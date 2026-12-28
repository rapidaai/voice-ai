# RFC 0135: Billing Controller Validation

- Status: Accepted
- Owner: Web API billing
- Approved by: Owner instruction and independent reviewer Codex (2026-12-26)
- Date: 2026-12-26
- Supersedes: RFC 0132 conditional webhook registration and billing foundation validation ownership only

## Context

The owner requested all billing foundation validation in the controller, clean persistence
services, and webhook registration without provider checks in the router. The current
router conditionally registers Stripe and the service validates Launch and binding identity.
The webhook and deployment binding are not activated in this workspace.

## Decision

Register POST /v1/billing/:provider/webhook/ unconditionally. The HTTP policy uses this same
route template with public admission. The controller compares the provider path parameter
with deployment configuration and rejects unsupported or mismatched providers with 400
before verification or persistence. The path never selects a gateway or overrides deployment
configuration. Stripe remains the only implemented provider.

The billing controller owns provider configuration, signature and envelope validation,
Launch readiness and binding identity comparison. The provider client performs remote reads
and transport decoding. Persistence services only retrieve catalog/binding facts, insert the
singleton binding, and insert deduplicated webhook receipts. Remove CheckLaunchCatalog.

First binding remains conditional on billing.enabled. The controller owns a short local
transaction around catalog retrieval, inline validation and singleton insertion. Services
use the existing transaction context and retain catalog row locks through that transaction.
Provider network calls occur before entering it. The insert uses ON CONFLICT DO NOTHING and
returns the stored singleton; the controller compares all fields before marking intake ready,
including when another process won insertion. Existing binding identity is immutable in SQL.
No generic validation callbacks or new transaction abstraction are introduced.

## Contracts and Ownership

- The router registers the route; the controller decides whether each request is admissible.
- Stripe's existing /v1/billing/stripe/webhook/ URL still matches the generic route.
- Unknown or unconfigured provider paths now reach the controller and fail without a write.
- Deployment configuration remains authoritative. Registering a route does not add Razorpay support.
- The controller owns startup validation and the first-binding transaction; services own queries
  and persistence. Database constraints, actor attribution and immutable identity guards remain.
- Body size and time bounds cover every response path. Receipt storage remains bounded by its
  child context and the parent request's remaining lifetime, rather than a guaranteed extra budget.

## Alternatives Rejected

- Conditional provider routes: contradicts the owner's requested router/controller separation.
- Validation callbacks passed to the service: hides controller flow and adds an unnecessary abstraction.
- Validate catalog outside a transaction: would release the existing locks before binding insertion.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | The Stripe URL is unchanged. Other provider paths return a controlled 400 instead of depending on router admission. Internal service methods are unpublished and change without aliases. |
| Failure and recovery | Any validation, transaction or provider failure leaves intake unready. Authentication stays local. Existing matching bindings still receive events when new actions are disabled. |
| Security and privacy | A generic public route increases reachable paths, not gateway authority. Controller checks precede signature verification and writes; signatures, mode and provenance remain mandatory. No raw payload is stored. |
| Data and migration | No schema or catalog value changes. Immutable binding, receipt deduplication and trusted service actors retain their SQL enforcement. |
| Concurrency and resources | Catalog reads and insertion share one controller-owned transaction. Unique conflicts return the winning immutable row for comparison. No remote call occurs while holding the catalog locks. Existing request deadlines remain. |
| Operations and observability | Existing safe errors report invalid requests and disabled intake. Operators retain backend provider selection and restart recovery. |

## Rollout and Rollback

Deploy controller, route and policy changes together. No database or provider setup is run in
this increment. Hosted operations remain disabled. Source rollback restores prior routing
and ownership while keeping persisted bindings and receipts. Do not alter immutable provenance.

## Verification

- Cover generic route matching, unsupported and mismatched providers, signature/envelope
  failures, catalog validation, concurrent insert comparison, bounded intake and no-write paths.
- Retain persistence coverage for immutable insertion, duplicate receipts and database failures.
- Run gofmt, scoped git diff --check, python3 bin/validate-rfc-layout and go build ./api/web-api/... ./cmd/web ./pkg/errors ./pkg/authentication/policy.
- Compile affected test packages with go test -c. Do not execute tests while the owner's pause
  remains active. Runtime PostgreSQL and provider checks and just agent-finalize remain pending.

## Review and Approval

- Challenger: Codex /root/proto_contract_challenge
- Outcome: Approved
- Resolved findings: No blocking findings. Existing configuration-loader validation remains unchanged.
- Open questions: None
- Approval reference: Owner instruction on 2026-12-26 to move validation into controllers and receive all provider paths without router checks; independent Codex approval of decision digest f6f30fda3f11c89b4314105c709b6940dfeec82b19f6cf3cbc4006f45ec76d24. This update records approval metadata only.
