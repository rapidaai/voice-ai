const { projectCredentialAuth } = require("../project-credential-auth");

const ACCESS_DENIED_CODE = 7;
const ACCESS_DENIED_MESSAGE = "Access denied";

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
    observedError.code !== ACCESS_DENIED_CODE ||
    !observedError.message.includes(ACCESS_DENIED_MESSAGE)
  ) {
    throw new Error(
      `${action} returned ${observedError.code}: ${observedError.message}`,
      { cause: observedError },
    );
  }
}

function call(sdk, client, method, request, auth) {
  return new Promise((resolve, reject) => {
    client[method](request, sdk.WithAuthContext(auth), (error, response) => {
      if (error) reject(error);
      else resolve(response);
    });
  });
}

function pagination(sdk) {
  const paginate = new sdk.Paginate();
  paginate.setPage(1);
  paginate.setPagesize(50);
  return paginate;
}

function metadata(sdk, key, value) {
  const option = new sdk.Metadata();
  option.setKey(key);
  option.setValue(value);
  return option;
}

function sameValues(actual, expected) {
  return (
    actual.length === expected.length &&
    [...actual].sort().every((value, index) => value === [...expected].sort()[index])
  );
}

function assertKnowledge(knowledge, expected, action) {
  if (
    !knowledge ||
    knowledge.getId() !== expected.id ||
    knowledge.getName() !== expected.name ||
    knowledge.getDescription() !== expected.description ||
    knowledge.getEmbeddingmodelprovidername() !== "openai" ||
    knowledge.getProjectid() !== requireValue("FLOW_PROJECT_ID") ||
    knowledge.getOrganizationid() !== requireValue("FLOW_FIXTURE_ID")
  ) {
    throw new Error(`${action} returned unexpected knowledge data`);
  }
  if (expected.tags) {
    const tags = knowledge.getKnowledgetag()?.getTagList() || [];
    if (!sameValues(tags, expected.tags)) {
      throw new Error(`${action} returned tags ${JSON.stringify(tags)}`);
    }
  }
}

function assertAssistantKnowledge(link, expected, action) {
  if (
    !link ||
    link.getId() !== expected.id ||
    link.getKnowledgeid() !== expected.knowledgeID ||
    link.getRetrievalmethod() !== expected.retrievalMethod ||
    link.getTopk() !== expected.topK ||
    Math.abs(link.getScorethreshold() - expected.scoreThreshold) > 0.0001 ||
    link.getRerankerenable() !== false
  ) {
    throw new Error(`${action} returned unexpected assistant knowledge data`);
  }
  if (expected.knowledgeName && link.getKnowledge()?.getName() !== expected.knowledgeName) {
    throw new Error(`${action} did not include the linked knowledge`);
  }
}

async function createAssistant(sdk, connection, mode) {
  const model =
    new sdk.CreateAssistantProviderRequest.CreateAssistantProviderModel();
  model.setModelprovidername("openai");
  const provider = new sdk.CreateAssistantProviderRequest();
  provider.setDescription("CI knowledge base lifecycle model provider");
  provider.setModel(model);

  const request = new sdk.CreateAssistantRequest();
  request.setName(`${requireValue("FLOW_ASSISTANT")} ${mode.name}`);
  request.setDescription("Created by the knowledge base lifecycle flow");
  request.setVisibility("private");
  request.setLanguage("english");
  request.setAssistantprovider(provider);

  const response = await sdk.CreateAssistant(connection, request, mode.auth);
  requireSuccess(response, `assistant creation with ${mode.name}`);
  const assistantID = response.getData()?.getId();
  if (!assistantID) {
    throw new Error(`assistant creation with ${mode.name} returned no identifier`);
  }
  return assistantID;
}

