# RFC 0113: Direct Endpoint Invocation

- Status: Accepted
- Owner: Access Management
- Approved by: Repository owner
- Date: 2026-12-07
- Supersedes: RFC 0095 and RFC 0099 only for the Endpoint `Deployment/Invoke`
  immediate-caller requirement

## Context

Endpoint authentication accepts valid User sessions, Project credentials, and internal service
assertions before applying its route policy. `Deployment/Invoke` currently permits only a User or
Project Principal delegated by the shared `internal:1` Service actor. A direct User session or
direct Project credential with the required Project tenant and permissions is therefore denied by
`caller_services` even though authentication constructed a valid Principal.

The repository owner requires public service APIs to follow one contract: authentication constructs
the Principal from any valid supported credential, and route policy decides access from actor,
tenant, proof, and permissions. Endpoint invocation is a public SDK operation. Its downstream Vault
and Integration calls remain internal service operations.

## Decision

Remove `caller_services` only from `/endpoint_api.Deployment/Invoke`. Keep its existing permission
policy unchanged in every other respect:

```yaml
authorization: permission
actors: [user, project]
context: project
project_token:
  audience: runtime
  binding: project
permissions:
  - project.provider_credentials.use
  - project.runtime.invoke
```

This admits a direct or delegated User with both permissions and a selected Project. It admits a
direct management Project credential or delegated runtime Project credential with both permissions
and matching Project context. Organization, Service, missing-tenant, missing-permission, and invalid
Project-proof Principals remain denied.

Endpoint continues issuing a destination-bound internal service assertion from the admitted
Principal when calling Web Vault and Integration Chat. Their policies retain `caller_services:
internal:1`; direct public credentials cannot call those downstream operations.

## Contracts and Ownership

- Endpoint policy owns public `Deployment/Invoke` admission.
- Authentication resolvers remain the sole owners of credential verification and Principal
  construction.
- Endpoint retains the admitted Principal and delegates it unchanged to its internal Vault and
  Integration clients.
- Web Vault and Integration policy remain the owners of their internal-only caller restrictions.
- Endpoint services and repositories retain tenant ownership, lookup, logging, cancellation, and
  side-effect ordering.

## Alternatives Rejected

- Keep Invoke delegated-only: rejected because it denies valid direct SDK User and Project
  credentials before their actor, tenant, proof, and permissions can decide access.
- Remove permissions or Project context: rejected because valid authentication alone does not grant
  runtime execution or provider-credential use.
- Remove downstream caller restrictions: rejected because Vault and Integration are internal
  service operations, not public SDK entry points.
- Add separate direct and delegated alternatives: rejected because both paths intentionally require
  the same actors, tenant, proof, and permissions. One policy without a caller predicate is complete.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Direct SDK User and Project credentials with both permissions begin working. Existing delegated internal calls remain valid. |
| Failure and recovery | Missing or invalid credentials fail authentication. Missing actor, tenant, proof, or permission fails policy before handler work. Rollback restores delegated-only admission. |
| Security and privacy | The public route admits only resolver-verified User or Project Principals with both existing permissions and Project context. Vault and Integration remain internal-only. No credential or Principal data is newly logged. |
| Data and migration | N/A. No schema, migration, stored data, or persisted representation changes. |
| Concurrency and resources | N/A. Immutable policy evaluation changes no goroutine, connection, timeout, retry, or cleanup ownership. |
| Operations and observability | Existing authentication and policy status logs distinguish invalid credentials, missing authentication, and denied authority. No new metric or configuration is required. |

## Rollout and Rollback

Deploy Endpoint independently after confirming direct and delegated Invoke cases in the supported
SDK flows. Stop rollout if a Service or Organization Principal is admitted, either permission can
be omitted, a tenant mismatch reaches downstream work, or a direct public credential reaches Vault
or Integration without Endpoint delegation.

Rollback restores the single `caller_services: internal:1` predicate in Endpoint policy. No data
repair or coordinated downstream deployment is required.

## Verification

Acceptance requires:

- direct and delegated Users with Project context and both permissions are admitted;
- direct management and delegated runtime Project credentials with Project context and both
  permissions are admitted;
- Organization, Service, missing tenant, missing either permission, and invalid Project proof are
  denied;
- Web Vault and Integration Chat retain their internal caller restrictions;
- Endpoint middleware order and handler ownership remain unchanged; and
- the supported direct Project-key Endpoint SDK flow passes.

Run:

```bash
go test -count=1 ./pkg/authentication/policy ./pkg/authentication/authorizer
go test -count=1 ./api/endpoint-api/api ./cmd/endpoint
just ci-flows-react
git diff --check
just agent-finalize "pkg/authentication/policy/v1/endpoint-api.yaml,pkg/authentication/policy/service_policy_test.go,rfcs/README.md,rfcs/0113-direct-endpoint-invocation.md"
```

## Review and Approval

- Challenger: `gpt-5-6-sol` and `gpt-6-astra` independent review panel
- Outcome: Approved
- Resolved findings: None
- Open questions: None
- Approval reference: Repository owner directed Endpoint policy alignment with direct authentication
  on 2026-12-07.
