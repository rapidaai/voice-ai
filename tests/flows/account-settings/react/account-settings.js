require("../../react-environment");

const {
  AuthenticateUser,
  AuthorizeUser,
  ChangePassword,
  ChangePasswordRequest,
  ConnectionConfig,
  GetUser,
  UpdateUser,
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
  const email = requireValue("FLOW_EMAIL");
  const updatedName = requireValue("FLOW_UPDATED_NAME");
  const oldPassword = requireValue("FLOW_OLD_PASSWORD");
  const newPassword = requireValue("FLOW_NEW_PASSWORD");
  const auth = ConnectionConfig.WithPersonalToken({
    Authorization: requireValue("FLOW_TOKEN"),
    AuthId: requireValue("FLOW_FIXTURE_ID"),
    ProjectId: requireValue("FLOW_PROJECT_ID"),
  });
  const connection = new ConnectionConfig(
    { web: webEndpoint },
    process.env.FLOW_SDK_DEBUG === "true",
  );

  const getUser = await call((callback) => GetUser(connection, callback, auth));
  requireSuccess(getUser, "get user");
  if (getUser.getData()?.getEmail() !== email) {
    throw new Error("get user returned an unexpected email");
  }

  const updateUser = await call((callback) =>
    UpdateUser(connection, callback, auth, updatedName),
  );
  requireSuccess(updateUser, "update user");
  if (updateUser.getData()?.getName() !== updatedName) {
    throw new Error("update user returned an unexpected name");
  }

  const rereadUser = await call((callback) => GetUser(connection, callback, auth));
  requireSuccess(rereadUser, "re-read user");
  if (rereadUser.getData()?.getName() !== updatedName) {
    throw new Error("update user did not persist the new name");
  }

  const authorize = await call((callback) =>
    AuthorizeUser(connection, callback, auth),
  );
  requireSuccess(authorize, "authorize user");
  if (authorize.getAuthentication()?.getUser()?.getEmail() !== email) {
    throw new Error("authorize returned an unexpected user");
  }
  if (!authorize.getToken()?.getToken()) {
    throw new Error("authorize returned no authentication token");
  }

  const changeRequest = new ChangePasswordRequest();
  changeRequest.setOldpassword(oldPassword);
  changeRequest.setPassword(newPassword);
  const changeResponse = await ChangePassword(connection, changeRequest, auth);
  requireSuccess(changeResponse, "change password");

  const newLogin = await call((callback) =>
    AuthenticateUser(connection, email, newPassword, callback),
  );
  requireSuccess(newLogin, "authenticate with new password");

  const oldLogin = await call((callback) =>
    AuthenticateUser(connection, email, oldPassword, callback),
  );
  if (oldLogin.getSuccess() || oldLogin.getCode() !== 401) {
    throw new Error("old password was still accepted after change");
  }

  await expectTransportError("unauthenticated get user", 16, () =>
    call((callback) => GetUser(connection, callback)),
  );
  await expectTransportError("invalid user update", 3, () =>
    call((callback) => UpdateUser(connection, callback, auth, " ")),
  );

  console.log("React SDK account settings flow passed");
}

main().then(
  () => process.exit(0),
  (error) => {
    console.error(error);
    process.exit(1);
  },
);
