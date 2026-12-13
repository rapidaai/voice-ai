const sdk = require("@rapidaai/nodejs");
const { runTextConversation } = require("../sdk-flow");

const assistantEndpoint =
  process.env.ASSISTANT_API_ENDPOINT || "assistant-api:9007";

const talk = {
  ConversationInitialization: sdk.ConversationInitialization,
  open(sdkClient, connection, auth, handlers) {
    const stream = sdkClient.AssistantTalk(connection.conversationClient, auth);
    stream.on("data", handlers.onData);
    stream.on("error", handlers.onError);
    stream.on("end", handlers.onEnd);
    return {
      write: (request) => stream.write(request),
      end: () => stream.end(),
      close: () => stream.cancel(),
    };
  },
};

runTextConversation(sdk, {
  makeConnection: (auth) =>
    sdk.ConnectionConfig.DefaultConnectionConfig(auth).withCustomEndpoint(
      { assistant: assistantEndpoint },
      true,
    ),
  clientName: "Node SDK",
  talk,
}).catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
