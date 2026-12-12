# RFC 0101: Assistant Call Continuation Authentication

- Status: Accepted
- Owner: Access Management and Voice Platform
- Approved by: Repository owner
- Date: 2026-12-01
- Supersedes: RFC 0100 only for Assistant telephony HTTP route availability and request logging; RFC 0096 and RFC 0076 only for post-rollback call-context schema contraction

## Context

Assistant call creation and call continuation have different credential owners. A User or Project
Principal authenticates initial inbound and outbound creation. An internal Service may delegate a
Project Principal under the same Project policy branch.
After creation, telephony providers connect media, deliver events, or request an outbound answer
without retaining that platform credential. The persisted CallContext restores the initiating
Principal, but the public context UUID is visible in URLs, logs, webhooks, and UI activity and is
not a bearer credential.

The seven telephony HTTP routes remain disabled because the global policy middleware runs before
handlers can restore the CallContext Principal. Marking them public would bypass
`project.runtime.invoke`. Enabling their policies without a continuation authenticator would return
`401 Unauthorized` to legitimate provider traffic.

One transport does not support an HTTP token. Asterisk AudioSocket sends a UUID as the first
16-byte frame and currently uses the public context UUID as its only proof. Twilio media cannot
depend on query parameters in its Stream URL. Query credentials also conflict with provider parsers
that choose query fields over POST bodies, and concrete request URLs are sensitive logging inputs.

CallContext currently stores 28 columns. Its numeric ID is unused, five authentication columns are
retained only for old-binary rollback, six provider diagnostic fields are written as one value, and
`updated_date` has no repository reader. The table must remain the authoritative session bootstrap
and media-claim owner, but it should not retain redundant compatibility fields forever.

## Decision

### Authentication boundary

Initial call creation keeps the existing platform authentication contract:

| Operation | Authentication | Principal source |
| --- | --- | --- |
| Outbound REST or gRPC creation | Existing User or Project Principal | Platform middleware |
| Initial provider call webhook | Existing platform credential, normally Project `x-api-key` | Platform middleware |
| Catch-all provider event webhook | Existing platform credential, normally Project `x-api-key` | Platform middleware |
| Context media continuation | Purpose handle | Stored CallContext Principal |
| Context event continuation | Purpose handle | Stored CallContext Principal |
| Vobiz outbound answer continuation | Purpose handle | Stored CallContext Principal |
| SIP media | Existing in-process session ownership | SIP runtime Principal |
| Asterisk AudioSocket media | Media purpose handle in the first UUID frame | Stored CallContext Principal |

Use provider-neutral continuation routes with the credential as the final path segment:

```text
/v1/talk/calls/:contextId/media/:credential
/v1/talk/calls/:contextId/events/:credential
/v1/talk/calls/:contextId/answer/:credential
```

The provider is loaded from CallContext and must agree with the registered provider-purpose-method
combination. Supplying a continuation credential on another route, combining one with an attached
platform Principal, or presenting more than one credential fails with `401 Unauthorized`.

The supported continuation matrix is closed:

| Provider | Media | Event | Answer |
| --- | --- | --- | --- |
| Twilio | WebSocket `GET` | HTTP `POST` | None |
| Exotel | WebSocket `GET` | HTTP `POST` | None |
| Vobiz | WebSocket `GET` | HTTP `POST` | HTTP `POST` |
| Vonage | WebSocket `GET` | HTTP `GET` | None |
| Telnyx | WebSocket `GET` | None | None |
| Asterisk | WebSocket `GET` or AudioSocket TCP UUID frame | HTTP `POST` | None |
| SIP | In-process only | In-process only | None |

Every unlisted provider, purpose, carrier, or method fails before Principal attachment. Adding a
combination requires a new reviewed contract and provider test.

### Purpose credential family

Each CallContext owns separate `media`, `event`, and, when required, `answer` credentials in
`call_context_credentials`. A credential row contains:

- `context_id`;
- `purpose`;
- a random UUID `generation`;
- `handle_digest`, the SHA-256 digest of the presented handle;
- `key_id`;
- `issued_date`;
- `expires_date`; and
- nullable `revoked_date`.

The primary key is `(context_id, purpose, generation)`. `context_id` references
`call_contexts(context_id)` with `ON DELETE CASCADE`. `handle_digest` has a unique index. At most one
unrevoked generation per context and purpose is current. Expired rows may remain for bounded audit
and cleanup but always fail verification.

