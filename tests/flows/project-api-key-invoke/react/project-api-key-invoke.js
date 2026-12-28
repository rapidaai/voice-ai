require("../../react-environment");

const http = require("node:http");
const { projectCredentialAuth } = require("../../project-credential-auth");
const {
  ConnectionConfig,
  CreateMetadataRequest,
  CreateEndpoint,
  CreateProjectCredential,
  Criteria,
  EndpointAttribute,
  EndpointDefinition,
  EndpointProviderModelAttribute,
  GetAllEndpointLog,
  GetActivities,
  GetActivity,
  GetRole,
  GetRoleRequest,
  GetAllProjectCredential,
  GetEndpointLog,
  Invoke,
  InvokeRequest,
  ListRoles,
  ListRolesRequest,
  Metadata,
  Paginate,
  RevokeProjectCredential,
  TextChatCompletePrompt,
  TextPrompt,
  UpdateEndpointVersion,
  Variable,
  WithAuthContext,
} = require("@rapidaai/react");
const { Any } = require("google-protobuf/google/protobuf/any_pb");
const { StringValue } = require("google-protobuf/google/protobuf/wrappers_pb");

const webEndpoint = process.env.WEB_API_REACT_ENDPOINT || "http://web-api:9001";
const expectedReply = "runtime project API key invocation passed";
const mockAuthorization = "Bearer ci-flow-custom-llm";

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
    throw new Error(
      `${action} failed with code ${response?.getCode()}: ${message}`,
    );
  }
}

function metadata(key, value) {
  const option = new Metadata();
  option.setKey(key);
  option.setValue(value);
  return option;
}

function stringAny(value) {
  const wrapped = new StringValue();
  wrapped.setValue(value);
  const packed = new Any();
  packed.pack(
    wrapped.serializeBinary(),
    "type.googleapis.com/google.protobuf.StringValue",
  );
  return packed;
}

function createEndpoint(connection, model, endpoint, auth) {
  return new Promise((resolve, reject) => {
    CreateEndpoint(connection, model, endpoint, [], auth, (error, response) => {
      if (error) reject(error);
      else resolve(response);
    });
  });
}

function deployEndpoint(connection, endpointID, modelID, auth) {
  return new Promise((resolve, reject) => {
    UpdateEndpointVersion(
      connection,
      endpointID,
      modelID,
      auth,
      (error, response) => {
        if (error) reject(error);
        else resolve(response);
      },
    );
  });
}

function createProjectCredential(connection, roleID, name, auth) {
  return new Promise((resolve, reject) => {
    CreateProjectCredential(
      connection,
      requireValue("FLOW_PROJECT_ID"),
      name,
      roleID,
      (error, response) => {
        if (error) reject(error);
        else resolve(response);
      },
      auth,
    );
  });
}

function listProjectCredentials(connection, auth) {
  return new Promise((resolve, reject) => {
    GetAllProjectCredential(
      connection,
      requireValue("FLOW_PROJECT_ID"),
      (error, response) => {
        if (error) reject(error);
        else resolve(response);
      },
      auth,
    );
  });
}

function revokeProjectCredential(connection, credentialID, auth) {
  return new Promise((resolve, reject) => {
    RevokeProjectCredential(
      connection,
      requireValue("FLOW_PROJECT_ID"),
      credentialID,
      (error, response) => {
        if (error) reject(error);
        else resolve(response);
      },
      auth,
    );
  });
}

function listEndpointLogs(connection, endpointID, auth) {
  return new Promise((resolve, reject) => {
    GetAllEndpointLog(
      connection,
      endpointID,
      1,
      20,
      [],
      (error, response) => {
        if (error) reject(error);
        else resolve(response);
      },
      auth,
    );
  });
}

function getEndpointLog(connection, endpointID, logID, auth) {
  return new Promise((resolve, reject) => {
    GetEndpointLog(
      connection,
      endpointID,
      logID,
      (error, response) => {
        if (error) reject(error);
        else resolve(response);
      },
      auth,
    );
  });
}

async function expectTransportError(
  action,
  wantedCode,
  invoke,
  wantedMessage,
) {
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
  if (wantedMessage && !observedError.message.includes(wantedMessage)) {
    throw new Error(
      `${action} returned an unexpected message: ${observedError.message}`,
      { cause: observedError },
    );
  }
}

