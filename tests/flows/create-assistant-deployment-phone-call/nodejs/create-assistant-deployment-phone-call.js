const {
  AssistantDefinition,
  AssistantPhoneDeployment,
  ConnectionConfig,
  CreateAssistant,
  CreateAssistantDeploymentRequest,
  CreateAssistantPhoneDeployment,
  CreateAssistantProviderRequest,
  CreateAssistantRequest,
  CreateBulkPhoneCall,
  CreateBulkPhoneCallRequest,
  CreateConversationMetric,
  CreateConversationMetricRequest,
  CreatePhoneCall,
  CreatePhoneCallRequest,
  GetAllAssistantConversation,
  GetAllAssistantConversationRequest,
  GetAllAssistantConversationMessage,
  GetAllConversationMessageRequest,
  GetAssistantConversation,
  GetAssistantConversationRequest,
  GetAssistantDeploymentRequest,
  Metric,
  Metadata,
  Paginate,
  WithAuthContext,
} = require("@rapidaai/nodejs");
const { startMockARIServer } = require("../mock-ari-server");
const { projectCredentialAuth } = require("../../project-credential-auth");

const assistantEndpoint =
  process.env.ASSISTANT_API_ENDPOINT || "assistant-api:9007";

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

function callDeployment(connection, method, request, auth) {
  return new Promise((resolve, reject) => {
    connection.assistantDeploymentClient[method](
      request,
      WithAuthContext(auth),
      (error, response) => {
        if (error) reject(error);
        else resolve(response);
      },
    );
  });
}

function callClient(client, method, request, auth) {
  return new Promise((resolve, reject) => {
    client[method](
      request,
      WithAuthContext(auth),
      (error, response) => {
        if (error) reject(error);
        else resolve(response);
      },
    );
  });
}

async function expectTransportError(action, wantedCode, wantedMessage, invoke) {
  let observedError;
  try {
    await invoke();
  } catch (error) {
    observedError = error;
  }
  if (!observedError) {
    throw new Error(`${action} unexpectedly succeeded`);
  }
  if (
    observedError.code !== wantedCode ||
    !observedError.message.includes(wantedMessage)
  ) {
    throw new Error(
      `${action} returned ${observedError.code}: ${observedError.message}`,
      { cause: observedError },
    );
  }
}

function getDeploymentRequest(assistantID) {
  const request = new GetAssistantDeploymentRequest();
  request.setAssistantid(assistantID);
  return request;
}

function listDeploymentRequest(connection, assistantID) {
  const RequestType =
    connection.assistantDeploymentClient.getAllAssistantPhoneDeployment
      .requestType;
  const request = new RequestType();
  request.setAssistantid(assistantID);
  return request;
}

function assertPhoneDeployment(deployment, assistantID, status, action) {
  if (
    !deployment?.getId() ||
    deployment.getAssistantid() !== assistantID ||
    deployment.getPhoneprovidername() !== "asterisk" ||
    deployment.getStatus() !== status
  ) {
    throw new Error(`${action} returned unexpected deployment data`);
  }
}

function conversationRequests(assistantID, conversationID) {
  const paginate = new Paginate();
  paginate.setPage(1);
  paginate.setPagesize(20);

  const list = new GetAllAssistantConversationRequest();
  list.setAssistantid(assistantID);
  list.setPaginate(paginate);

  const messages = new GetAllConversationMessageRequest();
  messages.setAssistantid(assistantID);
  messages.setAssistantconversationid(conversationID);
  messages.setPaginate(paginate);

  const detail = new GetAssistantConversationRequest();
  detail.setAssistantid(assistantID);
  detail.setId(conversationID);

  return { list, messages, detail };
}

function assertConversation(conversation, assistantID, conversationID, action) {
  if (
    !conversation ||
    conversation.getId() !== conversationID ||
    conversation.getAssistantid() !== assistantID ||
    conversation.getSource() !== "phone-call" ||
    conversation.getDirection() !== "outbound"
  ) {
    throw new Error(`${action} returned unexpected conversation data`);
  }
}

