# Web API permission map

This document maps the public Web API surface to its active authorization policy. It covers the
gRPC and REST services registered in `router/web.go` and identifies downstream service constraints
where Web proxies a request.

## Current status

The command-owned Web policy is evaluated after authentication for every registered route. Tables
below describe its active permission requirements. A route explicitly marked disabled rejects the
request before handler work. Handlers retain tenant ownership, target-role ceilings, validation,
and transaction checks after policy admission. Proxied requests may also face a stricter downstream
service policy, which is stated separately.

Console and API access use the same operation permission:

- a `USER` role authorizes a user session, including requests made by the console;
- a `PROJECT_TOKEN` role authorizes project-token API requests;
- UI visibility is presentation only and never replaces the backend permission check;
- Organization permissions are user-only in Version 1.

`Service/Method` below is the canonical gRPC operation name. A `+` means every listed condition is
required. `scope-selected` means the request or target role determines whether the Organization or
Project permission applies.

## Authentication and user self-service

These operations establish authentication or affect only the authenticated user's own account.
They are outside the role-permission catalog and retain their dedicated authentication checks.

| API | Authorization boundary |
| --- | --- |
| `AuthenticationService/Authenticate`, `RegisterUser`, `Linkedin`, `Google`, `Github` | Public authentication flow |
| `AuthenticationService/ForgotPassword`, `CreatePassword` | Dedicated one-time-token flow |
| `AuthenticationService/VerifyToken` | Internal Service credential resolution |
| `AuthenticationService/Authorize` | Existing authenticated-context validation |
| `AuthenticationService/GetUser`, `UpdateUser`, `ChangePassword` | Authenticated user acting on self |
| `NotificationService/GetNotificationSettting`, `UpdateNotificationSetting` | Authenticated user acting on self |
| `OrganizationService/CreateOrganization` | Authenticated user creating an organization, with or without an existing organization context |
| `OrganizationService/ListOrganizations` | Authenticated user listing their current organization memberships |

`AuthenticationService/GetAllUser` is not self-service and requires
`organization.members.read`.

## Organization and membership APIs

| API | Required permission |
| --- | --- |
| `OrganizationService/GetOrganization` | `organization.read` |
| `OrganizationService/UpdateOrganization` | `organization.update` |
| `OrganizationService/ListOrganizationAuditEvents` | `organization.audit.read`; actor names and emails additionally require `organization.members.read` and a current membership |
| `AuthenticationService/GetAllUser` | `organization.members.read` |
| `OrganizationService/InviteUserToOrganization` | `organization.members.invite` + access-management and target-role permission ceilings for every requested Organization or Project role |
| `OrganizationService/UpdateUserOrganizationRole` | `organization.access.manage` + every permission in the target role |
| `OrganizationService/DeleteUserFromOrganization` | `organization.members.remove` + the applicable protected-role and removal ceilings |
| `ProjectService/GetAllProject` | `organization.projects.read` |
| `ProjectService/CreateProject` | `organization.projects.create` |

No registered Web API currently maps to `organization.delete`,
`organization.ownership.manage`, `organization.security.read`,
`organization.security.manage`, `organization.sessions.revoke`, or
`organization.projects.archive`.

## Project and access APIs

| API | Required permission |
| --- | --- |
| `ProjectService/GetProject` | `project.read` |
| `ProjectService/UpdateProject` | `project.update` |
| `ProjectService/ArchiveProject` | `project.archive` |
| `ProjectService/AddUserToProjects` | `organization.access.manage` + every permission in each target role |
| `ProjectService/DeleteUserFromProject` | `project.access.manage` + the applicable protected-role and removal ceilings |
| `ProjectService/CreateProjectCredential` | `organization.access.manage` or `project.access.manage` |
| `ProjectService/GetAllProjectCredential` | `organization.access.manage` or `project.access.manage` |
| `ProjectService/RevokeProjectCredential` | `organization.project_access_tokens.revoke` or `project.access_tokens.revoke` |

Every new project credential must select one active Project-scoped `PROJECT_TOKEN` role. The
credential stores that immutable role ID, while migration `000016` assigns the built-in
`project_token_full_access` compatibility role to credentials that existed before the migration.
The server never uses that compatibility role as a default for a new credential. An active
credential reference prevents archival of its custom role; archived credential references do not.
Creating or listing Project credentials requires a selected Project and either broad access-management
permission shown above. Create responses retain the new plaintext key, and list responses retain the
plaintext key for every matching active credential. List responses also include the assigned role ID
and current role name, and new consumers use explicit pagination and name-or-role search.

