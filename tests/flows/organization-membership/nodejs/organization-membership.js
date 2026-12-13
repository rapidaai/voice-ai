const { ConnectionConfig, GetAllUser } = require("@rapidaai/nodejs");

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
  const ownerEmail = requireValue("FLOW_EMAIL");
  const auth = ConnectionConfig.WithPersonalToken({
    Authorization: requireValue("FLOW_TOKEN"),
    AuthId: requireValue("FLOW_FIXTURE_ID"),
    ProjectId: requireValue("FLOW_PROJECT_ID"),
  });
  const connection = new ConnectionConfig({ web: webEndpoint }, true);

  const ownerList = await GetAllUser(
    connection,
    1,
    25,
    [{ key: "email", value: ownerEmail }],
    auth,
  );
  requireSuccess(ownerList, "list organization owner");
  const owner = ownerList.getDataList().find((user) => user.getEmail() === ownerEmail);
  if (!owner) {
    throw new Error("organization owner was not listed");
  }
  if (owner.getId() !== organizationId) {
    throw new Error("listed organization owner returned an unexpected identifier");
  }
  if (owner.getStatus() !== "ACTIVE") {
    throw new Error(`listed organization owner returned status ${owner.getStatus()}`);
  }
  const ownerRoles = owner.getOrganizationrolesList().map((role) => role.getKey());
  if (ownerRoles.join(",") !== "organization_owner") {
    throw new Error("listed organization owner returned unexpected organization roles");
  }

  const byIdList = await GetAllUser(
    connection,
    1,
    25,
    [{ key: "id", value: organizationId }],
    auth,
  );
  requireSuccess(byIdList, "list organization owner by id");
  if (byIdList.getDataList().length !== 1) {
    throw new Error("organization owner id filter returned an unexpected member count");
  }

  await expectTransportError("unauthenticated member list", 16, () =>
    GetAllUser(connection, 1, 25, [], undefined),
  );

  console.log("Node SDK organization membership flow passed");
}

main().then(
  () => process.exit(0),
  (error) => {
    console.error(error);
    process.exit(1);
  },
);
