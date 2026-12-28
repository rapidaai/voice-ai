# RFC 0142: Disabled Organization Usage Summary Policy

- Status: Accepted
- Owner: Web API authorization
- Approved by: Owner instruction and independent reviewer Codex (2026-12-26)
- Date: 2026-12-26
- Supersedes: RFC 0126 usage-summary route activation timing only

## Context

GetOrganizationUsageSummary is published and registered through generated gRPC code,
but its controller is not implemented. The missing route policy currently returns
PermissionDenied and violates the exact registered-route inventory. The owner requested
the policy correction following the joint Codex and Claude review.

## Decision

Declare the RPC with authorization: disabled, matching other pending RPCs. Do not enable
the organization.billing.read policy until the summary implementation is ready. Leave the
proto, SDK, controller and pagination behavior unchanged in this correction.

## Contracts and Ownership

- The Web API policy catalog owns admission. The registered method remains unavailable.
- Calls reaching policy middleware return Unavailable instead of PermissionDenied.
- No caller gains access, and no handler, database or provider operation is enabled.
- The future implemented summary retains its approved organization.billing.read contract.

## Alternatives Rejected

- Add a permission policy immediately: admits callers to an unimplemented handler.
- Leave the policy absent: breaks the repository's complete route inventory standard.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Disabled-route status changes from PermissionDenied to Unavailable; the RPC has no working implementation to preserve. |
| Failure and recovery | The shared policy middleware rejects the call before the handler. Activation requires a separate implementation change. |
| Security and privacy | Access remains denied for every actor; no tenant data becomes reachable. |
| Data and migration | N/A: no schema, data or provider changes. |
| Concurrency and resources | N/A: a static route entry adds no mutable state or resource lifetime. |
| Operations and observability | The route becomes an explicit disabled operation in the inventory and middleware logs. |

## Rollout and Rollback

Ship the policy entry with its test expectations when required verification is allowed.
Reverting this correction restores the prior missing-policy denial and inventory gap.
No deployment or provider operation is part of this task.

## Verification

Cover explicit disabled admission in the policy package and add the RPC to the existing
router disabled-rule matrix. Inspect the generated route inventory and shared paginator.
Run gofmt on changed test files, scoped git diff --check, and
python3 bin/validate-rfc-layout. Tests and just agent-finalize remain paused by the owner;
source review does not authorize release. Exact deferred commands are in the task plan.

## Review and Approval

- Challenger: Codex /root/proto_contract_challenge
- Outcome: Approved
- Resolved findings: No blocking findings. Pagination remains unchanged.
- Open questions: None
- Approval reference: Owner request to add the policy after the combined API review;
  independent challenge recorded in /tmp/rapida-usage-summary-policy/challenge.md.
