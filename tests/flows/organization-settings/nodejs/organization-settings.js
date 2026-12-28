const {
  ConnectionConfig,
  GetOrganization,
  UpdateOrganization,
} = require("@rapidaai/nodejs");

const webEndpoint = process.env.WEB_API_ENDPOINT || "web-api:9001";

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

async function main() {
  const organizationId = requireValue("FLOW_FIXTURE_ID");
  const organizationName = requireValue("FLOW_ORGANIZATION");
  const updatedOrganization = requireValue("FLOW_UPDATED_ORGANIZATION");
  const updatedIndustry = requireValue("FLOW_UPDATED_INDUSTRY");
  const updatedContact = requireValue("FLOW_UPDATED_CONTACT");
  const auth = ConnectionConfig.WithPersonalToken({
    Authorization: requireValue("FLOW_TOKEN"),
    AuthId: requireValue("FLOW_FIXTURE_ID"),
    ProjectId: requireValue("FLOW_PROJECT_ID"),
  });
  const connection = new ConnectionConfig({ web: webEndpoint }, true);

  const getOrganization = await GetOrganization(connection, auth);
  requireSuccess(getOrganization, "get organization");
  if (getOrganization.getData()?.getId() !== organizationId) {
    throw new Error("get organization returned an unexpected identifier");
  }
  if (getOrganization.getData()?.getName() !== organizationName) {
    throw new Error("get organization returned an unexpected name");
  }

  const updateOrganization = await UpdateOrganization(
    connection,
    organizationId,
    auth,
    updatedOrganization,
    updatedIndustry,
    updatedContact,
  );
  requireSuccess(updateOrganization, "update organization");

  const rereadOrganization = await GetOrganization(connection, auth);
  requireSuccess(rereadOrganization, "re-read organization");
  if (rereadOrganization.getData()?.getName() !== updatedOrganization) {
    throw new Error("update organization did not persist the new name");
  }

  await expectTransportError("tenant mismatch organization update", 7, () =>
    UpdateOrganization(
      connection,
      requireValue("FLOW_OTHER_ORGANIZATION_ID"),
      auth,
      "CI Wrong Organization",
    ),
  );
  await expectTransportError("unauthenticated organization read", 16, () =>
    GetOrganization(connection, undefined),
  );

  console.log("Node SDK organization settings flow passed");
}

main().then(
  () => process.exit(0),
  (error) => {
    console.error(error);
    process.exit(1);
  },
);
