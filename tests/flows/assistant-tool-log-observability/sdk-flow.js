const { projectCredentialAuth } = require("../project-credential-auth");

function requireValue(name) {
  const value = process.env[name];
  if (!value) throw new Error(`${name} is required`);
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

async function expectAccessDenied(action, invoke) {
  let observedError;
  try {
    await invoke();
  } catch (error) {
    observedError = error;
  }
  if (!observedError) throw new Error(`${action} unexpectedly succeeded`);
  if (
    observedError.code !== 7 ||
    !observedError.message.includes("Access denied")
  ) {
    throw new Error(
      `${action} returned ${observedError.code}: ${observedError.message}`,
      { cause: observedError },
    );
  }
}

function call(sdk, connection, method, request, auth) {
  return new Promise((resolve, reject) => {
    connection.assistantClient[method](
      request,
      sdk.WithAuthContext(auth),
      (error, response) => {
        if (error) reject(error);
        else resolve(response);
      },
    );
  });
}

function listRequest(sdk) {
  const paginate = new sdk.Paginate();
  paginate.setPage(1);
  paginate.setPagesize(20);
  const request = new sdk.GetAllAssistantToolLogRequest();
  request.setProjectid(requireValue("FLOW_PROJECT_ID"));
  request.setPaginate(paginate);
  return request;
}

function detailRequest(sdk) {
  const request = new sdk.GetAssistantToolLogRequest();
  request.setProjectid(requireValue("FLOW_PROJECT_ID"));
  request.setId(requireValue("FLOW_TOOL_LOG_ID"));
  return request;
}

function assertLog(log, action) {
  if (
    !log ||
    log.getId() !== requireValue("FLOW_TOOL_LOG_ID") ||
    log.getProjectid() !== requireValue("FLOW_PROJECT_ID") ||
    log.getOrganizationid() !== requireValue("FLOW_FIXTURE_ID") ||
    log.getAssistantid() !== requireValue("FLOW_ASSISTANT_ID") ||
    log.getAssistantconversationid() !== requireValue("FLOW_CONVERSATION_ID") ||
    log.getAssistantconversationmessageid() !== "assistant-ci-tool-message" ||
    log.getAssistanttoolname() !== "lookup_order" ||
    log.getToolcallid() !== "call_ci_tool" ||
    log.getAssetprefix() !== "ci/tool/log" ||
    log.getTimetaken() !== "42" ||
    log.getStatus() !== "COMPLETE"
  ) {
    throw new Error(`${action} returned unexpected tool log data`);
  }
}

async function runToolLogObservability(sdk, makeConnection, clientName) {
  const connection = makeConnection();
  const modes = [
    {
      name: "personal access token",
      auth: sdk.ConnectionConfig.WithPersonalToken({
        Authorization: requireValue("FLOW_TOKEN"),
        AuthId: requireValue("FLOW_FIXTURE_ID"),
        ProjectId: requireValue("FLOW_PROJECT_ID"),
      }),
    },
    {
      name: "observer project key",
      auth: projectCredentialAuth(
        sdk.ConnectionConfig,
        requireValue("FLOW_OBSERVER_API_KEY"),
      ),
    },
  ];
  const runtimeAuth = projectCredentialAuth(
    sdk.ConnectionConfig,
    requireValue("FLOW_RUNTIME_API_KEY"),
  );

  await expectAccessDenied("runtime-only tool log listing", () =>
    call(sdk, connection, "getAllAssistantToolLog", listRequest(sdk), runtimeAuth),
  );
  await expectAccessDenied("runtime-only tool log detail", () =>
    call(sdk, connection, "getAssistantToolLog", detailRequest(sdk), runtimeAuth),
  );

  for (const mode of modes) {
    const listResponse = await call(
      sdk,
      connection,
      "getAllAssistantToolLog",
      listRequest(sdk),
      mode.auth,
    );
    requireSuccess(listResponse, `tool log listing with ${mode.name}`);
    if (
      listResponse.getPaginated()?.getTotalitem() !== 1 ||
      listResponse.getDataList().length !== 1
    ) {
      throw new Error(`tool log listing with ${mode.name} returned an unexpected count`);
    }
    assertLog(listResponse.getDataList()[0], `tool log listing with ${mode.name}`);

    const detailResponse = await call(
      sdk,
      connection,
      "getAssistantToolLog",
      detailRequest(sdk),
      mode.auth,
    );
    requireSuccess(detailResponse, `tool log detail with ${mode.name}`);
    assertLog(detailResponse.getData(), `tool log detail with ${mode.name}`);
  }

  console.log(`${clientName} assistant tool log observability flow passed`);
}

module.exports = { runToolLogObservability };
