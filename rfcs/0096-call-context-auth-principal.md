# RFC 0096: Store Call Context Auth Principal as JSON

- Status: Accepted
- Owner: Access Management
- Approved by: Repository owner
- Date: 2026-11-28
- Supersedes: RFC 0076 call-context Principal persistence representation only

## Context

Assistant call contexts persist a request Principal across asynchronous phone-call setup, media,
SIP, provider callback, telemetry, and webhook paths. The runtime currently models the Principal as
eleven proposed columns in migration `000062`. Those fields are always written and reconstructed as
one value, are not queried independently, and create invalid partial-row combinations that the
authentication package must reject.

Migration `000056` already added legacy `auth_user_id`, `auth_actor_type`, and `auth_actor_id`
columns. They and the original `auth_token` and `auth_type` columns remain the rollback contract for
the preceding binary. Existing terminal rows cannot be converted into current Principals because
they never stored proof or authorities.

## Decision

Migration `000062` adds exactly one nullable `jsonb` column named `auth_principal` with no default.
It does not add the eleven proposed scalar columns and does not rewrite migration `000056`. Both
directions use an explicit transaction, a transaction-local five-second lock timeout, and an
`ACCESS EXCLUSIVE` lock on `call_contexts` before checking row state or changing the schema. The
lock makes the drain check and schema change atomic while it is held. It is defense-in-depth after
deployment orchestration has stopped every preceding writer. A writer queued behind the migration
can resume after commit, so the lock is not the external writer fence and mixed binaries remain
prohibited.

`auth_principal` stores one versioned, nonsecret snapshot containing the complete Principal:
Subject, optional Service Actor, Tenant, Proof, and sorted authorities. Version 1 is the only
supported shape. The JSON contains no opaque credential, session token, service assertion, private
key, or provider credential.

Existing terminal rows retain `NULL` because their Principals cannot be truthfully reconstructed.
The existing migration precondition rejects pending or active legacy rows. Legacy authentication
columns remain available to the preceding binary throughout the compatibility window.

Binary rollback leaves migration `000062` applied because the additive nullable column is harmless
to the preceding binary and terminal green snapshots remain security evidence. Because the
preceding image bundles migration sources only through version 61, rollback starts that image with
its existing `-skip-migration` flag only after an operator verifies database migration version 62
is clean, `auth_principal` and all five legacy columns have the expected shape, and no nonterminal
green row remains. Starting the preceding image without that flag is prohibited because its
migration source rejects database version 62.

The down migration is only for a pre-traffic rollback or an explicitly approved purge after
archival. It refuses to run while any row contains a non-null `auth_principal`, then drops only that
new column.

Call-context persistence owns JSON encoding and decoding. Reads reject null, malformed, incomplete,
unknown-version, or invalid snapshots. Reconstruction always uses
`authentication.NewDirectPrincipal` or `authentication.NewDelegatedPrincipal`; persisted JSON does
not bypass domain validation. The duplicated Organization and Project routing projections must
equal the Tenant inside the snapshot before the Principal is used.

`Store.Save` is the sole create boundary. It rejects a missing or invalid `auth_principal`, a
Tenant mismatch, or a green row that also populates any legacy authentication value. Successful
green writes therefore leave `auth_token` and `auth_type` empty and `auth_user_id`,
`auth_actor_type`, and `auth_actor_id` null. Strict JSON decoding rejects an unknown field instead
of silently accepting schema drift.

No database function, trigger, generated contract, JWT, capability, index, or additional schema
object is introduced.

## Contracts and Ownership

- `api/assistant-api/internal/callcontext` owns the private Version 1 JSON shape, conversion, strict
  validation, and GORM persistence.
- `pkg/authentication` remains the sole owner of valid Principal construction.
- `call_contexts.auth_principal` is an internal persisted representation, not a public API or
  provider contract.
- Existing `organization_id` and `project_id` remain routing projections and must match the stored
  Principal Tenant.
- Existing legacy authentication columns remain unchanged and are not read or written by the green
  runtime. `Store.Save` enforces that new rows leave all five legacy values empty or null.

## Alternatives Rejected

- Eleven scalar columns: rejected because the value is atomic, fields are not queried separately,
  and partial combinations expand schema and validation complexity.
- A stored time-bound JWT: rejected because one context has several legitimate asynchronous reads,
  expiry would break late callbacks, and signing-key rotation adds failure modes without protecting
  against the trusted database owner.
- Rewriting migration `000056`: rejected because deployment state is not proven uniformly and
  rewriting migration history can diverge environments.
- Dropping legacy columns in `000062`: rejected because it removes the preceding binary's rollback
  representation before the compatibility window closes.
- Database functions or triggers: rejected because application persistence owns this internal
  value and the user requires no persistent procedural objects.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Green code requires `auth_principal` for new call contexts. Terminal legacy rows remain readable as history but intentionally cannot reconstruct a current Principal. Blue rollback continues using retained legacy columns after all green nonterminal rows drain and must use `-skip-migration` because its bundled source stops at version 61. |
