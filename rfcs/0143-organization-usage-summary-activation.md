# RFC 0143: Organization usage summary activation

- Status: Accepted
- Owner: Billing and organization maintainers
- Approved by: Independent reviewer /root/proto_contract_challenge
- Date: 2026-12-26
- Supersedes: RFC 0142 route activation timing; RFC 0126 section D utilization presentation only

## Context

The billing month selector changes only a label, while utilization displays raw processing
events. The summary RPC is already published but has no handler and is explicitly disabled.
The owner requests working monthly usage and asks us to choose aggregated or individual rows.

## Decision

Implement the published criteria-based summary contract and enable it for organization billing
readers. Aggregate in the database by project, usage type, and unit using SUM and COUNT.
Billing shows recorded processing totals for the selected UTC month. Expanding a project fetches
that project's summary for the selected range. Raw event APIs remain unchanged.

UI may convert nanoseconds to seconds for readability. Processing time must never be described
as connected minutes or priced as usage. Unmeasured measures retain the exact RFC 0126 list.
Missing rows mean no usage recorded, not zero. Package allowances stay separate from measured usage.

## Contracts and Ownership

- No protobuf or SDK contract changes. ProductUsage controller owns authentication and criteria
  validation: projectId, usageType, unit support equality; occurredAt requires one >= and one <
  bound in RFC3339, start before end, at most 366 days. Reject unknown, duplicate, empty, or
  unsupported criteria. At most five criteria. Project IDs are positive signed-bigint values.
- The service owns tenant-scoped queries and returns entities; the controller uses the common
  cast utility. For a requested project, a tenant-scoped lookup returning no project maps to
  InvalidArgument in the controller. Database failures map to Internal; cancellation/deadline
  propagate through gRPC. No service authentication or request-validation helpers.
- Policy requires a user, organization context, and organization.billing.read, matching the
  existing organization usage list. No project credential access to organization totals.
- Database aggregation reads the entire selected range, without a raw-row LIMIT that would
  silently undercount. Its output is grouped totals, not a paginated event list. Existing raw
  list pagination is unchanged. No new schema or provider operation.
- Billing UI owns pending/error/empty states and rejects stale responses after month or tenant
  changes. Packages show Launch, Scale, Grow, and a separate Enterprise offering; historical
  Free is only shown as the actual current subscription, never another offered package.

## Alternatives Rejected

- Sum one page of events: silently undercounts. Fetch all pages: unbounded client work and
  inconsistent snapshots. The existing summary contract is the correct boundary.
- Rename processing time to connected minutes: these are different measurements.
- Rewrite existing Free subscriptions: the owner removed backfill; presentation needs no data write.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Previously disabled RPC becomes available under its published contract; raw APIs unchanged. |
| Failure and recovery | Failed loads show retry; stale responses cannot replace the selected period. Overflow fails instead of returning partial totals. |
| Security and privacy | Organization comes only from Principal; requested project lookup and aggregation are tenant scoped. |
| Data and migration | Read-only aggregation. No database migration or existing subscription rewrite. |
| Concurrency and resources | Maximum 366-day range; database groups rather than shipping events. Context cancellation propagates. |
| Operations and observability | Controller logs database failures without exposing details to clients. No payment or metering activation. |

## Rollout and Rollback

Deploy handler and permission policy together, then the UI. Revert both to restore the disabled
endpoint, or roll back the UI independently. No persisted changes. Billing maintainers own rollout.
Tests remain paused by explicit owner instruction; this change is not approved for release until
required verification runs and passes.

## Verification

- Source tests cover tenant isolation, project mismatch, exact range edges, multiple event sums,
  criteria rejection, empty results, service failure, and policy allow/deny.
- UI source tests cover empty invoices versus filtered emptiness, package filtering, monthly
  requests, stale responses, and grouped project usage. Existing common primitives are reused.
- Allowed now: `go build ./api/web-api/... ./pkg/authentication/policy/... ./pkg/errors/...`,
  `cd ui && node_modules/.bin/tsc --noEmit --pretty false`, `python3 bin/validate-rfc-layout`.
- Deferred: focused Go/Jest/browser tests and `just agent-finalize` on changed paths. Exact
  scope and commands are recorded in `/tmp/rapida-billing-screen-fixes/plan.md`.

## Review and Approval

- Challenger: /root/proto_contract_challenge, independent read-only design review
- Outcome: Approved
- Resolved findings: No blocking design findings
- Open questions: None
- Approval reference: /tmp/rapida-billing-screen-fixes/challenge.md, 2026-12-26. Source implementation and deferred runtime verification remain separate gates.
