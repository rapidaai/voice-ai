# RFC 0112: Direct Credential Extraction

- Status: Accepted
- Owner: Access Management
- Approved by: Repository owner
- Date: 2026-12-07
- Supersedes: RFC 0111 only for credential extraction, repeated-value behavior, and blank optional
  User tenant selectors; RFC 0054 and RFC 0059 only for repeated credential or tenant-selector
  values and blank selected values; RFC 0085 only for repeated or blank optional User tenant
  selectors

## Context

An implementation proposed shared extraction functions to decide whether transport credential
values were complete. Those functions made each middleware harder to read and implemented RFC
0111's repeated-value rejection even though the transport already exposes an ordered value list.

The repository owner requires each credential middleware to keep the authentication path local and
linear: preserve an existing Principal, continue when required values are blank or missing, then
resolve the credential.

## Decision

Remove the shared HTTP and gRPC credential extraction functions. Each credential middleware reads
its required fields directly from the transport and uses `pkg/validator` for blank and range checks.

HTTP keeps its established source precedence. gRPC reads the first metadata value. When one source
contains repeated required credentials or optional tenant selectors, the transport-selected first
value is used. Repeated values have no separate authentication meaning.

Blank or missing required values continue without a Principal. Blank optional User tenant selectors
are ignored. A selected malformed value and a resolver-rejected credential remain Unauthenticated.
The middleware order and policy ownership from RFC 0111 do not change.

## Contracts and Ownership

- Each credential middleware owns its local transport reads, validation, resolver call, and Principal
  attachment.
- Transport source order owns required credential and optional tenant-selector value selection.
  Authentication middleware does not add duplicate-value policy.
- Route policy remains the owner of public, protected, disabled, actor, tenant, and permission
  decisions.
- Resolvers remain the owners of credential verification.

## Alternatives Rejected

- Keep generic extraction functions: rejected because credential reads are short, transport-specific,
  and clearer in their owning middleware.
- Add a separate duplicate-value policy: rejected because no current caller or authorization contract
  requires it.
- Concatenate repeated values: rejected because it changes the credential presented by the client.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Repeated required credentials and optional tenant selectors now use the first transport value instead of being rejected or behaving as absent. A blank optional User organization or Project selector is ignored instead of rejecting an otherwise complete User credential. |
| Failure and recovery | Missing required values defer to policy. Selected malformed values and resolver failures remain Unauthenticated. Rollback restores RFC 0111 extraction. |
| Security and privacy | Only resolver-verified credentials create a Principal. Repeated values grant no authority beyond the selected credential. Credential values remain unlogged. |
| Data and migration | N/A. No schema or stored-data change. |
| Concurrency and resources | N/A. Request-local extraction changes no shared state or resource lifetime. |
| Operations and observability | Authentication flow is shorter. Existing resolver and policy denial logs remain. |

## Rollout and Rollback

Deploy the shared middleware and tests together. Stop rollout if a missing required credential calls a
resolver, an existing Principal is replaced, or a malformed selected credential reaches policy as
anonymous. Roll back the middleware and tests together. No data repair is required.

## Verification

Acceptance requires HTTP, unary gRPC, and streaming gRPC tests proving:

- missing and blank required values pass to policy;
- existing Principals are preserved;
- distinct repeated required values select the first value for every credential type, including
  first-blank and first-nonblank cases;
- repeated optional User organization and Project selectors select the first value;
- blank optional User organization and Project selectors are ignored;
- malformed nonblank optional User selectors fail; and
- malformed or rejected selected credentials fail.

Run:

```bash
go test -count=1 ./pkg/middlewares/authentication
go test -count=1 ./cmd/assistant ./cmd/web ./cmd/integration ./cmd/endpoint
git diff --check
just agent-finalize "pkg/middlewares/authentication/http.go,pkg/middlewares/authentication/http_test.go,pkg/middlewares/authentication/grpc.go,pkg/middlewares/authentication/grpc_test.go,cmd/web/web.go,cmd/web/service_test.go,rfcs/README.md,rfcs/0110-runtime-authentication-continuity.md,rfcs/0111-first-complete-credential-authentication.md,rfcs/0112-direct-credential-extraction.md"
```

## Review and Approval

- Challenger: `gpt-5-6-sol` and `gpt-6-astra` independent review panel
- Outcome: Approved
- Resolved findings: The supersession now covers older repeated-value and blank-selector contracts.
  Verification now covers first-value selection for required credentials and optional tenant
  selectors across HTTP, unary gRPC, and streaming gRPC.
- Open questions: None
- Approval reference: Repository owner approved first-value handling for repeated required
  credentials and optional tenant selectors on 2026-12-07.
