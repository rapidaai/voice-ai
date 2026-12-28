# RFC 0139: Flat Organization Audit Migration

- Status: Accepted
- Owner: Web API organization
- Approved by: Owner instruction and independent challenger /root/proto_contract_challenge (2026-12-26)
- Date: 2026-12-26
- Supersedes: RFC 0130 database mutation trigger and procedural rollback guards; RFC 0133 organization audit mutation and history rollback guards only

## Context

The owner requests removal of `organization_audit_events_preserve_history` and a flat
migration. The unpublished migration creates a PL/pgSQL function and trigger, and its
rollback uses an anonymous block to reject existing audit or contact data.

## Decision

Use plain SQL DDL for the organization contact and audit migration in both directions.
Remove the history trigger, its function, and the procedural rollback block. Keep the
transaction, lock timeout, rollback table lock, columns, constraints, and indexes.

Audit writers continue to append events through the existing application API. The
database no longer rejects direct UPDATE, DELETE, or TRUNCATE through this trigger.
There is no replacement function, trigger, or application mutation API.

## Contracts and Ownership

Web API organization continues to own event creation and listing. ActorAudit columns,
creation timestamps, summaries, tenant authorization, public protos and UI contracts
are unchanged. Database operators own direct SQL access and preservation of data before
rollback. The down migration drops the audit table and contact columns without a
procedural check for existing data.

## Alternatives Rejected

- Retain or replace the trigger: conflicts with the requested flat migration.
- Retain the anonymous rollback block: leaves procedural migration logic.
- Add a corrective migration now: this changes the unpublished migration proposal;
  no existing database is being migrated by this task.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Public contracts and application writers are unchanged. Existing databases with the old trigger are not altered by editing this source. |
| Failure and recovery | Up and down remain transactional. Down no longer rejects populated rows; operators must preserve required data before rollback. |
| Security and privacy | Tenant authorization and summary privacy remain. Direct SQL writers can mutate history subject to remaining constraints and database privileges. |
| Data and migration | No database is changed in this task. Future down execution removes audit history and contact columns without a data-presence guard. |
| Concurrency and resources | Existing transaction, lock timeout and rollback lock remain. No additional connection, lock owner or worker is added. |
| Operations and observability | Operators no longer receive immutable-history trigger errors. Application events and attribution retain their current behavior. |

## Rollout and Rollback

Revise the unpublished migration before deployment. Do not apply SQL or inspect customer
data in this task. A database already using the old migration needs a separate deployment
change; this source edit does not remove an installed trigger. Source rollback restores
the prior files. Before any future down execution, the operator preserves needed audit
and contact data.

## Verification

- Inspect the up/down pair for matching table and column creation/removal, with no stored
  function, trigger, or anonymous procedural block.
- Compare the retained SQL statements with the prior migration. The earlier temporary
  pglast installation is no longer available; automated SQL parsing remains unverified.
- Run `python3 bin/validate-rfc-layout` and scoped whitespace checks.
- Independently review the frozen source diff. Tests, database up/down execution and
  `just agent-finalize` remain paused under the owner's instruction.

## Review and Approval

- Challenger: /root/proto_contract_challenge, independent read-only review
- Outcome: Approved
- Resolved findings: No blocking findings. Clarified that supersession includes RFC 0133 organization audit history rollback guards.
- Open questions: None
- Approval reference: Owner request to remove the history trigger/function and use a flat migration on 2026-12-26; independent challenge recorded in /tmp/rapida-flat-org-migration/challenge.md.
