# RFC 0125: Vault Internal and Privileged Access

- Status: Accepted
- Owner: Access Management
- Approved by: Repository owner
- Date: 2026-12-08
- Supersedes: RFC 0122 for `VaultService/GetCredential` admission

## Context

`VaultService/GetCredential` returns plaintext provider credentials. Trusted internal runtimes need
this operation without inheriting `project.provider_credentials.use` from the initiating subject.
User subjects and management Project clients with the explicit credential-use permission also need
a supported privileged path. One authenticated policy cannot express both trust boundaries because
the internal lane depends on verified caller service while the privileged lane depends on
permission.

## Decision

Use one `any_of` policy with two alternatives:

1. An authenticated User, Project, or Service Principal in exact Project context whose immediate
   caller is verified as `internal:1`. A Project subject must retain a runtime Project proof. This
   branch requires no subject permission.
2. A User subject or management-audience Project Principal in exact Project context with
   `project.provider_credentials.use`. This branch has no caller-service requirement. User
   admission is actor- and permission-based and intentionally does not distinguish a direct User
   session from a valid delegated User Principal.

Vault continues loading one active credential by ID, Organization ID, and Project ID. The ID
selects the row; the exact tenant query owns credential isolation. No runtime service inspects or
adds subject permissions.

## Contracts and Ownership

- Web Vault policy owns the two admission lanes.
- Shared internal service authentication owns verification of `internal:1`.
- User and Project authentication owns proof and effective permission resolution.
- Vault service owns the active ID, Organization, and Project lookup.
- Role grants, internal assertion issuance, public protobufs, and credential storage do not change.

## Alternatives Rejected

- Require credential-use from trusted internal calls: rejected because the trusted service already
  owns plaintext retrieval and runtime subjects should not gain management authority.
- Admit every authenticated caller: rejected because direct unprivileged clients could retrieve
  plaintext.
- Require a direct-subject predicate for privileged Users: rejected because valid User identity,
  exact tenant, and effective permission are the authorization contract. Caller provenance is not
  an additional requirement for this branch.
- Check permissions in model, STT, TTS, or AgentFlow code: rejected because authorization belongs
  to route policy.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Trusted debugger and widget runtime calls continue working. Privileged User subjects and management Project clients gain the intended plaintext retrieval path. |
| Failure and recovery | Missing internal caller or credential-use permission fails before Vault lookup. Wrong tenant or inactive credential fails at the existing query. |
| Security and privacy | Plaintext requires either verified internal service trust or explicit credential-use authority, plus exact Project tenancy. A valid delegated User with that authority is intentionally equivalent to a direct User. |
| Data and migration | N/A. No schema, role, credential, or stored-data change. |
| Concurrency and resources | N/A. Policy evaluation adds no resource or lifetime owner. |
| Operations and observability | Existing policy denials distinguish neither secret values nor credential IDs. Vault lookup telemetry remains unchanged. |

## Rollout and Rollback

Deploy the Web policy and tests together. Verify internal debugger and widget assertions,
privileged User subjects and management Project credentials, and every negative branch before
enabling traffic. Stop on any unprivileged admission, foreign caller admission without
credential-use, tenant mismatch, or secret telemetry. Rollback restores RFC 0122 internal-only
admission; no data cleanup is required.

## Verification

Acceptance requires:

- delegated internal User and Project subjects without credential-use are admitted;
- tenant-bound direct `internal:1` Service is admitted;
- User subjects and management Project subjects with credential-use are admitted;
- User subjects missing credential-use, runtime-audience direct Project credentials, foreign
  callers without credential-use, Organization subjects, missing tenant, and missing Principal
  are denied;
- connector-files policy and role grants remain unchanged; and
- Vault still queries active credential ID, Organization ID, and Project ID.

Run:

```bash
go test -count=1 ./pkg/authentication/policy ./pkg/clients/web ./api/web-api/internal/service/vault
go test -race -count=1 ./pkg/authentication/policy ./api/web-api/internal/service/vault
git diff --exit-code -- api/web-api/migrations/000014_create_role_catalog.up.sql
git diff --check
python3 bin/validate-rfc-layout
just agent-finalize "pkg/authentication/policy/v1/web-api.yaml,pkg/authentication/policy/web_vault_policy_test.go,api/web-api/README.md,rfcs/0122-trusted-internal-vault-credential-use.md,rfcs/0125-vault-internal-and-privileged-access.md,rfcs/README.md"
```

## Review and Approval

- Challenger: Independent policy and security challengers
- Outcome: Approved
- Resolved findings: Clarified that the privileged User alternative is actor- and permission-based
  and intentionally admits valid direct or delegated User Principals.
- Open questions: None
- Approval reference: Repository owner direction on 2026-12-08 to admit trusted internal callers
  without permission and User or management Project subjects with credential-use authority
