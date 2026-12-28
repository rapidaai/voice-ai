const http = require("http");
const { projectCredentialAuth } = require("../project-credential-auth");

const ACCESS_DENIED_CODE = 7;
const ACCESS_DENIED_MESSAGE = "Access denied";
const MOCK_MODEL = "ci-text-model";
const STREAM_MODE_TEXT = 1;
const DISCONNECTION_TYPE_USER = 2;
const TALK_TIMEOUT_MS = 30000;
const POLL_TIMEOUT_MS = 20000;
const POLL_INTERVAL_MS = 250;
// A new gRPC conversation currently reports conversation.resume because initialization
// carries the created conversation identifier. Accept either initialization event.
const INITIALIZATION_EVENTS = ["conversation.begin", "conversation.resume"];
const DEBUG = process.env.FLOW_SDK_DEBUG === "true";

function debug(...values) {
  if (DEBUG) console.error("[text-conversation]", ...values);
}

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

function assertAccessDenied(action, error) {
  if (!error) throw new Error(`${action} unexpectedly succeeded`);
  if (error.code !== ACCESS_DENIED_CODE || !String(error.message).includes(ACCESS_DENIED_MESSAGE)) {
    throw new Error(`${action} returned ${error.code}: ${error.message}`, { cause: error });
  }
}

async function expectAccessDenied(action, invoke) {
  let observedError;
  try {
    await invoke();
  } catch (error) {
    observedError = error;
  }
  assertAccessDenied(action, observedError);
}

function call(sdk, client, method, request, auth) {
  return new Promise((resolve, reject) => {
    client[method](request, sdk.WithAuthContext(auth), (error, response) => {
      if (error) reject(error);
      else resolve(response);
    });
  });
}

function requestClass(sdk, name, client, method, serviceName) {
  const RequestType =
    sdk[name] ||
    client?.[method]?.requestType ||
    sdk[serviceName]?.[method.charAt(0).toUpperCase() + method.slice(1)]?.requestType;
  if (!RequestType) throw new Error(`released SDK does not expose ${name}`);
  return RequestType;
}

function delay(milliseconds) {
  return new Promise((resolve) => setTimeout(resolve, milliseconds));
}

async function poll(action, read) {
  const deadline = Date.now() + POLL_TIMEOUT_MS;
  let lastValue;
  while (Date.now() < deadline) {
    lastValue = await read();
    if (lastValue.done) return lastValue.value;
    await delay(POLL_INTERVAL_MS);
  }
  throw new Error(`${action} did not converge within ${POLL_TIMEOUT_MS}ms: ${lastValue?.reason || "no detail"}`);
}

function pagination(sdk) {
  const paginate = new sdk.Paginate();
  paginate.setPage(1);
  paginate.setPagesize(50);
  return paginate;
}

function metadata(sdk, key, value) {
  const option = new sdk.Metadata();
  option.setKey(key);
  option.setValue(value);
  return option;
}

function startMockServer(port, expectedUserText, assistantReply, token) {
  const state = { completions: 0, webhooks: [] };
  const server = http.createServer((request, response) => {
    let body = "";
    request.setEncoding("utf8");
    request.on("data", (chunk) => {
      body += chunk;
    });
    request.on("end", () => {
      debug("mock request", request.method, request.url, body.slice(0, 2000));
      if (request.method === "POST" && request.url === "/webhook") {
        let payload = {};
        try {
          payload = JSON.parse(body || "{}");
        } catch {
          payload = {};
        }
        state.webhooks.push(payload);
        response.writeHead(200, { "Content-Type": "application/json" });
        response.end(JSON.stringify({ received: true }));
        return;
      }
      if (request.method !== "POST" || request.url !== "/v1/chat/completions") {
        response.writeHead(404, { "Content-Type": "application/json" });
        response.end(JSON.stringify({ error: { message: "not found" } }));
        return;
      }
      let payload;
      try {
        payload = JSON.parse(body);
      } catch {
        payload = {};
      }
      const userMessages = (payload.messages || []).filter((item) => item.role === "user");
      const lastUserMessage = userMessages[userMessages.length - 1];
      if (
        request.headers.authorization !== `Bearer ${token}` ||
        payload.model !== MOCK_MODEL ||
        payload.stream !== true ||
        lastUserMessage?.content !== expectedUserText
      ) {
        response.writeHead(400, { "Content-Type": "application/json" });
        response.end(JSON.stringify({ error: { message: "unexpected provider request" } }));
        return;
      }
      state.completions += 1;
      const chunk = (delta, finishReason) =>
        `data: ${JSON.stringify({
          id: "chatcmpl-ci-text-conversation",
          object: "chat.completion.chunk",
          created: 1,
          model: MOCK_MODEL,
          choices: [{ index: 0, delta, finish_reason: finishReason }],
        })}\n\n`;
      response.writeHead(200, {
        "Content-Type": "text/event-stream",
        "Cache-Control": "no-cache",
        Connection: "keep-alive",
      });
      response.write(chunk({ role: "assistant", content: "" }, null));
      response.write(chunk({ content: assistantReply }, null));
      response.write(chunk({}, "stop"));
      response.end("data: [DONE]\n\n");
    });
  });
  return new Promise((resolve, reject) => {
    server.once("error", reject);
    server.listen(port, "0.0.0.0", () => resolve({ server, state }));
  });
}