async function exerciseKnowledgeBase(sdk, connection, mode, keys) {
  const knowledgeClient = connection.knowledgeClient;
  const knowledgeName = `${requireValue("FLOW_KNOWLEDGE")} ${mode.name}`;
  const initialTags = ["ci-flow", "initial"];

  const createRequest = new sdk.CreateKnowledgeRequest();
  createRequest.setName(knowledgeName);
  createRequest.setDescription("Created by the knowledge base lifecycle flow");
  createRequest.setVisibility("private");
  createRequest.setTagsList(initialTags);
  createRequest.setEmbeddingmodelprovidername("openai");
  createRequest.addKnowledgeembeddingmodeloptions(
    metadata(sdk, "model.name", "text-embedding-3-small"),
  );

  await expectAccessDenied(`observer knowledge creation for ${mode.name}`, () =>
    call(sdk, knowledgeClient, "createKnowledge", createRequest, keys.observer),
  );
  const createResponse = await call(
    sdk,
    knowledgeClient,
    "createKnowledge",
    createRequest,
    mode.auth,
  );
  requireSuccess(createResponse, `knowledge creation with ${mode.name}`);
  const knowledgeID = createResponse.getData()?.getId();
  if (!knowledgeID) {
    throw new Error(`knowledge creation with ${mode.name} returned no identifier`);
  }
  assertKnowledge(
    createResponse.getData(),
    {
      id: knowledgeID,
      name: knowledgeName,
      description: "Created by the knowledge base lifecycle flow",
    },
    `knowledge creation with ${mode.name}`,
  );

  const getRequest = new sdk.GetKnowledgeRequest();
  getRequest.setId(knowledgeID);
  await expectAccessDenied(`runtime-only knowledge read for ${mode.name}`, () =>
    call(sdk, knowledgeClient, "getKnowledge", getRequest, keys.runtimeOnly),
  );
  const getResponse = await call(sdk, knowledgeClient, "getKnowledge", getRequest, mode.auth);
  requireSuccess(getResponse, `knowledge detail with ${mode.name}`);
  assertKnowledge(
    getResponse.getData(),
    {
      id: knowledgeID,
      name: knowledgeName,
      description: "Created by the knowledge base lifecycle flow",
      tags: initialTags,
    },
    `knowledge detail with ${mode.name}`,
  );

  const listRequest = new sdk.GetAllKnowledgeRequest();
  listRequest.setPaginate(pagination(sdk));
  await expectAccessDenied(`runtime-only knowledge list for ${mode.name}`, () =>
    call(sdk, knowledgeClient, "getAllKnowledge", listRequest, keys.runtimeOnly),
  );
  const listResponse = await call(
    sdk,
    knowledgeClient,
    "getAllKnowledge",
    listRequest,
    mode.auth,
  );
  requireSuccess(listResponse, `knowledge list with ${mode.name}`);
  const listed = listResponse.getDataList().find((item) => item.getId() === knowledgeID);
  assertKnowledge(
    listed,
    {
      id: knowledgeID,
      name: knowledgeName,
      description: "Created by the knowledge base lifecycle flow",
    },
    `knowledge list with ${mode.name}`,
  );
  if (listResponse.getPaginated()?.getTotalitem() !== listResponse.getDataList().length) {
    throw new Error(`knowledge list with ${mode.name} returned an inconsistent total`);
  }

  const updatedName = `${knowledgeName} updated`;
  const updateRequest = new sdk.UpdateKnowledgeDetailRequest();
  updateRequest.setKnowledgeid(knowledgeID);
  updateRequest.setName(updatedName);
  updateRequest.setDescription("Updated by the knowledge base lifecycle flow");
  await expectAccessDenied(`observer knowledge update for ${mode.name}`, () =>
    call(sdk, knowledgeClient, "updateKnowledgeDetail", updateRequest, keys.observer),
  );
  const updateResponse = await call(
    sdk,
    knowledgeClient,
    "updateKnowledgeDetail",
    updateRequest,
    mode.auth,
  );
  requireSuccess(updateResponse, `knowledge update with ${mode.name}`);

  const updatedTags = ["ci-flow", "updated"];
  const tagRequest = new sdk.CreateKnowledgeTagRequest();
  tagRequest.setKnowledgeid(knowledgeID);
  tagRequest.setTagsList(updatedTags);
  await expectAccessDenied(`observer knowledge tag creation for ${mode.name}`, () =>
    call(sdk, knowledgeClient, "createKnowledgeTag", tagRequest, keys.observer),
  );
  const tagResponse = await call(
    sdk,
    knowledgeClient,
    "createKnowledgeTag",
    tagRequest,
    mode.auth,
  );
  requireSuccess(tagResponse, `knowledge tag creation with ${mode.name}`);

  const updatedResponse = await call(
    sdk,
    knowledgeClient,
    "getKnowledge",
    getRequest,
    mode.auth,
  );
  requireSuccess(updatedResponse, `updated knowledge detail with ${mode.name}`);
  assertKnowledge(
    updatedResponse.getData(),
    {
      id: knowledgeID,
      name: updatedName,
      description: "Updated by the knowledge base lifecycle flow",
      tags: updatedTags,
    },
    `updated knowledge detail with ${mode.name}`,
  );

  const documentsRequest = new sdk.GetAllKnowledgeDocumentRequest();
  documentsRequest.setKnowledgeid(knowledgeID);
  documentsRequest.setPaginate(pagination(sdk));
  await expectAccessDenied(`runtime-only knowledge document list for ${mode.name}`, () =>
    call(sdk, knowledgeClient, "getAllKnowledgeDocument", documentsRequest, keys.runtimeOnly),
  );
  const documentsResponse = await call(
    sdk,
    knowledgeClient,
    "getAllKnowledgeDocument",
    documentsRequest,
    mode.auth,
  );
  requireSuccess(documentsResponse, `knowledge document list with ${mode.name}`);
  if (
    documentsResponse.getDataList().length !== 0 ||
    (documentsResponse.getPaginated()?.getTotalitem() || 0) !== 0
  ) {
    throw new Error(`knowledge document list with ${mode.name} was not empty`);
  }

  return { knowledgeID, knowledgeName: updatedName };
}

