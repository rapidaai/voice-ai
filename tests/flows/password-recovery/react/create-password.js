require("../../react-environment");

const {
  AuthenticateUser,
  ConnectionConfig,
  CreatePassword,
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

function requireEnvelopeFailure(response, action, wantedCode) {
  if (response?.getSuccess() || response.getCode() !== wantedCode) {
    const message = response?.getError()?.getHumanmessage() || "unknown error";
    throw new Error(`${action} returned code ${response?.getCode()}: ${message}`);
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

async function main() {
  const email = requireValue("FLOW_EMAIL");
  const token = requireValue("FLOW_PASSWORD_TOKEN");
  const newPassword = requireValue("FLOW_NEW_PASSWORD");
  const oldPassword = requireValue("FLOW_INITIAL_PASSWORD");
  const connection = new ConnectionConfig(
    { web: webEndpoint },
    process.env.FLOW_SDK_DEBUG === "true",
  );

  const created = await call((callback) =>
    CreatePassword(connection, token, newPassword, callback),
  );
  requireSuccess(created, "create password");

  const login = await call((callback) =>
    AuthenticateUser(connection, email, newPassword, callback),
  );
  requireSuccess(login, "authenticate with new password");
  if (login.getAuthentication()?.getUser()?.getEmail() !== email) {
    throw new Error("authenticate with new password returned an unexpected user");
  }

  const oldLogin = await call((callback) =>
    AuthenticateUser(connection, email, oldPassword, callback),
  );
  if (oldLogin.getSuccess() || oldLogin.getCode() !== 401) {
    throw new Error("old password was still accepted after recovery");
  }

  const invalid = await call((callback) =>
    CreatePassword(connection, "ci-flow-invalid-password-token", newPassword, callback),
  );
  requireEnvelopeFailure(invalid, "create password with invalid token", 400);

  console.log("React SDK password recovery flow passed");
}

main().then(
  () => process.exit(0),
  (error) => {
    console.error(error);
    process.exit(1);
  },
);