The HMAC input is this exact byte sequence:

```text
0x01
|| uint16_be(len(context_id_utf8)) || context_id_utf8
|| purpose_byte
|| uint16_be(len(provider_ascii)) || provider_ascii
|| uint64_be(assistant_id)
|| generation_rfc4122_network_bytes
|| int64_be(issued_date_unix_seconds)
|| int64_be(expires_date_unix_seconds)
```

Purpose bytes are `0x01` media, `0x02` event, and `0x03` answer. Provider is the lowercase ASCII
provider constant. Dates are UTC whole seconds with no fractional component. Context ID is valid
UTF-8 and at most 36 bytes. The HMAC output's first 16 bytes become the handle after setting byte 6
to UUID version 4 and byte 8 to the RFC 4122 variant. The public encoding is the lowercase canonical
UUID string. `handle_digest` is SHA-256 over those 16 UUID bytes, not the string.

The application never stores the raw handle. The row contains enough nonsecret input to reproduce
the same handle after restart, including for a retried Vobiz answer response. Database access alone
is insufficient to generate it. Verification hashes the presented handle, resolves one row, checks
expiry and revocation, loads the exact CallContext, reproduces the handle with its `key_id`, compares
in constant time, and binds purpose, provider, assistant, context, route, and method.

Use a dedicated Assistant call-credential key ring, separate from the platform root secret and
internal service assertion key. Issue with one active key ID and verify with all retained keys.
Distribute a new verifier key to every region before switching issuance. Retain an old key for the
longest credential lifetime plus clock allowance and remove it only after no unexpired credential
row references it.

Key IDs must match `[a-z0-9][a-z0-9._-]{0,63}`. Key values are standard-base64 encodings of exactly
32 random bytes. Startup fails on an empty ring, duplicate ID, identical decoded key bytes under
different IDs, malformed ID, malformed base64, incorrect key length, missing active ID, or more than
one configured active ID. Verification allows 60 seconds of clock allowance around issued and
expiry seconds; issuance never exceeds the stated lifetime.

Media and answer credentials expire after 15 minutes. Event credentials expire after the supported
maximum call duration plus callback grace, capped at 24 hours. A terminal CallContext rejects every
purpose even when the credential has not expired. Revoking all active rows stops one context without
changing the persisted Principal.

### Credential and state ownership

Credential verification does not consume a row. The CallContext pending-to-claimed transition
remains the only media-consumption authority across WebSocket, AudioSocket, and SIP. Exactly one
media claim may win. A duplicate valid media request returns `409 Conflict` before WebSocket upgrade
or media-session startup.

Answer and event credentials are reusable because providers retry them. A valid Vobiz answer retry
while the context remains pending returns the same response by reproducing the current media and
event handles. Claimed or terminal answer requests return a side-effect-free `204 No Content`.

Add `call_context_event_receipts` with `context_id`, a provider event digest, and `created_date` as
columns. Its primary key is `(context_id, event_digest)`; `created_date` is a non-key cleanup field.
`context_id` references `call_contexts(context_id)` with `ON DELETE CASCADE`. Provider parsers own a
versioned canonical event key from these parsed fields:

| Provider | Canonical event-key fields |
| --- | --- |
| Twilio | Call SID, CallStatus, StreamEvent, SequenceNumber, duration, error code, stream error |
| Exotel | Call SID, Status, DateUpdated, duration, cause, error code |
| Vobiz | CallUUID or RequestUUID, Event, CallStatus, duration |
| Vonage | UUID, status, timestamp, duration, detail, SIP code, reason, disconnected-by |
| Telnyx | `data.id` when present; otherwise call control/session ID, event type, occurred-at, duration, reason, error code |
| Asterisk | event ID when present; otherwise event type, channel ID, timestamp, state, dial status, cause, reason |

Each key is framed as Version 1 length-prefixed UTF-8 field names and values in the table order, then
SHA-256 hashed. Missing optional fields use zero length. Credentials, raw URLs, and unparsed payloads
are excluded. One Store transaction inserts the receipt and applies the provider state only while
CallContext is nonterminal and the new provider state progresses monotonically. It returns whether
the update won.

