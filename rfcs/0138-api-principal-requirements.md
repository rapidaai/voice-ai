# RFC 0138: API Principal Requirements

- Status: Accepted
- Owner: API controllers
- Approved by: Owner instruction and independent reviewer Codex (2026-12-26)
- Date: 2026-12-26
- Supersedes: RFC 0137 caller-adoption sequencing only

## Context

The owner approved Principal.Require and requested API adoption. Equivalent direct-user and
tenant-presence guards exist in web, integration, and assistant controllers. RFC 0137 defined
the shared method separately from callers. Test execution remains paused by the owner.

## Decision

Replace existing direct-user and organization/project-presence checks in API handlers with
the corresponding Principal.Require requirements. Billing combines direct-user and organization
requirements in that order. Existing organization-specific denial messages, generic integration
denials, connector response envelopes, and assistant errors are retained at their current owners.
Use the returned error text where it already matches the existing public message.

Replace redundant tenant range guards only where Principal constructors already enforce that
range. Preserve authentication-context lookup, identity allowlists, route policy, request validation,
resource-ID equality, service invocation, and error ordering. Do not add new restrictions or
move checks into services. Constructors and the shared requirement API remain unchanged.

Proceed with source adoption and compile-only verification under the owner's current instruction.
This supersedes the prior requirement to execute tests before editing callers. Test execution
and release approval remain pending; it does not authorize shipping unverified changes.

## Contracts and Ownership

- Principal owns the reusable preconditions, as specified in RFC 0137.
- Controllers preserve existing gRPC status codes, messages, and response envelopes.
- RouteAuthorizer remains responsible for permissions, actor allowlists, and caller provenance.
- Request resource equality remains inline in the owning controller. No generated API changes.
- Services, middleware, constructors, schemas, provider adapters, and deployment configuration
  are outside this change. Controllers that only have actor allowlists need no change.

## Alternatives Rejected

- Returning domain errors directly from RPCs: changes failures to gRPC Unknown.
- Expanding Require into a permission or request validation framework: duplicates existing owners.
- Changing every API to require a direct user: incorrectly rejects allowed credentials and services.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Existing successful identities, tenant scope, denial codes/messages, and response envelopes are preserved. |
| Failure and recovery | Rejection occurs before the same downstream work as before. Combined checks preserve first-failure order. |
| Security and privacy | Direct-user checks still reject delegation. Context-only requirements do not narrow or broaden actor permissions; resource equality remains mandatory where already checked. |
| Data and migration | N/A: no schema, writes, provider state, or generated contract change. |
| Concurrency and resources | N/A: synchronous immutable principal reads introduce no resources or lifecycle changes. |
| Operations and observability | No new logs or private error values. Runtime regressions remain a verification risk while tests are paused. |

## Rollout and Rollback

Review the API source changes as one candidate. No commit, deployment, or provider operation is
requested. Run the required tests before release. Reverting the controller substitutions restores
the previous inline checks without a data migration; the additive shared API can remain.

## Verification

Retain success/denial tests and add coverage for error precedence, delegated identities, missing
tenant context, and unchanged response messages where gaps exist. Update implementation-coupled
source assertions to recognize the equivalent shared guard without removing their safety checks.
Build affected API packages, compile their test binaries without executing them, run gofmt,
scoped git diff --check, and python3 bin/validate-rfc-layout. Exact commands and file ownership
are recorded in the task plan. Tests and just agent-finalize remain paused by owner instruction.

## Review and Approval

- Challenger: Codex /root/proto_contract_challenge
- Outcome: Approved
- Resolved findings: Project credential creation stays unchanged. Listing/revocation and telemetry guards retain their current positions.
- Open questions: None
- Approval reference: Owner request to adopt Require in APIs; independent challenge of decision digest 7cb0f21cd879453fd22a56e290c2113ef18c77a058f839915e3b9a30e49c4d47 on 2026-12-26.
