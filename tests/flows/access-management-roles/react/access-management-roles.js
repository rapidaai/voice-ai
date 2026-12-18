require("../../react-environment");

const { projectCredentialAuth } = require("../../project-credential-auth");
const {
  ArchiveCustomRole,
  ArchiveCustomRoleRequest,
  ConnectionConfig,
  CreateCustomRole,
  CreateCustomRoleRequest,
  CreateProjectCredential,
  Criteria,
  GetAllProjectCredential,
  GetProject,
  GetRole,
  GetRoleRequest,
  ListPermissions,
  ListPermissionsRequest,
  ListRoles,
  ListRolesRequest,
  Paginate,
  ReduceCustomRolePermissions,
  ReduceCustomRolePermissionsRequest,
  RevokeProjectCredential,
  RoleDefinitionType,
  RoleScope,
  RoleSubject,
  UpdateCustomRole,
  UpdateCustomRoleRequest,
} = require("@rapidaai/react");

const webEndpoint = process.env.WEB_API_REACT_ENDPOINT || "http://web-api:9001";
const projectReadPermission = "project.read";
const projectRolesReadPermission = "project.roles.read";
const roleChangeNotAllowedError = "1026315";
const roleNotFoundError = "1026313";
const initialRoleName = "CI Project Role Reader";
const initialRoleDescription = "Reads project details and project-token roles.";
const updatedRoleName = "CI Project Role Reader Updated";
const updatedRoleDescription =
  "Retains project read after role access is reduced.";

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