async function exerciseInfrastructureBlockedDenials(sdk, connection, mode, keys, knowledgeID) {
  // Document indexing and knowledge logs need document-api and OpenSearch, which the
  // CI stack does not run. Authorization is enforced before those dependencies are used.
  const documentRequest = new sdk.CreateKnowledgeDocumentRequest();
  documentRequest.setKnowledgeid(knowledgeID);
  documentRequest.setDatasource("manual");
  documentRequest.setName("CI denied document");
  await expectAccessDenied(`observer knowledge document creation for ${mode.name}`, () =>
    call(sdk, connection.knowledgeClient, "createKnowledgeDocument", documentRequest, keys.observer),
  );

  const indexRequest = new sdk.IndexKnowledgeDocumentRequest();
  indexRequest.setKnowledgeid(knowledgeID);
  indexRequest.setKnowledgedocumentidList(["1"]);
  indexRequest.setIndextype("semantic-search");
  await expectAccessDenied(`observer knowledge document indexing for ${mode.name}`, () =>
    call(sdk, connection.documentClient, "indexKnowledgeDocument", indexRequest, keys.observer),
  );

  const segmentListRequest = new sdk.GetAllKnowledgeDocumentSegmentRequest();
  segmentListRequest.setKnowledgeid(knowledgeID);
  segmentListRequest.setPaginate(pagination(sdk));
  await expectAccessDenied(`runtime-only knowledge segment list for ${mode.name}`, () =>
    call(
      sdk,
      connection.knowledgeClient,
      "getAllKnowledgeDocumentSegment",
      segmentListRequest,
      keys.runtimeOnly,
    ),
  );

  const updateSegmentRequest = new sdk.UpdateKnowledgeDocumentSegmentRequest();
  updateSegmentRequest.setDocumentid("1");
  updateSegmentRequest.setIndex("0");
  updateSegmentRequest.setDocumentname("CI denied document segment");
  await expectAccessDenied(`observer knowledge segment update for ${mode.name}`, () =>
    call(
      sdk,
      connection.knowledgeClient,
      "updateKnowledgeDocumentSegment",
      updateSegmentRequest,
      keys.observer,
    ),
  );

  const deleteSegmentRequest = new sdk.DeleteKnowledgeDocumentSegmentRequest();
  deleteSegmentRequest.setDocumentid("1");
  deleteSegmentRequest.setIndex("0");
  deleteSegmentRequest.setReason("CI authorization coverage");
  await expectAccessDenied(`observer knowledge segment deletion for ${mode.name}`, () =>
    call(
      sdk,
      connection.knowledgeClient,
      "deleteKnowledgeDocumentSegment",
      deleteSegmentRequest,
      keys.observer,
    ),
  );

  const logsRequest = new sdk.GetAllKnowledgeLogRequest();
  logsRequest.setProjectid(requireValue("FLOW_PROJECT_ID"));
  logsRequest.setPaginate(pagination(sdk));
  await expectAccessDenied(`runtime-only knowledge log list for ${mode.name}`, () =>
    call(sdk, connection.knowledgeClient, "getAllKnowledgeLog", logsRequest, keys.runtimeOnly),
  );

  const logRequest = new sdk.GetKnowledgeLogRequest();
  logRequest.setProjectid(requireValue("FLOW_PROJECT_ID"));
  logRequest.setId("1");
  await expectAccessDenied(`runtime-only knowledge log detail for ${mode.name}`, () =>
    call(sdk, connection.knowledgeClient, "getKnowledgeLog", logRequest, keys.runtimeOnly),
  );
}