function closeServer(server) {
  return new Promise((resolve) => {
    server.closeAllConnections?.();
    server.close(() => resolve());
  });
}

function initializationRequest(sdk, ConversationInitialization, assistantID) {
  const definition = new sdk.AssistantDefinition();
  definition.setAssistantid(assistantID);
  definition.setVersion("latest");
  const initialization = new ConversationInitialization();
  initialization.setAssistant(definition);
  initialization.setStreammode(STREAM_MODE_TEXT);
  const request = new sdk.AssistantTalkRequest();
  request.setInitialization(initialization);
  return request;
}

function userMessageRequest(sdk, text) {
  const message = new sdk.ConversationUserMessage();
  message.setId("ci-client-message");
  message.setText(text);
  message.setCompleted(true);
  const request = new sdk.AssistantTalkRequest();
  request.setMessage(message);
  return request;
}

function disconnectionRequest(sdk) {
  const disconnection = new sdk.ConversationDisconnection();
  disconnection.setType(DISCONNECTION_TYPE_USER);
  const request = new sdk.AssistantTalkRequest();
  request.setDisconnection(disconnection);
  return request;
}

function expectTalkDenied(sdk, talk, ConversationInitialization, connection, auth, assistantID, action) {
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => {
      stream.close();
      reject(new Error(`${action} did not fail within ${TALK_TIMEOUT_MS}ms`));
    }, TALK_TIMEOUT_MS);
    const stream = talk.open(sdk, connection, auth, {
      onData: () => {},
      onError: (error) => {
        clearTimeout(timer);
        try {
          assertAccessDenied(action, error);
          resolve();
        } catch (assertionError) {
          reject(assertionError);
        }
      },
      onEnd: () => {
        clearTimeout(timer);
        reject(new Error(`${action} ended without an access-denied status`));
      },
    });
    stream.write(initializationRequest(sdk, ConversationInitialization, assistantID));
  });
}

function runTalkTurn(sdk, talk, ConversationInitialization, connection, auth, assistantID, userText, action) {
  return new Promise((resolve, reject) => {
    const turn = { conversationID: "", userContextID: "", assistantContextID: "", assistantText: "" };
    let settled = false;
    let completed = false;
    const finish = (error) => {
      if (settled) return;
      settled = true;
      clearTimeout(timer);
      if (error) {
        stream.close();
        reject(error);
      } else {
        resolve(turn);
      }
    };
    const timer = setTimeout(() => {
      finish(new Error(`${action} did not complete within ${TALK_TIMEOUT_MS}ms: ${JSON.stringify(turn)}`));
    }, TALK_TIMEOUT_MS);
    const stream = talk.open(sdk, connection, auth, {
      onData: (response) => {
        debug("talk response", JSON.stringify(response.toObject()).slice(0, 1000));
        if (completed) return;
        if (response.hasError?.() && response.getError()) {
          finish(new Error(`${action} returned conversation error: ${response.getError().getMessage()}`));
          return;
        }
        if (response.hasInitialization() && !turn.conversationID) {
          turn.conversationID = response.getInitialization().getAssistantconversationid();
          if (!turn.conversationID) {
            finish(new Error(`${action} initialization returned no conversation identifier`));
            return;
          }
          stream.write(userMessageRequest(sdk, userText));
          return;
        }
        if (response.hasUser() && response.getUser().getCompleted()) {
          turn.userContextID = response.getUser().getId();
          return;
        }
        if (response.hasAssistant() && response.getAssistant().getCompleted()) {
          turn.assistantContextID = response.getAssistant().getId();
          turn.assistantText = response.getAssistant().getText();
          completed = true;
          stream.write(disconnectionRequest(sdk));
          stream.end();
        }
      },
      onError: (error) => {
        if (completed) {
          finish();
          return;
        }
        finish(new Error(`${action} failed with ${error.code}: ${error.message}`, { cause: error }));
      },
      onEnd: () => {
        if (completed) finish();
        else finish(new Error(`${action} ended before the assistant response: ${JSON.stringify(turn)}`));
      },
    });
    stream.write(initializationRequest(sdk, ConversationInitialization, assistantID));
  });
}