| Failure and recovery | Null, malformed, unsupported, partial, unknown-field, or tenant-mismatched snapshots fail closed before persistence and downstream authenticated work. A failed migration transaction leaves the preceding schema and binary authoritative. Binary rollback retains valid green security evidence. |
| Security and privacy | The JSON contains only validated nonsecret Principal facts. Raw credentials, tokens, assertions, keys, and provider secrets are excluded. Authorities and proof correlation values remain security-sensitive metadata and are not logged or exposed through JSON responses. |
| Data and migration | One nullable `jsonb` column replaces eleven proposed columns. Existing rows receive `NULL`; no identity is fabricated. Migration `000056` and its data remain unchanged. Explicit table locking protects the drain check and schema change only after deployment orchestration has stopped preceding writers. |
| Concurrency and resources | Encoding and decoding are request-local and create no goroutine, connection, timer, cache, or new mutable owner. Existing call-context claim and status concurrency are unchanged. |
| Operations and observability | Deployment stops unless nonterminal legacy rows are zero and the full migration history passes. Existing authentication errors identify the context and operation without logging the snapshot. |

## Rollout and Rollback

Scale every preceding Assistant writer to zero, disable automatic restart, and wait for every
instance to terminate. Then drain or terminate every nonterminal legacy row and apply migration
`000062`. Its table lock makes an active writer transaction exceed the bounded lock timeout instead
of racing the drain check, but it cannot fence a preceding process that is still able to reconnect
or resume after commit. Abort rollout if deployment orchestration cannot prove the preceding writer
set is empty. Deploy the matching Assistant binary, verify direct and delegated phone-call flows,
then switch traffic. Do not run mixed binaries against the migrated write path.

Binary rollback stops green writers and drains or terminates every nonterminal green row. Before
starting the preceding image, the operator verifies:

- `schema_migrations` reports clean version 62;
- `auth_principal` remains nullable `jsonb`;
- `auth_token`, `auth_type`, `auth_user_id`, `auth_actor_type`, and `auth_actor_id` retain their
  preceding types and nullability; and
- zero call contexts are nonterminal.

The operator then starts the preceding image with `./assistant-api -skip-migration`; the image must
not execute its version-61 migration source against the version-62 database. Terminal green rows
remain historical and their snapshot evidence remains stored, although the preceding binary does
not use it. The retained legacy columns allow preceding writers to resume. Release evidence records
the exact preceding image digest, preflight query results, command arguments, readiness result, and
rollback owner.

The down migration is limited to pre-traffic rollback or a separately approved archival and purge
operation because it refuses any non-null snapshot.

## Verification

Acceptance requires:

- migration `000062` adds only nullable `auth_principal jsonb` and its down migration drops only
  that new column;
- both migration directions lock the table before their precondition; up rejects nonterminal rows,
  down rejects any non-null snapshot, and both preserve every legacy authentication column;
- direct and delegated Principals round-trip Subject, Actor, Tenant, Proof, and sorted authorities;
- null, non-object, malformed, incomplete, unknown-field, unknown-version, invalid-constructor, and
  tenant-mismatched snapshots fail closed;
- successful writes leave legacy `auth_token`, `auth_type`, `auth_user_id`, `auth_actor_type`, and
  `auth_actor_id` empty or null;
- the real PostgreSQL migration history, writer-exclusion lock, pre-traffic rollback, and refusal to
  drop non-null snapshots execute successfully;
- rollout evidence proves every preceding Assistant writer was stopped with automatic restart
  disabled before migration, and the lock-timeout test proves an active writer leaves the schema
  unchanged rather than implying the database lock replaces that external fence;
- the exact preceding Assistant image boots and reaches readiness against clean database version 62
  with `-skip-migration` after the schema and zero-nonterminal preflight, while the same image without
  the flag demonstrably refuses the unknown migration version;
- focused Go tests, race tests, style checks, diff checks, and scoped finalization pass.

Required commands:

```bash
go test -count=1 ./api/assistant-api/internal/callcontext
go test -race -count=1 ./api/assistant-api/internal/callcontext
just agent-style-check
git diff --check
just agent-finalize "api/assistant-api/internal/callcontext/types.go,api/assistant-api/internal/callcontext/types_test.go,api/assistant-api/internal/callcontext/store_test.go,api/assistant-api/migrations/000062_add_call_context_auth_principal.up.sql,api/assistant-api/migrations/000062_add_call_context_auth_principal.down.sql"
```

## Review and Approval

- Challenger: Independent Codex contract, migration, and rollback review
- Outcome: Approved
- Resolved findings: Added transactional writer exclusion, mandatory create-boundary validation,
  strict JSON and Tenant checks, all-five legacy-field assertions, non-destructive binary rollback,
  down-migration snapshot protection, and the version-62 `-skip-migration` rollback boot contract.
- Open questions: None
- Approval reference: Repository owner directed and approved the one-column `auth_principal`
  migration on 2026-11-28. Challenger approved RFC digest
  `8401decba015b91ff528e26c8e001ba5e3e6237b11d12c73d3f722dae73dce56`.
