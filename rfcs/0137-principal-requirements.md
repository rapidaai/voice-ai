# RFC 0137: Principal Requirements

- Status: Accepted
- Owner: Authentication
- Approved by: Independent reviewer Codex (2026-12-26)
- Date: 2026-12-26
- Supersedes: N/A

## Context

Organization and billing controllers repeat checks for a direct user and an organization
context. Usage and dashboard controllers separately check for a project context. The owner
requested a composable Principal.Require API, with caller migration left for a later review.
Principal constructors already validate identity, proof, tenant ranges, and delegation.

## Decision

Add Principal.Require(requirements ...PrincipalRequirement) error with three typed string
constants: RequireDirectUser, RequireOrganization, and RequireProject. Direct user means a
user subject without a delegated service actor. Organization requires a selected organization;
project requires both the selected organization and project. These are principal preconditions,
not permission grants or resource ownership checks.

Require first rejects the zero principal using AuthenticationPrincipalInvalidError. For a
constructed principal, requirements are evaluated in the supplied order, stopping at the first
failure. Empty arguments require only a constructed principal. Duplicates are harmless. An
unrecognized requirement returns AuthenticationRequirementInvalidError, never success.

Return the existing style of typed domain errors from pkg/errors: AuthenticationDirectUserRequiredError,
AuthenticationOrganizationRequiredError, and AuthenticationProjectRequiredError. Error text is
fixed and includes no identity, tenant, proof, or supplied requirement values. HTTP and gRPC error
mapping stays at the controller or middleware boundary, as it does for existing principal errors.
Do not add transport dependencies, permission evaluation, request-ID matching, or new helpers.

## Contracts and Ownership

- Principal owns immutable checks against its already verified snapshot. Constructors continue
  to own proof, tenant range, and identity validation; Require does not reauthenticate credentials.
- pkg/errors owns the new error types and messages. Existing error types and messages stay intact.
- RouteAuthorizer remains the owner of route actors, authorities, caller services, and audiences.
- Controllers retain ownership of request validation, tenant/resource equality, and transport status.
- This is an additive internal Go API only. No callers, routes, wire contracts, services, or policies change.

## Alternatives Rejected

- Separate repeated checks in every controller: leaves identical principal rules scattered.
- Generic predicate functions, callbacks, or a rule registry: unnecessary for three fixed conditions.
- Returning gRPC status errors from the shared identity model: couples HTTP and service consumers
  to a transport and diverges from the existing typed principal errors.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Additive API only. Existing accessors, constructors, errors, policies, and caller behavior remain unchanged. |
| Failure and recovery | Zero principals and unknown requirements fail safely. All specified requirements must hold; the first failing condition supplies the typed error. |
| Security and privacy | Delegated users cannot satisfy RequireDirectUser. Tenant presence alone grants no permission. Errors expose no private values. |
| Data and migration | N/A: no persistence, schema, generated protocol, or data changes. |
| Concurrency and resources | Pure reads of an immutable value. No I/O, mutable state, goroutines, or new resources. |
| Operations and observability | No running path adopts the method in this change. Caller adoption must preserve existing transport codes and authorization policy. |

## Rollout and Rollback

Land definitions separately from adoption. Review the API before any caller migration. Removing
these unused definitions reverts the change without runtime or data effects. No deployment or
provider operation is part of this work.

## Verification

Cover direct and delegated identities, each tenant level, combined and repeated requirements,
evaluation order, empty arguments, zero principals, unknown requirements, fixed errors, and
snapshot immutability. Build with go build ./pkg/authentication/... ./pkg/errors ./api/web-api/... ./cmd/web.
Compile, without executing, authentication and error tests with go test -c for each package.
Run gofmt, scoped git diff --check, and python3 bin/validate-rfc-layout.
Test execution and just agent-finalize remain paused by the owner's instruction. Runtime
verification is required before caller adoption or release approval.

## Review and Approval

- Challenger: Codex /root/proto_contract_challenge
- Outcome: Approved
- Resolved findings: No blocking findings. Approval covers additive definitions only, with callers unchanged.
- Open questions: None
- Approval reference: Independent challenge of decision digest a5270c143b7bf9c2e00843f649dadf90f3b0c322abb57915f519e661b970b3e6 on 2026-12-26.