async function createAssistant(sdk, connection, setupAuth, mode) {
  const model = new sdk.CreateAssistantProviderRequest.CreateAssistantProviderModel();
  model.setModelprovidername("custom-llm");
  const systemPrompt = new sdk.TextPrompt();
  systemPrompt.setRole("system");
  systemPrompt.setContent("You are the CI order status assistant.");
  const template = new sdk.TextChatCompletePrompt();
  template.setPromptList([systemPrompt]);
  model.setTemplate(template);
  model.setAssistantmodeloptionsList([
    metadata(sdk, "rapida.credential_id", requireValue("FLOW_VAULT_ID")),
    metadata(sdk, "model.name", MOCK_MODEL),
  ]);
  const provider = new sdk.CreateAssistantProviderRequest();
  provider.setDescription("CI text conversation mock model");
  provider.setModel(model);

  const request = new sdk.CreateAssistantRequest();
  request.setName(`${requireValue("FLOW_ASSISTANT")} ${mode.name}`);
  request.setDescription("Created by the assistant text conversation flow");
  request.setVisibility("private");
  request.setLanguage("english");
  request.setAssistantprovider(provider);

  const response = await sdk.CreateAssistant(connection, request, setupAuth);
  requireSuccess(response, `assistant creation for ${mode.name}`);
  const assistantID = response.getData()?.getId();
  if (!assistantID) throw new Error(`assistant creation for ${mode.name} returned no identifier`);
  return assistantID;
}

async function createDeployments(sdk, connection, setupAuth, assistantID, mode) {
  const deployments = [
    { Model: sdk.AssistantApiDeployment, setter: "setApi", method: "createAssistantApiDeployment" },
    { Model: sdk.AssistantDebuggerDeployment, setter: "setDebugger", method: "createAssistantDebuggerDeployment" },
  ];
  for (const deploymentType of deployments) {
    const deployment = new deploymentType.Model();
    deployment.setAssistantid(assistantID);
    deployment.setIdealtimeout("30");
    deployment.setIdealtimeoutbackoff("2");
    deployment.setMaxsessionduration("180");
    const request = new sdk.CreateAssistantDeploymentRequest();
    request[deploymentType.setter](deployment);
    const response = await call(
      sdk,
      connection.assistantDeploymentClient,
      deploymentType.method,
      request,
      setupAuth,
    );
    requireSuccess(response, `${deploymentType.method} for ${mode.name}`);
  }
}

async function createWebhook(sdk, connection, setupAuth, assistantID, mode) {
  const CreateConfigurationRequest = requestClass(
    sdk,
    "CreateAssistantConfigurationRequest",
    connection.assistantClient,
    "createAssistantConfiguration",
    "AssistantService",
  );
  const request = new CreateConfigurationRequest();
  request.setAssistantid(assistantID);
  request.setConfigurationtype("webhook");
  request.setProvider("http");
  request.setEnabled(true);
  request.setOptionsList([
    metadata(sdk, "http_method", "POST"),
    metadata(sdk, "http_url", `${requireValue("FLOW_MOCK_URL")}/webhook`),
    metadata(sdk, "assistant_events", JSON.stringify(INITIALIZATION_EVENTS)),
    metadata(sdk, "timeout_seconds", "5"),
  ]);
  const response = await call(
    sdk,
    connection.assistantClient,
    "createAssistantConfiguration",
    request,
    setupAuth,
  );
  requireSuccess(response, `webhook configuration for ${mode.name}`);
}

