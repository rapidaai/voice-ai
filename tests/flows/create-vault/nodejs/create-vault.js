const {
  ConnectionConfig,
  AllOrganizationCredential,
  CreateProviderKey,
  DeleteProviderKey,
  GetCredentialRequest,
  WithAuthContext,
} = require("@rapidaai/nodejs");
const { projectCredentialAuth } = require("../../project-credential-auth");

const webEndpoint = process.env.WEB_API_ENDPOINT || "web-api:9001";

function requireValue(name) {
  const value = process.env[name];
  if (!value) {
    throw new Error(`${name} is required`);
  }
  return value;
}

function requireSuccess(response, action) {
  if (!response?.getSuccess() || response.getCode() !== 200) {
    const message = response?.getError()?.getHumanmessage() || "unknown error";
    throw new Error(`${action} failed with code ${response?.getCode()}: ${message}`);
  }
}

function call(invoke) {
  return new Promise((resolve, reject) => {
    invoke((error, response) => {
      if (error) reject(error);
      else resolve(response);
    });
  });
}

async function expectTransportError(action, wantedCode, invoke) {
  let observedError;
  try {
    await invoke();
  } catch (error) {
    observedError = error;
  }
  if (!observedError) {
    throw new Error(`${action} unexpectedly succeeded`);
  }
  if (observedError.code !== wantedCode) {
    throw new Error(
      `${action} returned transport code ${observedError.code}: ${observedError.message}`,
      { cause: observedError },
    );
  }
}

function getCredential(connection, vaultID, auth, method = "getCredential") {
  const request = new GetCredentialRequest();
  request.setVaultid(vaultID);
  return call((callback) =>
    connection.vaultClient[method](
      request,
      WithAuthContext(auth),
      callback,
    ),
  );
}

async function main() {
  const vaultName = requireValue("FLOW_VAULT_NAME");
  const auth = ConnectionConfig.WithPersonalToken({
    Authorization: requireValue("FLOW_TOKEN"),
    AuthId: requireValue("FLOW_FIXTURE_ID"),
    ProjectId: requireValue("FLOW_PROJECT_ID"),
  });
  const connection = new ConnectionConfig({ web: webEndpoint }, true);
  const projectAuth = projectCredentialAuth(
    ConnectionConfig,
    requireValue("FLOW_API_KEY"),
  );
  const observerAuth = projectCredentialAuth(
    ConnectionConfig,
    requireValue("FLOW_OBSERVER_API_KEY"),
  );
  const response = await CreateProviderKey(
    connection,
    "openai",
    "OpenAI",
    { api_key: "ci-openai-key" },
    vaultName,
    auth,
  );
  requireSuccess(response, "vault creation");

  const credential = response.getData();
  if (!credential || credential.getName() !== vaultName) {
    throw new Error("vault creation returned unexpected data");
  }
  if (credential.getProvider() !== "openai:OpenAI") {
    throw new Error("vault creation returned the wrong provider");
  }
  if (credential.getValue()?.toJavaScript().api_key !== "ci-openai-key") {
    throw new Error("vault creation returned the wrong credential value");
  }

  const listResponse = await AllOrganizationCredential(
    connection,
    1,
    100,
    [],
    auth,
  );
  requireSuccess(listResponse, "vault metadata listing");
  const listedCredential = listResponse
    .getDataList()
    .find((item) => item.getId() === credential.getId());
  if (
    !listedCredential ||
    listedCredential.getName() !== vaultName ||
    listedCredential.getProvider() !== "openai:OpenAI" ||
    listedCredential.getValue() !== undefined
  ) {
    throw new Error("vault metadata listing returned unexpected secret metadata");
  }

  const getResponse = await getCredential(
    connection,
    credential.getId(),
    auth,
  );
  requireSuccess(getResponse, "vault secret lookup");
  if (
    getResponse.getData()?.getId() !== credential.getId() ||
    getResponse.getData()?.getValue()?.toJavaScript().api_key !== "ci-openai-key"
  ) {
    throw new Error("vault secret lookup returned unexpected data");
  }

  const projectListResponse = await AllOrganizationCredential(
    connection,
    1,
    100,
    [],
    projectAuth,
  );
  requireSuccess(projectListResponse, "project-key vault metadata listing");
  if (
    !projectListResponse
      .getDataList()
      .some((item) => item.getId() === credential.getId())
  ) {
    throw new Error("project-key vault listing omitted the created credential");
  }
  const projectGetResponse = await getCredential(
    connection,
    credential.getId(),
    projectAuth,
  );
  requireSuccess(projectGetResponse, "project-key vault secret lookup");
  if (
    projectGetResponse.getData()?.getValue()?.toJavaScript().api_key !==
    "ci-openai-key"
  ) {
    throw new Error("project-key vault secret lookup returned unexpected data");
  }

  await expectTransportError("observer vault metadata listing", 7, () =>
    AllOrganizationCredential(connection, 1, 100, [], observerAuth),
  );
  await expectTransportError("observer vault secret lookup", 7, () =>
    getCredential(connection, credential.getId(), observerAuth),
  );
  await expectTransportError("observer vault creation", 7, () =>
    CreateProviderKey(
      connection,
      "openai",
      "OpenAI",
      { api_key: "must-not-persist" },
      "CI observer denied key",
      observerAuth,
    ),
  );

  await expectTransportError("unauthenticated vault metadata listing", 16, () =>
    AllOrganizationCredential(
      connection,
      1,
      100,
      [],
      undefined,
    ),
  );
  await expectTransportError("disabled vault deletion", 14, () =>
    DeleteProviderKey(connection, credential.getId(), auth),
  );
  await expectTransportError("disabled OAuth credential lookup", 14, () =>
    getCredential(connection, credential.getId(), auth, "getOauth2Credential"),
  );

  const afterRejection = await getCredential(
    connection,
    credential.getId(),
    auth,
  );
  requireSuccess(afterRejection, "vault lookup after rejected deletion");
  if (afterRejection.getData()?.getId() !== credential.getId()) {
    throw new Error("rejected vault deletion changed the credential");
  }

  console.log("Node SDK vault metadata, secret, policy, and disabled routes passed");
}

main().then(
  () => process.exit(0),
  (error) => {
    console.error(error);
    process.exit(1);
  },
);