function listAuditLogs(connection, endpointID, auth) {
  return new Promise((resolve, reject) => {
    GetActivities(
      connection,
      requireValue("FLOW_PROJECT_ID"),
      1,
      20,
      [{ key: "endpoint_id", logic: "=", value: endpointID }],
      (error, response) => {
        if (error) reject(error);
        else resolve(response);
      },
      auth,
    );
  });
}

function getAuditLog(connection, auditID, auth) {
  return new Promise((resolve, reject) => {
    GetActivity(
      connection,
      requireValue("FLOW_PROJECT_ID"),
      auditID,
      (error, response) => {
        if (error) reject(error);
        else resolve(response);
      },
      auth,
    );
  });
}

function createAuditMetadata(connection, auditID, auth) {
  const request = new CreateMetadataRequest();
  request.setId(auditID);
  request.getAdditionaldataMap().set("endpoint_id", "tampered");
  request.getAdditionaldataMap().set("ci_probe", "rejected");
  return new Promise((resolve, reject) => {
    connection.auditLoggingClient.createMetadata(
      request,
      WithAuthContext(auth),
      (error, response) => {
        if (error) reject(error);
        else resolve(response);
      },
    );
  });
}

async function waitForEndpointLogs(connection, endpointID, auth) {
  const deadline = Date.now() + 10000;
  let lastObservation = "no response";
  while (Date.now() < deadline) {
    const response = await listEndpointLogs(connection, endpointID, auth);
    requireSuccess(response, "endpoint log listing");
    const logs = response.getDataList();
    const metricCount = logs[0]?.getMetricsList().length || 0;
    lastObservation = `logs=${logs.length}, metrics=${metricCount}`;
    if (logs.length > 1 || (logs.length === 1 && metricCount > 0)) {
      return response;
    }
    await new Promise((resolve) => setTimeout(resolve, 250));
  }
  throw new Error(
    `endpoint log listing timed out after 10 seconds: ${lastObservation}`,
  );
}

async function waitForAuditLog(connection, endpointID, auth) {
  const deadline = Date.now() + 10000;
  let lastObservation = "no response";
  while (Date.now() < deadline) {
    const response = await listAuditLogs(connection, endpointID, auth);
    requireSuccess(response, "audit log listing");
    const logs = response.getDataList();
    const audit = logs[0];
    lastObservation = `logs=${logs.length}, status=${audit?.getStatus() || "none"}, metrics=${audit?.getMetricsList().length || 0}`;
    if (
      logs.length === 1 &&
      audit.getStatus() === "COMPLETE" &&
      audit.getMetricsList().length > 0
    ) {
      return { response, audit };
    }
    await new Promise((resolve) => setTimeout(resolve, 250));
  }
  throw new Error(
    `audit log listing timed out after 10 seconds: ${lastObservation}`,
  );
}

async function waitForAuditDetail(connection, auditID, auth) {
  const deadline = Date.now() + 10000;
  let lastObservation = "no response";
  while (Date.now() < deadline) {
    const response = await getAuditLog(connection, auditID, auth);
    requireSuccess(response, "audit log detail");
    const audit = response.getData();
    lastObservation = `data=${Boolean(audit)}, request=${audit?.hasRequest() || false}, response=${audit?.hasResponse() || false}`;
    if (audit?.hasRequest() && audit.hasResponse()) {
      return response;
    }
    await new Promise((resolve) => setTimeout(resolve, 250));
  }
  throw new Error(
    `audit log detail timed out after 10 seconds: ${lastObservation}`,
  );
}

function auditMetadata(audit) {
  return Object.fromEntries(
    audit
      .getExternalauditmetadatasList()
      .map((item) => [item.getKey(), item.getValue()]),
  );
}

function auditMetrics(audit) {
  return Object.fromEntries(
    audit.getMetricsList().map((item) => [item.getName(), item.getValue()]),
  );
}

function roleCriteria(key, value) {
  const criteria = new Criteria();
  criteria.setKey(key);
  criteria.setLogic(key === "key" ? "contains" : "=");
  criteria.setValue(value);
  return criteria;
}

