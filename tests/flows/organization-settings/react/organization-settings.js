require("../../react-environment");

const {
  ConnectionConfig,
  GetOrganization,
  UpdateOrganization,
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

function call(invoke) {
  return new Promise((resolve, reject) => {
    invoke((error, response) => {
      if (error) reject(error);
      else resolve(response);
    });
  });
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

async function main() {
  const organizationId = requireValue("FLOW_FIXTURE_ID");
  const updatedOrganization = requireValue("FLOW_UPDATED_ORGANIZATION");
  const updatedIndustry = requireValue("FLOW_UPDATED_INDUSTRY");
  const updatedContact = requireValue("FLOW_UPDATED_CONTACT");
  const auth = ConnectionConfig.WithPersonalToken({
    Authorization: requireValue("FLOW_TOKEN"),
    AuthId: requireValue("FLOW_FIXTURE_ID"),
    ProjectId: requireValue("FLOW_PROJECT_ID"),
  });
  const connection = new ConnectionConfig(
    { web: webEndpoint },
    process.env.FLOW_SDK_DEBUG === "true",
  );

  const getOrganization = await call((callback) =>
    GetOrganization(connection, auth, callback),
  );
  requireSuccess(getOrganization, "get organization");
  if (getOrganization.getData()?.getId() !== organizationId) {
    throw new Error("get organization returned an unexpected identifier");
  }
  if (getOrganization.getData()?.getName() !== requireValue("FLOW_ORGANIZATION")) {
    throw new Error("get organization returned an unexpected name");
  }

  const updateOrganization = await call((callback) =>
    UpdateOrganization(
      connection,
      organizationId,
      auth,
      callback,
      updatedOrganization,
      updatedIndustry,
      updatedContact,
    ),
  );
  requireSuccess(updateOrganization, "update organization");

  const rereadOrganization = await call((callback) =>
    GetOrganization(connection, auth, callback),
  );
  requireSuccess(rereadOrganization, "re-read organization");
  if (rereadOrganization.getData()?.getName() !== updatedOrganization) {
    throw new Error("update organization did not persist the new name");
  }

  await expectTransportError("tenant mismatch organization update", 7, () =>
    call((callback) =>
      UpdateOrganization(
        connection,
        requireValue("FLOW_OTHER_ORGANIZATION_ID"),
        auth,
        callback,
        "CI Wrong Organization",
      ),
    ),
  );
  await expectTransportError("unauthenticated organization read", 16, () =>
    call((callback) => GetOrganization(connection, undefined, callback)),
  );

  console.log("React SDK organization settings flow passed");
}

main().then(
  () => process.exit(0),
  (error) => {
    console.error(error);
    process.exit(1);
  },
);
