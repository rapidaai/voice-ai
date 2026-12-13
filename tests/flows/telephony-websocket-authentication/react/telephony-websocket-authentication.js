require("../../react-environment");

const { execFile } = require("node:child_process");
const { promisify } = require("node:util");

const {
  AssistantPhoneDeployment,
  ConnectionConfig,
  CreateAssistant,
  CreateAssistantDeploymentRequest,
  CreateAssistantPhoneDeployment,
  CreateAssistantProviderRequest,
  CreateAssistantRequest,
  Metadata,
} = require("@rapidaai/react");

const executeFile = promisify(execFile);
const assistantEndpoint =
  process.env.ASSISTANT_API_REACT_ENDPOINT || "http://assistant-api:9007";
const webEndpoint =
  process.env.WEB_API_REACT_ENDPOINT || "http://web-api:9001";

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

function requireStatus(response, wantedStatus, action) {
  if (response.status !== wantedStatus) {
    throw new Error(
      `${action} returned ${response.status}, expected ${wantedStatus}: ${response.body}`,
    );
  }
}

async function request(path, options = {}) {
  const response = await fetch(new URL(path, assistantEndpoint), {
    ...options,
    signal: AbortSignal.timeout(5000),
  });
  return { status: response.status, body: await response.text() };
}

async function queryContext(contextID) {
  const { stdout } = await executeFile(
    "psql",
    [
      "-v",
      "ON_ERROR_STOP=1",
      "-At",
      "-h",
      process.env.FLOW_POSTGRES_HOST || "postgres",
      "-U",
      "rapida_user",
      "-d",
      "assistant_db",
      "-c",
      `SELECT status || '|' || call_status FROM call_contexts WHERE context_id = '${contextID}'`,
    ],
    { env: process.env },
  );
  return stdout.trim();
}

async function waitForContext(contextID, wantedState) {
  const deadline = Date.now() + 5000;
  let state = "";
  while (Date.now() < deadline) {
    state = await queryContext(contextID);
    if (state === wantedState) return;
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
  throw new Error(
    `call context ${contextID} reached ${state}, expected ${wantedState}`,
  );
}

function mediaURL(contextID) {
  const url = new URL(`/v1/talk/calls/${contextID}/media`, assistantEndpoint);
  url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
  return url;
}

function connectWebSocket(url) {
  const socket = new WebSocket(url);
  let isOpen = false;
  const opened = new Promise((resolve, reject) => {
    socket.addEventListener(
      "open",
      () => {
        isOpen = true;
        resolve();
      },
      { once: true },
    );
    socket.addEventListener(
      "error",
      () => {
        if (!isOpen) reject(new Error(`WebSocket ${url} failed to open`));
      },
      { once: true },
    );
  });
  const closed = new Promise((resolve) => {
    socket.addEventListener("close", resolve, { once: true });
  });
  return { socket, opened, closed };
}

async function within(promise, action) {
  let timer;
  try {
    await Promise.race([
      promise,
      new Promise((_, reject) => {
        timer = setTimeout(() => reject(new Error(`${action} timed out`)), 5000);
      }),
    ]);
  } finally {
    clearTimeout(timer);
  }
}

async function createPhoneAssistant() {
  const connection = new ConnectionConfig(
    { web: webEndpoint, assistant: assistantEndpoint },
    process.env.FLOW_SDK_DEBUG === "true",
  );
  const auth = ConnectionConfig.WithPersonalToken({
    Authorization: requireValue("FLOW_TOKEN"),
    AuthId: requireValue("FLOW_FIXTURE_ID"),
    ProjectId: requireValue("FLOW_PROJECT_ID"),
  });

  const providerModel =
    new CreateAssistantProviderRequest.CreateAssistantProviderModel();
  providerModel.setModelprovidername("openai");
  const provider = new CreateAssistantProviderRequest();
  provider.setDescription("CI telephony WebSocket model provider");
  provider.setModel(providerModel);

  const assistantRequest = new CreateAssistantRequest();
  assistantRequest.setName(requireValue("FLOW_ASSISTANT"));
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
  if (!assistantID) throw new Error("assistant creation returned no identifier");

  const credentialOption = new Metadata();
  credentialOption.setKey("rapida.credential_id");
  credentialOption.setValue(requireValue("FLOW_VAULT_ID"));

  const phoneDeployment = new AssistantPhoneDeployment();
  phoneDeployment.setAssistantid(assistantID);
  phoneDeployment.setPhoneprovidername("asterisk");
  phoneDeployment.setGreeting("Hello from the telephony WebSocket flow");
  phoneDeployment.setIdealtimeout("30");
  phoneDeployment.setIdealtimeoutbackoff("2");
  phoneDeployment.setMaxsessionduration("180");
  phoneDeployment.addPhoneoptions(credentialOption);

  const deploymentRequest = new CreateAssistantDeploymentRequest();
  deploymentRequest.setPhone(phoneDeployment);
  const deploymentResponse = await CreateAssistantPhoneDeployment(
    connection,
    deploymentRequest,
    auth,
  );
  requireSuccess(deploymentResponse, "phone deployment creation");
  return assistantID;
}

async function run() {
  const assistantID = await createPhoneAssistant();
  const inboundPath =
    `/v1/talk/asterisk/call/${assistantID}` +
    `?from=${encodeURIComponent(requireValue("FLOW_CALLER_NUMBER"))}` +
    `&to=${encodeURIComponent(requireValue("FLOW_DIALED_NUMBER"))}` +
    `&channel_id=${encodeURIComponent(requireValue("FLOW_CHANNEL_ID"))}`;

  requireStatus(await request(inboundPath), 401, "unauthenticated inbound call");
  requireStatus(
    await request(inboundPath, { headers: { "x-api-key": "invalid-key" } }),
    401,
    "invalid-key inbound call",
  );
  requireStatus(
    await request(inboundPath, {
      headers: { "x-api-key": requireValue("FLOW_OBSERVER_API_KEY") },
    }),
    403,
    "observer inbound call",
  );

  const accepted = await request(inboundPath, {
    headers: { "x-api-key": requireValue("FLOW_API_KEY") },
  });
  requireStatus(accepted, 200, "authorized inbound call");
  const contextID = accepted.body.trim();
  if (!/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i.test(contextID)) {
    throw new Error(`authorized inbound call returned invalid context: ${contextID}`);
  }

  await waitForContext(contextID, "pending|SUCCESS");
  const callback = await request(`/v1/talk/calls/${contextID}/events`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({
      type: "ChannelStateChange",
      channel: { id: requireValue("FLOW_CHANNEL_ID"), state: "Ring" },
    }),
  });
  requireStatus(callback, 201, "public provider callback");
  await waitForContext(contextID, "pending|ringing");

  const primary = connectWebSocket(mediaURL(contextID));
  await within(primary.opened, "primary WebSocket connection");
  await waitForContext(contextID, "claimed|ringing");

  const replay = connectWebSocket(mediaURL(contextID));
  await within(replay.opened, "replayed WebSocket connection");
  await within(replay.closed, "replayed WebSocket rejection");
  if (primary.socket.readyState !== WebSocket.OPEN) {
    throw new Error("primary WebSocket closed while the replay was rejected");
  }

  primary.socket.close(1000, "flow complete");
  await within(primary.closed, "primary WebSocket closure");
  console.log(
    "telephony WebSocket authentication and single-claim flow verified",
  );
}

run().catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
