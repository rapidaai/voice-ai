require("../../react-environment");

const sdk = require("@rapidaai/react");
const { runTextConversation } = require("../sdk-flow");

const webEndpoint = process.env.WEB_API_REACT_ENDPOINT || "http://web-api:9001";
const assistantEndpoint =
  process.env.ASSISTANT_API_REACT_ENDPOINT || "http://assistant-api:9007";

// @rapidaai/react 1.1.95 does not export ConversationInitialization, but its bundled
// google-protobuf code registers every talk_api message on the global proto namespace.
const ConversationInitialization =
  globalThis.proto?.talk_api?.ConversationInitialization;
if (typeof ConversationInitialization !== "function") {
  throw new Error("released React SDK does not expose ConversationInitialization");
}

const talk = {
  ConversationInitialization,
  open(sdkClient, connection, auth, handlers) {
    const stream = sdkClient.AssistantTalk(connection, auth);
    let failed = false;
    stream.on("data", handlers.onData);
    stream.on("status", (status) => {
      if (status.code !== 0) {
        failed = true;
        handlers.onError({ code: status.code, message: status.details });
      }
    });
    stream.on("end", () => {
      if (!failed) handlers.onEnd();
    });
    return {
      write: (request) => stream.write(request),
      end: () => stream.end(),
      close: () => stream.cancel(),
    };
  },
};

runTextConversation(sdk, {
  makeConnection: () =>
    new sdk.ConnectionConfig(
      { web: webEndpoint, assistant: assistantEndpoint },
      process.env.FLOW_SDK_DEBUG === "true",
    ),
  clientName: "React SDK",
  talk,
}).catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
