# RFC 0110: Project SDK Authentication Context

- Status: Superseded
- Owner: Access Management
- Approved by: Repository owner
- Date: 2026-12-07
- Supersedes: RFC 0054 and RFC 0059 only for interpreting `x-auth-id` beside a complete
  Project credential
- Superseded by: [RFC 0111](0111-first-complete-credential-authentication.md)

## Context

The public SDK and web-plugin connection contracts send `x-api-key` as their Project credential
and `x-auth-id` as an untrusted end-user identifier. The debugger sends a User credential made of
`authorization` and `x-auth-id`, with optional tenant selectors.

The transport authentication middleware runs Project authentication before User authentication.
After a valid Project credential attaches a Project Principal, the User middleware currently
treats the SDK's `x-auth-id` as a partial second credential and rejects the request as
Unauthenticated. This breaks the documented SDK and web-plugin contract before route policy runs.

RFC 0054 classifies every partial User credential as invalid. RFC 0059 gives each credential
middleware ownership of its family and rejects when that family is present after another Principal
was attached. A narrow superseding decision is required to distinguish a Project SDK identifier
from an attempted User credential without weakening real credential-conflict rejection.

## Decision

Keep the existing SDK, debugger, middleware order, and route policies. Change only User transport
authentication so `x-auth-id` is treated as untrusted Project SDK context when all of these facts
are true:

- a direct Project-credential Principal is already attached, with a Project-credential subject,
  no Service actor, and Project-credential proof;
- the `authorization` key is absent from every supported HTTP source or gRPC metadata;
- HTTP supplies `x-auth-id` exclusively through one nonblank header value, or gRPC metadata supplies
  exactly one nonblank `x-auth-id` value; and
- no User organization or Project tenant selector is presented.

In that case, User middleware performs no resolver call, preserves the Project Principal, and
continues. It does not copy `x-auth-id` into the Principal or grant User authority.

Every other rule remains fail-closed:

- `authorization` beside any complete Project credential is a real credential-family conflict and
  returns Unauthenticated;
- `authorization` without exactly one nonblank `x-auth-id` is an invalid User credential;
- `x-auth-id` without `authorization` or an attached direct Project-credential Principal is a
  partial User credential and returns Unauthenticated;
- duplicate or blank SDK identifiers return Unauthenticated; and
- HTTP path or query `x-auth-id` remains a partial User credential and does not qualify for the
  Project SDK exception; and
- organization or Project tenant selectors without `authorization` remain invalid, including when
  a Project Principal is attached.

The same behavior applies to HTTP, unary gRPC, and streaming gRPC.

## Contracts and Ownership

- Project middleware remains the sole owner of `x-api-key` authentication and Project Principal
  construction.
- User middleware remains the sole owner of `authorization` authentication and User Principal
  construction. It also owns the narrow decision to ignore one valid SDK `x-auth-id` after Project
  authentication.
- `x-auth-id` is authenticated User identity only when accompanied by `authorization`. Beside an
  authenticated direct Project-credential Principal when the `authorization` key is entirely
  absent, it is untrusted request context.
- Route policy remains the sole owner of authorization and sees the unchanged Project Principal.
- SDK, UI, protobuf, service configuration, middleware order, policy files, and database contracts
  do not change.

## Alternatives Rejected

- Remove `UserId` from the SDK and web-plugin API: rejected because it breaks the documented public
  client contract and fixes the wrong ownership layer.
- Treat every `x-auth-id` as a User credential attempt: rejected because the same header is already
  part of the documented Project SDK contract.
- Ignore every partial User credential: rejected because it would weaken malformed-credential
  rejection for public routes and for Organization or Service Principals.
- Allow arbitrary User selector fields beside a Project Principal: rejected because the SDK
  compatibility requirement covers only one nonblank `x-auth-id`.
- Extend the exception to HTTP path or query values: rejected because the SDK contract sends the
  identifier as a header and those sources are outside this correction.
- Change middleware order or add route-specific exceptions: rejected because authentication
  semantics are transport-wide and policy-independent.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Existing SDK and web-plugin requests using `x-api-key` with one `x-auth-id` authenticate as direct Project-credential Principals. Debugger User authentication remains unchanged. |
| Failure and recovery | Malformed SDK identifiers, partial User credentials, and actual mixed credentials still fail before handlers. Rolling back the middleware restores the current SDK denial. |
| Security and privacy | The SDK identifier is never trusted, resolved, or added to the Principal. Only the verified Project credential supplies identity and authority. Credential values remain unlogged. |
| Data and migration | N/A. No schema, stored data, credential, role, or migration changes. |
| Concurrency and resources | N/A. Request-local branching changes no goroutine, cache, connection, timer, or mutable shared state. |
| Operations and observability | Existing generic authentication failure logs remain. Successful SDK requests produce no new credential or identifier logs. |

## Rollout and Rollback

Deploy the shared middleware with services that consume it. No client deployment ordering or
compatibility window is required because the SDK contract is unchanged.

Stop rollout if a request carrying both `x-api-key` and `authorization` succeeds, a selector-only
request without a Project Principal succeeds, the Project Principal changes, or debugger User
authentication regresses. Roll back the middleware binary to restore the prior fail-closed SDK
denial. No data repair is required.

## Verification

Acceptance requires equivalent HTTP, unary gRPC, and streaming gRPC tests proving:

- direct Project-credential Principal plus one nonblank HTTP header or gRPC metadata `x-auth-id`
  and no `authorization` key preserves the Project Principal and invokes no User resolver;
- Project credential plus a complete User credential is rejected;
- delegated Project subject plus `x-auth-id` without `authorization` is rejected;
- `x-auth-id` without `authorization` or a direct Project-credential Principal is rejected;
- HTTP path and query `x-auth-id` remain rejected beside a Project Principal;
- blank and duplicate `x-auth-id` values are rejected, as are blank and duplicate `authorization`
  values beside a Project credential;
- organization or Project selectors without `authorization` are rejected; and
- valid User and Project credentials retain their existing behavior.

Run:

```bash
go test -count=1 ./pkg/middlewares/authentication
git diff --check
just agent-finalize "pkg/middlewares/authentication/context.go,pkg/middlewares/authentication/http.go,pkg/middlewares/authentication/http_test.go,pkg/middlewares/authentication/grpc.go,pkg/middlewares/authentication/grpc_test.go,rfcs/0110-runtime-authentication-continuity.md"
```

## Review and Approval

- Challenger: `gpt-5-6-sol` and `gpt-6-astra` independent review panel
- Outcome: Approved
- Resolved findings: The exception now requires direct Project-credential provenance and complete
  absence of `authorization`; rejection wording distinguishes a partial User credential from a
  valid User credential. Verification covers delegated Project subjects and malformed
  `authorization` values. The owner limited the HTTP exception to the SDK header, leaving path and
  query inputs outside the change.
- Open questions: None
- Approval reference: Repository owner authorized the narrow middleware scope on 2026-12-07 and
  explicitly excluded HTTP path and query behavior.
