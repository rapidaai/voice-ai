require("../../react-environment");
const { projectCredentialAuth } = require("../../project-credential-auth");

const {
  ConnectionConfig,
  CreateEndpoint,
  CreateEndpointCacheConfiguration,
  CreateEndpointProviderModel,
  CreateEndpointRetryConfiguration,
  CreateEndpointTag,
  EndpointAttribute,
  EndpointProviderModelAttribute,
  GetAllEndpoint,
  GetAllEndpointProviderModel,
  GetEndpoint,
  Metadata,
  UpdateEndpointDetail,
  UpdateEndpointVersion,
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
    throw new Error(
      `${action} failed with code ${response?.getCode()}: ${message}`,
    );
  }
}

async function expectTransportError(action, wantedCode, wantedMessage, invoke) {
  let observedError;
  try {
    await invoke();
  } catch (error) {
    observedError = error;
  }
  if (!observedError) {
    throw new Error(`${action} unexpectedly succeeded`);
  }
  if (
    observedError.code !== wantedCode ||
    !observedError.message.includes(wantedMessage)
  ) {
    throw new Error(
      `${action} returned ${observedError.code}: ${observedError.message}`,
      { cause: observedError },
    );
  }
}

function callbackResult(invoke) {
  return new Promise((resolve, reject) => {
    invoke((error, response) => {
      if (error) {
        reject(error);
        return;
      }
      resolve(response);
    });
  });
}

function createModelAttribute(provider, model, description) {
  const option = new Metadata();
  option.setKey("model");
  option.setValue(model);

  const attribute = new EndpointProviderModelAttribute();
  attribute.setDescription(description);
  attribute.setModelprovidername(provider);
  attribute.addEndpointmodeloptions(option);
  return attribute;
}

function createEndpoint(connection, model, endpoint, auth) {
  return new Promise((resolve, reject) => {
    CreateEndpoint(connection, model, endpoint, [], auth, (error, response) => {
      if (error) {
        reject(error);
        return;
      }
      resolve(response);
    });
  });
}

function createEndpointProviderModel(connection, endpointID, model, auth) {
  return new Promise((resolve, reject) => {
    CreateEndpointProviderModel(
      connection,
      endpointID,
      model,
      auth,
      (error, response) => {
        if (error) {
          reject(error);
          return;
        }
        resolve(response);
      },
    );
  });
}

function getEndpoint(connection, endpointID, auth) {
  return new Promise((resolve, reject) => {
    GetEndpoint(
      connection,
      endpointID,
      undefined,
      auth,
      (error, response) => {
        if (error) {
          reject(error);
          return;
        }
        resolve(response);
      },
    );
  });
}

function deployEndpointVersion(connection, endpointID, modelID, auth) {
  return new Promise((resolve, reject) => {
    UpdateEndpointVersion(
      connection,
      endpointID,
      modelID,
      auth,
      (error, response) => {
        if (error) {
          reject(error);
          return;
        }
        resolve(response);
      },
    );
  });
}

function getAllEndpoints(connection, auth) {
  return callbackResult((callback) =>
    GetAllEndpoint(connection, 1, 100, [], callback, auth),
  );
}

function getAllEndpointProviderModels(connection, endpointID, auth) {
  return callbackResult((callback) =>
    GetAllEndpointProviderModel(
      connection,
      endpointID,
      1,
      100,
      [],
      callback,
      auth,
    ),
  );
}

function updateEndpointDetail(
  connection,
  endpointID,
  name,
  description,
  auth,
) {
  return callbackResult((callback) =>
    UpdateEndpointDetail(
      connection,
      endpointID,
      name,
      description,
      auth,
      callback,
    ),
  );
}

function createEndpointTag(connection, endpointID, tags, auth) {
  return callbackResult((callback) =>
    CreateEndpointTag(connection, endpointID, tags, auth, callback),
  );
}

function createEndpointRetryConfiguration(connection, endpointID, auth) {
  return callbackResult((callback) =>
    CreateEndpointRetryConfiguration(
      connection,
      endpointID,
      "retry-on-status",
      "3",
      "1",
      true,
      ["5XX"],
      auth,
      callback,
    ),
  );
}

function createEndpointCacheConfiguration(connection, endpointID, auth) {
  return callbackResult((callback) =>
    CreateEndpointCacheConfiguration(
      connection,
      endpointID,
      "standard",
      "60",
      0.9,
      auth,
      callback,
    ),
  );
}

