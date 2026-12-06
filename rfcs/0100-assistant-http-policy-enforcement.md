# RFC 0100: Assistant HTTP Policy Enforcement

- Status: Accepted
- Owner: Access Management
- Approved by: Repository owner
- Date: 2026-11-30
- Supersedes: RFC 0099 only for Assistant HTTP policy enforcement

## Context

Assistant loads one embedded authorization policy and enforces it for native gRPC and gRPC-Web,
but its Gin chain performs Project, Organization, Service, and User authentication without applying
the HTTP policy. RFC 0099 intentionally excluded Assistant HTTP because seven live telephony ingress
routes establish call context after routing and are marked `disabled` in the embedded policy.

The repository owner has requested uniform policy middleware on the Assistant Gin chain. This is an
authorization and compatibility change because policy runs before handlers and therefore rejects
those telephony routes before they can reconstruct call-context authentication.

## Decision

Add `NewPolicyHTTPMiddleware` once after every Assistant HTTP credential middleware and before route
handlers. Reuse the same immutable Assistant policy already loaded for gRPC. The Gin chain becomes:

```text
Project -> Organization -> Service -> User -> HTTP policy -> handler
```

Every request reaching policy is evaluated by its canonical method and Gin route template. Public
routes remove any attached Principal, protected routes require the policy's actor, tenant, proof,
and permissions, disabled routes return `503 Service Unavailable`, and missing or invalid policy
returns `403 Forbidden`. Invalid supplied credentials continue returning `401 Unauthorized` before
policy, including on public and disabled routes. CORS preflight handling and Gin trailing-slash
redirects continue completing before policy. Other requests that do not match a registered Gin
route have no route template and fail closed with `403 Forbidden` instead of reaching Gin's default
`404 Not Found` response.

The seven telephony ingress routes currently marked `disabled` intentionally stop before handler
work and return `503 Service Unavailable` when no preceding authentication middleware rejects the
request. This RFC does not weaken those entries to `public` and does not add a call-context or
provider-capability authenticator.

## Contracts and Ownership

- `pkg/authentication/policy/v1/assistant-api.yaml` remains the sole route authorization source.
- `cmd/assistant` owns generic middleware construction and ordering, without route-specific logic.
- `pkg/middlewares/authentication.NewPolicyHTTPMiddleware` owns HTTP policy evaluation and status
  responses.
- Telephony handlers no longer receive HTTP requests while their route policies remain disabled.
- Native gRPC and gRPC-Web authentication and authorization behavior does not change.
- Public protobuf, SDK, credential, Principal, and database contracts do not change.

## Alternatives Rejected

- Retain RFC 0099 HTTP behavior: rejected because it leaves Assistant HTTP without uniform policy
  enforcement.
- Mark telephony ingress public: rejected because these routes perform side effects and public policy
  would remove authenticated Principal state without validating provider capability.
- Add a call-context or provider-capability authenticator first: rejected for this change because it
  is a separate protocol and trust-boundary design, not the requested middleware-only activation.
- Add policy inside individual handlers: rejected because authorization must run once after generic
  authentication and before handler side effects.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Protected Assistant REST routes begin enforcing their catalog. Seven telephony ingress routes return `503` after successful or absent authentication, stopping inbound call, event, callback, and context flows. Unmatched paths reaching policy return `403` instead of `404`; CORS preflight and Gin redirects retain their preceding behavior. |
| Failure and recovery | Invalid supplied credentials return `401` before policy. At policy, missing authentication returns `401`, denial or missing policy returns `403`, and disabled routes return `503`. Removing the middleware restores the prior handler-owned HTTP behavior. |
| Security and privacy | Registered routes reaching policy fail closed before handler side effects. This change adds no credential, Principal, authority, request-body, or provider-secret logging. Existing full-URL request logging is a separate limitation. Telephony policy is not weakened to preserve compatibility. |
| Data and migration | No schema or migration changes. Rejected terminal callbacks can leave internal call-context status and provider-side call state stale, requiring reconciliation after an interrupted rollout. |
| Concurrency and resources | The policy is immutable and adds no goroutine, timer, connection, cache, or mutable shared state. Requests rejected before handlers allocate fewer resources. |
| Operations and observability | Operators must monitor HTTP `401`, `403`, and `503` by route. Rollout must stop on an unexpected protected-route denial or any requirement to preserve telephony ingress. |

## Rollout and Rollback

Deploy Assistant independently after exercising public, allowed, denied, disabled, and unmatched
HTTP requests in a production-like environment. Announce the telephony ingress outage, pause every
applicable call-initiation path, and drain active calls plus pending terminal callbacks before
activation. Stop rollout on an admitted request without required policy, an unexpected denial
outside the documented routes, or a requirement to keep phone flows active. Reconcile both provider
state and internal call-context status for any call interrupted despite the drain.

Record a verified Assistant image digest that retains RFC 0099 gRPC and gRPC-Web enforcement before
deployment. Rollback restores only that image or removes the HTTP policy middleware from the same
RFC 0099-enforcing base and redeploys. If neither is available, keep affected ingress disabled until
a compliant image is ready. Re-enable provider traffic only after all seven telephony routes have
returned to their prior behavior and interrupted call state is reconciled. There is no data
migration rollback.

## Verification

Acceptance requires:

- the Assistant Gin chain applies policy exactly once after all four credential middleware;
- public, allowed, missing-credential, invalid-credential, denied-permission, disabled,
  missing-policy, and unmatched requests return the documented status and only admitted requests
  reach handlers;
- invalid credentials return `401` before public, disabled, and missing-policy decisions, while CORS
  preflight requests and Gin trailing-slash redirects retain their preceding behavior;
- each registered Assistant HTTP route has exactly one embedded policy entry;
- all seven telephony ingress routes return `503` without handler work;
- native gRPC and gRPC-Web middleware ordering remains unchanged; and
- focused tests, race tests, style checks, and scoped finalization pass.

Run:

```bash
go test -count=1 ./cmd/assistant ./api/assistant-api/router ./api/assistant-api/api/... ./pkg/authentication/policy ./pkg/middlewares/authentication
go test -race -count=1 ./cmd/assistant ./pkg/middlewares/authentication
git diff --check
just agent-style-check
just agent-finalize "cmd/assistant/assistant.go,cmd/assistant/service_test.go,rfcs/0100-assistant-http-policy-enforcement.md"
```

## Review and Approval

- Challenger: Independent GPT-6 Astra compatibility reviewer and GPT-5.5 security reviewer
- Outcome: Approved
- Resolved findings: Documented authentication, CORS, and redirect precedence; constrained rollback
  to RFC 0099-enforcing images; required active-call and terminal-callback drain plus internal-state
  reconciliation; qualified the existing sensitive-logging limitation.
- Open questions: None
- Approval reference: Repository owner request on 2026-11-30 to add the Assistant HTTP policy
  middleware directly after authentication
