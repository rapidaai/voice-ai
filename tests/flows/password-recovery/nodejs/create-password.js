const {
  AuthenticateUser,
  ConnectionConfig,
  CreatePassword,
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

function requireEnvelopeFailure(response, action, wantedCode) {
  if (response?.getSuccess() || response.getCode() !== wantedCode) {
    const message = response?.getError()?.getHumanmessage() || "unknown error";
    throw new Error(`${action} returned code ${response?.getCode()}: ${message}`);
  }
}

async function main() {
  const email = requireValue("FLOW_EMAIL");
  const token = requireValue("FLOW_PASSWORD_TOKEN");
  const newPassword = requireValue("FLOW_NEW_PASSWORD");
  const oldPassword = requireValue("FLOW_INITIAL_PASSWORD");
  const connection = new ConnectionConfig({ web: webEndpoint }, true);

  const created = await CreatePassword(connection, token, newPassword);
  requireSuccess(created, "create password");

  const login = await AuthenticateUser(connection, email, newPassword);
  requireSuccess(login, "authenticate with new password");
  if (login.getAuthentication()?.getUser()?.getEmail() !== email) {
    throw new Error("authenticate with new password returned an unexpected user");
  }

  const oldLogin = await AuthenticateUser(connection, email, oldPassword);
  if (oldLogin.getSuccess() || oldLogin.getCode() !== 401) {
    throw new Error("old password was still accepted after recovery");
  }

  const invalid = await CreatePassword(
    connection,
    "ci-flow-invalid-password-token",
    newPassword,
  );
  requireEnvelopeFailure(invalid, "create password with invalid token", 400);

  console.log("Node SDK password recovery flow passed");
}

main().then(
  () => process.exit(0),
  (error) => {
    console.error(error);
    process.exit(1);
  },
);