function assertModel(model, endpointID, modelID, provider, optionValue) {
  if (
    !model?.getId() ||
    model.getEndpointid() !== endpointID ||
    (modelID && model.getId() !== modelID) ||
    model.getModelprovidername() !== provider
  ) {
    throw new Error(
      `${provider} endpoint provider model returned unexpected data`,
    );
  }

  if (optionValue) {
    const options = model.getEndpointmodeloptionsList();
    if (
      options.length !== 1 ||
      options[0].getKey() !== "model" ||
      options[0].getValue() !== optionValue
    ) {
      throw new Error(`${provider} endpoint model option was not returned`);
    }
  }
}

function assertEndpoint(endpoint, endpointID, endpointName, modelID) {
  if (
    !endpoint ||
    endpoint.getId() !== endpointID ||
    endpoint.getOrganizationid() !== requireValue("FLOW_FIXTURE_ID") ||
    endpoint.getProjectid() !== requireValue("FLOW_PROJECT_ID") ||
    endpoint.getName() !== endpointName ||
    endpoint.getEndpointprovidermodelid() !== modelID
  ) {
    throw new Error("endpoint lookup returned unexpected data");
  }
}

function authentication() {
  return {
    name: "personal access token",
    auth: ConnectionConfig.WithPersonalToken({
      Authorization: requireValue("FLOW_TOKEN"),
      AuthId: requireValue("FLOW_FIXTURE_ID"),
      ProjectId: requireValue("FLOW_PROJECT_ID"),
    }),
  };
}