async function readConversationMessages(sdk, connection, auth, assistantID, conversationID) {
  const request = new sdk.GetAllConversationMessageRequest();
  request.setAssistantid(assistantID);
  request.setAssistantconversationid(conversationID);
  request.setPaginate(pagination(sdk));
  const response = await call(
    sdk,
    connection.conversationClient,
    "getAllConversationMessage",
    request,
    auth,
  );
  requireSuccess(response, "conversation message list");
  return response.getDataList();
}

function findMessage(messages, messageID) {
  return messages.find((message) => message.getMessageid() === messageID);
}

function assertTurnMessages(messages, turn, userText, assistantReply, action) {
  const user = findMessage(messages, `user-${turn.userContextID}`);
  const assistant = findMessage(messages, `assistant-${turn.assistantContextID}`);
  if (
    !user ||
    user.getRole() !== "user" ||
    user.getBody() !== userText ||
    user.getAssistantconversationid() !== turn.conversationID ||
    !assistant ||
    assistant.getRole() !== "assistant" ||
    assistant.getBody() !== assistantReply
  ) {
    throw new Error(`${action} did not return the persisted user and assistant messages`);
  }
  return { user, assistant };
}

async function exerciseMessages(sdk, connection, mode, keys, assistantID, turn, texts) {
  const messages = await poll(`message persistence for ${mode.name}`, async () => {
    const current = await readConversationMessages(
      sdk,
      connection,
      mode.auth,
      assistantID,
      turn.conversationID,
    );
    const ready =
      findMessage(current, `user-${turn.userContextID}`) &&
      findMessage(current, `assistant-${turn.assistantContextID}`);
    return {
      done: Boolean(ready),
      value: current,
      reason: `messages=${current.map((item) => item.getMessageid()).join(",")}`,
    };
  });
  assertTurnMessages(messages, turn, texts.user, texts.assistant, `conversation messages for ${mode.name}`);

  const userMessageID = `user-${turn.userContextID}`;
  const metricRequest = new sdk.CreateMessageMetricRequest();
  metricRequest.setAssistantid(assistantID);
  metricRequest.setAssistantconversationid(turn.conversationID);
  metricRequest.setMessageid(userMessageID);
  const metric = new sdk.Metric();
  metric.setName("ci_feedback");
  metric.setValue("helpful");
  metric.setDescription("CI text conversation feedback");
  metricRequest.addMetrics(metric);
  await expectAccessDenied(`observer message metric creation for ${mode.name}`, () =>
    call(sdk, connection.conversationClient, "createMessageMetric", metricRequest, keys.observer),
  );
  const metricResponse = await call(
    sdk,
    connection.conversationClient,
    "createMessageMetric",
    metricRequest,
    mode.auth,
  );
  requireSuccess(metricResponse, `message metric creation for ${mode.name}`);

  const withMetric = await readConversationMessages(
    sdk,
    connection,
    mode.auth,
    assistantID,
    turn.conversationID,
  );
  const persistedMetrics = findMessage(withMetric, userMessageID)?.getMetricsList() || [];
  if (
    !persistedMetrics.some(
      (item) => item.getName() === "ci_feedback" && item.getValue() === "helpful",
    )
  ) {
    throw new Error(`message metric for ${mode.name} was not returned with the user message`);
  }

  const assistantMessagesRequest = new sdk.GetAllAssistantMessageRequest();
  assistantMessagesRequest.setAssistantid(assistantID);
  assistantMessagesRequest.setPaginate(pagination(sdk));
  await expectAccessDenied(`automation assistant message list for ${mode.name}`, () =>
    call(sdk, connection.assistantClient, "getAllAssistantMessage", assistantMessagesRequest, keys.automation),
  );
  const assistantMessages = await call(
    sdk,
    connection.assistantClient,
    "getAllAssistantMessage",
    assistantMessagesRequest,
    mode.auth,
  );
  requireSuccess(assistantMessages, `assistant message list for ${mode.name}`);
  const assistantMessageList = assistantMessages.getDataList();
  assertTurnMessages(assistantMessageList, turn, texts.user, texts.assistant, `assistant message list for ${mode.name}`);
  if (assistantMessageList.some((item) => item.getAssistantid() && item.getAssistantid() !== assistantID)) {
    throw new Error(`assistant message list for ${mode.name} returned another assistant's message`);
  }

  const projectMessagesRequest = new sdk.GetAllMessageRequest();
  projectMessagesRequest.setPaginate(pagination(sdk));
  await expectAccessDenied(`automation project message list for ${mode.name}`, () =>
    call(sdk, connection.assistantClient, "getAllMessage", projectMessagesRequest, keys.automation),
  );
  const projectMessages = await call(
    sdk,
    connection.assistantClient,
    "getAllMessage",
    projectMessagesRequest,
    mode.auth,
  );
  requireSuccess(projectMessages, `project message list for ${mode.name}`);
  assertTurnMessages(projectMessages.getDataList(), turn, texts.user, texts.assistant, `project message list for ${mode.name}`);
}

