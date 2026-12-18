# RFC 0114: Complete Endpoint Log Audit Identity

- Status: Superseded
- Owner: Access Management
- Approved by: Repository owner
- Date: 2026-12-07
- Supersedes: RFC 0001, RFC 0003, and RFC 0008 only for the omitted `endpoint_logs`
  actor migration, its rollback contract, and its executable migration verification
- Superseded by: [RFC 0115](0115-endpoint-log-audit-schema-only.md)

## Context

The actor-aware audit migration converted the Endpoint tables inventoried in migrations 2 through
6, but omitted `endpoint_logs`. The current Endpoint writer explicitly inserts
`created_actor_type`, `created_actor_id`, `updated_actor_type`, and `updated_actor_id`. A database at
Endpoint migration version 6 does not contain those columns, so invocation succeeds while the
asynchronous log insert fails and no invocation log or metrics are persisted.

The current runtime also splits log creation and completion across independent goroutines. Their
errors are discarded, completion does not reject a zero-row update, and completion can run before
creation. Even with the schema fixed, a successful invocation can therefore leave no log, an
in-progress log, or a completed log without metrics and without an actionable runtime signal.

RFC 0001 requires actor-aware columns across audited resources and requires old application
binaries to remain stopped after legacy-column cleanup. RFC 0003 replaces SQL-text tests with
executable PostgreSQL verification. RFC 0008 assumes the actor columns already exist while making
writers explicit. This RFC resolves the missing `endpoint_logs` schema and records the precise
compatibility, rollback, and verification contract needed to complete those decisions.

## Decision

Add Endpoint migration 7 without rewriting migrations 1 through 6. The up migration:

- adds `created_actor_type` as `NOT NULL` with a temporary `unknown` default and adds the
  nullable creation ID and updated-actor pair;
- maps historical rows to `created_actor_type='unknown'` with a null actor ID and leaves the
  updated actor absent;
- accepts only `unknown` with a null ID, an absent updated pair, or a supported durable actor type
  with an ID greater than zero;
- validates both named actor-pair constraints; and
- removes the temporary creation default while retaining `NOT NULL` before traffic resumes so
  future writes fail closed when the application omits durable actor identity.

This is a coordinated, non-rolling schema cutover. Operators fence Endpoint writes, stop every
preceding Endpoint binary, apply and verify migration 7, then start only binaries that explicitly
persist actor fields. Compatibility with a preceding writer after migration 7 is intentionally not
provided.

The down migration is a development-validation aid. It acquires an `ACCESS EXCLUSIVE` lock before
inspecting or changing `endpoint_logs` and may remove the columns only when every row contains no
durable actor identity: the creation pair is `unknown`/null, and the updated pair is absent or
`unknown`/null. Production recovery after migration 7 is fix-forward while Endpoint writes remain
fenced. A version-6 database has no compatible current Endpoint binary and is not a traffic-serving
rollback target.

Add executable PostgreSQL integration verification, invoked by
`just ci-endpoint-log-audit-migration`, that runs the full Endpoint migration history and proves:

- migration 7 upgrades a populated version-6 database;
- historical rows retain unknown creation attribution;
- positive supported actor pairs are accepted;
- zero, negative, mismatched, and unsupported actor pairs are rejected;
- the down migration blocks while durable actor data exists;
- the down migration blocks concurrent inserts while deciding rollback safety; and
- an unknown-only database can return to version 6 without leaving actor columns.

Make the invocation handler the single owner of core log ordering. It creates the log before any
Vault or provider call and completes the log after a successful provider response without launching
either transition in a goroutine. A creation failure stops invocation before an external provider
call. Every credential-option, Vault, or provider failure after creation synchronously attempts a
`FAILED` transition before returning the original invocation error. A failure-transition persistence
error is logged once with the nonsecret request ID and does not replace the original error. A
completion failure preserves the successful provider response but emits one actionable error with
the request ID.

`CreateEndpointLog` owns one database transaction containing the core row, arguments, metadata,
and options. The completion operation owns one database transaction containing metrics and the core
`COMPLETE` transition. The failure operation owns the core `FAILED` transition. Both terminal
operations reject a zero-row update. This removes partial child writes and ensures `COMPLETE` never
commits without its metrics. No service method launches background work or discards a persistence
error.

## Contracts and Ownership

- Endpoint migrations own the `endpoint_logs` schema and schema-version transitions.
- The Endpoint invocation handler owns the ordered create, provider, and completion sequence.
- Endpoint log service transactions own durable actor values, atomic child rows, and explicit
  `COMPLETE` or `FAILED` terminal transitions.
- The release operator owns the write fence, backup identity, old-binary shutdown, migration
  execution, verification, and traffic resumption.
- The PostgreSQL integration check owns executable migration regression coverage. Go tests must not
  inspect migration SQL text.
- Public Endpoint and SDK response contracts do not change.

## Alternatives Rejected

- Rewrite migrations 2 through 6: rejected because applied migration history is immutable and a
  new forward migration is safe for version-6 databases.
- Keep the `unknown` creation default after rollout: rejected because it would hide future writer
  regressions instead of failing closed.
- Support mixed preceding and current Endpoint binaries: rejected because Phase 3 cleanup already
  removed legacy columns and requires a coordinated non-rolling cutover.
