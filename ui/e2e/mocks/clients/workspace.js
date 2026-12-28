const {
  fulfillGrpcWeb,
  protobufBoolean,
  protobufBytes,
} = require('../grpc-web');
const { Timestamp } = require('google-protobuf/google/protobuf/timestamp_pb');
const previousWindow = global.window;
const previousSelf = global.self;
global.window = global;
global.self = global;
const {
  CreateOrganizationRequest,
  CreateOrganizationResponse,
  GetOrganizationResponse,
  ListOrganizationsRequest,
  ListOrganizationsResponse,
  ListOrganizationAuditEventsRequest,
  ListOrganizationAuditEventsResponse,
  Organization,
  OrganizationSummary,
  OrganizationAuditEvent,
  Paginated,
  UpdateOrganizationRequest,
  UpdateOrganizationResponse,
} = require('@rapidaai/react');
if (previousWindow === undefined) delete global.window;
else global.window = previousWindow;
if (previousSelf === undefined) delete global.self;
else global.self = previousSelf;

const WORKSPACE_LIST_PATHS = [
  '**/web_api.AuthenticationService/GetAllUser',
  '**/web_api.ProjectService/GetAllProject',
];
const ORGANIZATION_PATH = '**/web_api.OrganizationService/GetOrganization';
const WORKSPACE_CREATION_PATHS = Object.freeze({
  organization: '/web_api.OrganizationService/CreateOrganization',
  project: '/web_api.ProjectService/CreateProject',
});
const EMPTY_WORKSPACE_LIST_RESPONSE = Buffer.concat([
  protobufBoolean(2, true),
  protobufBytes(5, Buffer.alloc(0)),
]);
const WORKSPACE_CREATION_RESPONSE = protobufBoolean(2, true);

async function mockWorkspaceCreation(page, resource, onCreate) {
  const path = WORKSPACE_CREATION_PATHS[resource];
  if (!path) throw new Error(`Unknown workspace resource: ${resource}`);
  await page.route(`**${path}`, route => {
    if (route.request().method() !== 'POST') return route.fallback();
    onCreate?.();
    return fulfillGrpcWeb(route, WORKSPACE_CREATION_RESPONSE);
  });
}

