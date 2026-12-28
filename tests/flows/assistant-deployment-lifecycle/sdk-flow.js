const { projectCredentialAuth } = require("../project-credential-auth");

function requireValue(name) {
  const value = process.env[name];
  if (!value) throw new Error(`${name} is required`);
  return value;
}

function requireSuccess(response, action) {
  if (!response?.getSuccess() || response.getCode() !== 200) {
    const message = response?.getError()?.getHumanmessage() || "unknown error";
    throw new Error(
      `${action} failed with code ${response?.getCode()}: ${message}`,
    );
  }
}

async function expectTransportError(action, invoke) {
  let observedError;
  try {
    await invoke();
  } catch (error) {
    observedError = error;
  }
  if (!observedError) throw new Error(`${action} unexpectedly succeeded`);
  if (observedError.code !== 7 || !observedError.message.includes("Access denied")) {
    throw new Error(
      `${action} returned ${observedError.code}: ${observedError.message}`,
      { cause: observedError },
    );
  }
}

function callDeployment(sdk, connection, method, request, auth) {
  return new Promise((resolve, reject) => {
    connection.assistantDeploymentClient[method](
      request,
      sdk.WithAuthContext(auth),
      (error, response) => {
        if (error) reject(error);
        else resolve(response);
      },
    );
  });
}

function deploymentTypes(sdk) {
  return [
    {
      name: "API",
      Model: sdk.AssistantApiDeployment,
      requestSetter: "setApi",
      createMethod: "createAssistantApiDeployment",
      getMethod: "getAssistantApiDeployment",
      listMethod: "getAllAssistantApiDeployment",
      disableMethod: "disableAssistantApiDeployment",
    },
    {
      name: "debugger",
      Model: sdk.AssistantDebuggerDeployment,
      requestSetter: "setDebugger",
      createMethod: "createAssistantDebuggerDeployment",
      getMethod: "getAssistantDebuggerDeployment",
      listMethod: "getAllAssistantDebuggerDeployment",
      disableMethod: "disableAssistantDebuggerDeployment",
    },
    {
      name: "web-plugin",
      Model: sdk.AssistantWebpluginDeployment,
      requestSetter: "setPlugin",
      createMethod: "createAssistantWebpluginDeployment",
      getMethod: "getAssistantWebpluginDeployment",
      listMethod: "getAllAssistantWebpluginDeployment",
      disableMethod: "disableAssistantWebpluginDeployment",
      configure(deployment) {
        deployment.addSuggestion("Ask about account status");
      },
    },
    {
      name: "WhatsApp",
      Model: sdk.AssistantWhatsappDeployment,
      requestSetter: "setWhatsapp",
      createMethod: "createAssistantWhatsappDeployment",
      getMethod: "getAssistantWhatsappDeployment",
      listMethod: "getAllAssistantWhatsappDeployment",
      disableMethod: "disableAssistantWhatsappDeployment",
      configure(deployment, sdkClient) {
        deployment.setWhatsappprovidername("ci-whatsapp");
        const option = new sdkClient.Metadata();
        option.setKey("ci.option");
        option.setValue("ci-value");
        deployment.addWhatsappoptions(option);
      },
      assert(deployment, action) {
        if (deployment.getWhatsappprovidername() !== "ci-whatsapp") {
          throw new Error(`${action} returned the wrong WhatsApp provider`);
        }
      },
      assertPersisted(deployment, action) {
        const options = deployment.getWhatsappoptionsList();
        if (
          options.length !== 1 ||
          options[0].getKey() !== "ci.option" ||
          options[0].getValue() !== "ci-value"
        ) {
          throw new Error(`${action} omitted the persisted WhatsApp option`);
        }
      },
    },
  ];
}

function createDeploymentRequest(sdk, type, assistantID) {
  const deployment = new type.Model();
  deployment.setAssistantid(assistantID);
  deployment.setGreeting(`Hello from the CI ${type.name} deployment`);
  deployment.setIdealtimeout("30");
  deployment.setIdealtimeoutbackoff("2");
  deployment.setMaxsessionduration("180");
  type.configure?.(deployment, sdk);

  const request = new sdk.CreateAssistantDeploymentRequest();
  request[type.requestSetter](deployment);
  return request;
}

function getDeploymentRequest(sdk, assistantID) {
  const request = new sdk.GetAssistantDeploymentRequest();
  request.setAssistantid(assistantID);
  return request;
}

function listDeploymentRequest(sdk, connection, type, assistantID) {
  const RequestType =
    sdk.GetAllAssistantDeploymentRequest ||
    connection.assistantDeploymentClient[type.listMethod].requestType;
  const request = new RequestType();
  request.setAssistantid(assistantID);
  return request;
}

function assertDeployment(type, deployment, assistantID, status, action) {
  if (
    !deployment?.getId() ||
    deployment.getAssistantid() !== assistantID ||
    deployment.getStatus() !== status
  ) {
    throw new Error(`${action} returned unexpected deployment data`);
  }
  type.assert?.(deployment, action);
}

async function createAssistant(sdk, connection, auth, name) {
  const providerModel =
    new sdk.CreateAssistantProviderRequest.CreateAssistantProviderModel();
  providerModel.setModelprovidername("openai");
  const provider = new sdk.CreateAssistantProviderRequest();
  provider.setDescription("CI deployment lifecycle provider");
  provider.setModel(providerModel);

  const request = new sdk.CreateAssistantRequest();
  request.setName(name);
  request.setVisibility("private");
  request.setLanguage("english");
  request.setAssistantprovider(provider);

  const response = await sdk.CreateAssistant(connection, request, auth);
  requireSuccess(response, "assistant creation");
  const assistantID = response.getData()?.getId();
  if (!assistantID) throw new Error("assistant creation returned no identifier");
  return assistantID;
}