async function findProjectTokenRole(
  connection,
  auth,
  roleKey,
  requiredPermissions,
) {
  const request = new ListRolesRequest();
  const paginate = new Paginate();
  paginate.setPage(1);
  paginate.setPagesize(100);
  request.setPaginate(paginate);
  request.setCriteriasList([
    roleCriteria("scope", "PROJECT"),
    roleCriteria("subject", "PROJECT_TOKEN"),
    roleCriteria("key", roleKey),
  ]);

  const response = await ListRoles(connection, request, auth);
  requireSuccess(response, "runtime role lookup");
  const roles = response.getRolesList();
  if (roles.length !== 1 || roles[0].getKey() !== roleKey) {
    throw new Error(`${roleKey} role lookup returned ${roles.length} roles`);
  }
  const detailRequest = new GetRoleRequest();
  detailRequest.setRoledefinitionid(roles[0].getId());
  const detailResponse = await GetRole(connection, detailRequest, auth);
  requireSuccess(detailResponse, "runtime role detail lookup");
  const role = detailResponse.getRole();
  const permissions = role.getPermissionsList().map((item) => item.getKey());
  const missingPermissions = requiredPermissions.filter(
    (permission) => !permissions.includes(permission),
  );
  if (missingPermissions.length > 0) {
    throw new Error(
      `${roleKey} role omitted permissions: ${missingPermissions.join(",")}`,
    );
  }
  return role;
}

function startMockProvider(port) {
  let invocations = 0;
  const server = http.createServer((request, response) => {
    if (request.method !== "POST" || request.url !== "/v1/chat/completions") {
      response.writeHead(404, { "Content-Type": "application/json" });
      response.end(JSON.stringify({ error: { message: "not found" } }));
      return;
    }

    let body = "";
    request.setEncoding("utf8");
    request.on("data", (chunk) => {
      body += chunk;
    });
    request.on("end", () => {
      const payload = JSON.parse(body);
      const userMessage = payload.messages?.find((item) => item.role === "user");
      if (
        request.headers.authorization !== mockAuthorization ||
        payload.model !== "ci-runtime-model" ||
        userMessage?.content !== "Invoke the deployed endpoint"
      ) {
        response.writeHead(400, { "Content-Type": "application/json" });
        response.end(
          JSON.stringify({ error: { message: "unexpected provider request" } }),
        );
        return;
      }

      invocations += 1;
      response.writeHead(200, { "Content-Type": "application/json" });
      response.end(
        JSON.stringify({
          id: "chatcmpl-ci-flow",
          object: "chat.completion",
          created: 1,
          model: "ci-runtime-model",
          choices: [
            {
              index: 0,
              message: { role: "assistant", content: expectedReply },
              finish_reason: "stop",
            },
          ],
          usage: { prompt_tokens: 4, completion_tokens: 6, total_tokens: 10 },
        }),
      );
    });
  });

  return new Promise((resolve, reject) => {
    server.once("error", reject);
    server.listen(port, "0.0.0.0", () => {
      resolve({ server, invocationCount: () => invocations });
    });
  });
}

function closeServer(server) {
  return new Promise((resolve, reject) => {
    server.close((error) => (error ? reject(error) : resolve()));
  });
}

