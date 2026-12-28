require("../../react-environment");

const { ConnectionConfig, ForgotPassword } = require("@rapidaai/react");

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
  const unknownEmail = requireValue("FLOW_UNKNOWN_EMAIL");
  const connection = new ConnectionConfig(
    { web: webEndpoint },
    process.env.FLOW_SDK_DEBUG === "true",
  );

  const forgot = await call((callback) => ForgotPassword(connection, email, callback));
  requireSuccess(forgot, "forgot password");

  const missing = await call((callback) =>
    ForgotPassword(connection, unknownEmail, callback),
  );
  requireEnvelopeFailure(missing, "forgot password for unknown email", 400);

  console.log("React SDK password recovery request passed");
}

main().then(
  () => process.exit(0),
  (error) => {
    console.error(error);
    process.exit(1);
  },
);
