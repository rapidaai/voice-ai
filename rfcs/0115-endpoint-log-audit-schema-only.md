# RFC 0115: Endpoint Log Audit Schema Only

- Status: Accepted
- Owner: Access Management
- Approved by: Repository owner
- Date: 2026-12-07
- Supersedes: RFC 0114 in full

## Context

Endpoint log creation already writes `created_actor_type`, `created_actor_id`,
`updated_actor_type`, and `updated_actor_id`. The `endpoint_logs` table at migration version 6 does
not contain those columns, so the existing write fails after an endpoint invocation.

RFC 0114 combined the missing schema migration with changes to endpoint invocation ordering,
transactions, failure transitions, service interfaces, and tests. Those runtime changes are not
approved. The required correction is limited to making the database schema match the existing
writer. Existing handler and service behavior must remain unchanged.

## Decision

Add Endpoint migration 7 without changing migrations 1 through 6 or any runtime function. The up
migration:

- adds the four actor columns already written by the endpoint log service;
- assigns historical rows an explicit `unknown` creation actor with no actor ID;
- requires supported durable creation and update actors to have positive IDs, while an update actor
  may also be absent;
- validates the creation and update actor-pair constraints; and
- removes the temporary creation default so future writes must provide creation identity.

The down migration is development-only. It acquires an `ACCESS EXCLUSIVE` lock and removes the
columns only when `endpoint_logs` is empty. Production recovery is fix-forward.

No endpoint handler, entity, service interface, service implementation, asynchronous behavior,
status transition, or Go test changes are part of this decision.

Add one focused executable PostgreSQL migration verifier. It owns only migration 7 schema and data
checks and does not exercise or replace endpoint service behavior tests.

## Contracts and Ownership

- Endpoint migrations own the `endpoint_logs` schema and migration 7 transition.
- The existing endpoint log service remains the sole runtime writer and is not modified.
- The focused PostgreSQL verifier owns migration 7 upgrade, constraint, and rollback evidence.
- The release operator owns write fencing, backup, migration execution, validation, and traffic
  resumption.
- Public APIs, SDKs, policies, and runtime ownership do not change.

## Alternatives Rejected

- Change service and handler functions with the schema migration: rejected because runtime
  lifecycle behavior is outside the approved correction.
- Rewrite an earlier migration: rejected because applied migration history is immutable.
- Keep a permanent `unknown` default: rejected because it would hide missing actor propagation in
  future writes.
- Permit down migration with retained rows: rejected because dropping audit columns would erase
  attribution and complicate a development-only rollback.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Migration 7 makes the table compatible with the existing actor-aware writer. Older binaries that omit actor fields are incompatible after the temporary default is removed. |
| Failure and recovery | Migration or constraint failure stops rollout while writes remain fenced. Production recovery is fix-forward. Development rollback requires an empty table. |
| Security and privacy | Constraints allow only supported actor types with positive durable IDs. No credentials, tokens, request content, or response content are added. |
| Data and migration | Historical rows receive `unknown` creation attribution. Existing rows are preserved. Actor columns cannot be dropped while rows remain. |
| Concurrency and resources | The release write fence prevents application contention. The down migration uses `ACCESS EXCLUSIVE` locking and a five-second lock timeout. |
| Operations and observability | Operators verify the migration version and a successful endpoint invocation with its persisted log before resuming traffic. Runtime logging behavior is unchanged. |

## Rollout and Rollback

1. Record the release owner, backup identity, current Endpoint migration version, and rollback
   owner.
2. Fence Endpoint writes and stop all Endpoint binaries.
3. Apply migration 7 and verify its columns and constraints.
4. Start the current Endpoint binary and run the Project-key endpoint invocation flow.
5. Resume traffic only after the invocation and its endpoint log succeed.

Stop rollout on a lock timeout, migration failure, invalid actor constraint, unexpected migration
version, failed invocation, or missing endpoint log. Production recovery keeps writes fenced and
fixes forward. The down migration may be used only in development after clearing `endpoint_logs`.

## Verification

Acceptance requires:

- migration 7 upgrades a populated version-6 database without changing existing rows other than
  adding `unknown` creation attribution;
- valid User and Project actor pairs are accepted;
- missing, zero, negative, mismatched, unsupported, and `unknown` update actor pairs are rejected;
- rollback rejects a populated table and succeeds for an empty table;
- the existing Project-key endpoint flow persists an endpoint log; and
- no endpoint runtime or service function changes are present in the candidate diff.

Run:

```bash
just ci-endpoint-log-audit-migration
go test -count=1 ./api/endpoint-api/internal/service/log
just ci-flows-react
git diff --check
test -z "$(git status --porcelain=v1 --untracked-files=all -- api/endpoint-api/api api/endpoint-api/internal)"
just agent-finalize "api/endpoint-api/migrations/000007_complete_endpoint_log_audit_actor_identity.up.sql,api/endpoint-api/migrations/000007_complete_endpoint_log_audit_actor_identity.down.sql,tests/integration/migrations/endpoint-log-audit-identity/run.sh,just/ci.just,rfcs/README.md,rfcs/0114-complete-endpoint-log-audit-identity.md,rfcs/0115-endpoint-log-audit-schema-only.md"
```

## Review and Approval

- Challenger: Independent `gpt-5-6-sol` review
- Outcome: Approved after challenge and repository owner approval
- Resolved findings: reject `unknown` updated actors; require focused executable PostgreSQL
  verification; include untracked runtime paths in the no-runtime-change check
- Open questions: None
- Approval reference: Repository owner directed commit and push after the migration-only challenge
  passed on 2026-12-07.