function httpLogListRequest(sdk) {
  const request = new sdk.GetAllAssistantHTTPLogRequest();
  request.setProjectid(requireValue("FLOW_PROJECT_ID"));
  request.setPaginate(pagination(sdk));
  return request;
}

async function listHTTPLogs(sdk, connection, auth, assistantID) {
  const response = await call(
    sdk,
    connection.assistantClient,
    "getAllAssistantHTTPLog",
    httpLogListRequest(sdk),
    auth,
  );
  requireSuccess(response, "HTTP log list");
  return response.getDataList().filter((log) => log.getAssistantid() === assistantID);
}

async function exerciseHTTPLogs(sdk, connection, mode, keys, assistantID, turn, mock) {
  const webhookURL = `${requireValue("FLOW_MOCK_URL")}/webhook`;
  const initializationLog = await poll(`webhook HTTP log for ${mode.name}`, async () => {
    const logs = await listHTTPLogs(sdk, connection, mode.auth, assistantID);
    const log = logs.find(
      (item) =>
        INITIALIZATION_EVENTS.includes(item.getSourceevent()) &&
        item.getAssistantconversationid() === turn.conversationID,
    );
    return {
      done: Boolean(log),
      value: log,
      reason: `logs=${logs.map((item) => item.getSourceevent()).join(",")}`,
    };
  });
  if (
    initializationLog.getHttpurl() !== webhookURL ||
    initializationLog.getHttpmethod() !== "POST" ||
    initializationLog.getStatus() !== "COMPLETE" ||
    initializationLog.getResponsestatus() !== "200" ||
    initializationLog.getRetrycount() !== 0
  ) {
    throw new Error(`webhook HTTP log for ${mode.name} has unexpected request data`);
  }

  await expectAccessDenied(`runtime-only HTTP log list for ${mode.name}`, () =>
    call(sdk, connection.assistantClient, "getAllAssistantHTTPLog", httpLogListRequest(sdk), keys.runtimeOnly),
  );
  const detailRequest = new sdk.GetAssistantHTTPLogRequest();
  detailRequest.setProjectid(requireValue("FLOW_PROJECT_ID"));
  detailRequest.setId(initializationLog.getId());
  await expectAccessDenied(`runtime-only HTTP log detail for ${mode.name}`, () =>
    call(sdk, connection.assistantClient, "getAssistantHTTPLog", detailRequest, keys.runtimeOnly),
  );
  const detailResponse = await call(
    sdk,
    connection.assistantClient,
    "getAssistantHTTPLog",
    detailRequest,
    mode.auth,
  );
  requireSuccess(detailResponse, `HTTP log detail for ${mode.name}`);
  const detail = detailResponse.getData();
  if (
    detail?.getId() !== initializationLog.getId() ||
    detail.getSourceevent() !== initializationLog.getSourceevent() ||
    detail.getHttpurl() !== webhookURL ||
    detail.getAssistantconversationid() !== turn.conversationID
  ) {
    throw new Error(`HTTP log detail for ${mode.name} returned unexpected data`);
  }

  const retryRequest = new sdk.RetryAssistantHTTPLogRequest();
  retryRequest.setProjectid(requireValue("FLOW_PROJECT_ID"));
  retryRequest.setId(initializationLog.getId());
  const webhookCountBeforeRetry = mock.state.webhooks.length;
  await expectAccessDenied(`observer HTTP log retry for ${mode.name}`, () =>
    call(sdk, connection.assistantClient, "retryAssistantHTTPLog", retryRequest, keys.observer),
  );
  if (mock.state.webhooks.length !== webhookCountBeforeRetry) {
    throw new Error(`denied HTTP log retry for ${mode.name} reached the webhook receiver`);
  }
  const retryResponse = await call(
    sdk,
    connection.assistantClient,
    "retryAssistantHTTPLog",
    retryRequest,
    mode.auth,
  );
  requireSuccess(retryResponse, `HTTP log retry for ${mode.name}`);
  const retried = retryResponse.getData();
  if (
    !retried?.getId() ||
    retried.getId() === initializationLog.getId() ||
    retried.getSourceevent() !== `retry.${initializationLog.getSourceevent()}` ||
    retried.getRetrycount() !== 1 ||
    retried.getStatus() !== "COMPLETE"
  ) {
    throw new Error(`HTTP log retry for ${mode.name} returned unexpected data`);
  }
  if (mock.state.webhooks.length !== webhookCountBeforeRetry + 1) {
    throw new Error(`HTTP log retry for ${mode.name} did not reach the webhook receiver once`);
  }
  const retriedLogs = await listHTTPLogs(sdk, connection, mode.auth, assistantID);
  if (!retriedLogs.some((item) => item.getId() === retried.getId())) {
    throw new Error(`HTTP log list for ${mode.name} omitted the retried request`);
  }
}

