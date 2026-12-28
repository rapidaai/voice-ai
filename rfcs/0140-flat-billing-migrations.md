# RFC 0140: Flat Billing Migrations

- Status: Accepted
- Owner: Web API billing
- Approved by: Owner instruction and independent challenger /root/proto_contract_challenge (2026-12-26)
- Date: 2026-12-26
- Supersedes: RFCs 0126, 0132 and 0133 custom billing triggers/functions and procedural migration preflight/rollback guards in migrations 000021 and 000022 only

## Context

The owner requests removal of `billing_provider_bindings_preserve_identity` and other
functions so the billing migrations remain flat, following the organization migration
change in RFC 0139. The unpublished billing migrations contain eight trigger/function
pairs and three anonymous preflight or rollback blocks.

## Decision

Remove all custom trigger/function definitions and their matching rollback drops from
the billing provider-state migration. Remove the anonymous procedural blocks from its
rollback and from both directions of the Launch catalog migration.

Retain plain SQL schema and data statements: tables, columns, checks, foreign keys,
unique constraints, indexes, actor attribution, transactions, lock settings, catalog
seeds, subscription bootstrap bookkeeping and rollback restoration/deletion statements.
Built-in SQL expressions remain. No replacement functions, triggers, or runtime
validation changes are introduced by this source cleanup.

## Contracts and Ownership

Web API billing retains its existing service and controller ownership. Public APIs,
provider selection and UI contracts do not change. The database no longer supplies the
removed identity, immutable request/replay, effect transition, cross-table sales-price,
or webhook-attempt checks. Declarative constraints remain authoritative where present;
application writers and database operators retain responsibility for valid state changes.
This decision does not claim that runtime code replaces every removed trigger rule.

Migration operators own checking deployment prerequisites and preserving required billing
data before rollback. The migrations no longer reject provider activity, catalog drift,
actor changes, or bootstrap snapshot drift through procedural guard blocks. Existing
constraint failures still abort the transaction.

## Alternatives Rejected

- Remove only the named binding function: leaves other billing migrations procedural.
- Replace guards with new functions or disguised SQL exceptions: conflicts with the
  owner's request for flat migrations.
- Change catalog values, remove bookkeeping, or add application guards now: exceeds
  this migration-source cleanup.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Application and public contracts are unchanged. Previously installed triggers remain until a separate deployment change removes them. |
| Failure and recovery | Transactions and constraints still apply. Procedural preflight and populated/drifted rollback refusal are removed, so operators must verify prerequisites and preserve data themselves. |
| Security and privacy | Existing authorization and actor columns remain. Direct SQL changes can alter identities, requests, outcomes or counters where only removed triggers prevented them. |
| Data and migration | No database is touched in this task. Later bootstrap/rollback execution can overwrite changed plan assignments or discard billing records without the former procedural guards. Seed and restoration statements are unchanged. |
| Concurrency and resources | Existing transaction locks, indexes and uniqueness remain. Cross-row serialization performed inside sales-price/effect triggers is removed. No new worker or connection owner is added. |
| Operations and observability | Removed rules no longer produce their custom exception messages. Operational verification is required before deploying provider operations against the revised schema. |

## Rollout and Rollback

Update the unpublished source before applying it, in the existing migration order.
This task performs no database migration. Already applied installations need a separate
deployment change because editing the files does not remove installed objects. Source
rollback restores the prior migration files. Before future database rollback, operators
preserve needed records and verify catalog/subscription state; the retained down DML
does not itself refuse all post-bootstrap changes.

## Verification

- Review both migration pairs against the before snapshots. Only custom procedural
  objects, anonymous guard blocks, matching drops and one stale comment may change.
- Search the four SQL files for remaining custom functions, triggers, or anonymous blocks.
- Run `python3 bin/validate-rfc-layout` and scoped whitespace checks.
- Obtain independent design challenge and frozen-source review. The previous temporary
  SQL parser is unavailable, so automated SQL parsing remains unverified.
- Tests, database execution and `just agent-finalize` remain paused. Source approval
  does not imply migration execution or deployment approval.

## Review and Approval

- Challenger: /root/proto_contract_challenge, independent read-only review
- Outcome: Approved
- Resolved findings: No blocking findings. Proposed SQL contains only the authorized procedural removals and comment correction.
- Open questions: None
- Approval reference: Owner request on 2026-12-26 to remove billing history/identity functions and keep migrations flat; independent challenge in /tmp/rapida-flat-billing-migrations/challenge.md.
