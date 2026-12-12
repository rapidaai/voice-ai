const {
  ConnectionConfig,
  GetAllAssistant,
  GetAllAssistantRequest,
  Paginate,
} = require("@rapidaai/nodejs");
const { projectCredentialAuth } = require("./tests/flows/project-credential-auth");

const assistantEndpoint = "assistant-api:9007";
// Smoke credentials are run-scoped and stay inside the isolated Compose network.

function createRequest() {
  const paginate = new Paginate();
  paginate.setPage(1);
  paginate.setPagesize(20);

  const request = new GetAllAssistantRequest();
  request.setPaginate(paginate);
  return request;
}

async function verifyAuthentication(name, authentication) {
  const connection = ConnectionConfig.DefaultConnectionConfig(authentication)
    .withCustomEndpoint({ assistant: assistantEndpoint }, true);
  const response = await GetAllAssistant(connection, createRequest());

  if (!response.getSuccess() || response.getCode() !== 200) {
    throw new Error(`${name} SDK request failed with code ${response.getCode()}`);
  }

  console.log(`${name} SDK authentication passed`);
}

async function main() {
  await verifyAuthentication(
    "Project API key",
    projectCredentialAuth(ConnectionConfig, process.env.CI_STACK_PROJECT_API_KEY),
  );
  await verifyAuthentication(
    "Personal access token",
    ConnectionConfig.WithPersonalToken({
      Authorization: process.env.CI_STACK_AUTH_TOKEN,
      AuthId: "1",
      ProjectId: "1",
    }),
  );
}

main().then(
  () => process.exit(0),
  (error) => {
    console.error(error);
    process.exit(1);
  },
);