async function runTextConversation(sdk, options) {
  const { makeConnection, clientName, talk } = options;
  const userText = requireValue("FLOW_USER_TEXT");
  const assistantReply = requireValue("FLOW_ASSISTANT_REPLY");
  const port = Number.parseInt(requireValue("FLOW_MOCK_PORT"), 10);
  const mock = await startMockServer(port, userText, assistantReply, requireValue("FLOW_MOCK_TOKEN"));
  const personalToken = sdk.ConnectionConfig.WithPersonalToken({
    Authorization: requireValue("FLOW_TOKEN"),
    AuthId: requireValue("FLOW_FIXTURE_ID"),
    ProjectId: requireValue("FLOW_PROJECT_ID"),
  });
  const keys = {
    observer: projectCredentialAuth(sdk.ConnectionConfig, requireValue("FLOW_OBSERVER_API_KEY")),
    automation: projectCredentialAuth(sdk.ConnectionConfig, requireValue("FLOW_AUTOMATION_API_KEY")),
    runtimeOnly: projectCredentialAuth(sdk.ConnectionConfig, requireValue("FLOW_RUNTIME_API_KEY")),
  };
  const modes = [
    { name: "personal access token", auth: personalToken },
    {
      name: "project API key",
      auth: projectCredentialAuth(sdk.ConnectionConfig, requireValue("FLOW_API_KEY")),
    },
  ];

  try {
    for (const mode of modes) {
      const connection = makeConnection(mode.auth);
      // Configuration writes accept personal access tokens only, so setup always uses one.
      const assistantID = await createAssistant(sdk, connection, personalToken, mode);
      await createDeployments(sdk, connection, personalToken, assistantID, mode);
      await createWebhook(sdk, connection, personalToken, assistantID, mode);

      if (talk) {
        const completionsBeforeDenial = mock.state.completions;
        await expectTalkDenied(
          sdk,
          talk,
          talk.ConversationInitialization,
          connection,
          keys.observer,
          assistantID,
          `observer AssistantTalk for ${mode.name}`,
        );
        if (mock.state.completions !== completionsBeforeDenial) {
          throw new Error(`denied AssistantTalk for ${mode.name} reached the model provider`);
        }
      }
      const completionsBefore = mock.state.completions;
      const turn = talk
        ? await runTalkTurn(
          sdk,
          talk,
          talk.ConversationInitialization,
          connection,
          mode.auth,
          assistantID,
          userText,
          `AssistantTalk for ${mode.name}`,
        )
        : await options.produceTurn(mode, assistantID);
      if (
        !turn.userContextID ||
        turn.userContextID !== turn.assistantContextID ||
        turn.assistantText !== assistantReply
      ) {
        throw new Error(`AssistantTalk for ${mode.name} returned an unexpected turn: ${JSON.stringify(turn)}`);
      }
      if (mock.state.completions !== completionsBefore + 1) {
        throw new Error(`AssistantTalk for ${mode.name} did not call the model provider exactly once`);
      }

      await exerciseMessages(sdk, connection, mode, keys, assistantID, turn, {
        user: userText,
        assistant: assistantReply,
      });
      await exerciseHTTPLogs(sdk, connection, mode, keys, assistantID, turn, mock);
    }
  } finally {
    await closeServer(mock.server);
  }
  console.log(`${clientName} assistant text conversation passed for ${modes.length} authentication modes`);
}

module.exports = { runTextConversation, runTalkTurn, expectTalkDenied, startMockServer };