Provider call-state rank is `new < initiated < ringing < answered < terminal`. `completed`,
`failed`, and `cancelled` are terminal peers. A transition may advance to a higher nonterminal rank
or from any nonterminal rank to one terminal value. Same-rank, backward, terminal-to-anything, and
competing terminal transitions are no-ops. The first terminal transaction wins. Stream-started maps
to answered for persistence. Receipt uniqueness suppresses the exact provider retry; progression
rules suppress different out-of-order or repeated-status callbacks.
Duplicate receipts and callbacks that lose to a terminal transition return `204` before logs,
metrics, webhooks, or other provider side effects.

External side effects are at most once after the receipt transaction commits. A transactional
outbox is outside this change because the current observability pipeline is best effort and no
exactly-once delivery requirement is established.

### Middleware and policy

Add an Assistant-owned public construction facade under `api/assistant-api/callcontext`. It builds
the store-backed continuation authenticator without exporting internal persistence types. The
authenticator runs after Project, Organization, Service, and User authenticators and before the
Assistant policy middleware. Command code owns only dependency construction and ordering; it does
not contain credential or authorization decisions.

The authenticator activates only for the registered continuation route templates. It validates the
credential and state, reconstructs the stored Principal, and attaches it once. It does not claim
media, parse provider payloads, update call status, or emit side effects.

The Assistant policy catalog remains the sole authorization owner. Initial and catch-all routes use
the existing runtime alternatives. Continuation routes allow User or Project subjects with Project
context and `project.runtime.invoke`; delegation does not change the subject branch. A valid
credential without the permission returns `403 Forbidden`. A disabled route returns
`503 Service Unavailable`.

Catch-all event authentication must match both `OrganizationID` and `ProjectID` of the Principal
stored in the resolved CallContext before parsing, persistence, or side effects. A mismatch returns
`403 Forbidden`; the handler must not replace the incoming Principal before this comparison.

The current global middleware architecture requires one Assistant command wiring change to insert
the authenticator before policy. Moving authentication into handlers or evaluating policy twice was
rejected because either path creates a second authorization owner.

### Provider and transport contract

- Twilio, Exotel, Vobiz, Vonage, and Telnyx receive purpose handles in path-based continuation URLs.
- Vobiz receives an answer handle and exact context-derived media and event URLs.
- Asterisk WebSocket receives public context ID and media handle as separate ARI variables and uses
  both in the WebSocket path.
- Asterisk AudioSocket sends the media handle, not the public context ID, as its initial UUID frame.
  The server resolves its digest to CallContext and then performs the shared media claim.
- Asterisk deployment examples and UI instructions change atomically with server activation.
- SIP receives no external credential and retains its in-process Principal and media claim.
- Provider media framing, codecs, resampling, STT, TTS, VAD, and end-of-speech behavior do not
  change.

Asterisk inbound returns `text/plain` containing exactly
`<context-id>|<media-credential>` with no whitespace or trailing newline. The dialplan splits field
1 into `RAPIDA_CONTEXT_ID` and field 2 into `RAPIDA_MEDIA_CREDENTIAL`. WebSocket connects to
`/v1/talk/calls/${RAPIDA_CONTEXT_ID}/media/${RAPIDA_MEDIA_CREDENTIAL}`. AudioSocket sends
`${RAPIDA_MEDIA_CREDENTIAL}` as its UUID argument. Outbound ARI requests set exactly the same two
variables. Missing, extra, empty, or non-UUID fields fail before media startup.

For a persisted SIP CallContext, losing the atomic claim terminates the new pipeline and must not
fall back to `Get`. An already established in-process SIP session may continue only under its
existing session owner; an unsaved inbound SIP context follows the existing in-process path and
does not create a second persisted claim owner.

Continuation credentials are never query parameters, so provider POST parsers retain body
ownership. Initial and catch-all routes still support configured `x-api-key` query authentication;
provider raw payloads, logs, metrics, traces, and webhooks must remove authentication fields.

### CallContext schema contraction

Migration `000062` remains unchanged. Credential and receipt tables are additive and ship before
any CallContext contraction.

After the RFC 0096 old-binary rollback window closes, reduce `call_contexts` from 28 columns to the
following 16-column target:

```text
context_id
status
assistant_id
conversation_id
project_id
organization_id
auth_principal
provider
direction
caller_number
from_number
created_date
assistant_provider_id
channel_uuid
call_status
call_status_detail
```

Keep `status` and `call_status` as separate scalar state machines. `status` owns media claim and
terminal suppression. `call_status` owns provider progression and compare-and-set updates. Keep
Project and Organization projections because they provide an independent Tenant agreement and
project cleanup contract.

Replace `call_error`, `failure_class`, `failure_reason`, `disconnect_reason`, `retryable`, and
`provider_status_code` with one nullable, strict, versioned `call_status_detail jsonb` value.
Version 1 is this closed object, with every field required and no null values:

```json
{
  "version": 1,
  "error": "",
  "failureClass": "",
  "failureReason": "",
  "disconnectReason": "",
  "retryable": false,
  "providerStatusCode": 0
}
```

Empty strings, `false`, and zero preserve the current scalar defaults. Updates replace the whole
object; malformed values, unknown fields, null fields, trailing values, and unsupported versions
fail closed on read. During compatibility, readers treat SQL `NULL` as pre-expansion history only.
Green status writes always populate JSON and the six scalar columns. Backfill updates only null JSON
rows. Validation aborts if a nonnull JSON value disagrees with its scalar projection. Keep
`call_status` scalar for compare-and-set predicates.

Drop numeric `id`, `updated_date`, and the five legacy authentication columns only after external
database-consumer attestation, rollback closure, data profiling, and archive or purge approval.
Promote the existing unique `context_id` to the primary key while retaining nullable `id` during
one compatibility release. Do not fabricate IDs or authentication evidence in a down migration.

Retain indexes for exact context lookup and owned cleanup. Add a nonunique composite index on
`(provider, assistant_id, channel_uuid, created_date DESC)` for callback correlation. Index changes
require query-plan and production index-usage evidence. A concurrent index operation is an
operational step outside a transactional contraction migration.

The contraction is a later release. Shipping its migration in the credential expansion release is
prohibited because automatic startup migration would remove the preceding binary's rollback
contract before the observation window closes.

### Logging and secret handling

The shared HTTP request logger records method, Gin route template, status, and duration after
completion. It never records concrete paths or queries. Unmatched routes use a fixed marker.

Application, ingress, CDN, WAF, and tracing configurations must redact credential path segments.
Errors may include context IDs but never handles, handle digests, key IDs, raw provider URLs, raw
authentication query fields, or event receipt digests. Generated provider URLs remain bounded to
approximately 1 KB and are tested for every provider.

## Contracts and Ownership

- `api/assistant-api/internal/callcontext` owns credential derivation and verification, credential
  and receipt persistence, Principal reconstruction, media claim, conditional event application,
  and schema conversion.
- `api/assistant-api/callcontext` owns the public authenticator construction boundary.
- `pkg/authentication` remains the sole owner of valid Principal construction.
- The Assistant policy catalog owns route actor, context, and permission authorization.
- `cmd/assistant` owns middleware dependency wiring and order only.
- Talk handlers own response mapping and invoke side effects only after Store reports an applied
  event.
- Telephony provider adapters own protocol-specific URL placement and stable event identity.
- The AudioSocket server owns first-frame parsing and delegates credential resolution and media
  claim to CallContext.
- The root configuration owner distributes the dedicated call-credential key ring consistently to
  every Assistant region.
- One authoritative Postgres writer, or a synchronously consistent global database, owns
  credential lookup, revocation, media claim, event receipt, and terminal transitions. An
  asynchronously replicated cache is never an authorization source.
- Public protobuf and SDK contracts do not change. Provider callback URLs, Asterisk variables,
  AudioSocket first-frame meaning, and internal database schema do change.
- Credential rows are deleted after `expires_date` plus the 60-second allowance and operational
  audit grace. Event receipts remain until their CallContext retention owner deletes the context.
  Parent deletion cascades to credentials and receipts before key-reference retirement checks.

## Alternatives Rejected

- Stateless JWTs: rejected because they require a rotating signing contract, do not fit the
  AudioSocket UUID frame, and add claims that duplicate CallContext.
- Random digest-only handles: rejected because raw handles cannot be reproduced after restart for
  deterministic Vobiz answer retries without storing or encrypting bearer secrets.