async function exerciseDeployment(
  sdk,
  connection,
  type,
  assistantID,
  auth,
  observerAuth,
) {
  const createRequest = createDeploymentRequest(sdk, type, assistantID);
  await expectTransportError(`observer ${type.name} deployment creation`, () =>
    callDeployment(sdk, connection, type.createMethod, createRequest, observerAuth),
  );

  const createResponse = await callDeployment(
    sdk,
    connection,
    type.createMethod,
    createRequest,
    auth,
  );
  requireSuccess(createResponse, `${type.name} deployment creation`);
  const created = createResponse.getData();
  assertDeployment(type, created, assistantID, "ACTIVE", `${type.name} creation`);

  const getRequest = getDeploymentRequest(sdk, assistantID);
  const listRequest = listDeploymentRequest(sdk, connection, type, assistantID);

  for (const [readerName, readerAuth] of [
    ["owner", auth],
    ["observer", observerAuth],
  ]) {
    const getResponse = await callDeployment(
      sdk,
      connection,
      type.getMethod,
      getRequest,
      readerAuth,
    );
    requireSuccess(getResponse, `${readerName} ${type.name} deployment lookup`);
    assertDeployment(
      type,
      getResponse.getData(),
      assistantID,
      "ACTIVE",
      `${readerName} ${type.name} lookup`,
    );
    type.assertPersisted?.(
      getResponse.getData(),
      `${readerName} ${type.name} lookup`,
    );

    const listResponse = await callDeployment(
      sdk,
      connection,
      type.listMethod,
      listRequest,
      readerAuth,
    );
    requireSuccess(listResponse, `${readerName} ${type.name} deployment listing`);
    if (
      listResponse.getPaginated()?.getTotalitem() !== 1 ||
      listResponse.getDataList()[0]?.getId() !== created.getId()
    ) {
      throw new Error(`${readerName} ${type.name} listing omitted the deployment`);
    }
    type.assertPersisted?.(
      listResponse.getDataList()[0],
      `${readerName} ${type.name} listing`,
    );
  }

  await expectTransportError(`observer ${type.name} deployment disable`, () =>
    callDeployment(sdk, connection, type.disableMethod, getRequest, observerAuth),
  );

  const disableResponse = await callDeployment(
    sdk,
    connection,
    type.disableMethod,
    getRequest,
    auth,
  );
  requireSuccess(disableResponse, `${type.name} deployment disable`);
  const disabled = disableResponse.getData();
  assertDeployment(type, disabled, assistantID, "INACTIVE", `${type.name} disable`);

  const disabledGetResponse = await callDeployment(
    sdk,
    connection,
    type.getMethod,
    getRequest,
    observerAuth,
  );
  requireSuccess(disabledGetResponse, `disabled ${type.name} deployment lookup`);
  if (disabledGetResponse.getData()?.getId() !== disabled.getId()) {
    throw new Error(`${type.name} lookup did not return the inactive version`);
  }
  type.assertPersisted?.(
    disabledGetResponse.getData(),
    `disabled ${type.name} deployment lookup`,
  );

  const historyResponse = await callDeployment(
    sdk,
    connection,
    type.listMethod,
    listRequest,
    observerAuth,
  );
  requireSuccess(historyResponse, `${type.name} deployment history`);
  const history = historyResponse.getDataList();
  const inactiveVersion = history.find(
    (deployment) =>
      deployment.getId() === disabled.getId() &&
      deployment.getStatus() === "INACTIVE",
  );
  if (
    historyResponse.getPaginated()?.getTotalitem() !== 2 ||
    !inactiveVersion ||
    history.some((deployment) => deployment.getStatus() === "ACTIVE")
  ) {
    throw new Error(`${type.name} history did not preserve disabled state`);
  }
  type.assertPersisted?.(inactiveVersion, `${type.name} deployment history`);
}

async function runDeploymentLifecycle(sdk, makeConnection, clientName) {
  const observerAuth = projectCredentialAuth(
    sdk.ConnectionConfig,
    requireValue("FLOW_OBSERVER_API_KEY"),
  );
  const modes = [
    {
      name: "personal access token",
      auth: sdk.ConnectionConfig.WithPersonalToken({
        Authorization: requireValue("FLOW_TOKEN"),
        AuthId: requireValue("FLOW_FIXTURE_ID"),
        ProjectId: requireValue("FLOW_PROJECT_ID"),
      }),
    },
    {
      name: "project API key",
      auth: projectCredentialAuth(
        sdk.ConnectionConfig,
        requireValue("FLOW_API_KEY"),
      ),
    },
  ];

  for (const mode of modes) {
    const connection = makeConnection(mode.auth);
    const assistantID = await createAssistant(
      sdk,
      connection,
      mode.auth,
      `${requireValue("FLOW_ASSISTANT")} ${mode.name}`,
    );
    for (const type of deploymentTypes(sdk)) {
      await exerciseDeployment(
        sdk,
        connection,
        type,
        assistantID,
        mode.auth,
        observerAuth,
      );
    }
    console.log(`${clientName} deployment lifecycle passed with ${mode.name}`);
  }
}

module.exports = { runDeploymentLifecycle };