async function exerciseAssistantTag(sdk, connection, mode, keys, assistantID) {
  const tags = ["ci-flow", "knowledge"];
  const tagRequest = new sdk.CreateAssistantTagRequest();
  tagRequest.setAssistantid(assistantID);
  tagRequest.setTagsList(tags);
  await expectAccessDenied(`observer assistant tag creation for ${mode.name}`, () =>
    call(sdk, connection.assistantClient, "createAssistantTag", tagRequest, keys.observer),
  );
  const tagResponse = await call(
    sdk,
    connection.assistantClient,
    "createAssistantTag",
    tagRequest,
    mode.auth,
  );
  requireSuccess(tagResponse, `assistant tag creation with ${mode.name}`);

  const getRequest = new sdk.GetAssistantRequest();
  const assistantDefinition = new sdk.AssistantDefinition();
  assistantDefinition.setAssistantid(assistantID);
  getRequest.setAssistantdefinition(assistantDefinition);
  const getResponse = await sdk.GetAssistant(connection, getRequest, mode.auth);
  requireSuccess(getResponse, `tagged assistant detail with ${mode.name}`);
  const actualTags = getResponse.getData()?.getAssistanttag()?.getTagList() || [];
  if (!sameValues(actualTags, tags)) {
    throw new Error(
      `tagged assistant detail with ${mode.name} returned ${JSON.stringify(actualTags)}`,
    );
  }
}