The current `ProjectService` has no rotate or reduce-access RPC. Revoke accepts either
`organization.project_access_tokens.revoke` or `project.access_tokens.revoke`; handler checks bind
the credential and selected Project to the admitted tenant.

## Role catalog APIs

| API | Required permission |
| --- | --- |
| `AccessManagementService/ListPermissions`, `ListRoles`, `GetRole` | `organization.roles.read` for Organization scope; `project.roles.read` for Project scope |
| `AccessManagementService/CreateCustomRole` | `organization.roles.create` + the creation ceiling defined by RFC 0026 |
| `AccessManagementService/UpdateCustomRole`, `ReduceCustomRolePermissions` | `organization.roles.update` in the definition's owning Organization |
| `AccessManagementService/ArchiveCustomRole` | `organization.roles.archive` in the definition's owning Organization |

Reusable Project role definitions remain Organization-owned. `project.roles.read` permits reading
eligible definitions in a concrete Project but does not permit changing them.

## Provider credential and connector APIs

All currently registered vault operations resolve a Project context.

| API | Required permission |
| --- | --- |
| `VaultService/CreateProviderCredential` | `organization.provider_credentials.create` or `project.provider_credentials.create` for a User in the selected Project |
| `VaultService/GetAllOrganizationCredential` | `organization.provider_credentials.read_metadata` or `project.provider_credentials.read_metadata` |
| `VaultService/DeleteCredential` | Disabled |
| `ConnectService/GeneralConnect` and OAuth connector callbacks under `/v1/connect-*` | Disabled |
| `ConnectService/GetConnectorFiles` | `project.provider_credentials.use` |

`VaultService/GetCredential` returns a credential value through either the shared internal-service
trust boundary or the privileged credential-use boundary. Project-bound delegated User and runtime
Project subjects and tenant-bound direct internal Services are admitted without changing their
permission snapshots. User subjects and management Project credentials with
`project.provider_credentials.use` are also admitted. Other public credentials remain denied.
`VaultService/GetOauth2Credential` remains disabled because its refresh and persistence contract
is not covered by this exception.

No registered Web API currently owns Organization-scoped provider credential storage or Project
credential update and rotate operations.

## Project resources

The current catalog treats assistants, endpoints, knowledge bases, tools, configurations, tags,
and provider-model selections as Project resources.

| Required permission | APIs |
| --- | --- |
| `project.resources.read` | `AssistantService/GetAssistant`, `GetAllAssistant`, `GetAllAssistantProvider`, `GetAssistantConfiguration`, `GetAllAssistantConfiguration`, `GetAssistantTool`, `GetAllAssistantTool`, `GetAssistantKnowledge`, `GetAllAssistantKnowledge` |
| `project.resources.create` | `AssistantService/CreateAssistant`, `CreateAssistantProvider`, `CreateAssistantTag`, `CreateAssistantConfiguration`, `CreateAssistantTool`, `CreateAssistantKnowledge` |
| `project.resources.update` | `AssistantService/UpdateAssistantVersion`, `UpdateAssistantDetail`, `UpdateAssistantConfiguration`, `UpdateAssistantTool`, `UpdateAssistantKnowledge` |
| `project.resources.delete` | `AssistantService/DeleteAssistant`, `DeleteAssistantConfiguration`, `DeleteAssistantTool`, `DeleteAssistantKnowledge` |
| `project.resources.read` | `EndpointService/GetEndpoint`, `GetAllEndpoint`, `GetAllEndpointProviderModel` |
| `project.resources.create` | `EndpointService/CreateEndpoint` |
| `project.resources.update` | `EndpointService/UpdateEndpointVersion`, `CreateEndpointProviderModel`, `CreateEndpointCacheConfiguration`, `CreateEndpointRetryConfiguration`, `CreateEndpointTag`, `UpdateEndpointDetail` |
| `project.resources.read` | `KnowledgeService/GetKnowledge`, `GetAllKnowledge`, `GetAllKnowledgeDocument`, `GetAllKnowledgeDocumentSegment` |
| `project.resources.create` | `KnowledgeService/CreateKnowledge`, `CreateKnowledgeTag`, `CreateKnowledgeDocument` |
| `project.resources.update` | `KnowledgeService/UpdateKnowledgeDetail`, `UpdateKnowledgeDocumentSegment`, `DocumentService/IndexKnowledgeDocument` |
| `project.resources.delete` | `KnowledgeService/DeleteKnowledgeDocumentSegment` |

