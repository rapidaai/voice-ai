require("../../react-environment");

const { projectCredentialAuth } = require("../../project-credential-auth");

const {
  AssistantDefinition,
  ConnectionConfig,
  CreateAssistant,
  CreateAssistantProviderRequest,
  CreateAssistantRequest,
  GetAssistant,
  GetAssistantRequest,
  WebTalk,
} = require("@rapidaai/react");

const webEndpoint = process.env.WEB_API_REACT_ENDPOINT || "http://web-api:9001";
const assistantEndpoint =
  process.env.ASSISTANT_API_REACT_ENDPOINT || "http://assistant-api:9007";

function requireValue(name) {
  const value = process.env[name];
  if (!value) {
    throw new Error(`${name} is required`);
  }
  return value;
}

function createRequest() {
  const model =
    new CreateAssistantProviderRequest.CreateAssistantProviderModel();
  model.setModelprovidername("openai");
  const provider = new CreateAssistantProviderRequest();
  provider.setModel(model);
  const request = new CreateAssistantRequest();
  request.setName("Rejected React authorization request");
  request.setVisibility("private");
  request.setLanguage("english");
  request.setAssistantprovider(provider);
  return request;
}

function getRequest(assistantID) {
  const definition = new AssistantDefinition();
  definition.setAssistantid(assistantID);
  const request = new GetAssistantRequest();
  request.setAssistantdefinition(definition);
  return request;
}

async function expectDenied(action, wantedCode, invoke) {
  try {
    await invoke();
    throw new Error(`${action} unexpectedly succeeded`);
  } catch (error) {
    if (error?.message === `${action} unexpectedly succeeded`) {
      throw error;
    }
    if (error?.code === wantedCode) {
      console.log(`${action} was rejected with transport code ${error.code}`);
      return;
    }
    throw new Error(`${action} returned an unexpected error`, { cause: error });
  }
}

async function expectMissing(action, invoke) {
  try {
    await invoke();
    throw new Error(`${action} unexpectedly succeeded`);
  } catch (error) {
    if (error?.message === `${action} unexpectedly succeeded`) {
      throw error;
    }
    if (error?.code === 2 && error?.message === "record not found") {
      console.log(`${action} was rejected as not found`);
      return;
    }
    throw new Error(`${action} returned an unexpected error`, { cause: error });
  }
}

function expectStreamDenied(action, wantedCode, wantedDetails, openStream) {
  return new Promise((resolve, reject) => {
    let stream;
    const timeout = setTimeout(() => {
      stream?.cancel();
      reject(new Error(`${action} did not return a transport status`));
    }, 5000);
    const finish = (status) => {
      clearTimeout(timeout);
      if (status?.code === wantedCode && status?.details === wantedDetails) {
        console.log(`${action} was rejected with transport code ${status.code}`);
        resolve();
        return;
      }
      reject(
        new Error(
          `${action} returned unexpected transport status ${status?.code}: ${status?.details}`,
        ),
      );
    };
    try {
      stream = openStream();
      stream.on("status", finish);
      stream.end();
    } catch (error) {
      clearTimeout(timeout);
      reject(error);
    }
  });
}

async function main() {
  const connection = new ConnectionConfig(
    { assistant: assistantEndpoint, web: webEndpoint },
    process.env.FLOW_SDK_DEBUG === "true",
  );
  const ownerID = requireValue("FLOW_FIXTURE_ID");
  const ownerProjectID = requireValue("FLOW_PROJECT_ID");
  const ownerToken = requireValue("FLOW_TOKEN");

  await expectDenied("invalid personal access token", 16, () =>
    CreateAssistant(
      connection,
      createRequest(),
      ConnectionConfig.WithPersonalToken({
        Authorization: "invalid-personal-access-token",
        AuthId: ownerID,
        ProjectId: ownerProjectID,
      }),
    ),
  );

  await expectDenied("invalid project API key", 16, () =>
    CreateAssistant(
      connection,
      createRequest(),
      projectCredentialAuth(ConnectionConfig, "invalid"),
    ),
  );

  await expectDenied("cross-project access", 16, () =>
    CreateAssistant(
      connection,
      createRequest(),
      ConnectionConfig.WithPersonalToken({
        Authorization: ownerToken,
        AuthId: ownerID,
        ProjectId: requireValue("FLOW_OTHER_PROJECT_ID"),
      }),
    ),
  );

  await expectDenied("user without project permission", 7, () =>
    CreateAssistant(
      connection,
      createRequest(),
      ConnectionConfig.WithPersonalToken({
        Authorization: requireValue("FLOW_RESTRICTED_TOKEN"),
        AuthId: requireValue("FLOW_RESTRICTED_USER_ID"),
        ProjectId: ownerProjectID,
      }),
    ),
  );

  await expectMissing("viewer authentication fixture", () =>
    GetAssistant(
      connection,
      getRequest("999999999999"),
      ConnectionConfig.WithPersonalToken({
        Authorization: requireValue("FLOW_RESTRICTED_TOKEN"),
        AuthId: requireValue("FLOW_RESTRICTED_USER_ID"),
        ProjectId: ownerProjectID,
      }),
    ),
  );

  await expectStreamDenied(
    "WebTalk with invalid authentication",
    16,
    "Invalid authentication credentials",
    () =>
      WebTalk(
        connection,
        ConnectionConfig.WithPersonalToken({
          Authorization: "invalid-personal-access-token",
          AuthId: ownerID,
          ProjectId: ownerProjectID,
        }),
      ),
  );

  await expectStreamDenied(
    "WebTalk without runtime permission",
    7,
    "Access denied",
    () =>
      WebTalk(
        connection,
        ConnectionConfig.WithPersonalToken({
          Authorization: requireValue("FLOW_RESTRICTED_TOKEN"),
          AuthId: requireValue("FLOW_RESTRICTED_USER_ID"),
          ProjectId: ownerProjectID,
        }),
      ),
  );

  await expectMissing("nonexistent assistant identifier", () =>
    GetAssistant(
      connection,
      getRequest("999999999999"),
      ConnectionConfig.WithPersonalToken({
        Authorization: ownerToken,
        AuthId: ownerID,
        ProjectId: ownerProjectID,
      }),
    ),
  );

  console.log("React SDK authorization boundary flow passed");
}

main().then(
  () => process.exit(0),
  (error) => {
    console.error(error);
    process.exit(1);
  },
);
