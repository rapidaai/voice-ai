# RFC 0102: Crash-Safe Media Claim Lease

- Status: Superseded
- Owner: Access Management and Voice Platform
- Approved by: Repository owner
- Date: 2026-12-02
- Supersedes: RFC 0101 only for media claim state, pre-runtime cleanup, and the final CallContext column target

## Context

RFC 0101 keeps `call_contexts.status` as the single media-consumption authority. A caller atomically
changes `pending` to `claimed` before WebSocket upgrade, AudioSocket startup, or SIP media startup.
That prevents two media owners, but the implementation review found two recovery gaps.

First, setup can fail after the claim and before media starts. Releasing by matching `updated_date`
is unsafe because provider event progression also changes that value while leaving the context
claimed. The legitimate owner then cannot release its failed preparation. Timestamp reuse can also
allow stale cleanup to match a later claim.

Second, an HTTP request context can be canceled by the same connection failure that makes WebSocket
upgrade fail. Cleanup performed with that context may never reach Postgres. Process termination can
likewise leave a pre-runtime claim without any cleanup attempt.

The claim therefore needs an identity and a bounded preparation lifetime that are independent of
provider status updates and request cancellation. The solution must keep CallContext as the only
media owner, preserve terminal state, avoid a background cleanup service, and minimize schema
growth before the later CallContext contraction.

## Decision

### Persisted claim state

Add one nullable `media_claim jsonb` column to `call_contexts`. Do not add separate generation,
expiry, phase, or owner columns. A preparation is a strict Version 1 object:

```json
{
  "version": 1,
  "phase": "preparing",
  "generation": "11111111-1111-4111-8111-111111111111",
  "expiresUnix": 1796200000
}
```

`generation` is a new random canonical UUID for each preparation attempt. `expiresUnix` is a
whole-second Unix timestamp set to 30 seconds after the database claim. PostgreSQL time owns both
expiry creation and comparison, and one statement uses one database-clock instant. Application
clock skew cannot create, extend, or transfer ownership. The value is internal concurrency state,
never a provider credential, URL value, Principal field, or log attribute.

The database permits only these combinations:

| `status` | `media_claim` | Meaning |
| --- | --- | --- |
| `pending` | `NULL` | Available for one media preparation |
| `claimed` | Version 1 `preparing` object | One uncommitted preparation owns the generation |
| `claimed` | Version 1 `active` object | Runtime ownership committed to that generation |
| `claimed` | `NULL` | Legacy committed media that cannot be reclaimed |
| terminal | `NULL` | Media cannot start or be reclaimed |

The active object retains the same generation and expiry value. Its preparation expiry no longer
transfers ownership. Retaining the generation makes a commit retry distinguish an acknowledged
commit from ownership loss without creating a second state column. Existing `claimed/NULL` rows
remain committed. Existing pending and terminal rows remain valid with `NULL media_claim`.

### Store ownership contract

The CallContext Store owns three atomic operations and returns an opaque internal claim value that
contains the CallContext plus its generation:

1. Claim changes `pending/NULL` to `claimed/preparing` with a new generation. It may instead replace
   an expired `claimed/preparing` object with a new generation. It never changes active, legacy
   committed, or terminal rows.
2. Commit matches context ID, `claimed`, `preparing`, the exact generation, and an unexpired lease
   using the database clock. It changes only the phase to `active`. Repeating Commit for the exact
   active generation returns success, which resolves a lost database acknowledgement.
3. Release matches context ID, `claimed`, `preparing`, and the exact generation, then changes the
   row to `pending/NULL`. It may release its unchanged generation after expiry, but cannot match a
   generation that another claimant replaced.

Commit or release returning an ownership-lost result means another state won. The caller aborts
prepared resources and must not start media. A stale owner cannot commit or release a newer
preparation. Terminal transitions clear either phase in the same transaction. Nonterminal provider
event transitions never change `media_claim` and may continue changing `updated_date`.

The opaque claim value, not a bare CallContext or context ID, is the only accepted input to Commit
or Release. This makes claim ownership explicit at compile time. Commit is the runtime ownership
linearization point. If a terminal event wins first, Commit fails. If Commit wins first, a later
terminal event clears the state and normal transport shutdown applies. The database and an external
media loop cannot start atomically, so a process crash after durable Commit is intentionally treated
as post-commit runtime failure. Safety is at most one runtime owner, not guaranteed media startup.