function conversationMetricRequest(assistantID, conversationID) {
  const metric = new Metric();
  metric.setName("ci.flow.score");
  metric.setValue("1");
  metric.setDescription("Conversation flow coverage marker");

  const request = new CreateConversationMetricRequest();
  request.setAssistantid(assistantID);
  request.setAssistantconversationid(conversationID);
  request.addMetrics(metric);
  return request;
}

function authenticationModes() {
  return [
    {
      name: "personal access token",
      auth: ConnectionConfig.WithPersonalToken({
        Authorization: requireValue("FLOW_TOKEN"),
        AuthId: requireValue("FLOW_FIXTURE_ID"),
        ProjectId: requireValue("FLOW_PROJECT_ID"),
      }),
    },
    {
      name: "project API key",
      auth: projectCredentialAuth(ConnectionConfig, requireValue("FLOW_API_KEY")),
    },
  ];
}

async function runFlow(mode) {
  const auth = mode.auth;
  const connection = ConnectionConfig.DefaultConnectionConfig(
    auth,
  ).withCustomEndpoint({ assistant: assistantEndpoint }, true);
  const observerAuth = projectCredentialAuth(
    ConnectionConfig,
    requireValue("FLOW_OBSERVER_API_KEY"),
  );

  const providerModel =
    new CreateAssistantProviderRequest.CreateAssistantProviderModel();
  providerModel.setModelprovidername("openai");
  const provider = new CreateAssistantProviderRequest();
  provider.setDescription("CI phone flow model provider");
  provider.setModel(providerModel);

  const assistantRequest = new CreateAssistantRequest();
  assistantRequest.setName(`${requireValue("FLOW_ASSISTANT")} ${mode.name}`);
  assistantRequest.setVisibility("private");
  assistantRequest.setLanguage("english");
  assistantRequest.setAssistantprovider(provider);

  const assistantResponse = await CreateAssistant(
    connection,
    assistantRequest,
    auth,
  );
  requireSuccess(assistantResponse, "assistant creation");
  const assistantID = assistantResponse.getData()?.getId();
  if (!assistantID)
    throw new Error("assistant creation returned no identifier");

  const credentialOption = new Metadata();
  credentialOption.setKey("rapida.credential_id");
  credentialOption.setValue(requireValue("FLOW_VAULT_ID"));

  const phoneDeployment = new AssistantPhoneDeployment();
  phoneDeployment.setAssistantid(assistantID);
  phoneDeployment.setPhoneprovidername("asterisk");
  phoneDeployment.setGreeting("Hello from the CI phone flow");
  phoneDeployment.setIdealtimeout("30");
  phoneDeployment.setIdealtimeoutbackoff("2");
  phoneDeployment.setMaxsessionduration("180");
  phoneDeployment.addPhoneoptions(credentialOption);

  const deploymentRequest = new CreateAssistantDeploymentRequest();
  deploymentRequest.setPhone(phoneDeployment);
  await expectTransportError(
    "observer phone deployment creation",
    7,
    "Access denied",
    () =>
      callDeployment(
        connection,
        "createAssistantPhoneDeployment",
        deploymentRequest,
        observerAuth,
      ),
  );
  const deploymentResponse = await CreateAssistantPhoneDeployment(
    connection,
    deploymentRequest,
    auth,
  );
  requireSuccess(deploymentResponse, "phone deployment creation");
  const createdDeployment = deploymentResponse.getData();
  assertPhoneDeployment(
    createdDeployment,
    assistantID,
    "ACTIVE",
    "phone deployment creation",
  );

  const getRequest = getDeploymentRequest(assistantID);
  const getResponse = await callDeployment(
    connection,
    "getAssistantPhoneDeployment",
    getRequest,
    auth,
  );
  requireSuccess(getResponse, "phone deployment lookup");
  assertPhoneDeployment(
    getResponse.getData(),
    assistantID,
    "ACTIVE",
    "phone deployment lookup",
  );

  const listRequest = listDeploymentRequest(connection, assistantID);
  const listResponse = await callDeployment(
    connection,
    "getAllAssistantPhoneDeployment",
    listRequest,
    auth,
  );
  requireSuccess(listResponse, "phone deployment listing");
  if (
    listResponse.getPaginated()?.getTotalitem() !== 1 ||
    listResponse.getDataList()[0]?.getId() !== createdDeployment.getId()
  ) {
    throw new Error("phone deployment listing omitted the active deployment");
  }

  const observerGetResponse = await callDeployment(
    connection,
    "getAssistantPhoneDeployment",
    getRequest,
    observerAuth,
  );
  requireSuccess(observerGetResponse, "observer phone deployment lookup");
  const observerListResponse = await callDeployment(
    connection,
    "getAllAssistantPhoneDeployment",
    listRequest,
    observerAuth,
  );
  requireSuccess(observerListResponse, "observer phone deployment listing");
  await expectTransportError(
    "observer phone deployment disable",
    7,
    "Access denied",
    () =>
      callDeployment(
        connection,
        "disableAssistantPhoneDeployment",
        getRequest,
        observerAuth,
      ),
  );

  const assistant = new AssistantDefinition();
  assistant.setAssistantid(assistantID);
  assistant.setVersion("latest");
  const callRequest = new CreatePhoneCallRequest();
  callRequest.setAssistant(assistant);
  callRequest.setFromnumber(requireValue("FLOW_FROM_NUMBER"));
  callRequest.setTonumber(requireValue("FLOW_TO_NUMBER"));

  await expectTransportError(
    "observer phone call creation",
    7,
    "Access denied",
    () =>
      callClient(
        connection.conversationClient,
        "createPhoneCall",
        callRequest,
        observerAuth,
      ),
  );

  const callResponse = await CreatePhoneCall(connection, callRequest);
  requireSuccess(callResponse, "phone call creation");
  const conversationID = callResponse.getData()?.getId();
  if (!conversationID) {
    throw new Error("phone call creation returned no conversation identifier");
  }

  const requests = conversationRequests(assistantID, conversationID);
  const assistantListResponse = await GetAllAssistantConversation(
    connection,
    requests.list,
    observerAuth,
  );
  requireSuccess(assistantListResponse, "observer assistant conversation listing");
  if (assistantListResponse.getPaginated()?.getTotalitem() !== 1) {
    throw new Error("assistant conversation listing returned an unexpected count");
  }
  assertConversation(
    assistantListResponse.getDataList()[0],
    assistantID,
    conversationID,
    "assistant conversation listing",
  );

  const detailResponse = await GetAssistantConversation(
    connection,
    requests.detail,
    observerAuth,
  );
  requireSuccess(detailResponse, "observer assistant conversation detail");
  assertConversation(
    detailResponse.getData(),
    assistantID,
    conversationID,
    "assistant conversation detail",
  );

  const assistantMessagesResponse = await GetAllAssistantConversationMessage(
    connection,
    requests.messages,
    observerAuth,
  );
  requireSuccess(
    assistantMessagesResponse,
    "observer assistant conversation messages",
  );
  if (
    assistantMessagesResponse.getPaginated()?.getTotalitem() !== 0 ||
    assistantMessagesResponse.getDataList().length !== 0
  ) {
    throw new Error("new phone conversation unexpectedly contained messages");
  }

  const talkListResponse = await callClient(
    connection.conversationClient,
    "getAllAssistantConversation",
    requests.list,
    observerAuth,
  );
  requireSuccess(talkListResponse, "observer talk conversation listing");
  if (talkListResponse.getPaginated()?.getTotalitem() !== 1) {
    throw new Error("talk conversation listing returned an unexpected count");
  }
  assertConversation(
    talkListResponse.getDataList()[0],
    assistantID,
    conversationID,
    "talk conversation listing",
  );

  const talkMessagesResponse = await callClient(
    connection.conversationClient,
    "getAllConversationMessage",
    requests.messages,
    observerAuth,
  );
  requireSuccess(talkMessagesResponse, "observer talk conversation messages");
  if (talkMessagesResponse.getPaginated()?.getTotalitem() !== 0) {
    throw new Error("talk message listing returned an unexpected count");
  }

  const metricResponse = await CreateConversationMetric(
    connection,
    assistantID,
    conversationID,
    [
      {
        name: "ci.flow.score",
        value: "1",
        description: "Conversation flow coverage marker",
      },
    ],
  );
  requireSuccess(metricResponse, "conversation metric creation");

  const metricRequest = conversationMetricRequest(assistantID, conversationID);
  await expectTransportError(
    "observer conversation metric creation",
    7,
    "Access denied",
    () =>
      callClient(
        connection.conversationClient,
        "createConversationMetric",
        metricRequest,
        observerAuth,
      ),
  );

  const DashboardRequest =
    connection.assistantClient.getAssistantDashboard.requestType;
  const dashboardRequest = new DashboardRequest();
  dashboardRequest.setAssistantid(assistantID);
  const dashboardResponse = await callClient(
    connection.assistantClient,
    "getAssistantDashboard",
    dashboardRequest,
    observerAuth,
  );
  requireSuccess(dashboardResponse, "observer assistant dashboard");
  if (dashboardResponse.getData()?.getSummary()?.getTotalsessions() !== 1) {
    throw new Error("assistant dashboard omitted the outbound conversation");
  }

  const bulkRequest = new CreateBulkPhoneCallRequest();
  bulkRequest.addPhonecalls(callRequest);
  bulkRequest.addPhonecalls(callRequest);
  await expectTransportError(
    "observer bulk phone call creation",
    7,
    "Access denied",
    () =>
      callClient(
        connection.conversationClient,
        "createBulkPhoneCall",
        bulkRequest,
        observerAuth,
      ),
  );
  const bulkResponse = await CreateBulkPhoneCall(connection, bulkRequest);
  requireSuccess(bulkResponse, "bulk phone call creation");
  if (
    bulkResponse.getDataList().length !== 2 ||
    bulkResponse.getDataList().some((conversation) => !conversation.getId())
  ) {
    throw new Error("bulk phone call creation returned unexpected conversations");
  }

  const disableResponse = await callDeployment(
    connection,
    "disableAssistantPhoneDeployment",
    getRequest,
    auth,
  );
  requireSuccess(disableResponse, "phone deployment disable");
  const disabledDeployment = disableResponse.getData();
  assertPhoneDeployment(
    disabledDeployment,
    assistantID,
    "INACTIVE",
    "phone deployment disable",
  );

  const disabledGetResponse = await callDeployment(
    connection,
    "getAssistantPhoneDeployment",
    getRequest,
    observerAuth,
  );
  requireSuccess(disabledGetResponse, "disabled phone deployment lookup");
  if (disabledGetResponse.getData()?.getId() !== disabledDeployment.getId()) {
    throw new Error("phone deployment lookup did not return the inactive version");
  }

  const disabledListResponse = await callDeployment(
    connection,
    "getAllAssistantPhoneDeployment",
    listRequest,
    observerAuth,
  );
  requireSuccess(disabledListResponse, "disabled phone deployment listing");
  const deploymentHistory = disabledListResponse.getDataList();
  if (
    disabledListResponse.getPaginated()?.getTotalitem() !== 2 ||
    !deploymentHistory.some(
      (deployment) =>
        deployment.getId() === disabledDeployment.getId() &&
        deployment.getStatus() === "INACTIVE",
    ) ||
    deploymentHistory.some((deployment) => deployment.getStatus() === "ACTIVE")
  ) {
    throw new Error("phone deployment history did not preserve disabled state");
  }

  console.log(
    `Node SDK phone deployment and conversation lifecycle passed with ${mode.name}`,
  );
}

async function main() {
  const mockServer = await startMockARIServer(
    Number(requireValue("FLOW_ARI_PORT")),
  );
  try {
    for (const mode of authenticationModes()) {
      await runFlow(mode);
    }
  } finally {
    await new Promise((resolve, reject) => {
      mockServer.close((error) => (error ? reject(error) : resolve()));
    });
  }
}

main().then(
  () => process.exit(0),
  (error) => {
    console.error(error);
    process.exit(1);
  },
);