The generic resource permissions do not distinguish assistants, endpoints, knowledge bases, tools,
or their child objects. That breadth is part of the current catalog and must be treated as one
authority boundary during enforcement.

Web admits `EndpointService/ForkEndpoint` with `project.resources.create`, but Endpoint currently
disables the route because its handler is not implemented. A caller therefore cannot complete a
fork operation.

## Deployments and runtime

| API | Required permission |
| --- | --- |
| Every `AssistantDeploymentService/Get*` and `GetAll*` RPC | `project.deployments.read` |
| Every `AssistantDeploymentService/Create*` and `Disable*` RPC | `project.deployments.manage` |
| `Deployment/Invoke` at Web admission | `project.runtime.invoke` |
| `Deployment/Invoke` at Endpoint execution | `project.runtime.invoke`, `project.provider_credentials.use` |

Web admits the external `Deployment/Invoke` request with `project.runtime.invoke`. Endpoint then
admits only a User or Project Principal delegated through the shared internal-service trust
boundary with both runtime permissions. Direct Service and Organization Principals are denied.

`Deployment/Probe` and `Deployment/Update` are disabled because they are unimplemented.

## Billing APIs

Billing RPCs require a user actor and a selected organization. The backend resolves the
organization from authenticated context; requests cannot choose another organization's
customer, subscription, or invoices.

| RPC | Permission |
| --- | --- |
| `BillingService/GetAllPlans`, `GetAllAddons`, `GetSubscription`, `GetBillingOverview`, `ListInvoices` | `organization.billing.read` |
| `BillingService/CreateCheckoutSession`, `CreateBillingManagementSession` | `organization.billing.manage` |

The current increment reads local billing projections. Apply the approved billing schema
before deploying these models. Billing contact name, email and phone come from Organization
and are edited through `UpdateOrganization`; address, tax IDs and masked payment methods
remain provider snapshots. No contact copy is edited through billing.

`ListInvoices` accepts `Criteria` for number/planName (`contains`), status (`=`), and
issuedAt (`>=`, `<`). Dates use UTC with an exclusive upper bound. Pagination defaults to
page 1 and 10 items; page size cannot exceed 100. Issued invoices sort by issue date and
local ID descending. Currency totals stay separate and unknown tax remains absent.

Hosted payment operations validate requests and return `BILLING_DISABLED` (412, code 12608)
without creating operations, customers or session URLs. `supportedActions` is empty until
provider integration is implemented and activated. The add-on catalog is empty under the
deferred activation contract. Subscription and invoice reads remain local during provider
outages; an eligible upcoming invoice is `UNAVAILABLE` while provider preview is disabled.

### Provider binding and webhook receipts

Migrations `000021` and `000022` own billing state and the Launch catalog. They must precede
provider use. Application startup performs no billing initialization or catalog scans.
Migration `000022` seeds catalog data only; it does not backfill subscriptions or store
previous-plan snapshots. New organizations receive Launch in their creation transaction.

The `billing` section is optional. Its presence configures billing; omitting it or setting
`billing: null` disables provider activity and requires no payment credentials. A deployment
selects its provider through the existing Web API YAML configuration:

```yaml
billing:
  provider: stripe
  stripe:
    secret_key: <restricted Stripe key>
    webhook_secret: <endpoint signing secret>
    api_version: "2025-10-29.clover"
    livemode: false
```

Razorpay configuration uses its API key pair and a separate webhook signing secret:

```yaml
billing:
  provider: razorpay
  razorpay:
    key_id: <Razorpay key ID>
    key_secret: <Razorpay key secret>
    webhook_secret: <endpoint signing secret>
    livemode: false
```

