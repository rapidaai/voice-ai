# RFC 0116: Enable Provider Credential Creation

- Status: Accepted
- Owner: Access Management
- Approved by: Repository owner
- Date: 2026-12-07
- Supersedes: RFC 0026, RFC 0053, and RFC 0054 only for the disabled
  `CreateProviderCredential` route and its recent-MFA prerequisite
- Partially superseded by: [RFC 0117](0117-remove-unreachable-provider-request-nil-check.md) only
  for nil request validation and testing

## Context

The console exposes provider-credential creation without checking its provider-credential create
access rule. The permissions `organization.provider_credentials.create` and
`project.provider_credentials.create` exist in the role catalog, and the Web API handler and
service already create a credential in the selected Project.

The Web authorization policy nevertheless marks
`/vault_api.VaultService/CreateProviderCredential` as disabled. Policy enforcement therefore
rejects every console request before the handler runs, including Project and Organization
administrators. The current SDK flow asserts this rejection instead of the intended create
behavior.

## Decision

Change only the Web route policy for `CreateProviderCredential` to `any_of` with two alternatives:

- a User subject in Project context with `organization.provider_credentials.create`; or
- a User subject in Project context with `project.provider_credentials.create`.

The selected Project remains mandatory. Project, Organization, Service, and System subjects remain
denied. The Vault controller owns request validation and response construction. The unchanged Vault
service owns tenant-bound persistence, actor attribution, and persistence errors.

This decision explicitly replaces the earlier recent-MFA prerequisite for provider-credential
creation. The platform has no recent-MFA proof or policy keyword, and the repository owner accepts
the increased exposure of allowing a valid User session with explicit credential-create permission
to store a provider secret without step-up authentication. Project-token creation and every other
recent-MFA-dependent route remain unchanged. Adding recent MFA later requires its own authentication
design and rollout.

Before enabling the route, make the provider-credential controller reject a nil request, blank or
noncanonical provider and name values, values longer than the persisted 200-character limits, a
missing credential object, and an empty credential object with `InvalidArgument`. The controller
passes the validated provider, name, and credential map to the unchanged Vault service. Provider-
specific credential-field validation remains outside this generic storage boundary.

Replace the create-vault flow's expected-unavailable assertion with success checks for the returned
credential and its persisted Project and actor ownership. Keep a policy matrix covering both
allowed permissions and denial for missing permission, missing Project context, and non-User
subjects.

## Contracts and Ownership

- The Web authorization policy owns route admission and the Organization-or-Project permission
  alternatives.
- The Vault controller owns typed request validation and passes only validated values to the
  service. The Vault service retains tenant-bound persistence ownership and is not modified.
- The UI retains its current action visibility and request construction and is not modified.
- The public RPC changes from universally unavailable to permission-gated for User subjects.
- No credential value, schema, SDK signature, or Project-token contract changes.

## Alternatives Rejected

- Keep the route disabled until recent MFA exists: rejected because no recent-MFA contract exists,
  while the permission catalog and console advertise a usable create capability. This deliberately
  accepts permission-only creation risk for this route.
- Allow Project credentials: rejected because the requested console flow authenticates a User and
  secret creation is not required for automation clients.
- Add authorization checks in the controller: rejected because route authorization belongs to the
  shared policy and duplicating it would create two admission sources of truth.
- Change the UI or service functions: rejected because request validation belongs to the controller,
  tenant persistence belongs to the service, and UI visibility does not authorize the request.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Authorized User callers regain the behavior available before unified policy enforcement. Malformed requests now return `InvalidArgument`; unauthorized and non-User callers remain denied. |
| Failure and recovery | Policy denial and controller validation fail closed before persistence. Persistence failures retain current responses. Rollback restores the disabled policy and expected-unavailable flow. |
| Security and privacy | Only Users with an explicit Organization- or Project-scoped create permission may store a provider secret. This supersedes the route's recent-MFA prerequisite and therefore increases impact from a stolen authorized User session. Credential values remain under existing Vault storage and response contracts. |
| Data and migration | No schema or migration changes. Successful requests add the same tenant-bound Vault rows already owned by the existing service. |
| Concurrency and resources | N/A: policy evaluation and the existing synchronous create path add no new concurrency or resource lifetime. |
| Operations and observability | Existing policy-denial and Vault error reporting remain authoritative. The end-to-end flow proves both RPC success and durable tenant ownership. |

## Rollout and Rollback

Deploy the policy and tests with the Web API. After deployment, use an authorized console User to
create a provider credential in a selected Project, then confirm it appears in the existing list.
Stop rollout if an allowed User is denied, a disallowed subject succeeds, or the row is stored under
the wrong tenant or actor.

Rollback restores `authorization: disabled`, the documentation entry, and the expected-unavailable
flow. Controller validation may remain because it safely hardens a dormant route. Existing
credentials created while enabled remain valid and tenant-bound; rollback does not delete customer
credentials.

## Verification

Acceptance requires:

- Organization credential administrators can create in a selected Project;
- Project administrators can create in their selected Project;
- Users missing both create permissions are denied;
- Users without a selected Project are denied;
- Project, Organization, Service, and System subjects are denied;
- nil, blank, noncanonical, oversized, missing-credential, and empty-credential requests return
  `InvalidArgument` without calling the Vault service;
- the React and Node create-vault flows receive the created credential and verify its persisted
  Project and actor identity; and
- no UI, Vault service, schema, or SDK implementation changes are present.

Run:

```bash
go test -count=1 ./pkg/authentication/policy
go test -count=1 ./api/web-api/api
just ci-flows-react
just ci-flows-node
git diff --check
just agent-finalize "pkg/authentication/policy/v1/web-api.yaml,pkg/authentication/policy/service_policy_test.go,api/web-api/api/vault.go,api/web-api/api/vault_test.go,api/web-api/api/testdata/authentication-policy-matrix.json,tests/flows/create-vault/react/create-vault.js,tests/flows/create-vault/nodejs/create-vault.js,tests/flows/create-vault/react/run.sh,tests/flows/create-vault/nodejs/run.sh,tests/flows/create-vault/run.sh,tests/flows/project-fixture.sh,tests/flows/README.md,api/web-api/README.md,rfcs/README.md,rfcs/0116-enable-provider-credential-creation.md"
```

## Review and Approval

- Challenger: Independent `gpt-6.2-sol` review
- Outcome: Approved after challenge and repository owner approval
- Resolved findings: explicit recent-MFA waiver and supersession; controller validation before
  enablement; accurate unconditional UI visibility contract
- Open questions: None
- Approval reference: Repository owner approved the documented permission-only recent-MFA waiver
  and directed implementation on 2026-12-07.