On an ambiguous Commit database error, the owner retries Commit with the same opaque claim through
the bounded detached context. An exact active generation proves the earlier Commit succeeded. If
the result cannot be reconciled, the owner aborts and does not start media. Active state is never
reclaimed by expiry, because doing so could create a second runtime owner.

### Transport lifecycle and resource ownership

Every transport resolves fallible remote dependencies before claiming when possible. Each claimed
transport has one preparation owner with an idempotent Abort operation. Abort closes only resources
allocated before Commit. It can run after ownership loss, timeout, cancellation, or repeated
cleanup without affecting another generation.

- WebSocket claims before upgrade. The preparation owner holds only the upgraded connection and
  observer. Commit succeeds before streamer construction, talker construction, or media invocation.
  Abort closes the connection and observer. Provider streamer constructors run only after Commit,
  because they create independent contexts, channels, media sessions, and reader goroutines.
- AudioSocket verifies the framed media credential, resolves dependencies, and claims. Its
  preparation owner holds only the connection and observer. Commit succeeds before streamer
  construction, talker construction, or media invocation. Abort closes the connection and observer.
- Persisted SIP preparation owns the opaque claim and a `PreparedCallRuntime`, whose existing Close
  operation cancels the talk context and closes the streamer. `StartPreparedSession` commits
  immediately before starting the runtime. A start delayed beyond expiry loses ownership, closes
  the prepared runtime, and does not run media. Discard releases only its exact preparing generation.
  Unsaved inbound SIP keeps its existing in-process ownership and has no persisted claim.

WebSocket and AudioSocket streamers and talkers are constructed only after Commit because their
current contracts have no pre-start Abort operation. A post-commit streamer or talker construction
failure is a runtime failure and leaves the call consumed. This decision avoids adding dormant and
active phases to every provider streamer or widening the shared Streamer and Talking interfaces for
one claim lifecycle.

### Retry contract

Media continuation is at most once after Commit, as established by RFC 0101. A WebSocket provider
may reconnect after a pre-commit failure once Release succeeds, or after an abandoned preparation
expires and is replaced, while its media credential remains valid. A connection after active or
legacy committed state receives the existing duplicate-media response and cannot start a second
runtime. The platform does not provide transparent post-commit media reconnection.

This rule applies to Twilio, Exotel, Vonage, Vobiz, Telnyx, and Asterisk WebSocket transports.
AudioSocket follows the same rule after its credential frame. SIP uses its single in-process
prepared runtime and does not expose an external reconnect credential.

### Cancellation and crash recovery

Pre-commit Release and ambiguous-Commit reconciliation use a context derived with
`context.WithoutCancel` and a fixed two-second timeout. They do not inherit request cancellation
and cannot block shutdown indefinitely. A failure emits only the bounded operational event defined
below.

If cleanup cannot reach Postgres or the process exits before Commit, the preparing state becomes
reclaimable after 30 seconds. A new claimant atomically replaces the expired generation. The old
claimant's later Commit or Release cannot match. No sweeper, timer goroutine, cache, or asynchronous
replica owns this recovery. A crash after Commit remains consumed to preserve single ownership.

### Schema and migration contract

The later RFC 0101 contraction keeps `media_claim` and still drops `updated_date`. The final
CallContext target therefore has 17 columns rather than 16. `media_claim` is retained because it is
authoritative concurrency state, not compatibility or diagnostic data.

Migration 000064 is additive. It adds the nullable column without a default, adds the strict check
constraint as `NOT VALID`, and validates it separately. The constraint accepts `NULL` or the exact
Version 1 object with no unknown fields, a `preparing` or `active` phase, a canonical UUID
generation, and an integer expiry. It also enforces the status combinations above. No existing row
requires backfill.

Both up and down migrations set a five-second lock timeout. Validation has a bounded statement
timeout and must be safe with concurrent Version 63 writers. A lock-timeout or validation-timeout
failure aborts the deployment step for retry. Migration tests measure that the add-column and
add-constraint locks do not wait beyond the budget and that concurrent legacy writes remain valid.

Version 1 claims stay disabled until every writer understands the new phases. Before activation,
Version 63 binaries may continue writing only rows with `media_claim = NULL`. After activation, no
Version 63 writer may remain. This gate prevents a legacy terminal update from violating the state
constraint on a Version 1 claim.