- Reject every down migration when `endpoint_logs` contains any row: rejected because historical
  unknown-only rows contain no durable attribution to lose.
- Use migration 7 down as a production rollback: rejected because version 6 has no compatible
  current Endpoint binary and dropping actor columns after durable attribution would erase audit
  identity.
- Add Go tests that read SQL files: rejected by RFC 0003 because they test text rather than actual
  PostgreSQL behavior.
- Keep asynchronous core log transitions and add only error logging: rejected because logging does
  not prevent completion from racing creation or committing partial state.
- Fail a successful provider response when completion persistence fails: rejected because the
  external provider work has already completed and returning failure would encourage duplicate
  invocation. The runtime records an actionable internal error and leaves the log visibly
  in-progress for recovery.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Migration 7 is additive for the current writer but intentionally incompatible with preceding Endpoint writers after the temporary default is removed. The write fence and complete old-binary shutdown are mandatory. |
| Failure and recovery | Lock or validation failure aborts migration before traffic resumes. Log creation failure stops before provider work. Post-create invocation errors transition the log to `FAILED`. Completion or failure-transition persistence errors are logged with request ID. Production recovery after migration 7 is fix-forward. |
| Security and privacy | Database constraints require supported actor types and positive durable IDs. No credential, token, request, response, or new personal data is stored. |
| Data and migration | Historical rows receive explicit unknown attribution. Durable actor data is never silently dropped. Migrations 1 through 6 remain unchanged. |
| Concurrency and resources | `ACCESS EXCLUSIVE` serializes rollback inspection against inserts. The write fence prevents application contention during rollout. Runtime log transitions are synchronous and ordered; child writes share their owner's transaction. Lock acquisition is bounded by the migration lock timeout. |
| Operations and observability | Operators record backup identity, stopped Endpoint instances, migration version, verification output, and rollout owner before resuming traffic. Creation errors are returned before provider work. Post-create failures are terminal. Completion and failure-transition persistence errors are logged once with the request ID. |

## Rollout and Rollback

1. Record the release owner, backup identity, current Endpoint migration version, and rollback
   owner.
2. Fence Endpoint invocation writes and stop all Endpoint binaries.
3. Create the coordinated database backup required by RFC 0001 for disaster recovery. Do not treat
   the version-6 Endpoint snapshot as a traffic-serving rollback target.
4. Apply Endpoint migration 7 and run `just ci-endpoint-log-audit-migration` in the release
   environment.
5. Start only the current Endpoint binary and run the Project-key invocation probe.
6. Resume traffic only after an Endpoint log and its metrics complete with the expected actor.

Stop rollout on a lock timeout, migration validation error, remaining preceding binary, absent log,
missing metric, invalid actor pair, or unexpected migration version.

Production recovery keeps writes fenced and fixes forward. The down migration may be exercised only
in development verification on an unknown-only database. Restoring the full pre-Phase3 coordinated
backup and its corresponding binaries remains the platform-wide disaster-recovery procedure from
RFC 0001; restoring the version-6 Endpoint snapshot with the current or immediately preceding
binary is not supported.

## Verification

Acceptance requires:

- a version-6 database with historical logs upgrades without fabricating actor identity;
- direct User and Project service tests create and complete logs with positive durable actor IDs,
  `COMPLETE` status, time, and metrics;
- create, child-write, zero-row completion, and metric failures are returned to the owning caller;
- credential-option, Vault, and provider failures produce a `FAILED` log, and a failed terminal
  transition preserves the original invocation error while emitting an actionable log;
- the Project SDK flow asserts one completed log with positive Project creation and update actors and
  at least one metric;
- invalid actor pairs fail at the database boundary;
- rollback safety holds under populated and concurrent-write cases;
- the supported React Project-key invocation flow creates log metrics; and
- no SQL-text migration test is introduced.

Run:

```bash
just ci-endpoint-log-audit-migration
go test -count=1 ./api/endpoint-api/internal/service/log ./api/endpoint-api/api
just ci-flows-react
git diff --check
just agent-finalize "api/endpoint-api/migrations/000007_complete_endpoint_log_audit_actor_identity.up.sql,api/endpoint-api/migrations/000007_complete_endpoint_log_audit_actor_identity.down.sql,api/endpoint-api/api/invoker-endpoint.go,api/endpoint-api/api/invoker-endpoint_test.go,api/endpoint-api/internal/service/log/service.go,api/endpoint-api/internal/service/log/service_test.go,tests/flows/project-fixture.sh,tests/integration/migrations/endpoint-log-audit-identity/run.sh,just/ci.just,rfcs/README.md,rfcs/0114-complete-endpoint-log-audit-identity.md"
```

## Review and Approval

- Challenger: `gpt-5-6-sol` and `gpt-6-astra` two-family review panels
- Outcome: Approved after challenge and repository owner approval
- Resolved findings: ordered transactional log ownership; positive actor IDs; explicit
  `created_actor_type NOT NULL`; synchronous `FAILED` transitions; zero-row rejection; executable
  PostgreSQL verification; development-only down migration; fix-forward production recovery
- Open questions: None
- Approval reference: Repository owner directed RFC acceptance and commit planning on 2026-12-07.
