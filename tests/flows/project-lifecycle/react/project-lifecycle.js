require("../../react-environment");

const {
  AddUserToProjects,
  AddUserToProjectsRequest,
  ConnectionConfig,
  CreateProject,
  DeleteProject,
  DeleteUserFromProject,
  DeleteUserFromProjectRequest,
  GetAllProject,
  GetProject,
  ProjectRoleAssignment,
  UpdateProject,
} = require("@rapidaai/react");

const webEndpoint = process.env.WEB_API_REACT_ENDPOINT || "http://web-api:9001";

function requireValue(name) {
  const value = process.env[name];
  if (!value) {
    throw new Error(`${name} is required`);
  }
  return value;
}

function call(invoke) {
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

function requireSuccess(response, action) {
  if (!response?.getSuccess() || response.getCode() !== 200) {
    const message = response?.getError()?.getHumanmessage() || "unknown error";
    throw new Error(
      `${action} failed with code ${response?.getCode()}: ${message}`,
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
  if (!observedError) throw new Error(`${action} unexpectedly succeeded`);
  if (observedError.code !== wantedCode) {
    throw new Error(
      `${action} returned ${observedError.code}: ${observedError.message}`,
      { cause: observedError },
    );
  }
}

function assertProject(project, projectID, name, description) {
  if (
    !project ||
    project.getId() !== projectID ||
    project.getName() !== name ||
    project.getDescription() !== description ||
    project.getStatus() !== "ACTIVE"
  ) {
    throw new Error("project lookup returned unexpected data");
  }
}

async function getProject(connection, projectID, auth, action) {
  const response = await call((callback) =>
    GetProject(connection, projectID, callback, auth),
  );
  requireSuccess(response, action);
  return response.getData();
}

async function listProjects(connection, auth) {
  const response = await call((callback) =>
    GetAllProject(connection, 1, 100, [], callback, auth),
  );
  requireSuccess(response, "project listing");
  return response.getDataList();
}

async function main() {
  const connection = new ConnectionConfig(
    { web: webEndpoint },
    process.env.FLOW_SDK_DEBUG === "true",
  );
  const organizationAuth = {
    authorization: requireValue("FLOW_TOKEN"),
    "x-auth-id": requireValue("FLOW_OWNER_ID"),
  };
  const auth = { ...organizationAuth };
  const memberOrganizationAuth = {
    authorization: requireValue("FLOW_MEMBER_TOKEN"),
    "x-auth-id": requireValue("FLOW_MEMBER_ID"),
  };
  const projectName = requireValue("FLOW_PROJECT");
  const initialDescription = "Created by the CI React project lifecycle flow";

  await expectTransportError("member project creation", 7, () =>
    call((callback) =>
      CreateProject(
        connection,
        `${projectName} denied`,
        initialDescription,
        memberOrganizationAuth,
        callback,
      ),
    ),
  );

  const createResponse = await call((callback) =>
    CreateProject(
      connection,
      projectName,
      initialDescription,
      auth,
      callback,
    ),
  );
  requireSuccess(createResponse, "project creation");
  const projectID = createResponse.getData()?.getId();
  if (!projectID) {
    throw new Error("project creation returned no identifier");
  }
  auth["x-project-id"] = projectID;
  assertProject(
    createResponse.getData(),
    projectID,
    projectName,
    initialDescription,
  );

  const memberVisibleProjects = await listProjects(
    connection,
    memberOrganizationAuth,
  );
  if (!memberVisibleProjects.some((project) => project.getId() === projectID)) {
    throw new Error("organization member project listing omitted the created project");
  }

  const createdProject = await getProject(
    connection,
    projectID,
    auth,
    "created project lookup",
  );
  assertProject(createdProject, projectID, projectName, initialDescription);

  const updatedName = requireValue("FLOW_UPDATED_PROJECT");
  const updatedDescription = "Updated by the CI React project lifecycle flow";
  const updateResponse = await call((callback) =>
    UpdateProject(
      connection,
      projectID,
      callback,
      auth,
      updatedName,
      updatedDescription,
    ),
  );
  requireSuccess(updateResponse, "project update");

  const updatedProject = await getProject(
    connection,
    projectID,
    auth,
    "updated project lookup",
  );
  assertProject(updatedProject, projectID, updatedName, updatedDescription);

  const projects = await listProjects(connection, auth);
  const listedProject = projects.find((project) => project.getId() === projectID);
  assertProject(listedProject, projectID, updatedName, updatedDescription);

  const assignment = new ProjectRoleAssignment();
  assignment.setProjectid(projectID);
  assignment.setRoledefinitionidsList(["110"]);
  const addUserRequest = new AddUserToProjectsRequest();
  addUserRequest.setUserid(requireValue("FLOW_MEMBER_ID"));
  addUserRequest.addProjectroles(assignment);
  const memberProjectAuth = {
    ...memberOrganizationAuth,
    "x-project-id": projectID,
  };
  const addUserResponse = await AddUserToProjects(
    connection,
    addUserRequest,
    auth,
  );
  requireSuccess(addUserResponse, "add user to project");
  if (!addUserResponse.getDataList().some((project) => project.getId() === projectID)) {
    throw new Error("add user response did not include the project");
  }
  await expectTransportError("member project assignment", 7, () =>
    AddUserToProjects(connection, addUserRequest, memberProjectAuth),
  );

  const projectWithMember = await getProject(
    connection,
    projectID,
    auth,
    "project membership lookup",
  );
  assertProject(projectWithMember, projectID, updatedName, updatedDescription);
  const members = projectWithMember.getMembersList();
  const owner = members.find(
    (member) => member.getId() === requireValue("FLOW_OWNER_ID"),
  );
  const addedMember = members.find(
    (member) => member.getId() === requireValue("FLOW_MEMBER_ID"),
  );
  if (
    members.length !== 2 ||
    !owner ||
    !addedMember ||
    addedMember.getEmail() !== requireValue("FLOW_MEMBER_EMAIL")
  ) {
    throw new Error("project membership lookup returned unexpected users");
  }

  await expectTransportError("member project update", 7, () =>
    call((callback) =>
      UpdateProject(
        connection,
        projectID,
        callback,
        memberProjectAuth,
        `${updatedName} denied`,
        updatedDescription,
      ),
    ),
  );
  await expectTransportError("member project archival", 7, () =>
    call((callback) =>
      DeleteProject(connection, projectID, callback, memberProjectAuth),
    ),
  );

  const deleteMemberRequest = new DeleteUserFromProjectRequest();
  deleteMemberRequest.setUserid(requireValue("FLOW_MEMBER_ID"));
  deleteMemberRequest.setProjectid(projectID);
  await expectTransportError("member project member removal", 7, () =>
    DeleteUserFromProject(connection, deleteMemberRequest, memberProjectAuth),
  );
  const deleteMemberResponse = await DeleteUserFromProject(
    connection,
    deleteMemberRequest,
    auth,
  );
  requireSuccess(deleteMemberResponse, "remove user from project");
  if (deleteMemberResponse.getId() !== requireValue("FLOW_MEMBER_ID")) {
    throw new Error("remove user from project returned an unexpected user");
  }

  const projectWithoutMember = await getProject(
    connection,
    projectID,
    auth,
    "project lookup after member removal",
  );
  const remainingMembers = projectWithoutMember.getMembersList();
  if (
    remainingMembers.length !== 1 ||
    remainingMembers[0].getId() !== requireValue("FLOW_OWNER_ID")
  ) {
    throw new Error("removed user remained visible in the project");
  }

  const archiveResponse = await call((callback) =>
    DeleteProject(connection, projectID, callback, auth),
  );
  requireSuccess(archiveResponse, "project archival");
  if (archiveResponse.getId() !== "0") {
    throw new Error("project archival response ID contract changed");
  }
  const projectsAfterArchive = await listProjects(connection, organizationAuth);
  if (projectsAfterArchive.some((project) => project.getId() === projectID)) {
    throw new Error("archived project remained visible in project listing");
  }

  console.log("React SDK project lifecycle, membership, and archival flow passed");
}

main().then(
  () => process.exit(0),
  (error) => {
    console.error(error);
    process.exit(1);
  },
);
