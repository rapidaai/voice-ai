const sdk = require("@rapidaai/nodejs");
const { runToolLogObservability } = require("../sdk-flow");

const assistantEndpoint =
  process.env.ASSISTANT_API_ENDPOINT || "assistant-api:9007";

runToolLogObservability(
  sdk,
  () =>
    sdk.ConnectionConfig.DefaultConnectionConfig().withCustomEndpoint(
      { assistant: assistantEndpoint },
      true,
    ),
  "Node SDK",
).catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