- One credential for every purpose: rejected because event lifetime and exposure would expand
  media and answer authority.
- Context UUID as bearer credential: rejected because it is intentionally visible and currently
  acts as unsafe AudioSocket proof.
- Query credentials: rejected because Twilio media cannot rely on them, provider parsers conflict
  with them, and infrastructure commonly logs queries.
- Platform Project key in provider URLs: rejected because the service does not retain raw initiating
  credentials and must not expose long-lived Project authority.
- Internal service assertions: rejected because they identify services and are not call-purpose
  credentials.
- Handler-owned authorization: rejected because it bypasses or duplicates the policy owner.
- Merging `status` and `call_status`: rejected because media claim and provider progression have
  valid independent transitions and compare-and-set predicates.
- Removing Tenant projections: rejected because they remain an accepted fail-closed integrity and
  cleanup contract.
- Transactional outbox: deferred because exactly-once external side effects are not an established
  requirement for this change.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Provider continuation URLs and Asterisk variables change. Old calls must drain before activation. AudioSocket dialplans must send the media handle instead of context ID. Initial platform-authenticated routes remain compatible. |
| Failure and recovery | Missing, malformed, mixed, expired, revoked, or mismatched credentials fail with `401`; missing permission fails with `403`; duplicate media fails with `409`; terminal or duplicate provider retries return `204`; disabled policy or authoritative database failure returns `503`. Restart reproduces active handles from metadata and retained keys. |
| Security and privacy | Purpose separation, bounded expiry, digest-only storage, dedicated rotating keys, exact route binding, terminal gating, and log redaction limit credential exposure. The stored Principal remains nonsecret security evidence and is never placed in the handle. |
| Data and migration | Two additive tables and a later expand-contract CallContext migration are required. Legacy auth columns and historical null Principals remain until rollback and archive gates close. Destructive contraction requires backup and cannot have a truthful synthetic down migration. |
| Concurrency and resources | One database remains the linearizable owner. Media claim, event receipt, terminal transition, revocation, and answer retry rules are explicit. Authentication adds indexed credential and context reads but no cache, goroutine, timer, or channel. |
| Operations and observability | Operators must distribute and retire key-ring entries, coordinate Asterisk rollout, drain legacy calls, inspect external database consumers, redact infrastructure paths, retain bounded credential and receipt rows, and monitor route-template response codes. |

## Rollout and Rollback

Deliver the change in three deployable releases: credential expansion and activation, CallContext
compatibility, then CallContext contraction.

Credential expansion and activation release:

1. Distribute the initial verification key to every region and configure one issuance key.
2. Add credential and receipt tables plus indexes without changing existing CallContext columns.
3. Deploy a compatibility binary that can verify new credentials but continues generating legacy
   URLs. Keep new continuation policies disabled. Green validation receives no call-creation traffic.
4. Update Asterisk WebSocket and AudioSocket dialplans and verify both values before traffic switch.
5. Pause new calls before any new-URL writer receives traffic. Stop old writers with automatic
   restart disabled, then drain nonterminal calls, legacy continuation URLs, and provider retries.
6. Deploy the activation binary that generates only new URLs and enable continuation policies as
   the same traffic switch. Do not run mixed URL writers.
7. Verify every provider and observe for the longest credential lifetime plus callback grace.

Rollback before activation restores the prior image and dialplan. Rollback after activation pauses
new calls, drains or terminates new-format contexts, disables continuation policies, restores the
prior image, and then restores the prior dialplan. Credential tables remain additive and inert.

CallContext compatibility release:

1. Record closure of the RFC 0096 old-binary rollback window and inventory all deployed images.
2. Obtain database, analytics, CDC, support, backup, and retention-owner attestations.
3. Add `call_status_detail`, dual-write, backfill if historical detail is retained, and validate.
4. Promote `context_id` while retaining nullable numeric `id` for this compatibility release.
5. Observe the full approved rollback window with both representations consistent.

CallContext contraction release:

1. Take and verify a restorable backup, archive or purge unconvertible terminal evidence by policy,
   stop writers, and run bounded-lock preflight checks.
2. Drop numeric ID, five legacy auth columns, six scalar detail columns, and `updated_date` in one
   later forward contraction migration.
3. Verify catalog shape, row counts, context lookup, provider correlation, and cleanup ownership
   before restoring traffic.

