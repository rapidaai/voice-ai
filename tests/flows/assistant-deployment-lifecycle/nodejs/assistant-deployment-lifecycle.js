const sdk = require("@rapidaai/nodejs");
const { runDeploymentLifecycle } = require("../sdk-flow");

const assistantEndpoint =
  process.env.ASSISTANT_API_ENDPOINT || "assistant-api:9007";

runDeploymentLifecycle(
  sdk,
  (auth) =>
    sdk.ConnectionConfig.DefaultConnectionConfig(auth).withCustomEndpoint(
      { assistant: assistantEndpoint },
      true,
    ),
  "Node SDK",
).catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
