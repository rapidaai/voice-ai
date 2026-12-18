function projectCredentialAuth(ConnectionConfig, apiKey) {
  const auth = ConnectionConfig.WithSDK({ ApiKey: apiKey });

  // Published SDKs retain this legacy field, but Project credentials present only x-api-key.
  delete auth["x-auth-id"];
  return auth;
}

module.exports = { projectCredentialAuth };
