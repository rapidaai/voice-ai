# RFC 0129: Remove Organization Creation Idempotency

- Status: Accepted
- Owner: Web API organization
- Approved by: Owner instruction and independent challenger /root/proto_contract_challenge (2026-12-20)
- Date: 2026-12-20
- Supersedes: RFC 0126 organization creation replay protection and RFC 0127 CreateOrganizationRequest idempotency field only

## Context

The owner explicitly rejected creation request deduplication after reviewing its purpose.
The proposed key exists only in ungenerated proto source and unapplied migration 000020.
The pinned proto baseline has no such field, and no application code consumes the column.

## Decision

Remove organization creation idempotency from the proposal. Organization creation accepts
the organization and contact fields without a request key or server replay guarantee.
Stripe Checkout and Portal operation idempotency remain governed by RFC 0126.

## Contracts and Ownership

Web API organization owns CreateOrganization and the organizations table. Remove the
proposed CreateOrganizationRequest.idempotencyKey field 5 and its compatibility comment.
Keep all remaining field numbers unchanged. Field 5 was never published, so no deprecation
or reserved-field compatibility shim is needed.

Remove organizations.creation_idempotency_key, its two CHECK constraints, and its
creator-scoped unique index from migration 000020. Remove their rollback statements and
the rollback guard for key data. Keep contact columns and audit events unchanged.
Other provisions of RFCs 0126, 0127 and 0128 remain in effect.

## Alternatives Rejected

- Retaining an optional request key leaves schema and API complexity the owner rejected.
- Using organization names for deduplication would introduce an unrelated uniqueness rule.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | No published field or generated client is removed. Remaining proto field numbers stay unchanged. |
| Failure and recovery | Retrying an uncertain creation request may create another organization. The API makes no replay guarantee. |
| Security and privacy | N/A: authorization and contact/audit privacy contracts are unchanged. |
| Data and migration | Only an unapplied proposed migration changes. No database data is removed or rewritten. |
| Concurrency and resources | Concurrent creation requests remain separate operations. No name-based uniqueness or new locking is introduced. |
| Operations and observability | N/A: no deployed handler, telemetry, Stripe operation or background worker changes. |

## Rollout and Rollback

Apply this removal to canonical proto source and migration 000020 before generation or
database deployment. No database execution or SDK generation is part of this change.
Before publication, revert this focused source change to restore the proposal. A deployed
version would require a separate additive schema and API decision, not editing migration history.

## Verification

- Confirm no creation-idempotency identifiers remain in migration 000020 and its rollback.
- Compile canonical protos with `protoc -I protos/artifacts --include_imports --descriptor_set_out=/tmp/rapida-billing-no-org-idempotency.pb protos/artifacts/*.proto`.
- Parse both changed SQL files and their PL/pgSQL with the existing temporary pglast tool.
- Run `git -C protos/artifacts diff --check` and `python3 bin/validate-rfc-layout`.
- Check remaining field numbers and unchanged billing idempotency contracts by source inspection.
- No tests, generators or database migration execution while the owner test pause remains.

## Review and Approval

- Challenger: /root/proto_contract_challenge, independent read-only design review
- Outcome: Approved
- Resolved findings: No blocking issues. Verified unpublished scope, stable remaining field numbers, retained billing idempotency and documented retry behavior.
- Open questions: None
- Approval reference: Owner instruction, "no that is not required", after the creation key explanation on 2026-12-20.
