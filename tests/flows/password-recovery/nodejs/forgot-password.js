const { ConnectionConfig, ForgotPassword } = require("@rapidaai/nodejs");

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
  const unknownEmail = requireValue("FLOW_UNKNOWN_EMAIL");
  const connection = new ConnectionConfig({ web: webEndpoint }, true);

  const forgot = await ForgotPassword(connection, email);
  requireSuccess(forgot, "forgot password");

  const missing = await ForgotPassword(connection, unknownEmail);
  requireEnvelopeFailure(missing, "forgot password for unknown email", 400);

  console.log("Node SDK password recovery request passed");
}

main().then(
  () => process.exit(0),
  (error) => {
    console.error(error);
    process.exit(1);
  },
);
