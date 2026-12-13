require("../../react-environment");

const {
  ConnectionConfig,
  GetNotificationSetting,
  GetNotificationSettingRequest,
  NotificationSetting,
  UpdateNotificationSetting,
  UpdateNotificationSettingRequest,
} = require("@rapidaai/react");

const webEndpoint = process.env.WEB_API_REACT_ENDPOINT || "http://web-api:9001";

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

// The read response omits the stored event type because its projection tag is incorrect.
// The runner verifies that field directly in the database.
function requireSetting(response, channel, enabled, action) {
  requireSuccess(response, action);
  const setting = response
    .getDataList()
    .find((item) => item.getChannel() === channel);
  if (!setting) {
    throw new Error(`${action} did not return the configured setting`);
  }
  if (setting.getEnabled() !== enabled) {
    throw new Error(`${action} returned enabled=${setting.getEnabled()}, expected ${enabled}`);
  }
  if (setting.getStatus() !== "ACTIVE") {
    throw new Error(`${action} returned status ${setting.getStatus()}`);
  }
}

function updateRequest(channel, eventType, enabled) {
  const setting = new NotificationSetting();
  setting.setChannel(channel);
  setting.setEventtype(eventType);
  setting.setEnabled(enabled);
  const request = new UpdateNotificationSettingRequest();
  request.addSettings(setting);
  return request;
}

async function main() {
  const channel = requireValue("FLOW_CHANNEL");
  const eventType = requireValue("FLOW_EVENT_TYPE");
  const auth = ConnectionConfig.WithPersonalToken({
    Authorization: requireValue("FLOW_TOKEN"),
    AuthId: requireValue("FLOW_FIXTURE_ID"),
    ProjectId: requireValue("FLOW_PROJECT_ID"),
  });
  const connection = new ConnectionConfig(
    { web: webEndpoint },
    process.env.FLOW_SDK_DEBUG === "true",
  );

  const initial = await GetNotificationSetting(
    connection,
    new GetNotificationSettingRequest(),
    auth,
  );
  requireSuccess(initial, "get notification settings");

  const disable = await UpdateNotificationSetting(
    connection,
    updateRequest(channel, eventType, false),
    auth,
  );
  requireSuccess(disable, "disable notification setting");
  const disabled = await GetNotificationSetting(
    connection,
    new GetNotificationSettingRequest(),
    auth,
  );
  requireSetting(disabled, channel, false, "re-read disabled notification setting");

  const enable = await UpdateNotificationSetting(
    connection,
    updateRequest(channel, eventType, true),
    auth,
  );
  requireSuccess(enable, "enable notification setting");
  const enabled = await GetNotificationSetting(
    connection,
    new GetNotificationSettingRequest(),
    auth,
  );
  requireSetting(enabled, channel, true, "re-read enabled notification setting");

  await expectTransportError("unauthenticated notification read", 16, () =>
    GetNotificationSetting(connection, new GetNotificationSettingRequest()),
  );
  await expectTransportError("unauthenticated notification update", 16, () =>
    UpdateNotificationSetting(connection, updateRequest(channel, eventType, true)),
  );

  console.log("React SDK notification settings flow passed");
}

main().then(
  () => process.exit(0),
  (error) => {
    console.error(error);
    process.exit(1);
  },
);
