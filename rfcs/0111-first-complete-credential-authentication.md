# RFC 0111: First Complete Credential Authentication

- Status: Superseded
- Owner: Access Management
- Approved by: Repository owner
- Date: 2026-12-07
- Supersedes: RFC 0054 and RFC 0059 only for partial credentials, credential conflicts, and
  missing resolver behavior; RFC 0110 in full
- Superseded by: [RFC 0112](0112-direct-credential-extraction.md)

## Context

The current transport middleware treats partial credentials as authentication failures and rejects
any credential input after another middleware has attached a Principal. This requires every
credential middleware to understand conflict behavior and caused the documented Project SDK shape,
`x-api-key` with an `x-auth-id` end-user identifier, to fail in User middleware.

The narrow RFC 0110 exception preserves that SDK request but adds Project-provenance and transport
shape conditions to User middleware. The repository owner selected a simpler model: each middleware
authenticates only one complete credential, otherwise it passes control unchanged. Route policy
remains responsible for deciding whether a request without a Principal may reach the handler.

Because middleware order selects the first complete credential, every service must use the same
order. Web currently installs User before Service while Assistant, Endpoint, and Integration install
Service before User.

## Decision

Use this fixed authentication order for HTTP, unary gRPC, and streaming gRPC:

```text
Project -> Organization -> Service -> User -> Policy
```

Each credential middleware uses linear guard clauses:

1. If the request is canceled or expired, stop with the existing context status.
2. If a Principal is already attached, continue without inspecting credentials or calling a
   resolver.
3. Extract the middleware's required credential fields using existing HTTP source precedence or
   gRPC metadata rules.
4. If every required field does not have exactly one selected nonblank value, continue without a
   Principal and without calling a resolver.
5. If the required fields are complete, validate optional fields, resolve the credential, attach
   the Principal, and continue. Resolver rejection remains Unauthenticated.

Required fields are:

| Credential type | Required fields |
| --- | --- |
| Project | `x-api-key` |
| Organization | `x-org-key` |
| Service | `x-internal-service-key` |
| User | `authorization` and `x-auth-id` |

Blank, duplicate, or partial required fields therefore behave like absent authentication. A public
policy may admit the request; a protected policy returns Unauthenticated because no Principal was
created. Once a complete User credential is selected, supplied organization and Project selectors
retain their existing validation and tenant-selection behavior.

When more than one complete credential type is supplied, the first type in the fixed order creates
the Principal and every later middleware passes through. There is no credential-conflict error or
Principal replacement. If the first complete credential is invalid and its resolver rejects it,
authentication stops and does not fall back to a later credential.

A nil or typed-nil resolver rejects only when its middleware receives a complete credential. It does
not reject requests that already have a Principal or do not contain a complete credential for that
middleware.

## Contracts and Ownership

- Each credential middleware owns completeness, validation, resolver invocation, and Principal
  attachment for its credential type.
- Middleware order owns deterministic selection when multiple complete credential types are
  supplied. Every service uses the fixed order in this RFC.
- The first attached Principal is immutable for the remainder of the request.
- Route policy remains the sole owner of public, protected, disabled, unknown-route, actor, tenant,
  and permission decisions.
- Resolvers remain the owners of credential verification. A complete but invalid credential is not
  converted into anonymous access.
- SDK, protobuf, credential storage, database, route policy, and resolver contracts do not change.

## Alternatives Rejected

- Keep RFC 0110's Project-specific User middleware exception: rejected because it adds special-case
  provenance and transport logic to a generic credential middleware.
- Reject every partial credential before policy: rejected because policy already owns whether a
  request without a Principal is admissible.
- Reject multiple complete credential types: rejected because the selected model preserves the
  first Principal and skips later credential middleware.
- Add a separate credential-selection middleware: rejected because the fixed middleware order and
  existing Principal guard provide deterministic selection with fewer moving parts.
- Let each service retain its current order: rejected because identical requests could resolve to
  different Principals across services.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Project SDK and web-plugin requests authenticate as Project without a special User exception. Debugger User credentials remain valid. Partial credentials may now reach public handlers without a Principal. |
| Failure and recovery | Complete invalid credentials still fail Unauthenticated. Incomplete credentials defer to policy. Multiple complete credentials select the first fixed-order type. Rolling back restores strict partial and conflict rejection. |
| Security and privacy | Authorization still uses only a resolver-verified Principal. Partial fields grant no identity or authority. A caller with multiple valid credentials can choose only among credentials it already possesses, with deterministic Project-first precedence. Credential values remain unlogged. |
| Data and migration | N/A. No schema, stored data, credential, role, or migration changes. |
| Concurrency and resources | N/A. Request-local guards change no goroutine, cache, connection, timer, or shared mutable state. Skipped middleware performs fewer resolver calls. |
| Operations and observability | Authentication failures decrease for partial and later credentials. Protected routes still expose missing authentication through policy. Existing resolver and policy denial logs remain. |

## Rollout and Rollback

Deploy the shared middleware and standardized Web ordering together. Other services already use the
selected order. No client deployment or data migration is required.

Stop rollout if middleware replaces an attached Principal, invokes a resolver for an incomplete
credential, falls back after rejecting a complete credential, services use different ordering, or
protected policy admits a request without a Principal. Roll back the middleware and Web wiring
together to restore RFC 0059 behavior. No data repair is required.

## Verification

Acceptance requires equivalent HTTP, unary gRPC, and streaming gRPC coverage proving:

- every credential type authenticates one complete valid credential;
- absent, blank, duplicate, and partial required fields skip resolver work and defer to policy;
- an existing Principal bypasses every later credential middleware without replacement;
- a complete rejected credential returns Unauthenticated without fallback;
- valid and invalid optional User tenant selectors retain their current behavior;
- public policy admits and shadows requests without a Principal, while protected policy returns
  Unauthenticated;
- multiple complete credentials select the first type in the fixed order; and
- nil and typed-nil resolvers reject complete credentials but are bypassed for incomplete
  credentials and requests with an existing Principal, equivalently across HTTP, unary gRPC, and
  streaming gRPC; and
- Assistant, Endpoint, Integration, and Web install the same authentication order before policy.

Run:

```bash
go test -count=1 ./pkg/middlewares/authentication
go test -count=1 ./cmd/assistant ./cmd/web ./cmd/integration ./cmd/endpoint
git diff --check
just agent-finalize "pkg/middlewares/authentication/context.go,pkg/middlewares/authentication/http.go,pkg/middlewares/authentication/http_test.go,pkg/middlewares/authentication/grpc.go,pkg/middlewares/authentication/grpc_test.go,cmd/web/web.go,cmd/web/service_test.go,rfcs/0110-runtime-authentication-continuity.md,rfcs/0111-first-complete-credential-authentication.md"
```

## Review and Approval

- Challenger: `gpt-5-6-sol` and `gpt-6-astra` independent review panel
- Outcome: Approved
- Resolved findings: Verification now requires the complete, incomplete, and existing-Principal
  matrix for nil and typed-nil resolvers across every transport.
- Open questions: None
- Approval reference: Repository owner approved first-complete credential authentication and
  consistent service ordering on 2026-12-07; the corrected RFC challenge was approved by both
  reviewer families on 2026-12-07.