async function installWorkspaceClientMock(page) {
  for (const path of WORKSPACE_LIST_PATHS) {
    await page.route(path, route => {
      if (route.request().method() !== 'POST') return route.fallback();
      return fulfillGrpcWeb(route, EMPTY_WORKSPACE_LIST_RESPONSE);
    });
  }
  const organizations = new Map();
  await page.route('**/web_api.OrganizationService/*', async route => {
    const http = route.request();
    if (http.method() !== 'POST') return route.fallback();
    if (http.headers()['x-project-id'] !== undefined) {
      throw new Error('Organization requests must omit the project header');
    }
    const operation = http.url().split('/').pop();
    const body = http.postDataBuffer();
    if (!body || body.length < 5 || body[0] !== 0)
      throw new Error('Missing organization gRPC data frame');
    const bytes = body.subarray(5, 5 + body.readUInt32BE(1));
    const memberships = await page.evaluate(
      () =>
        JSON.parse(localStorage.getItem('rpd::__user') || '{}').state
          ?.authentication?.organizationsList || [],
    );
    for (const membership of memberships) {
      if (!organizations.has(membership.id)) {
        const item = new Organization();
        item.setId(membership.id);
        item.setName(membership.name);
        item.setSize('agency');
        item.setIndustry('Software');
        item.setContact(
          membership.id === '202'
            ? 'e2e@example.test'
            : 'northwind@example.test',
        );
        item.setContactname(
          membership.id === '202' ? 'E2E User' : 'Northwind Contact',
        );
        item.setContactphone('');
        organizations.set(membership.id, item);
      }
    }
    if (operation === 'CreateOrganization') {
      if (http.headers()['x-organization-id'] !== undefined)
        throw new Error('Creation must use user identity only');
      const request = CreateOrganizationRequest.deserializeBinary(bytes);
      const item = new Organization();
      item.setId(
        String(Math.max(202, ...Array.from(organizations.keys(), Number)) + 1),
      );
      item.setName(request.getOrganizationname());
      item.setSize(request.getOrganizationsize());
      item.setIndustry(request.getOrganizationindustry());
      organizations.set(item.getId(), item);
      const response = new CreateOrganizationResponse();
      response.setCode(200);
      response.setSuccess(true);
      response.setData(item);
      return fulfillGrpcWeb(route, Buffer.from(response.serializeBinary()));
    }
    if (operation === 'ListOrganizations') {
      const request = ListOrganizationsRequest.deserializeBinary(bytes);
      const name =
        request
          .getCriteriasList()
          .find(item => item.getKey() === 'name')
          ?.getValue()
          .toLowerCase() || '';
      const matching = memberships
        .map(item => organizations.get(item.id))
        .filter(item => item.getName().toLowerCase().includes(name));
      const pageNumber = request.getPaginate()?.getPage() || 1;
      const pageSize = request.getPaginate()?.getPagesize() || 10;
      const response = new ListOrganizationsResponse();
      response.setCode(200);
      response.setSuccess(true);
      response.setDataList(
        matching
          .slice((pageNumber - 1) * pageSize, pageNumber * pageSize)
          .map(item => {
            const summary = new OrganizationSummary();
            summary.setId(item.getId());
            summary.setName(item.getName());
            summary.setSize(item.getSize());
            summary.setIndustry(item.getIndustry());
            return summary;
          }),
      );
      const paginated = new Paginated();
      paginated.setCurrentpage(pageNumber);
      paginated.setTotalitem(matching.length);
      response.setPaginated(paginated);
      return fulfillGrpcWeb(route, Buffer.from(response.serializeBinary()));
    }
    const organizationId = http.headers()['x-organization-id'];
    const organization = organizations.get(organizationId);
    if (!organization || !memberships.some(item => item.id === organizationId))
      throw new Error(
        'Organization request targeted an unavailable membership',
      );
    if (operation === 'GetOrganization') {
      const response = new GetOrganizationResponse();
      response.setCode(200);
      response.setSuccess(true);
      response.setData(organization);
      return fulfillGrpcWeb(route, Buffer.from(response.serializeBinary()));
    }
    if (operation === 'UpdateOrganization') {
      const request = UpdateOrganizationRequest.deserializeBinary(bytes);
      if (request.getOrganizationid() !== organizationId)
        throw new Error(
          'Organization update ID does not match its target header',
        );
      if (request.hasOrganizationname())
        organization.setName(request.getOrganizationname());
      if (request.hasOrganizationsize())
        organization.setSize(request.getOrganizationsize());
      if (request.hasOrganizationindustry())
        organization.setIndustry(request.getOrganizationindustry());
      if (request.hasOrganizationcontact())
        organization.setContact(request.getOrganizationcontact());
      if (request.hasOrganizationcontactname())
        organization.setContactname(request.getOrganizationcontactname());
      if (request.hasOrganizationcontactphone())
        organization.setContactphone(request.getOrganizationcontactphone());
      const response = new UpdateOrganizationResponse();
      response.setCode(200);
      response.setSuccess(true);
      return fulfillGrpcWeb(route, Buffer.from(response.serializeBinary()));
    }
    if (operation === 'ListOrganizationAuditEvents') {
      const request =
        ListOrganizationAuditEventsRequest.deserializeBinary(bytes);
      const pageNumber = request.getPaginate()?.getPage() || 1;
      const pageSize = request.getPaginate()?.getPagesize() || 10;
      const events = [
        [
          'organization.updated',
          'ORGANIZATION',
          'SUCCEEDED',
          'Organization profile updated.',
        ],
        [
          'organization.member.invited',
          'ACCESS',
          'SUCCEEDED',
          'Member invited.',
        ],
        [
          'organization.role.assigned',
          'ACCESS',
          'SUCCEEDED',
          'Organization role assigned.',
        ],
        [
          'organization.update.failed',
          'ORGANIZATION',
          'FAILED',
          'Organization update failed. No settings were changed.',
        ],
        ['project.created', 'PROJECT', 'SUCCEEDED', 'Project created.'],
        [
          'organization.contact.updated',
          'ORGANIZATION',
          'SUCCEEDED',
          'Organization contact updated.',
        ],
      ].map(([action, category, outcome, summary], index) => {
        const event = new OrganizationAuditEvent();
        event.setId(String(1006 - index));
        const created = new Timestamp();
        created.setSeconds(1797673320 - index * 3600);
        event.setCreateddate(created);
        event.setActortype(index === 5 ? 'system' : 'user');
        event.setActorid(index === 5 ? '0' : '101');
        if (index < 2) {
          event.setActorname('E2E User');
          event.setActoremail('user@example.test');
        }
        event.setAction(action);
        event.setCategory(category);
        event.setOutcome(outcome);
        event.setSummary(summary);
        return event;
      });
      const response = new ListOrganizationAuditEventsResponse();
      response.setCode(200);
      response.setSuccess(true);
      response.setDataList(
        events.slice((pageNumber - 1) * pageSize, pageNumber * pageSize),
      );
      const paginated = new Paginated();
      paginated.setCurrentpage(pageNumber);
      paginated.setTotalitem(events.length);
      response.setPaginated(paginated);
      return fulfillGrpcWeb(route, Buffer.from(response.serializeBinary()));
    }
    return route.fallback();
  });
}

module.exports = {
  ORGANIZATION_PATH,
  WORKSPACE_CREATION_PATHS,
  WORKSPACE_LIST_PATHS,
  installWorkspaceClientMock,
  mockWorkspaceCreation,
};
