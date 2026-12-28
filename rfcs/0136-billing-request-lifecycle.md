# RFC 0136: Billing Request Lifecycle

- Status: Accepted
- Owner: Web API billing
- Approved by: Owner instruction and independent reviewer Codex (2026-12-26)
- Date: 2026-12-26
- Supersedes: RFC 0135 startup verification and catalog admission; RFC 0132 billing enablement flag

## Context

The owner requested optional billing configuration without an Enabled flag, ordinary
controller construction in WebApiRoute, and removal of Initialize and unnecessary validation.
AppRunner currently constructs and initializes a special controller, scans the Launch catalog,
and caches readiness before HTTP serving. Billing provider state has not been activated here.

## Decision

Billing configuration presence is the sole activation signal. Omitted or null billing disables
provider activity. Remove Enabled, Initialize, startup catalog admission, cached binding ID,
and the extra AppRunner controller field and router argument. WebApiRoute constructs the
controller alongside the other controllers. Construction performs no database or provider I/O.

The controller authenticates and validates each supported webhook before provider or database
work. It then reads the immutable binding and the configured provider identity under the
request's existing bounded context. If no binding exists, insert the verified identity with
ON CONFLICT DO NOTHING and read the winning row. Compare provider, merchant, environment and
mode before recording the deduplicated event. No startup phase, catalog scan, controller-owned
transaction, global readiness state, or validation utility is needed. Catalog migrations remain
the owner of Launch setup. Remove the unused GetDefaultPlanCatalog service method.

## Contracts and Ownership

- Router construction follows existing HTTP controller patterns; the callback URL is unchanged.
- Config presence selects billing, and billing.provider selects the deployment adapter. Razorpay
  configuration remains available, but only Stripe has a runtime adapter in this increment.
- The controller owns request authentication and binding comparison; services query and persist.
- Signature, envelope, request limits, nonempty signing secret and service actor checks remain.
- Supported authenticated events resolve provenance before recording. Unsupported signed events
  retain the existing 204 without writes. Provider or storage failure returns 503 for retry.
- Hosted payment operations and event processing remain deferred; this only records receipts.

## Alternatives Rejected

- Calling Initialize inside the constructor: retains the startup behavior the owner removed.
- Trusting a fixed binding ID without checking the merchant: can attach receipts to a different account.
- Caching verification with locks or once-only state: adds lifecycle and retry complexity without need.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | New unactivated configuration drops enabled. Presence configures billing; absence disables it. The HTTP route and response contract remain. |
| Failure and recovery | Provider verification happens during authenticated requests. A failure returns 503 and a later delivery retries without restarting the application. |
| Security and privacy | No provider or persistence work precedes signature and event validation. Empty signing keys remain rejected. Only verified identity and event references are stored, with safe error codes. |
| Data and migration | No schema change. Existing immutable binding constraints and receipt deduplication remain. Launch migrations own catalog setup; webhook intake no longer validates plan allowances. |
| Concurrency and resources | Requests use local binding state. Atomic singleton insertion returns the winning row for comparison. Provider identity reads add latency per supported callback within the existing request deadline. |
| Operations and observability | App startup has no billing side effects. Omit billing to disable intake; re-add matching credentials to resume. Request failures log codes without secrets. |

## Rollout and Rollback

Deploy config and controller changes together after existing billing migrations. Remove the
obsolete enabled key from deployment configuration. No provider writes or migration execution
are part of this change. Removing billing disables provider operations and preserves stored
records. Source rollback can restore prior initialization using the same immutable binding.

## Verification

Cover optional config, first/existing/conflicting bindings, provider and database failures,
signature and envelope rejection before side effects, context deadlines and route construction.
Retain persistence concurrency, actor, duplicate receipt and cancellation coverage.
Run gofmt, scoped git diff --check, python3 bin/validate-rfc-layout, go build ./api/web-api/... ./cmd/web,
and go test -c for the changed packages. Tests and just agent-finalize remain paused by the owner.

## Review and Approval

- Challenger: Codex /root/proto_contract_challenge
- Outcome: Approved
- Resolved findings: No blocking findings. One bounded request context covers provenance and receipt persistence.
- Open questions: None
- Approval reference: Owner instructions on configuration presence and removal of Initialize; independent Codex approval of decision digest 7e516a3f9396dae88372fc21b08a4cb368008e2c2d1c1edfe4a0a86b36d1609f.
