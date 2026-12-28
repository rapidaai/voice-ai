require("../../react-environment");

const {
  ConnectionConfig,
  DeleteUserFromOrganization,
  DeleteUserFromOrganizationRequest,
  GetAllUser,
  InviteUserToOrganization,
  InviteUserToOrganizationRequest,
  ProjectRoleAssignment,
  UpdateOrganizationRequest,
  UpdateUserOrganizationRole,
  UpdateUserOrganizationRoleRequest,
  WithAuthContext,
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

function requireEnvelopeFailure(response, action, wantedCode, wantedErrorCode) {
  if (response?.getSuccess() || response.getCode() !== wantedCode) {
    const message = response?.getError()?.getHumanmessage() || "unknown error";
    throw new Error(`${action} returned code ${response?.getCode()}: ${message}`);
  }
  if (response.getError()?.getErrorcode() !== String(wantedErrorCode)) {
    throw new Error(
      `${action} returned error code ${response.getError()?.getErrorcode()}, expected ${wantedErrorCode}`,
    );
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

function roleKeys(user) {
  return user.getOrganizationrolesList().map((role) => role.getKey());
}

function listedMember(response, email) {
  return response.getDataList().find((user) => user.getEmail() === email);
}

async function main() {
  const organizationId = requireValue("FLOW_FIXTURE_ID");
  const projectId = requireValue("FLOW_PROJECT_ID");
  const memberEmail = requireValue("FLOW_MEMBER_EMAIL");
  const otherUserId = requireValue("FLOW_OTHER_USER_ID");
  const auth = ConnectionConfig.WithPersonalToken({
    Authorization: requireValue("FLOW_TOKEN"),
    AuthId: requireValue("FLOW_FIXTURE_ID"),
    ProjectId: requireValue("FLOW_PROJECT_ID"),
  });
  const restrictedAuth = ConnectionConfig.WithPersonalToken({
    Authorization: requireValue("FLOW_RESTRICTED_TOKEN"),
    AuthId: requireValue("FLOW_RESTRICTED_USER_ID"),
    ProjectId: requireValue("FLOW_PROJECT_ID"),
  });
  const connection = new ConnectionConfig(
    { web: webEndpoint },
    process.env.FLOW_SDK_DEBUG === "true",
  );

  const inviteRequest = new InviteUserToOrganizationRequest();
  inviteRequest.setEmail(memberEmail);
  const projectRole = new ProjectRoleAssignment();
  projectRole.setProjectid(projectId);
  projectRole.addRoledefinitionids("112");
  inviteRequest.addProjectroles(projectRole);
  inviteRequest.addOrganizationroledefinitionids("108");
  await expectTransportError("restricted member invitation", 7, () =>
    InviteUserToOrganization(connection, inviteRequest, restrictedAuth),
  );
  await expectTransportError("restricted member listing", 7, () =>
    call((callback) =>
      GetAllUser(connection, 1, 50, [], callback, restrictedAuth),
    ),
  );
  const organizationRequest = new UpdateOrganizationRequest();
  organizationRequest.setOrganizationid(organizationId);
  organizationRequest.setOrganizationname("Permission check");
  await expectTransportError("restricted organization update", 7, () =>
    call((callback) =>
      connection.organizationClient.updateOrganization(
        organizationRequest,
        WithAuthContext(restrictedAuth),
        callback,
      ),
    ),
  );
  const invite = await InviteUserToOrganization(connection, inviteRequest, auth);
  requireSuccess(invite, "invite member");
  const invited = invite.getData();
  if (!invited) {
    throw new Error("invite member returned no member");
  }
  const memberId = invited.getId();
  if (!memberId) {
    throw new Error("invite member returned no identifier");
  }
  if (invited.getEmail() !== memberEmail) {
    throw new Error("invite member returned an unexpected email");
  }
  if (invited.getStatus() !== "INVITED") {
    throw new Error(`invite member returned status ${invited.getStatus()}`);
  }
  if (roleKeys(invited).join(",") !== "organization_member") {
    throw new Error("invite member returned unexpected organization roles");
  }

  const invitedList = await call((callback) =>
    GetAllUser(connection, 1, 50, [{ key: "email", value: memberEmail }], callback, auth),
  );
  requireSuccess(invitedList, "list invited member");
  const listedInvite = listedMember(invitedList, memberEmail);
  if (!listedInvite) {
    throw new Error("invited member was not listed");
  }
  if (listedInvite.getId() !== memberId) {
    throw new Error("listed invited member returned an unexpected identifier");
  }
  if (listedInvite.getStatus() !== "INVITED") {
    throw new Error(`listed invited member returned status ${listedInvite.getStatus()}`);
  }
  if (roleKeys(listedInvite).join(",") !== "organization_member") {
    throw new Error("listed invited member returned unexpected organization roles");
  }

  const updateRequest = new UpdateUserOrganizationRoleRequest();
  updateRequest.setUserid(memberId);
  updateRequest.addRoledefinitionids("102");
  await expectTransportError("restricted member role update", 7, () =>
    UpdateUserOrganizationRole(connection, updateRequest, restrictedAuth),
  );
  const update = await UpdateUserOrganizationRole(connection, updateRequest, auth);
  requireSuccess(update, "update member role");

  const updatedList = await call((callback) =>
    GetAllUser(connection, 1, 50, [{ key: "email", value: memberEmail }], callback, auth),
  );
  requireSuccess(updatedList, "list updated member");
  const listedUpdate = listedMember(updatedList, memberEmail);
  if (!listedUpdate) {
    throw new Error("updated member was not listed");
  }
  if (roleKeys(listedUpdate).join(",") !== "organization_admin") {
    throw new Error("updated member returned unexpected organization roles");
  }

  const ownerUpdateRequest = new UpdateUserOrganizationRoleRequest();
  ownerUpdateRequest.setUserid(organizationId);
  ownerUpdateRequest.addRoledefinitionids("102");
  const ownerUpdate = await UpdateUserOrganizationRole(connection, ownerUpdateRequest, auth);
  requireEnvelopeFailure(ownerUpdate, "owner role update", 403, 1025007);

  const nonMemberRequest = new UpdateUserOrganizationRoleRequest();
  nonMemberRequest.setUserid(otherUserId);
  nonMemberRequest.addRoledefinitionids("102");
  const nonMemberUpdate = await UpdateUserOrganizationRole(connection, nonMemberRequest, auth);
  requireEnvelopeFailure(nonMemberUpdate, "non-member role update", 400, 1025006);

  const ownerDeleteRequest = new DeleteUserFromOrganizationRequest();
  ownerDeleteRequest.setUserid(organizationId);
  const ownerDelete = await DeleteUserFromOrganization(connection, ownerDeleteRequest, auth);
  requireEnvelopeFailure(ownerDelete, "owner delete", 403, 1023007);

  const deleteRequest = new DeleteUserFromOrganizationRequest();
  deleteRequest.setUserid(memberId);
  await expectTransportError("restricted member deletion", 7, () =>
    DeleteUserFromOrganization(connection, deleteRequest, restrictedAuth),
  );
  const deleted = await DeleteUserFromOrganization(connection, deleteRequest, auth);
  requireSuccess(deleted, "delete member");
  if (deleted.getId() !== memberId) {
    throw new Error("delete member returned an unexpected identifier");
  }

  const afterDelete = await call((callback) =>
    GetAllUser(connection, 1, 50, [{ key: "email", value: memberEmail }], callback, auth),
  );
  requireSuccess(afterDelete, "list after delete");
  if (listedMember(afterDelete, memberEmail)) {
    throw new Error("deleted member was still listed");
  }

  await expectTransportError("unauthenticated member list", 16, () =>
    call((callback) => GetAllUser(connection, 1, 25, [], callback)),
  );

  console.log("React SDK organization membership flow passed");
}

main().then(
  () => process.exit(0),
  (error) => {
    console.error(error);
    process.exit(1);
  },
);
