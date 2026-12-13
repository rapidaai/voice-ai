require("../../react-environment");

const sdk = require("@rapidaai/react");
const { runKnowledgeBaseLifecycle } = require("../sdk-flow");

const webEndpoint = process.env.WEB_API_REACT_ENDPOINT || "http://web-api:9001";
const assistantEndpoint =
  process.env.ASSISTANT_API_REACT_ENDPOINT || "http://assistant-api:9007";

runKnowledgeBaseLifecycle(
  sdk,
  () =>
    new sdk.ConnectionConfig(
      { web: webEndpoint, assistant: assistantEndpoint },
      process.env.FLOW_SDK_DEBUG === "true",
    ),
  "React SDK",
).catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