### Operational event and redaction

Claim lifecycle operations emit one structured event named `call_context_media_claim`. Its bounded
fields are `operation` (`claim`, `commit`, or `release`), `outcome` (`success`, `conflict`,
`expired_replaced`, `database_error`, or `ownership_lost`), and the existing bounded `transport` and
`provider` names. Context ID may appear only in application logs, never as a metric label.

The event and every error path omit generation, expiry, media credential, AudioSocket handle, raw
request path, and provider URL. Rollout aggregation derives conflict, replacement, database error,
and ownership-loss counts from this event without adding an unrelated telemetry subsystem.

## Contracts and Ownership

- `api/assistant-api/internal/callcontext` owns the strict JSON value and atomic Claim, Commit,
  Release, expiry replacement, idempotent reconciliation, and terminal clearing operations.
- WebSocket and AudioSocket handlers own their transport preparation until Commit succeeds.
- SIP `preparedSession` owns its runtime preparation and exact claim until Commit succeeds.
- A preparation owner must abort every resource it allocated when Commit loses ownership or cannot
  be reconciled.
- The authoritative Postgres writer is the only source of claim ownership and expiry.
- Provider event progression owns `call_status` but cannot change a nonterminal `media_claim`.
- Request contexts own request work only. A bounded detached context owns pre-commit cleanup.
- Public routes, provider credential formats, policy rules, purpose credentials, and SDK contracts
  remain unchanged from RFC 0101.

## Alternatives Rejected

- `updated_date` as the generation: rejected because unrelated event updates invalidate cleanup and
  timestamp reuse is not a unique ownership proof.
- One `claim_generation` column without expiry: rejected because process exit or cleanup database
  failure still burns the context permanently.
- Clearing the generation at Commit: rejected because a lost acknowledgement cannot distinguish a
  successful Commit from lost ownership.
- Reclaiming active state: rejected because a slow or partitioned runtime could still own media.
- Separate generation, expiry, and phase columns: rejected because one strict cohesive JSON value
  satisfies the current query and avoids scalar column growth.
- A new claim table: rejected because it duplicates CallContext media ownership and requires a
  second row lifecycle for every claim transition.
- Release by context ID and status only: rejected because delayed cleanup can reset a later owner.
- A background reaper: rejected because exact-row Claim can replace expired preparation safely.
- New Close methods or a dormant activation phase on shared transport interfaces: rejected because
  WebSocket and AudioSocket streamer allocation can follow Commit, while SIP already owns runtime
  closure.
- Transparent post-commit reconnect: rejected because proving the former runtime stopped would need
  a renewable runtime lease and would weaken the at-most-one-owner contract.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Existing claimed rows remain committed. Public provider and SDK contracts do not change. Migration precedes code, and activation waits for every writer to understand Version 1. |
| Failure and recovery | Pre-commit failures release immediately when possible. Canceled requests and process exits recover through bounded cleanup or expiry replacement. Post-commit runtime failure remains consumed. |
| Security and privacy | Random generations prevent stale-owner mutation. Generations, credentials, raw paths, and provider URLs never appear in logs or metrics. Terminal rows cannot be reclaimed. |
| Data and migration | One nullable JSONB column and one validated check constraint are additive. Lock and statement timeouts bound migration waits. |
| Concurrency and resources | Atomic exact-generation predicates choose one owner. Transport preparation has one abort owner. No goroutine, timer, cache, or second writer is added. |
| Operations and observability | One bounded structured event exposes claim outcomes. Replacements, ownership loss, or database errors are rollout stop signals. |

## Rollout and Rollback

1. Apply migration 000064 everywhere before deploying code that creates Version 1 claims. Retry on
   either bounded lock or validation timeout rather than bypassing it.
2. Deploy Store and transport readers that accept legacy `claimed/NULL` and both Version 1 phases
   while continuation routes remain disabled. Confirm no Version 63 writer remains.
3. Run fresh-history, Version 63 upgrade, mixed-writer, rollback, concurrency, crash-recovery, and
   all transport tests in the compatibility image.
4. Activate Version 1 Claim and the RFC 0101 continuation routes through one controlled traffic
   switch after old calls drain.
