# RFC 0133: Billing Actor Audit Alignment

- Status: Accepted
- Owner: Web API organization and billing
- Approved by: Owner instruction and independent reviewer Codex (2026-12-20)
- Date: 2026-12-20
- Supersedes: RFCs 0126, 0130 and 0132 persisted actor column names and attribution only

## Context

The owner requested correction of the audit convention gaps in the proposed organization
and billing schema. `pkg/models/gorm/audited.go` defines Mutable as record status plus four
actor columns, and ActorAudit as the same actor columns without record status. None of the
nine new tables in unapplied migrations 000020-000022 has all four columns. Existing billing
plans and quotas also lack them; subscriptions already use Mutable.

## Decision

Use the existing ActorAudit column contract on all nine new tables and on billing plans and
quotas: `created_actor_type varchar(32)`, `created_actor_id bigint`,
`updated_actor_type varchar(32)` and `updated_actor_id bigint`. No new shared base type,
extra record status, duplicate actor pair or change to billing states is needed.

Replace `actor_type` and `actor_id` on organization audit events and billing operations with
the creation pair. Preserve creation attribution in the existing account, operation,
effect and webhook identity guards. Immutable organization audit events and deployment
bindings retain their mutation guards and require both update actor columns to remain NULL.
ActorAudit does not imply that an immutable record becomes editable.

Creation type is NOT NULL with no permanent default. Known types are user, project,
organization, service and system, each requiring a non-NULL positive ID. Explicit
`unknown` with NULL ID is allowed only as a migration/backfill representation, following
existing migration conventions. Runtime writers must supply a trusted known actor.
The update pair is either both NULL, or a supported known type and non-NULL positive ID.
Unknown update actors, partial pairs, zero IDs and negative IDs are rejected.

Organization event creation remains limited to user, service or system with a positive ID.
Operation creation remains user-only with a positive ID. Recovery keeps that initiating
user and records the worker in the update pair. Provider events, projections and effects
use the trusted service/system identity of their writer; provider customer/event IDs are
never actor IDs. Missing runtime identity must fail the write rather than invent an actor.
Provisioning such trusted background identities remains a prerequisite for later gateway
implementation, without adding configuration or authentication changes in this scope.

The public audit event remains unchanged: actorType/actorId are projections of the creation
pair. System events expose actorId 0 as before; the positive stored system identity is not
exposed. An actorId=0 criterion selects created_actor_type=system. A positive actorId
criterion matches the stored creation ID only for user/service events. Update the database
actor index to use created_actor_id. Preserve all protobuf field numbers and privacy rules.

Existing BillingPlan and BillingPlanQuota embed `gorm_model.ActorAudit` alongside Audited.
BillingSubscription keeps Audited plus Mutable; do not embed ActorAudit twice. New runtime
entities and writers remain deferred. Their migration columns now match the shared model.
Existing timestamps, keys, statuses and provider references retain their separate meanings.

### Migration attribution and rollback

Add catalog actor columns in unapplied 000021, backfill historical plans/quotas explicitly
as unknown/NULL, and remove any temporary creation default. Do not edit applied 000018 or
000019. Use explicit unknown/NULL creation attribution for 000022's new plan, quota,
display-price and bootstrap-bookkeeping rows, without a fabricated system ID. Update actor
pairs remain NULL for these migration statements because no authenticated writer exists.
The bookkeeping snapshot construction remains part of one migration, not an application edit.

Preserve the preexisting actor fields on existing subscriptions when changing their plan.
Keep explicit unknown/NULL on newly bootstrapped subscriptions as already implemented.
Seeded financial amounts, quotas, ownership and restoration rules remain unchanged.

Before 000021 removes catalog actor columns, refuse rollback if any plan/quota has attribution
other than the migration's unknown/NULL creation and NULL update pair. Before 000022 restores
or deletes owned catalog rows, require those same actor values for the three legacy plans,
the three new plans, owned quotas and the Grow display price. Refuse removal of bootstrap
bookkeeping if its actor fields differ. Existing snapshot, provider activity and immutable
history rollback guards remain. Thus rollback never silently discards a real actor.

## Contracts and Ownership

Shared GORM types remain the source of field names, types and JSON hiding. Organization
writers own event attribution. Billing writers own account, catalog, invoice and operation
attribution, and update attribution in the same transaction as the business change. SQL
enforces actor pairs and immutable creation identities where existing guards already apply.
Migration owners alone use explicit unknown attribution for seed/backfill work.

## Alternatives Rejected

- Add Mutable everywhere: introduces unrelated record lifecycle state and invoice-status conflicts.
- Keep custom actor fields alongside ActorAudit: duplicates the initiating actor.
- Use system ID 0 in storage: violates the existing durable actor-ID convention.
- Invent a system actor ID for seeds: falsely attributes historical/migration changes.
- Rewrite historical migrations or add future handlers now: exceeds this correction's scope.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | New SQL remains unapplied. Existing plan/quota entities require the revised schema before deployment; public protos and JSON remain unchanged. |
| Failure and recovery | Invalid or missing runtime identity fails writes. Recovery preserves the original user and records the service writer separately. |
| Security and privacy | Actor fields remain hidden by ActorAudit JSON tags. Public system sentinel and current audit privacy remain unchanged. |
| Data and migration | Historical catalog rows use explicit unknown attribution. Rollback refuses any real attribution and retains current history guards. |
| Concurrency and resources | Actor writes belong to existing transactions. No new worker, lock owner, table or distributed behavior is introduced. |
| Operations and observability | Future automated writers must obtain trusted positive service/system identities before activation. No permanent unknown default hides missing propagation. |

## Rollout and Rollback

Revise 000020-000022 before applying them. Update existing entity embeddings and focused
entity tests together. Deploy the schema before the actor-aware catalog entities. Stop on
invalid actor pairs or drift. Source rollback is possible while unapplied; database rollback
uses the attribution and existing financial-history guards above. No database operation or
test execution is authorized during the current test pause.

## Verification

- Parse all six SQL files with pglast parse_sql and parse_plpgsql, without a database.
- Inspect every new table plus catalog ALTERs for the four actor columns, strict pair checks,
  immutable update-null checks, identity guards and matching down-column removals.
- Verify all bootstrap INSERT statements provide explicit creation identity and down guards
  cover attribution on every row they remove or restore.
- Update the existing entity audit-ownership test and add a JSON regression assertion for
  hidden actor fields. Run gofmt only; do not run tests.
- Keep canonical proto hashes unchanged. Run `python3 bin/validate-rfc-layout` and scoped
  whitespace checks. Obtain independent review before source handoff.
- Tests, database up/down execution, generated clients and `just agent-finalize` remain
  paused. Runtime propagation and PostgreSQL behavior need verification before release.

## Review and Approval

- Challenger: Codex /root/proto_contract_challenge
- Outcome: Approved
- Resolved findings: No Critical or Major findings. Verified actor ownership, strict pair checks, immutable history, public projections and rollback attribution.
- Open questions: None
- Approval reference: Owner instruction to update all identified gaps; independent report `/tmp/rapida-rfc-0133-codex-approval.md`, reviewed SHA-256 `2964c81348773c2ab06b809087edb33559b2a155d200d4870640bcf2a1a2dd11`. This update records approval metadata only.
