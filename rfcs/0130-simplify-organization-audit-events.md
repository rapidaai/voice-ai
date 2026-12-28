# RFC 0130: Simplify Organization Audit Events

- Status: Accepted
- Owner: Web API organization
- Approved by: Owner instruction and independent challenger /root/proto_contract_challenge (2026-12-20)
- Date: 2026-12-20
- Supersedes: RFC 0126 organization audit event storage, timestamp, target and change-detail contracts; RFC 0127 structured audit change representation only

## Context

The owner wants immutable audit rows containing a summary of the change. References to
changed entities belong in a separate future table. The current unpublished proposal has
target fields, structured before/after changes and an occurred_at timestamp. Migration
000020 is unapplied, and neither the proposed audit API nor its generated clients exists
in the running application.

## Decision

Store an append-only audit summary with id, organization_id, created_date, actor_type,
actor_id, action, category, outcome and summary. Use the repository's created_date naming
and UTC timestamp convention. It records when the event row is created. There is no
updated_date because audit events cannot be edited.

Remove target_type, target_id, target_label and changes from this table. Do not introduce
a replacement reference table yet. Corrections are new audit entries. Reject UPDATE,
DELETE and TRUNCATE with a statement trigger. INSERT remains the write operation.

## Contracts and Ownership

Web API organization owns event capture and listing. Its writers provide a nonempty,
server-written summary. The database defaults created_date to the current UTC time and
preserves the row thereafter. The existing organization foreign key and actor rules stay.

In the unpublished OrganizationAuditEvent proto, rename timestamp field 2 from occurredAt
to createdDate. Remove targetType, targetId, targetLabel, changes and the now-unused
AuditFieldChange message. Keep every remaining field number unchanged. No reserved fields
or deprecation shims are needed for these unpublished additions.

ListOrganizationAuditEvents criteria use createdDate with >= and <; ordering is
created_date DESC, id DESC. Existing pagination, the 366-day range bound, category,
outcome and actorId filters remain. Usage APIs keep their occurredAt contracts.

Summaries must not contain contact values, member names/emails or sensitive target
identifiers. Contact changes use descriptions such as "Organization contact updated."
Actor names/emails remain permission-gated read projections; they are not persisted in
the audit row. Capture coverage and authorization from RFC 0126 remain unchanged.

## Alternatives Rejected

- Adding updated_date implies an edit lifecycle that audit records must not have.
- Keeping structured changes or target fields retains the complexity the owner removed.
- Adding the future reference table now has no current consumer or approved contract.
- Relying only on API conventions would still allow ordinary SQL to mutate audit rows.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Only unpublished proto additions change. Remaining field numbers stay stable. The future UI integration must use createdDate and summary. |
| Failure and recovery | INSERT errors leave no partial row. Corrections append another event; ordinary UPDATE, DELETE and TRUNCATE fail. |
| Security and privacy | Summaries remain server-written and exclude sensitive values. Actor identity and tenant authorization rules remain unchanged. |
| Data and migration | The unapplied migration is simplified without touching stored data. Rollback still refuses removal of populated audit history. |
| Concurrency and resources | Events insert independently. Timestamp ties use id for deterministic ordering. No new mutable state or worker is introduced. |
| Operations and observability | created_date is the record creation time, including events captured after a delay. Detailed target references and before/after values are unavailable by design. Trusted schema owners still control DDL. |

## Rollout and Rollback

Update migration 000020 and canonical proto source before generation or database deployment.
No generated clients, application handlers or UI fixtures change in this phase. Rollback
locks and checks the table first, then removes its trigger/function only when no events
would be lost. If applied with events, stop and preserve the audit history. Before
publication, the proposal can be reverted at the source layer without database actions.

## Verification

- Parse both SQL files and their PL/pgSQL using the existing temporary pglast tool.
- Compile canonical protos with `protoc -I protos/artifacts --include_imports --descriptor_set_out=/tmp/rapida-billing-audit-summary.pb protos/artifacts/*.proto`.
- Compare against the previous proposal descriptor: only the audit timestamp rename, four removed fields and AuditFieldChange removal are allowed.
- Run `git -C protos/artifacts diff --check` and `python3 bin/validate-rfc-layout`.
- Review trigger event coverage, rollback order, privacy, remaining field numbers and creation-date indexes.
- Database insertion, rejected mutations and up/down verification remain deferred while the owner's test pause is active. No tests or SQL execution in this phase.

## Review and Approval

- Challenger: /root/proto_contract_challenge, independent read-only design review
- Outcome: Approved
- Resolved findings: No blocking issues. Verified immutable summaries, timestamp/filter alignment, retained privacy and authorization, and guarded rollback.
- Open questions: None
- Approval reference: Owner request on 2026-12-20 for immutable organization audit summaries and deferred target references.
