# RFC 0122: Trusted Internal Vault Credential Use

- Status: Superseded
- Owner: Access Management
- Approved by: Repository owner
- Date: 2026-12-07
- Supersedes: RFC 0095 only for delegated authorization on `VaultService/GetCredential`
- Superseded by: [RFC 0125](0125-vault-internal-and-privileged-access.md)

## Context

Assistant debugger and SDK entry require `project.runtime.invoke`. During provider initialization,
Assistant preserves the initiating User or Project subject and Project tenant in a destination-bound
internal service assertion before calling `VaultService/GetCredential`.

The Vault policy admits a tenant-bound direct internal Service without permissions, but requires
`project.provider_credentials.use` when the same internal caller preserves a User or Project
subject. A debugger member with `project.runtime.invoke` therefore passes WebTalk authorization and
then fails provider initialization with `PermissionDenied` when its role lacks the additional use
permission.

This difference does not constrain the trusted internal service. Any holder of the shared internal
key can already issue the admitted direct Service Principal for the same Project tenant. Requiring
an additional delegated-subject permission changes behavior based only on whether the service
preserved the initiating subject.

Granting the reused permission to runtime roles is not safe. The same permission authorizes the
public connector-files route, so a runtime Project token would gain unrelated connector access.

## Decision

Replace the two `VaultService/GetCredential` alternatives with one authenticated policy:

```yaml
authorization: authenticated
actors: [user, project, service]
context: project
caller_services:
  - issuer: internal
    actor_id: 1
project_token:
  audience: runtime
  binding: project
```

The immediate caller must remain the verified shared internal Service. A direct public User or
Project credential has itself as caller and remains denied. A delegated User or Project and a
tenant-bound direct Service from `internal:1` are admitted only with nonzero Organization and
Project context. Project subjects must retain an accepted Project proof.

Do not add, remove, or synthesize role permissions. Do not change WebTalk, AssistantTalk, public
connector authorization, internal assertion issuance, Vault lookup predicates, or credential
response handling.

## Contracts and Ownership

- Web Vault policy owns admission for the plaintext credential route.
- Shared internal service authentication owns verification of the destination-bound assertion and
  derivation of caller `internal:1`.
- Assistant and other internal clients continue preserving subject, tenant, and authorities. They
  do not add permissions.
- Vault service continues matching active credential ID, Organization ID, and Project ID before
  returning plaintext.
- Role catalog, public APIs, protobufs, SDKs, and connector policies are unchanged.

## Alternatives Rejected

- Grant `project.provider_credentials.use` to runtime roles: rejected because that permission also
  admits the public connector-files route and would expand runtime Project-token authority.
- Mint the permission inside Assistant: rejected because services must not fabricate subject
  authority.
- Convert delegated calls to direct Service calls: rejected because it discards the initiating
  subject without improving the already accepted internal trust boundary.
- Keep the current alternatives: rejected because Principal preservation alone changes whether the
  same trusted internal caller can initialize a configured provider.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Provider-backed runtime calls succeed for Project-bound Users and Project tokens already authorized to enter their runtime. Direct public Vault calls remain denied. |
| Failure and recovery | Invalid internal assertions, missing Project tenant, wrong Project proof, absent credentials, and tenant mismatch continue failing without a secret. |
| Security and privacy | Delegated calls no longer require a subject permission that direct internal Service calls never required. This does not expand the capability of a shared-key holder, but it makes that accepted trust explicit and consistent. |
| Data and migration | N/A. No schema, catalog, role, assignment, credential, or persisted-data change. |
| Concurrency and resources | N/A. Request count, timeout, cancellation, and database behavior are unchanged. |
| Operations and observability | The existing generic policy denial becomes a successful Vault lookup for eligible internal runtime calls. No credential values or assertions enter telemetry. |

## Rollout and Rollback

Deploy Web policy before or with Assistant. Existing Assistant clients already issue the accepted
internal assertion, so no coordinated protocol rollout is required. Verify debugger User and
widget Project-token provider initialization, then verify direct public Vault requests remain
denied. Stop rollout on any public admission, tenant mismatch, secret telemetry, or unresolved
Critical or Major finding.

Rollback restores the two-branch permission policy. Runtime calls whose subjects lack
`project.provider_credentials.use` will again fail during provider initialization. No data cleanup
is required.

## Verification

Acceptance criteria:

- a Project-bound User with `project.runtime.invoke` but without
  `project.provider_credentials.use` survives real internal assertion issue, verification, and
  Vault policy authorization;
- a direct management-audience widget Project credential without the use permission is reissued by
  the internal client and resolves at Web as a delegated Service-assertion Project Principal before
  Vault policy authorization;
- a tenant-bound direct internal Service remains admitted;
- direct public User and Project credentials, Organization subjects, foreign callers, missing
  Principal, and incomplete tenant context remain denied;
- connector-files policy and all role grants remain byte-for-byte unchanged; and
- the Vault active credential query and synchronous no-cache client behavior remain unchanged.

Run:

```bash
go test -count=1 ./pkg/authentication/policy ./pkg/clients ./pkg/clients/web
go test -count=1 ./api/assistant-api/internal/adapters/internal ./api/web-api/api ./api/web-api/internal/service/vault
go test -race -count=1 ./pkg/authentication/policy ./pkg/clients/web ./api/web-api/internal/service/vault
git diff --exit-code -- api/web-api/migrations/000014_create_role_catalog.up.sql
git diff --check
python3 bin/validate-rfc-layout
just agent-finalize "pkg/authentication/policy/v1/web-api.yaml,pkg/authentication/policy/web_vault_policy_test.go,api/web-api/README.md,rfcs/0121-runtime-role-provider-credential-use.md,rfcs/0122-trusted-internal-vault-credential-use.md,rfcs/README.md"
```

## Review and Approval

- Challenger: Independent Codex design challenger
- Outcome: Approved
- Resolved findings: Added the Web README contract update, a focused assertion that public
  connector authorization remains permission-protected, and an explicit role-catalog no-diff
  check.
- Open questions: None
- Approval reference: Repository owner approval on 2026-12-08