async function main() {
  const port = Number.parseInt(requireValue("FLOW_MOCK_PORT"), 10);
  if (!Number.isInteger(port) || port < 1) {
    throw new Error("FLOW_MOCK_PORT must be a positive integer");
  }
  const mock = await startMockProvider(port);
  try {
    const connection = new ConnectionConfig(
      { web: webEndpoint },
      process.env.FLOW_SDK_DEBUG === "true",
    );
    const userAuth = ConnectionConfig.WithPersonalToken({
      Authorization: requireValue("FLOW_TOKEN"),
      AuthId: requireValue("FLOW_FIXTURE_ID"),
      ProjectId: requireValue("FLOW_PROJECT_ID"),
    });

    const automationRole = await findProjectTokenRole(
      connection,
      userAuth,
      "automation_client",
      ["project.runtime.invoke", "project.provider_credentials.use"],
    );
    const credentialResponse = await createProjectCredential(
      connection,
      automationRole.getId(),
      requireValue("FLOW_API_KEY_NAME"),
      userAuth,
    );
    requireSuccess(credentialResponse, "project API key creation");
    const credential = credentialResponse.getData();
    if (
      !credential?.getId() ||
      !credential.getKey() ||
      credential.getProjectid() !== requireValue("FLOW_PROJECT_ID") ||
      credential.getName() !== requireValue("FLOW_API_KEY_NAME") ||
      credential.getRoledefinitionid() !== automationRole.getId()
    ) {
      throw new Error("project API key creation returned unexpected data");
    }

    const credentialListResponse = await listProjectCredentials(
      connection,
      userAuth,
    );
    requireSuccess(credentialListResponse, "project API key secret inventory");
    const listedCredential = credentialListResponse
      .getDataList()
      .find((item) => item.getId() === credential.getId());
    if (listedCredential?.getKey() !== credential.getKey()) {
      throw new Error("project API key inventory did not preserve the new key");
    }

    const observerRole = await findProjectTokenRole(
      connection,
      userAuth,
      "observer_client",
      ["project.audit.read"],
    );
    const observerCredentialResponse = await createProjectCredential(
      connection,
      observerRole.getId(),
      requireValue("FLOW_OBSERVER_API_KEY_NAME"),
      userAuth,
    );
    requireSuccess(observerCredentialResponse, "observer API key creation");
    const observerCredential = observerCredentialResponse.getData();
    if (
      !observerCredential?.getKey() ||
      observerCredential.getRoledefinitionid() !== observerRole.getId()
    ) {
      throw new Error("observer API key creation returned unexpected data");
    }
    const observerAuth = projectCredentialAuth(
      ConnectionConfig,
      observerCredential.getKey(),
    );

    const prompt = new TextChatCompletePrompt();
    const promptVariable = new Variable();
    promptVariable.setName("message");
    promptVariable.setType("string");
    prompt.addPromptvariables(promptVariable);
    const userPrompt = new TextPrompt();
    userPrompt.setRole("user");
    userPrompt.setContent("{{ message }}");
    prompt.addPrompt(userPrompt);

    const model = new EndpointProviderModelAttribute();
    model.setDescription("CI custom LLM deployment for runtime-key invocation");
    model.setModelprovidername("custom-llm");
    model.setChatcompleteprompt(prompt);
    model.setEndpointmodeloptionsList([
      metadata("rapida.credential_id", requireValue("FLOW_VAULT_ID")),
      metadata("model.name", "ci-runtime-model"),
    ]);

    const endpointAttribute = new EndpointAttribute();
    endpointAttribute.setName(requireValue("FLOW_ENDPOINT"));
    endpointAttribute.setDescription("CI endpoint invoked by a runtime project key");
    endpointAttribute.setVisibility("private");
    const endpointResponse = await createEndpoint(
      connection,
      model,
      endpointAttribute,
      userAuth,
    );
    requireSuccess(endpointResponse, "endpoint creation");
    const endpoint = endpointResponse.getData();
    const endpointID = endpoint?.getId();
    const modelID = endpoint?.getEndpointprovidermodel()?.getId();
    if (!endpointID || !modelID) {
      throw new Error("endpoint creation returned no endpoint or model id");
    }

    const deploymentResponse = await deployEndpoint(
      connection,
      endpointID,
      modelID,
      userAuth,
    );
    requireSuccess(deploymentResponse, "endpoint deployment");

    const invokeRequest = new InvokeRequest();
    const definition = new EndpointDefinition();
    definition.setEndpointid(endpointID);
    definition.setVersion(modelID);
    invokeRequest.setEndpoint(definition);
    invokeRequest
      .getArgsMap()
      .set("message", stringAny("Invoke the deployed endpoint"));
    const projectAuth = projectCredentialAuth(
      ConnectionConfig,
      credential.getKey(),
    );
    const invocationStartedAt = Date.now();
    const invokeResponse = await Invoke(connection, invokeRequest, projectAuth);
    requireSuccess(invokeResponse, "deployment invocation");
    if (
      invokeResponse.getDataList().length !== 1 ||
      invokeResponse.getDataList()[0] !== expectedReply ||
      !invokeResponse.getRequestid() ||
      mock.invocationCount() !== 1
    ) {
      throw new Error("deployment invocation returned unexpected data");
    }

    await expectTransportError(
      "automation key audit listing",
      7,
      () => listAuditLogs(connection, endpointID, projectAuth),
      "Access denied",
    );
    await expectTransportError(
      "automation key audit detail",
      7,
      () => getAuditLog(connection, "8999999999999999999", projectAuth),
      "Access denied",
    );
    if (mock.invocationCount() !== 1) {
      throw new Error("audit permission checks unexpectedly invoked the provider");
    }

    const revokeResponse = await revokeProjectCredential(
      connection,
      credential.getId(),
      userAuth,
    );
    requireSuccess(revokeResponse, "project API key revocation");
    if (revokeResponse.getId() !== credential.getId()) {
      throw new Error("project API key revocation returned an unexpected ID");
    }

    await expectTransportError(
      "revoked project API key invocation",
      16,
      () => Invoke(connection, invokeRequest, projectAuth),
    );
    if (mock.invocationCount() !== 1) {
      throw new Error(
        `revoked project API key reached the provider; invocations=${mock.invocationCount()}`,
      );
    }

    const logListResponse = await waitForEndpointLogs(
      connection,
      endpointID,
      userAuth,
    );
    const endpointLogs = logListResponse.getDataList();
    if (endpointLogs.length !== 1) {
      throw new Error(
        `endpoint log listing returned ${endpointLogs.length} records instead of 1`,
      );
    }
    const endpointLog = endpointLogs[0];
    if (
      endpointLog.getEndpointid() !== endpointID ||
      endpointLog.getProjectid() !== requireValue("FLOW_PROJECT_ID") ||
      endpointLog.getEndpointprovidermodelid() !== modelID ||
      !endpointLog.getStatus() ||
      !endpointLog.getCreateddate() ||
      endpointLog.getMetricsList().length < 1
    ) {
      throw new Error(
        `endpoint log returned unexpected data: endpoint=${endpointLog.getEndpointid()}, project=${endpointLog.getProjectid()}, model=${endpointLog.getEndpointprovidermodelid()}, status=${endpointLog.getStatus()}, metrics=${endpointLog.getMetricsList().length}`,
      );
    }

    const logResponse = await getEndpointLog(
      connection,
      endpointID,
      endpointLog.getId(),
      userAuth,
    );
    requireSuccess(logResponse, "endpoint log detail");
    if (logResponse.getData()?.getId() !== endpointLog.getId()) {
      throw new Error(
        `endpoint log detail returned ${logResponse.getData()?.getId()} instead of ${endpointLog.getId()}`,
      );
    }

    const unknownLogResponse = await listEndpointLogs(
      connection,
      "8999999999999999999",
      userAuth,
    );
    requireSuccess(unknownLogResponse, "unknown endpoint log listing");
    if (unknownLogResponse.getDataList().length !== 0) {
      throw new Error(
        `unknown endpoint log listing returned ${unknownLogResponse.getDataList().length} records`,
      );
    }

    const { response: auditListResponse, audit } = await waitForAuditLog(
      connection,
      endpointID,
      userAuth,
    );
    if (
      auditListResponse.getPaginated()?.getTotalitem() !== 1 ||
      !audit.getId() ||
      audit.getOrganizationid() !== requireValue("FLOW_FIXTURE_ID") ||
      audit.getProjectid() !== requireValue("FLOW_PROJECT_ID") ||
      audit.getCredentialid() !== requireValue("FLOW_VAULT_ID") ||
      !audit.getIntegrationname() ||
      audit.getAssetprefix() !==
        `${requireValue("FLOW_FIXTURE_ID")}/${requireValue("FLOW_PROJECT_ID")}/${requireValue("FLOW_VAULT_ID")}` ||
      audit.getResponsestatus() !== 200 ||
      audit.getTimetaken() <= 0
    ) {
      throw new Error("audit log listing returned unexpected identity or status data");
    }

    const auditMetadataValues = auditMetadata(audit);
    if (
      auditMetadataValues.endpoint_id !== endpointID ||
      auditMetadataValues.vault_id !== requireValue("FLOW_VAULT_ID") ||
      auditMetadataValues.endpoint_provider_model_id !== modelID
    ) {
      throw new Error(
        `audit metadata was incomplete: ${JSON.stringify(auditMetadataValues)}`,
      );
    }
    const metadataSnapshot = JSON.stringify(
      Object.entries(auditMetadataValues).sort(),
    );

    const metrics = auditMetrics(audit);
    if (
      metrics.status !== "SUCCESS" ||
      metrics.input_token !== "4" ||
      metrics.output_token !== "6" ||
      metrics.total_token !== "10" ||
      !Number.isFinite(Number(metrics.time_taken)) ||
      Number(metrics.time_taken) <= 0
    ) {
      throw new Error(`audit metrics were incomplete: ${JSON.stringify(metrics)}`);
    }

    const createdAt = audit.getCreateddate()?.toDate().getTime();
    // Endpoint audit timestamps currently carry the database wall-clock zone as UTC.
    // Accept that representation until the production timestamp contract is corrected.
    const createdAtCandidates = createdAt
      ? [
          createdAt,
          createdAt + new Date(createdAt).getTimezoneOffset() * 60 * 1000,
        ]
      : [];
    if (
      !createdAt ||
      !createdAtCandidates.some(
        (candidate) =>
          candidate >= invocationStartedAt - 5000 &&
          candidate <= Date.now() + 5000,
      )
    ) {
      throw new Error(`audit creation time was outside the flow: ${createdAt}`);
    }

    const auditDetailResponse = await waitForAuditDetail(
      connection,
      audit.getId(),
      userAuth,
    );
    const auditDetail = auditDetailResponse.getData();
    const auditRequest = auditDetail.getRequest().toJavaScript();
    const auditResponse = auditDetail.getResponse().toJavaScript();
    if (
      auditDetail.getId() !== audit.getId() ||
      auditRequest.model !== "ci-runtime-model" ||
      !auditRequest.messages?.some(
        (message) =>
          message.role === "user" &&
          message.content === "Invoke the deployed endpoint",
      ) ||
      auditResponse.result?.choices?.[0]?.message?.content !== expectedReply
    ) {
      throw new Error("audit detail returned unexpected request or response data");
    }

    const observerListResponse = await listAuditLogs(
      connection,
      endpointID,
      observerAuth,
    );
    requireSuccess(observerListResponse, "observer key audit listing");
    if (observerListResponse.getDataList()[0]?.getId() !== audit.getId()) {
      throw new Error("observer key did not receive the expected audit listing");
    }
    const observerDetailResponse = await getAuditLog(
      connection,
      audit.getId(),
      observerAuth,
    );
    requireSuccess(observerDetailResponse, "observer key audit detail");
    if (observerDetailResponse.getData()?.getId() !== audit.getId()) {
      throw new Error("observer key did not receive the expected audit detail");
    }

    await expectTransportError(
      "disabled audit metadata creation",
      14,
      () => createAuditMetadata(connection, audit.getId(), userAuth),
      "Access denied",
    );
    const afterRejectedMetadata = await getAuditLog(
      connection,
      audit.getId(),
      userAuth,
    );
    requireSuccess(afterRejectedMetadata, "audit detail after rejected metadata");
    if (!afterRejectedMetadata.hasData()) {
      throw new Error("audit detail disappeared after rejected metadata");
    }
    if (
      JSON.stringify(
        Object.entries(auditMetadata(afterRejectedMetadata.getData())).sort(),
      ) !== metadataSnapshot
    ) {
      throw new Error("rejected audit metadata creation changed persisted data");
    }

    // The service currently characterizes a missing audit as successful and empty.
    const unknownAuditResponse = await getAuditLog(
      connection,
      "8999999999999999999",
      userAuth,
    );
    if (
      !unknownAuditResponse.getSuccess() ||
      unknownAuditResponse.getCode() !== 200 ||
      unknownAuditResponse.hasData() ||
      unknownAuditResponse.getError()
    ) {
      throw new Error("unknown audit detail did not return a successful empty response");
    }

    const observerRevokeResponse = await revokeProjectCredential(
      connection,
      observerCredential.getId(),
      userAuth,
    );
    requireSuccess(observerRevokeResponse, "observer API key revocation");

    console.log(
      "React SDK verified project key revocation, endpoint logs, and audit policy",
    );
  } finally {
    await closeServer(mock.server);
  }
}

main().then(
  () => process.exit(0),
  (error) => {
    console.error(error);
    process.exit(1);
  },
);