5. Monitor the bounded claim event, provider media success, terminal races, and resource cleanup.

Rollback first disables continuation routes and pauses new calls. Drain active calls, stop every
Version 1 writer, and wait at least 30 seconds so no preparing owner can still commit. Under the
same lock budget, atomically change every remaining expired `claimed/preparing` row to
`pending/NULL`, every residual `claimed/active` row to legacy `claimed/NULL`, and assert that no
nonnull `media_claim` remains. Only then start the prior image. The prior image can safely release
legacy claimed rows and write terminal status because every row it can touch has a null claim.

The down migration is optional during image rollback and runs only after the zero-nonnull assertion
and after no Version 1 image can return. Its lock timeout aborts instead of waiting indefinitely.
If the drain or database gate cannot complete, rollback remains stopped and the Version 1-compatible
image stays active.

Stop rollout on two committed media owners, terminal-state overwrite, stale-owner mutation, raw
generation or credential data in logs, unexplained expired replacement, resource leakage, or an
increase in provider media connection failures.

## Verification

Acceptance requires:

- real PostgreSQL migration tests for fresh history and Version 63 upgrade, including malformed
  JSON rejection, concurrent legacy writes, bounded lock failure, bounded validation failure, and
  a prior binary performing Claim, Release, and terminal updates before Version 1 activation;
- rollback tests that stop Version 1 writers, convert expired preparing and residual active rows,
  assert zero nonnull claims, run prior-binary Release and terminal writes, and exercise the down
  migration lock budget;
- Store race tests proving one pending claimant, one expired replacement, exact-generation Commit
  and Release, Commit rejection at expiry, idempotent Commit after a lost acknowledgement,
  terminal clearing, stale-owner no-op, double-Release no-op, active no-op, and database errors;
- races where a nonterminal event changes `updated_date` without affecting Release, a terminal
  event wins before Commit, Commit wins before a terminal event, and replacement beats stale
  Commit and Release;
- WebSocket tests for upgrade, Commit, reconciliation, streamer, talker, and invocation failures,
  including request cancellation, detached timeout, repeated Abort, and connection and observer
  closure for every pre-commit failure. Real-provider tests prove no streamer constructor, reader,
  channel owner, or media session starts before Commit;
- retry tests for Twilio, Exotel, Vonage, Vobiz, Telnyx, and Asterisk WebSocket proving a released or
  expired preparation can reconnect and active or legacy committed state rejects reconnect;
- AudioSocket tests for the same claim and resource boundaries after the framed credential,
  including proof that streamer construction and its frame reader start only after Commit;
- SIP tests for setup failure, prepared-session discard, Commit immediately before start, delayed
  start after expiry, concurrent replacement, lost ownership, idempotent Close, and unsaved inbound
  behavior;
- crash simulation proving an expired preparation can be replaced and the old process cannot Commit
  or Release, plus post-Commit crash behavior that never permits a replacement runtime;
- log tests across every transport, database error, and detached timeout proving bounded event
  fields and absence of generation, expiry, credentials, handles, raw paths, and provider URLs;
- focused race tests and final repository validation:

```text
go test -count=1 ./api/assistant-api/internal/callcontext ./api/assistant-api/internal/channel/telephony ./api/assistant-api/api/talk ./api/assistant-api/socket ./api/assistant-api/sip/pipeline
go test -race -count=1 ./api/assistant-api/internal/callcontext ./api/assistant-api/internal/channel/telephony ./api/assistant-api/api/talk ./api/assistant-api/socket ./api/assistant-api/sip/pipeline
just agent-finalize "api/assistant-api/internal/callcontext,api/assistant-api/internal/channel/telephony,api/assistant-api/api/talk,api/assistant-api/socket,api/assistant-api/sip/pipeline,api/assistant-api/migrations"
```

## Review and Approval

- Challenger: Independent concurrency/database and transport/rollout reviewers
- Outcome: Approved
- Resolved findings: The first correction resolved three concurrency Majors, four transport and
  rollout Majors, and two Minors except for pre-Commit streamer ownership. The second correction
  moved WebSocket and AudioSocket streamer construction after Commit and resolved that final Major.
- Open questions: None
- Approval reference: Orca messages `msg_a81cab435a38` and `msg_56feaca6a587`; repository owner
  implementation approval on 2026-12-03