async function exerciseAssistantKnowledge(sdk, connection, mode, keys, assistantID, knowledge) {
  const assistantClient = connection.assistantClient;

  const createRequest = new sdk.CreateAssistantKnowledgeRequest();
  createRequest.setAssistantid(assistantID);
  createRequest.setKnowledgeid(knowledge.knowledgeID);
  createRequest.setRetrievalmethod("semantic-search");
  createRequest.setTopk(4);
  createRequest.setScorethreshold(0.5);
  createRequest.setRerankerenable(false);
  await expectAccessDenied(`observer assistant knowledge creation for ${mode.name}`, () =>
    call(sdk, assistantClient, "createAssistantKnowledge", createRequest, keys.observer),
  );
  const createResponse = await call(
    sdk,
    assistantClient,
    "createAssistantKnowledge",
    createRequest,
    mode.auth,
  );
  requireSuccess(createResponse, `assistant knowledge creation with ${mode.name}`);
  const linkID = createResponse.getData()?.getId();
  if (!linkID) {
    throw new Error(`assistant knowledge creation with ${mode.name} returned no identifier`);
  }
  const created = {
    id: linkID,
    knowledgeID: knowledge.knowledgeID,
    retrievalMethod: "semantic-search",
    topK: 4,
    scoreThreshold: 0.5,
  };
  assertAssistantKnowledge(
    createResponse.getData(),
    created,
    `assistant knowledge creation with ${mode.name}`,
  );

  const getRequest = new sdk.GetAssistantKnowledgeRequest();
  getRequest.setAssistantid(assistantID);
  getRequest.setId(linkID);
  await expectAccessDenied(`runtime-only assistant knowledge read for ${mode.name}`, () =>
    call(sdk, assistantClient, "getAssistantKnowledge", getRequest, keys.runtimeOnly),
  );
  const getResponse = await call(
    sdk,
    assistantClient,
    "getAssistantKnowledge",
    getRequest,
    mode.auth,
  );
  requireSuccess(getResponse, `assistant knowledge detail with ${mode.name}`);
  assertAssistantKnowledge(
    getResponse.getData(),
    { ...created, knowledgeName: knowledge.knowledgeName },
    `assistant knowledge detail with ${mode.name}`,
  );

  const listRequest = new sdk.GetAllAssistantKnowledgeRequest();
  listRequest.setAssistantid(assistantID);
  listRequest.setPaginate(pagination(sdk));
  await expectAccessDenied(`runtime-only assistant knowledge list for ${mode.name}`, () =>
    call(sdk, assistantClient, "getAllAssistantKnowledge", listRequest, keys.runtimeOnly),
  );
  const listResponse = await call(
    sdk,
    assistantClient,
    "getAllAssistantKnowledge",
    listRequest,
    mode.auth,
  );
  requireSuccess(listResponse, `assistant knowledge list with ${mode.name}`);
  if (listResponse.getDataList().length !== 1) {
    throw new Error(`assistant knowledge list with ${mode.name} did not return one link`);
  }
  assertAssistantKnowledge(
    listResponse.getDataList()[0],
    { ...created, knowledgeName: knowledge.knowledgeName },
    `assistant knowledge list with ${mode.name}`,
  );

  const updateRequest = new sdk.UpdateAssistantKnowledgeRequest();
  updateRequest.setId(linkID);
  updateRequest.setAssistantid(assistantID);
  updateRequest.setKnowledgeid(knowledge.knowledgeID);
  updateRequest.setRetrievalmethod("hybrid-search");
  updateRequest.setTopk(8);
  updateRequest.setScorethreshold(0.25);
  updateRequest.setRerankerenable(false);
  await expectAccessDenied(`observer assistant knowledge update for ${mode.name}`, () =>
    call(sdk, assistantClient, "updateAssistantKnowledge", updateRequest, keys.observer),
  );
  const updateResponse = await call(
    sdk,
    assistantClient,
    "updateAssistantKnowledge",
    updateRequest,
    mode.auth,
  );
  requireSuccess(updateResponse, `assistant knowledge update with ${mode.name}`);
  const updatedResponse = await call(
    sdk,
    assistantClient,
    "getAssistantKnowledge",
    getRequest,
    mode.auth,
  );
  requireSuccess(updatedResponse, `updated assistant knowledge detail with ${mode.name}`);
  assertAssistantKnowledge(
    updatedResponse.getData(),
    { ...created, retrievalMethod: "hybrid-search", topK: 8, scoreThreshold: 0.25 },
    `updated assistant knowledge detail with ${mode.name}`,
  );

  const deleteRequest = new sdk.DeleteAssistantKnowledgeRequest();
  deleteRequest.setAssistantid(assistantID);
  deleteRequest.setId(linkID);
  await expectAccessDenied(`observer assistant knowledge deletion for ${mode.name}`, () =>
    call(sdk, assistantClient, "deleteAssistantKnowledge", deleteRequest, keys.observer),
  );
  const retainedResponse = await call(
    sdk,
    assistantClient,
    "getAllAssistantKnowledge",
    listRequest,
    mode.auth,
  );
  requireSuccess(retainedResponse, `assistant knowledge list after denied deletion with ${mode.name}`);
  if (retainedResponse.getDataList().length !== 1) {
    throw new Error(`denied assistant knowledge deletion with ${mode.name} removed the link`);
  }
  const deleteResponse = await call(
    sdk,
    assistantClient,
    "deleteAssistantKnowledge",
    deleteRequest,
    mode.auth,
  );
  requireSuccess(deleteResponse, `assistant knowledge deletion with ${mode.name}`);
  const emptyResponse = await call(
    sdk,
    assistantClient,
    "getAllAssistantKnowledge",
    listRequest,
    mode.auth,
  );
  requireSuccess(emptyResponse, `assistant knowledge list after deletion with ${mode.name}`);
  if (emptyResponse.getDataList().length !== 0) {
    throw new Error(`assistant knowledge deletion with ${mode.name} left an active link`);
  }
}

async function runKnowledgeBaseLifecycle(sdk, makeConnection, clientName) {
  const keys = {
    observer: projectCredentialAuth(
      sdk.ConnectionConfig,
      requireValue("FLOW_OBSERVER_API_KEY"),
    ),
    runtimeOnly: projectCredentialAuth(
      sdk.ConnectionConfig,
      requireValue("FLOW_RUNTIME_API_KEY"),
    ),
  };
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
      name: "project API key",
      auth: projectCredentialAuth(sdk.ConnectionConfig, requireValue("FLOW_API_KEY")),
    },
  ];

  for (const mode of modes) {
    const connection = makeConnection(mode.auth);
    const assistantID = await createAssistant(sdk, connection, mode);
    const knowledge = await exerciseKnowledgeBase(sdk, connection, mode, keys);
    await exerciseInfrastructureBlockedDenials(
      sdk,
      connection,
      mode,
      keys,
      knowledge.knowledgeID,
    );
    await exerciseAssistantTag(sdk, connection, mode, keys, assistantID);
    await exerciseAssistantKnowledge(sdk, connection, mode, keys, assistantID, knowledge);
  }
  console.log(`${clientName} knowledge base lifecycle passed for ${modes.length} authentication modes`);
}

module.exports = { runKnowledgeBaseLifecycle };