async function runFlow(mode, endpointNumber) {
  const connection = new ConnectionConfig(
    { web: webEndpoint },
    process.env.FLOW_SDK_DEBUG === "true",
  );
  const endpointName = `${requireValue("FLOW_ENDPOINT")} ${endpointNumber}`;
  const endpointAttribute = new EndpointAttribute();
  endpointAttribute.setName(endpointName);
  endpointAttribute.setDescription("CI React SDK endpoint");
  endpointAttribute.setVisibility("private");

  const initialModel = createModelAttribute(
    "openai",
    "gpt-4o-mini",
    "CI initial endpoint provider model",
  );
  const endpointResponse = await createEndpoint(
    connection,
    initialModel,
    endpointAttribute,
    mode.auth,
  );
  requireSuccess(endpointResponse, "endpoint creation");

  const endpoint = endpointResponse.getData();
  if (
    !endpoint?.getId() ||
    endpoint.getOrganizationid() !== requireValue("FLOW_FIXTURE_ID") ||
    endpoint.getProjectid() !== requireValue("FLOW_PROJECT_ID") ||
    endpoint.getName() !== endpointName
  ) {
    throw new Error("endpoint creation returned unexpected ownership data");
  }

  const initialModelID = endpoint.getEndpointprovidermodel().getId();
  assertModel(
    endpoint.getEndpointprovidermodel(),
    endpoint.getId(),
    initialModelID,
    "openai",
  );

  const observerAuth = projectCredentialAuth(
    ConnectionConfig,
    requireValue("FLOW_OBSERVER_API_KEY"),
  );

  if (endpointNumber === 1) {
    const listResponse = await getAllEndpoints(connection, observerAuth);
    requireSuccess(listResponse, "observer endpoint listing");
    if (
      !listResponse
        .getDataList()
        .some((listedEndpoint) => listedEndpoint.getId() === endpoint.getId())
    ) {
      throw new Error("observer endpoint listing omitted the created endpoint");
    }
  }

  const initialGetResponse = await getEndpoint(
    connection,
    endpoint.getId(),
    mode.auth,
  );
  requireSuccess(initialGetResponse, "initial endpoint lookup");
  const initialEndpoint = initialGetResponse.getData();
  assertEndpoint(initialEndpoint, endpoint.getId(), endpointName, initialModelID);
  assertModel(
    initialEndpoint.getEndpointprovidermodel(),
    endpoint.getId(),
    initialModelID,
    "openai",
    "gpt-4o-mini",
  );

  const secondaryModel = createModelAttribute(
    "anthropic",
    "claude-3-5-sonnet",
    "CI secondary endpoint provider model",
  );
  const providerResponse = await createEndpointProviderModel(
    connection,
    endpoint.getId(),
    secondaryModel,
    mode.auth,
  );
  requireSuccess(providerResponse, "endpoint provider model creation");
  const secondaryModelID = providerResponse.getData().getId();
  assertModel(
    providerResponse.getData(),
    endpoint.getId(),
    secondaryModelID,
    "anthropic",
  );

  let expectedEndpointName = endpointName;
  if (endpointNumber === 1) {
    const providerListResponse = await getAllEndpointProviderModels(
      connection,
      endpoint.getId(),
      observerAuth,
    );
    requireSuccess(providerListResponse, "observer endpoint model listing");
    const modelIDs = new Set(
      providerListResponse.getDataList().map((listedModel) => listedModel.getId()),
    );
    if (!modelIDs.has(initialModelID) || !modelIDs.has(secondaryModelID)) {
      throw new Error("endpoint model listing omitted a created provider model");
    }

    const updatedName = `${endpointName} updated`;
    await expectTransportError(
      "observer endpoint detail update",
      7,
      "Access denied",
      () =>
        updateEndpointDetail(
          connection,
          endpoint.getId(),
          updatedName,
          "CI observer update must fail",
          observerAuth,
        ),
    );
    const updateResponse = await updateEndpointDetail(
      connection,
      endpoint.getId(),
      updatedName,
      "CI updated React SDK endpoint",
      mode.auth,
    );
    requireSuccess(updateResponse, "endpoint detail update");
    if (
      updateResponse.getData()?.getName() !== updatedName ||
      updateResponse.getData()?.getDescription() !==
        "CI updated React SDK endpoint"
    ) {
      throw new Error("endpoint detail update returned unexpected data");
    }
    expectedEndpointName = updatedName;

    const tagResponse = await createEndpointTag(
      connection,
      endpoint.getId(),
      ["ci", "flow"],
      mode.auth,
    );
    requireSuccess(tagResponse, "endpoint tag creation");

    const retryResponse = await createEndpointRetryConfiguration(
      connection,
      endpoint.getId(),
      mode.auth,
    );
    requireSuccess(retryResponse, "endpoint retry configuration creation");
    const retry = retryResponse.getData();
    if (
      retry?.getRetrytype() !== "retry-on-status" ||
      retry.getMaxattempts() !== "3" ||
      retry.getDelayseconds() !== "1" ||
      !retry.getExponentialbackoff() ||
      retry.getRetryablesList()[0] !== "5XX"
    ) {
      throw new Error("endpoint retry configuration returned unexpected data");
    }

    const cacheResponse = await createEndpointCacheConfiguration(
      connection,
      endpoint.getId(),
      mode.auth,
    );
    requireSuccess(cacheResponse, "endpoint cache configuration creation");
    const cache = cacheResponse.getData();
    if (
      cache?.getCachetype() !== "standard" ||
      cache.getExpiryinterval() !== "60" ||
      Math.abs(cache.getMatchthreshold() - 0.9) > 0.0001
    ) {
      throw new Error("endpoint cache configuration returned unexpected data");
    }
  }

  const deployResponse = await deployEndpointVersion(
    connection,
    endpoint.getId(),
    secondaryModelID,
    mode.auth,
  );
  requireSuccess(deployResponse, "endpoint version deployment");

  const deployedGetResponse = await getEndpoint(
    connection,
    endpoint.getId(),
    mode.auth,
  );
  requireSuccess(deployedGetResponse, "deployed endpoint lookup");
  const deployedEndpoint = deployedGetResponse.getData();
  assertEndpoint(
    deployedEndpoint,
    endpoint.getId(),
    expectedEndpointName,
    secondaryModelID,
  );
  assertModel(
    deployedEndpoint.getEndpointprovidermodel(),
    endpoint.getId(),
    secondaryModelID,
    "anthropic",
    "claude-3-5-sonnet",
  );

  console.log(
    `React SDK endpoint lifecycle ${endpointNumber} passed with ${mode.name}`,
  );
}

async function main() {
  const endpointCount = Number.parseInt(requireValue("FLOW_EXPECTED_COUNT"), 10);
  if (!Number.isInteger(endpointCount) || endpointCount < 1) {
    throw new Error("FLOW_EXPECTED_COUNT must be a positive integer");
  }

  const mode = authentication();
  for (
    let endpointNumber = 1;
    endpointNumber <= endpointCount;
    endpointNumber += 1
  ) {
    await runFlow(mode, endpointNumber);
  }
}

main().then(
  () => process.exit(0),
  (error) => {
    console.error(error);
    process.exit(1);
  },
);