After contraction, rollback requires coordinated database restore or forward repair with the
matching image and migration metadata. A down migration must not recreate empty security evidence
or fabricated identifiers.

Stop rollout on any wrong-context or wrong-purpose admission, cross-Project callback, duplicate
side effect, raw credential in any log plane, two successful media claims, unexpected provider
`401`, database divergence between regions, failed migration precondition, or inability to restore
the verified backup.

## Verification

Acceptance requires:

- deterministic handle vectors, digest-only persistence, key overlap, key retirement, duplicate ID,
  duplicate decoded key material, key parsing, expiry, revocation, tamper, purpose, provider,
  assistant, context, route, and method tests;
- middleware-order tests proving platform credentials and continuation handles authenticate before
  the same policy owner, with mixed credentials rejected;
- media tests proving exactly one claim wins before WebSocket upgrade or AudioSocket startup;
- SIP tests proving a lost persisted claim fails closed and cannot start a second pipeline;
- answer tests proving restart-stable Vobiz responses and side-effect-free retries;
- event tests proving receipt uniqueness, nonterminal compare-and-set behavior, terminal races, and
  no duplicate logs, metrics, webhooks, or state effects;
- direct and delegated stored Principals passing the same `project.runtime.invoke` policy and
  missing permission failing with `403`;
- provider URL tests for Twilio, Exotel, Vobiz, Vonage, Telnyx, and Asterisk plus URL length limits;
- Asterisk WebSocket, AudioSocket, and SIP regression tests;
- initial and catch-all platform-credential success, query/body conflict rejection, and exact
  Organization and Project equality before effects;
- request, provider payload, error, metric, trace, webhook, and fixture checks proving credentials
  are absent;
- real PostgreSQL migration tests for fresh history, version-61 and version-62 upgrades, lock
  timeout, writer exclusion, expand/backfill/validate/contract refusal and success, catalog shape,
  backup restoration, and preceding-image compatibility;
- external-consumer and key-distribution rollout evidence; and
- focused, race, integration, smoke, style, finalization, and high-risk independent review passing
  with no unresolved critical or major findings.

Run:

```bash
go test -count=1 ./config ./cmd/assistant ./pkg/middlewares ./pkg/middlewares/authentication ./pkg/authentication/policy
go test -count=1 ./api/assistant-api/callcontext ./api/assistant-api/router ./api/assistant-api/api/talk ./api/assistant-api/internal/callcontext
go test -count=1 ./api/assistant-api/internal/channel/telephony/... ./api/assistant-api/socket ./api/assistant-api/sip/...
go test -race -count=1 ./cmd/assistant ./pkg/middlewares ./api/assistant-api/callcontext ./api/assistant-api/api/talk ./api/assistant-api/internal/callcontext ./api/assistant-api/internal/channel/telephony/... ./api/assistant-api/socket ./api/assistant-api/sip/...
just ci-telephony-callbacks
just ci-integration
just ci-smoke
just validate-rfc-layout
git diff --check
just agent-style-check
just agent-finalize "config,cmd/assistant,pkg/middlewares,pkg/authentication/policy,api/assistant-api/callcontext,api/assistant-api/api/talk,api/assistant-api/internal/callcontext,api/assistant-api/internal/channel/telephony,api/assistant-api/internal/type,api/assistant-api/router,api/assistant-api/socket,api/assistant-api/sip,api/assistant-api/migrations,tests/integration/telephony/callbacks,tests/smoke,ui/src/app/components/dialogs/assistant,rfcs/0101-assistant-call-context-http-authentication.md"
bin/agent-review --working-tree --risk high
```

## Review and Approval

- Challenger: Independent schema, migration, security, and provider-compatibility reviewers
- Outcome: Approved
- Resolved findings: Replaced query JWTs with reproducible purpose handles; secured AudioSocket;
  separated media claim from retryable credentials; added event receipt ownership, key overlap,
  multi-region consistency, provider-neutral routes, infrastructure redaction, staged contraction,
  real migration verification, and explicit command-wiring scope.
- Open questions: None
- Approval reference: Independent final challenge approved decision digest `38a05684721b3bb0e727601955a57bc535913c81d609bb3af38586c28282328a` on 2026-12-01; repository owner approved the accepted RFC in this session on 2026-12-01