function requireRejectedEnvelope(
  response,
  action,
  wantedCode,
  wantedErrorCode,
) {
  if (
    response?.getSuccess() ||
    response?.getCode() !== wantedCode ||
    response?.getError()?.getErrorcode() !== wantedErrorCode
  ) {
    throw new Error(
      `${action} returned success=${response?.getSuccess()} code=${response?.getCode()} error=${response?.getError()?.getErrorcode()}`,
    );
  }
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

function page() {
  const paginate = new Paginate();
  paginate.setPage(1);
  paginate.setPagesize(100);
  return paginate;
}

function criteria(key, value) {
  const item = new Criteria();
  item.setKey(key);
  item.setLogic(key === "key" ? "contains" : "=");
  item.setValue(value);
  return item;
}

function listPermissionsRequest() {
  const request = new ListPermissionsRequest();
  request.setPaginate(page());
  request.setCriteriasList([criteria("scope", "PROJECT")]);
  return request;
}

function listRolesRequest() {
  const request = new ListRolesRequest();
  request.setPaginate(page());
  request.setCriteriasList([
    criteria("scope", "PROJECT"),
    criteria("subject", "PROJECT_TOKEN"),
    criteria("key", requireValue("FLOW_ROLE_KEY")),
  ]);
  return request;
}

function builtInRoleRequest() {
  const request = new ListRolesRequest();
  request.setPaginate(page());
  request.setCriteriasList([
    criteria("scope", "PROJECT"),
    criteria("subject", "PROJECT_TOKEN"),
    criteria("key", "automation_client"),
  ]);
  return request;
}

function getRoleRequest(roleID) {
  const request = new GetRoleRequest();
  request.setRoledefinitionid(roleID);
  return request;
}

function createRoleRequest(permissionIDs) {
  const request = new CreateCustomRoleRequest();
  request.setKey(requireValue("FLOW_ROLE_KEY"));
  request.setName(initialRoleName);
  request.setDescription(initialRoleDescription);
  request.setScope(RoleScope.ROLE_SCOPE_PROJECT);
  request.setSubject(RoleSubject.ROLE_SUBJECT_PROJECT_TOKEN);
  request.setPermissiondefinitionidsList(permissionIDs);
  return request;
}

function updateRoleRequest(roleID) {
  const request = new UpdateCustomRoleRequest();
  request.setRoledefinitionid(roleID);
  request.setName(updatedRoleName);
  request.setDescription(updatedRoleDescription);
  return request;
}

function reductionRequest(roleID, permissionID, preview, digest = "") {
  const request = new ReduceCustomRolePermissionsRequest();
  request.setRoledefinitionid(roleID);
  request.setPermissiondefinitionidsList([permissionID]);
  request.setReason("Remove project role discovery from the active project key.");
  request.setPreview(preview);
  request.setConfirmationdigest(digest);
  return request;
}

function archiveRoleRequest(roleID) {
  const request = new ArchiveCustomRoleRequest();
  request.setRoledefinitionid(roleID);
  request.setReason("Complete the access-management flow after key revocation.");
  return request;
}

function call(invoke) {
  return new Promise((resolve, reject) => {
    invoke((error, response) => {
      if (error) reject(error);
      else resolve(response);
    });
  });
}

function createProjectCredential(connection, roleID, auth) {
  return call((callback) =>
    CreateProjectCredential(
      connection,
      requireValue("FLOW_PROJECT_ID"),
      requireValue("FLOW_API_KEY_NAME"),
      roleID,
      callback,
      auth,
    ),
  );
}

function listProjectCredentials(connection, auth) {
  return call((callback) =>
    GetAllProjectCredential(
      connection,
      requireValue("FLOW_PROJECT_ID"),
      callback,
      auth,
    ),
  );
}

function revokeProjectCredential(connection, credentialID, auth) {
  return call((callback) =>
    RevokeProjectCredential(
      connection,
      requireValue("FLOW_PROJECT_ID"),
      credentialID,
      callback,
      auth,
    ),
  );
}

function getProject(connection, auth) {
  return call((callback) =>
    GetProject(
      connection,
      requireValue("FLOW_PROJECT_ID"),
      callback,
      auth,
    ),
  );
}

function permissionKeys(role) {
  return role.getPermissionsList().map((permission) => permission.getKey());
}

function assertRole(
  role,
  roleID,
  expectedPermissions,
  expectedName,
  expectedDescription,
) {
  const actualPermissions = permissionKeys(role).sort();
  if (
    role.getId() !== roleID ||
    role.getKey() !== requireValue("FLOW_ROLE_KEY") ||
    role.getScope() !== RoleScope.ROLE_SCOPE_PROJECT ||
    role.getSubject() !== RoleSubject.ROLE_SUBJECT_PROJECT_TOKEN ||
    role.getDefinitiontype() !== RoleDefinitionType.ROLE_DEFINITION_TYPE_CUSTOM ||
    role.getName() !== expectedName ||
    role.getDescription() !== expectedDescription ||
    actualPermissions.join(",") !== [...expectedPermissions].sort().join(",")
  ) {
    throw new Error(
      `role ${role.getId()} returned unexpected permissions: ${actualPermissions.join(",")}`,
    );
  }
}

async function main() {
  const connection = new ConnectionConfig(
    { web: webEndpoint },
    process.env.FLOW_SDK_DEBUG === "true",
  );
  const userAuth = ConnectionConfig.WithPersonalToken({
    Authorization: requireValue("FLOW_TOKEN"),
    AuthId: requireValue("FLOW_FIXTURE_ID"),
    ProjectId: requireValue("FLOW_PROJECT_ID"),
  });

  await expectTransportError("unauthenticated role listing", 16, () =>
    ListRoles(connection, listRolesRequest()),
  );

  const permissionsResponse = await ListPermissions(
    connection,
    listPermissionsRequest(),
    userAuth,
  );
  requireSuccess(permissionsResponse, "project permission listing");
  const permissions = new Map(
    permissionsResponse
      .getPermissionsList()
      .map((permission) => [permission.getKey(), permission.getId()]),
  );
  const projectReadID = permissions.get(projectReadPermission);
  const projectRolesReadID = permissions.get(projectRolesReadPermission);
  if (!projectReadID || !projectRolesReadID) {
    throw new Error("project permission listing omitted required role permissions");
  }

  const builtInResponse = await ListRoles(
    connection,
    builtInRoleRequest(),
    userAuth,
  );
  requireSuccess(builtInResponse, "built-in role listing");
  const builtInRole = builtInResponse.getRolesList()[0];
  if (
    builtInResponse.getRolesList().length !== 1 ||
    builtInRole.getKey() !== "automation_client" ||
    builtInRole.getDefinitiontype() !==
      RoleDefinitionType.ROLE_DEFINITION_TYPE_BUILT_IN
  ) {
    throw new Error("built-in role listing returned unexpected data");
  }
  const builtInName = builtInRole.getName();
  const builtInDescription = builtInRole.getDescription();
  const builtInUpdate = await UpdateCustomRole(
    connection,
    updateRoleRequest(builtInRole.getId()),
    userAuth,
  );
  requireRejectedEnvelope(
    builtInUpdate,
    "built-in role update",
    400,
    roleChangeNotAllowedError,
  );
  const builtInReduction = await ReduceCustomRolePermissions(
    connection,
    reductionRequest(builtInRole.getId(), projectReadID, true),
    userAuth,
  );
  requireRejectedEnvelope(
    builtInReduction,
    "built-in role reduction",
    404,
    roleNotFoundError,
  );
  const builtInArchive = await ArchiveCustomRole(
    connection,
    archiveRoleRequest(builtInRole.getId()),
    userAuth,
  );
  requireRejectedEnvelope(
    builtInArchive,
    "built-in role archival",
    400,
    roleChangeNotAllowedError,
  );
  const unchangedBuiltInResponse = await GetRole(
    connection,
    getRoleRequest(builtInRole.getId()),
    userAuth,
  );
  requireSuccess(unchangedBuiltInResponse, "built-in role lookup after rejection");
  const unchangedBuiltInRole = unchangedBuiltInResponse.getRole();
  if (
    unchangedBuiltInRole?.getId() !== builtInRole.getId() ||
    unchangedBuiltInRole.getKey() !== "automation_client" ||
    unchangedBuiltInRole.getName() !== builtInName ||
    unchangedBuiltInRole.getDescription() !== builtInDescription ||
    unchangedBuiltInRole.getDefinitiontype() !==
      RoleDefinitionType.ROLE_DEFINITION_TYPE_BUILT_IN
  ) {
    throw new Error("built-in role changed after rejected mutations");
  }

  const createdResponse = await CreateCustomRole(
    connection,
    createRoleRequest([projectReadID, projectRolesReadID]),
    userAuth,
  );
  requireSuccess(createdResponse, "custom role creation");
  const roleID = createdResponse.getRole()?.getId();
  if (!roleID) {
    throw new Error("custom role creation returned no identifier");
  }
  assertRole(createdResponse.getRole(), roleID, [
    projectReadPermission,
    projectRolesReadPermission,
  ], initialRoleName, initialRoleDescription);

  const updatedResponse = await UpdateCustomRole(
    connection,
    updateRoleRequest(roleID),
    userAuth,
  );
  requireSuccess(updatedResponse, "custom role update");
  assertRole(updatedResponse.getRole(), roleID, [
    projectReadPermission,
    projectRolesReadPermission,
  ], updatedRoleName, updatedRoleDescription);

  const listedResponse = await ListRoles(
    connection,
    listRolesRequest(),
    userAuth,
  );
  requireSuccess(listedResponse, "custom role listing");
  if (
    listedResponse.getRolesList().length !== 1 ||
    listedResponse.getRolesList()[0].getId() !== roleID
  ) {
    throw new Error("custom role listing did not return the created role");
  }

  const roleResponse = await GetRole(
    connection,
    getRoleRequest(roleID),
    userAuth,
  );
  requireSuccess(roleResponse, "custom role lookup");
  assertRole(roleResponse.getRole(), roleID, [
    projectReadPermission,
    projectRolesReadPermission,
  ], updatedRoleName, updatedRoleDescription);

  const credentialResponse = await createProjectCredential(
    connection,
    roleID,
    userAuth,
  );
  requireSuccess(credentialResponse, "project key creation");
  const credential = credentialResponse.getData();
  if (
    !credential?.getId() ||
    !credential.getKey() ||
    credential.getRoledefinitionid() !== roleID
  ) {
    throw new Error("project key creation returned unexpected data");
  }

  const credentialList = await listProjectCredentials(connection, userAuth);
  requireSuccess(credentialList, "project key listing");
  if (
    !credentialList
      .getDataList()
      .some((item) => item.getId() === credential.getId())
  ) {
    throw new Error("project key listing omitted the created key");
  }

  const projectAuth = projectCredentialAuth(ConnectionConfig, credential.getKey());
  const keyPermissionsResponse = await ListPermissions(
    connection,
    listPermissionsRequest(),
    projectAuth,
  );
  requireSuccess(keyPermissionsResponse, "project-key permission listing");
  const keyPermissionKeys = keyPermissionsResponse
    .getPermissionsList()
    .map((permission) => permission.getKey());
  if (
    !keyPermissionKeys.includes(projectReadPermission) ||
    !keyPermissionKeys.includes(projectRolesReadPermission)
  ) {
    throw new Error("project-key permission listing omitted required permissions");
  }
  const keyRolesResponse = await ListRoles(
    connection,
    listRolesRequest(),
    projectAuth,
  );
  requireSuccess(keyRolesResponse, "project-key role listing");
  if (keyRolesResponse.getRolesList()[0]?.getId() !== roleID) {
    throw new Error("project-key role listing omitted its assigned custom role");
  }
  const keyRoleResponse = await GetRole(
    connection,
    getRoleRequest(roleID),
    projectAuth,
  );
  requireSuccess(keyRoleResponse, "project-key role lookup");
  assertRole(keyRoleResponse.getRole(), roleID, [
    projectReadPermission,
    projectRolesReadPermission,
  ], updatedRoleName, updatedRoleDescription);

  await expectTransportError("project-key role creation", 7, () =>
    CreateCustomRole(
      connection,
      createRoleRequest([projectReadID]),
      projectAuth,
    ),
  );
  await expectTransportError("project-key role update", 7, () =>
    UpdateCustomRole(connection, updateRoleRequest(roleID), projectAuth),
  );
  await expectTransportError("project-key role reduction", 7, () =>
    ReduceCustomRolePermissions(
      connection,
      reductionRequest(roleID, projectRolesReadID, true),
      projectAuth,
    ),
  );
  await expectTransportError("project-key role archival", 7, () =>
    ArchiveCustomRole(connection, archiveRoleRequest(roleID), projectAuth),
  );

  const previewResponse = await ReduceCustomRolePermissions(
    connection,
    reductionRequest(roleID, projectRolesReadID, true),
    userAuth,
  );
  requireSuccess(previewResponse, "role reduction preview");
  const preview = previewResponse.getPreview();
  const digest = preview?.getConfirmationdigest();
  const impact = preview
    ?.getImpactsList()
    .find((item) => item.getSubjectid() === credential.getId());
  if (
    digest?.length !== 64 ||
    !impact ||
    impact.getProjectid() !== requireValue("FLOW_PROJECT_ID") ||
    impact.getSubject() !== RoleSubject.ROLE_SUBJECT_PROJECT_TOKEN ||
    impact.getAssignmentstatus() !== "ACTIVE"
  ) {
    throw new Error("role reduction preview omitted the active project key impact");
  }
  assertRole(
    preview.getResultingrole(),
    roleID,
    [projectReadPermission],
    updatedRoleName,
    updatedRoleDescription,
  );

  const reducedResponse = await ReduceCustomRolePermissions(
    connection,
    reductionRequest(roleID, projectRolesReadID, false, digest),
    userAuth,
  );
  requireSuccess(reducedResponse, "role permission reduction");
  assertRole(
    reducedResponse.getRole(),
    roleID,
    [projectReadPermission],
    updatedRoleName,
    updatedRoleDescription,
  );

  await expectTransportError("reduced project-key permission listing", 7, () =>
    ListPermissions(connection, listPermissionsRequest(), projectAuth),
  );
  await expectTransportError("reduced project-key role listing", 7, () =>
    ListRoles(connection, listRolesRequest(), projectAuth),
  );
  await expectTransportError("reduced project-key role lookup", 7, () =>
    GetRole(connection, getRoleRequest(roleID), projectAuth),
  );

  const projectResponse = await getProject(connection, projectAuth);
  requireSuccess(projectResponse, "reduced project-key project lookup");
  if (projectResponse.getData()?.getId() !== requireValue("FLOW_PROJECT_ID")) {
    throw new Error("reduced project key did not retain project read access");
  }

  const assignedArchiveResponse = await ArchiveCustomRole(
    connection,
    archiveRoleRequest(roleID),
    userAuth,
  );
  requireRejectedEnvelope(
    assignedArchiveResponse,
    "assigned custom role archival",
    400,
    roleChangeNotAllowedError,
  );

  const revokeResponse = await revokeProjectCredential(
    connection,
    credential.getId(),
    userAuth,
  );
  requireSuccess(revokeResponse, "project key revocation");
  if (revokeResponse.getId() !== credential.getId()) {
    throw new Error("project key revocation returned an unexpected identifier");
  }
  await expectTransportError("revoked project-key project lookup", 16, () =>
    getProject(connection, projectAuth),
  );

  const archiveResponse = await ArchiveCustomRole(
    connection,
    archiveRoleRequest(roleID),
    userAuth,
  );
  requireSuccess(archiveResponse, "custom role archival");
  if (
    archiveResponse.getRoledefinitionid() !== roleID ||
    !archiveResponse.getCorrelationid()
  ) {
    throw new Error("custom role archival returned unexpected data");
  }

  const archivedListResponse = await ListRoles(
    connection,
    listRolesRequest(),
    userAuth,
  );
  requireSuccess(archivedListResponse, "archived role listing");
  if (archivedListResponse.getRolesList().length !== 0) {
    throw new Error("archived custom role remained visible in role listing");
  }

  console.log(
    "React SDK verified custom role lifecycle and project-key permission enforcement",
  );
}

main().then(
  () => process.exit(0),
  (error) => {
    console.error(error);
    process.exit(1);
  },
);