These fields follow Razorpay's [API authentication](https://razorpay.com/docs/api/authentication)
and [webhook verification](https://razorpay.com/docs/webhooks/validate-test) requirements.
Test and live accounts use the same API URL with different keys. Credentials are excluded
from configuration JSON. This defines Razorpay configuration only; its payment and webhook
adapter is not implemented yet.

The configuration loader uses the shared decoder and struct validation. The billing controller
rejects unsupported adapters and empty webhook signing secrets. Configure the API version to
match the pinned Stripe SDK and set the mode to match the account. The restricted key needs
read access to the current account and balance for request-time identity verification.
Configuration secrets are never persisted or logged. Controller construction performs no I/O.

After authenticating a supported webhook, the controller reads the binding and verifies the
provider account and mode. A missing binding is inserted atomically. The controller compares
the stored or conflict-winning row before recording the event. Merchant, mode and deployment
`env` remain immutable database provenance. Writes use the existing positive `service_id` as
the service actor. Hosted checkout and management sessions still return `BILLING_DISABLED`
until those operations are implemented.

The router always registers `POST /v1/billing/:provider/webhook/`. The controller rejects an
unsupported provider or one that differs from backend configuration with 400, before signature
verification or persistence. The Stripe URL remains `/v1/billing/stripe/webhook/`. Public route
admission does not enable another gateway. The controller authenticates the raw request with the endpoint signature. It
reads the raw body through Gin with a 1 MiB limit. The shared Gin HTTP server limits complete
request reads to 10 seconds and owns body cleanup. The controller checks signature age, mode
and API version, and rejects Connect or
delegated-context events. Recognized billing events commit their identity as `PENDING` before
204; duplicate event IDs leave the original receipt and processing state unchanged. Valid
events outside the billing event set return 204 without a record. Invalid requests return
400; provider or persistence failures return 503 for retry. Binding lookup, provider identity,
binding creation and receipt storage share a 10-second child context bounded by the parent
request's remaining lifetime. Raw event payloads are never stored.

Request failures log safe diagnostic codes while authentication and local billing reads remain
available. A later webhook retries provider verification without cached startup readiness.
Configuration changes require deployment reload. The immutable binding must not be edited to
switch accounts. Receipt processing, reconciliation, hosted
payment operations and verified paid-price activation are subsequent increments. Receipts
remain pending until the worker is implemented; receipt acknowledgement alone changes no
entitlement or invoice projection.

## Conversations, observability, usage, and audit

| API | Required permission |
| --- | --- |
| `AssistantService/GetAllAssistantMessage`, `GetAllConversationMessage`, `GetAllMessage`, `GetAllAssistantConversation`, `GetAssistantConversation` | `project.conversations.read` |
| `AssistantService/GetAssistantDashboard` | `project.observability.read` |
| `AssistantService/GetAssistantHTTPLog`, `GetAllAssistantHTTPLog`, `GetAssistantToolLog`, `GetAllAssistantToolLog` | `project.observability.read` |
| `AssistantService/RetryAssistantHTTPLog` | `project.observability.read` + `project.resources.update` |
| `EndpointService/GetAllEndpointLog`, `GetEndpointLog` | `project.observability.read` |
| `KnowledgeService/GetAllKnowledgeLog`, `GetKnowledgeLog` | `project.observability.read` |
| `ObservabilityService/GetAllTelemetry` | `project.observability.read` |
| `DashboardService/GetProjectDashboard` | `project.observability.read` |
| `ProductUsageService/GetProductUsages` | `project.observability.read` |
| `ProductUsageService/GetOrganizationUsages` | `organization.billing.read` |
| `AuditLoggingService/GetAuditLog`, `GetAllAuditLog` | `project.audit.read` |

No registered Web API currently maps to conversation delete/export, observability export, Project
audit export, or Organization audit read/export permissions.

`ProductUsageService/CreateProductUsage` is an internal write admitted only through the shared
internal-service trust boundary.
`AuditLoggingService/CreateMetadata` is disabled because it is unimplemented.

## Enforcement contract and gaps

Active rows in this inventory follow these enforcement invariants:

1. The endpoint must declare and evaluate its required permission on the backend.
2. User and Project Token assignments must exist for the concrete Organization or Project.
3. Project-token endpoints must also enforce token audience and resource binding.
4. Internal service delegation preserves the originating actor, scope, permissions, and token
   constraints under the accepted shared internal-service contract.
5. Secret-returning credential RPCs other than the internal-only `GetCredential` exception require
   contract correction because the accepted catalog has no secret-read permission.
6. Denials must be tested for both user sessions and project tokens wherever both subjects are
   eligible.

The permission catalog is seeded by `migrations/000014_create_role_catalog.up.sql`. RFC 0026 remains
the authoritative Version 1 policy; this README records current Web admission and downstream
service constraints.
