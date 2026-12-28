# RFC 0141: Launch Catalog Seeding Only

- Status: Accepted
- Owner: Web API billing
- Approved by: Owner instruction and independent challenger /root/proto_contract_challenge (2026-12-26)
- Date: 2026-12-26
- Supersedes: RFCs 0126, 0132 and 0133 Launch subscription backfill, bootstrap bookkeeping and previous-plan restoration; RFC 0140 retention of that bookkeeping and subscription migration DML only

## Context

The owner confirms there are no previous customers to migrate. The unpublished Launch
migration unnecessarily copies subscription rows into `billing_launch_bootstrap`, tracks
previous plans, creates missing subscriptions, and restores or deletes them on rollback.
Organization creation already creates a Launch subscription in its own transaction.

## Decision

Keep migration 000022 as catalog seeding only and rename its files from
`bootstrap_launch_billing_catalog` to `seed_launch_billing_catalog`.

Remove the bootstrap table and snapshots, all subscription backfill and reassignment,
and all subscription restoration or deletion on rollback. Lock only the three catalog
tables the seed changes. Preserve the current plan, quota and price seed statements,
including the default-plan switch and Enterprise catalog configuration. Historical
migrations 000018 and 000019 remain unchanged.

The down migration removes only the catalog entries owned by this seed and reverses its
catalog configuration changes. It does not move customers to another plan or delete
subscriptions. Existing foreign keys reject removal of a plan that is still referenced;
the transaction rolls back its preceding catalog changes if that occurs.

## Contracts and Ownership

Web API billing owns the catalog seed. Organization creation owns new subscriptions and
continues selecting the active default Launch plan. APIs, provider behavior and UI
contracts remain unchanged. No application references the bootstrap table. Operators
apply the schema and catalog before starting organization creation.

## Alternatives Rejected

- Keep historical snapshots and customer conversion: the owner confirms that there is
  no previous customer population requiring that logic.
- Delete catalog seeding entirely: Launch creation and the package UI still require
  plans, allowances and the sales display price.
- Rewrite already committed migrations or invent a replacement tracking table: exceeds
  the focused cleanup and retains unnecessary migration complexity.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Catalog values and public contracts are unchanged. No prior customer conversion is offered under the owner's fresh-deployment premise. |
| Failure and recovery | Catalog constraints and the transaction still apply. Rollback fails if a seeded plan is referenced rather than rewriting subscriptions. |
| Security and privacy | No customer snapshots are stored. Existing actor attribution, tenant authorization and application subscription ownership remain unchanged. |
| Data and migration | Removes a proposed table and customer DML before deployment. This task does not change any database; old installed bootstrap tables are not removed by source edits. |
| Concurrency and resources | Locks are limited to catalog tables. No subscription writes, background work or new mutable resource is added. |
| Operations and observability | The migration name reflects catalog seeding. Operators must use a separate explicit plan if an installation actually has previous customer subscriptions to convert. |

## Rollout and Rollback

Revise the unpublished migration pair before deployment, retaining version 000022 and
the existing schema order. Do not execute SQL in this task. Application startup must
follow catalog seeding. Source rollback restores the prior files. Database rollback
removes the seed only when its plans are unreferenced; it performs no customer restoration.

## Verification

- Verify the organization create service already inserts a subscription for the active
  default Launch plan.
- Compare the retained catalog DML with the earlier seed. Search the new pair for
  bootstrap tables, subscription DML and procedural SQL; none may remain.
- Run `python3 bin/validate-rfc-layout` and scoped whitespace checks.
- Obtain independent challenge and frozen-source review. Automated SQL parsing is
  unavailable; tests, database execution and `just agent-finalize` remain paused.

## Review and Approval

- Challenger: /root/proto_contract_challenge, independent read-only review
- Outcome: Approved
- Resolved findings: No blocking findings. Catalog DML remains unchanged; organization creation owns subscriptions and existing foreign keys protect referenced plans on rollback.
- Open questions: None
- Approval reference: Owner statement on 2026-12-26 that there was no previous customer setup to migrate; independent challenge in /tmp/rapida-launch-catalog-seed/challenge.md.
