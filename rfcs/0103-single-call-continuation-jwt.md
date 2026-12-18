# RFC 0103: Single Call Continuation JWT

- Status: Draft
- Owner: Access Management and Voice Platform
- Approved by: Pending
- Date: 2026-12-06
- Supersedes: RFC 0101 only for continuation credential format, lifetime, persistence, revocation, Asterisk bootstrap, and the sentence that every terminal CallContext rejects every purpose; RFC 0102 remains authoritative for media claim ownership and recovery

## Context

RFC 0101 introduced separate opaque `media`, `event`, and `answer` handles for telephony
continuation routes. The current candidate persists derivation and lifetime state for every handle,
performs a credential lookup before the required CallContext lookup, and reproduces each handle so
provider URLs can be rebuilt after restart. Media and answer handles last 15 minutes, while event
handles last 24 hours.

CallContext is already the authoritative session bootstrap record. It owns provider and assistant
identity and a Version 1 Principal snapshot. Continuation authentication reconstructs that stored
Principal before the existing Assistant policy checks `project.runtime.invoke`. The credential is
therefore proof of server issuance and a CallContext lookup key, not an authorization or business
state source.

One server-issued JWT can replace the three HTTP and WebSocket handles without changing route
shapes, provider methods, Principal reconstruction, policy, call handling, media ownership, or event
application. This removes the general purpose-credential lifecycle and its extra lookup. It also
deliberately expands one stolen route credential from one purpose to every supported continuation
purpose for the same call, and changes the longest callback window to 60 minutes.

Asterisk AudioSocket is the protocol exception. Its first frame is externally defined as type
`0x01`, a two-byte length, and exactly 16 UUID bytes. A compact JWT cannot be sent in that frame, so
AudioSocket still requires a separate, independently verifiable UUID credential. SIP has no external
continuation credential, and WebRTC admission remains on its existing gRPC and policy path.

The opaque credential implementation, RFC 0101 migration 000063 candidate, and related files are
not present in repository history as of 2026-12-06. They exist only in the shared working tree.
Repository evidence cannot prove whether an external environment ran that migration or issued an
opaque handle. The direct cleanup in this decision therefore requires deployment-owner attestation
before acceptance.

This draft is based on the reviewed task plan with SHA-256
`e25768936e8f33c848db451b77d8d1b15f2126d61602178a67515d4786a3047d`.
The migration and byte-contract changes below are correction round two of two. No further RFC
correction round is available without owner escalation under the Governed lifecycle.

## Decision

### One route JWT

Issue one compact JWT for each CallContext and use the same value, unchanged, in the final
credential segment of every supported HTTP and WebSocket continuation route:

```text
/v1/talk/calls/:contextId/media/:credential
/v1/talk/calls/:contextId/events/:credential
/v1/talk/calls/:contextId/answer/:credential
```

Route templates, URL schemes, HTTP methods, payloads, and the closed provider support matrix remain
as defined by RFC 0101. The registered route and stored provider, not a token purpose claim, select
the allowed operation. Unknown providers and unsupported route and method combinations fail before
Principal attachment.

The JWT header is a closed object containing exactly:

```json
{
  "alg": "HS256",
  "typ": "JWT",
  "kid": "<configured-continuation-key-id>"
}
```

The claims are a closed Version 1 object containing exactly `version`, `iss`, `aud`, `sub`,
`provider`, `assistantId`, `iat`, and `exp`. `version` is `1`; `iss` is the configured Assistant
service name; `aud` is the fixed Assistant call-continuation audience; and `sub` is the CallContext
ID. Provider and assistant ID are copied from that CallContext. Times are UTC whole seconds, and
`exp - iat` is exactly 3600 seconds. Verification permits 60 seconds of clock allowance only at the
issued-at and expiry boundaries. Issuance never extends the 60-minute lifetime.

The encoded value has exactly three canonical, unpadded base64url segments. Verification rejects
duplicate JSON members, unknown header or claim members, noncanonical encoding, a missing or unknown
key ID, any algorithm other than HS256, an issuer or audience mismatch, a lifetime other than 3600
seconds, and invalid issued-at or expiry time. The key ID performs an exact lookup in a dedicated
Assistant continuation signing-key ring. The platform root secret and internal service-assertion
keys are not valid continuation keys.

The token contains no Principal, tenant, actor, proof, authorities, route permission, provider
secret, media claim, or call-state data. After signature and claim verification, the authenticator
loads the exact CallContext, requires context, provider, and assistant agreement, reconstructs the
stored Principal, and attaches it once. The persisted continuation authentication value described
below holds the selected issuance key ID and issued time, so the same token can be reproduced after
restart without persisting the JWT or signature.

The configured active key is required and selected only while preparing a new non-SIP CallContext.
Verification and reproduction select the persisted key ID from the retained key map and never fall
back to, or require, the current active key. A read-only or drain instance can therefore verify and
reproduce existing bearers with retained keys while new call creation remains disabled. A key
remains retained until at least 60 minutes plus the 60-second clock allowance after its last
issuance. Every Assistant instance serving the deployment uses the same retained key set, and every
instance allowed to create new calls uses the same configured active key.

### One-to-one continuation authentication state

Persist continuation authentication state on its owning CallContext rather than in a second
credential table. One nullable `continuation_authentication` JSON value is the complete Version 1
state:

```json
{
  "version": 1,
  "keyId": "continuation-2026-12",
  "issuedUnix": 1796515200,
  "audioSocketDigest": "<64-lowercase-hex-sha256>"
}
```

The object contains exactly `version`, `keyId`, and `issuedUnix`, plus `audioSocketDigest` only for
Asterisk. `version` is the integer `1`; `keyId` satisfies the dedicated key-ring identifier contract;
and `issuedUnix` is a nonnegative integer UTC whole-second value that fits an unsigned 64-bit
integer. The optional digest is exactly 32 bytes
encoded as 64 lowercase hexadecimal characters. It is SHA-256 over the canonical 16 UUID bytes,
not over their string form. The database permits `NULL` only when provider is SIP or status is one
of the terminal values `completed`, `failed`, or `cancelled`. This allowance preserves mixed
history; it does not permit application creation of a non-SIP context without state or clearing
valid state during a terminal transition. Asterisk requires the digest, and every other provider
with HTTP or WebSocket continuation forbids it.

The database enforces the closed object shape, field types, key ID syntax, provider-specific null
and digest rules, and whole-second issued time. A unique partial expression index on
`audioSocketDigest` resolves an AudioSocket UUID directly to its one CallContext. The JWT verifier
already has the context ID from the route and reads the same CallContext row. No general credential
row, foreign-key lifecycle, expiry index, revocation column, or second authentication-state owner is
created.

Before the single CallContext insert, the setup owner generates the context ID, selects the
configured active key, captures one whole-second issued time, builds and validates the strict JSON
value, deterministically derives the route JWT and optional AudioSocket UUID, calculates the UUID
digest, and validates every provider URL or bootstrap value. The one insert persists the pending
CallContext, Principal snapshot, and continuation authentication state together. Failure in context
ID generation, key selection, signing, UUID derivation, JSON validation, URL construction, or the
insert returns setup failure before provider instructions and cannot leave an orphan pending
CallContext.

For Asterisk, derive the AudioSocket UUID from this byte-exact HMAC input:

```text
0x01
|| uint16_be(46)
|| ascii("rapida.assistant.call-continuation.audiosocket")
|| uint16_be(len(context_id_utf8)) || context_id_utf8
|| uint16_be(len(provider_ascii)) || provider_ascii
|| uint64_be(assistant_id)
|| uint64_be(issued_unix)
```

`0x01` is the derivation version, and the following 46-byte ASCII literal is the fixed domain. The
context ID is valid UTF-8, contains 1 through 36 bytes, and is framed by one unsigned 16-bit length.
Provider is the registered lowercase ASCII identifier, contains only `a-z`, `0-9`, `.`, `_`, or
`-`, contains at most 65535 bytes, and is framed by one unsigned 16-bit length. Assistant ID is a
nonzero unsigned 64-bit integer.
Issued Unix is the nonnegative whole-second value from `issuedUnix`, represented as an unsigned
64-bit integer. Every integer and length is encoded big-endian, and no terminator, separator,
Unicode conversion, or implicit field is present.

Compute HMAC-SHA256 over that input with the 32-byte continuation key selected by persisted `keyId`.
Copy the first 16 HMAC bytes, set zero-based byte 6 to `(byte6 & 0x0f) | 0x40`, and set zero-based
byte 8 to `(byte8 & 0x3f) | 0x80`. Encode the adjusted bytes as the canonical lowercase
`8-4-4-4-12` UUID string. Compute `audioSocketDigest` as lowercase hexadecimal SHA-256 over the
adjusted raw 16 UUID bytes, not the UUID string. The digest index locates the CallContext; the
service repeats this derivation and compares the raw 16 bytes in constant time. Neither raw bearer
is persisted.

The normative deterministic vector uses key bytes `00 01 02 ... 1f`, context ID
`123e4567-e89b-12d3-a456-426614174000`, provider `asterisk`, assistant ID `42`, and issued Unix
`1796515200`:

```text
input = 01002e7261706964612e617373697374616e742e63616c6c2d636f6e74696e756174696f6e2e617564696f736f636b6574002431323365343536372d653839622d313264332d613435362d3432363631343137343030300008617374657269736b000000000000002a000000006b14a580
hmac_sha256 = a958ef0885c8cbb551a72122d90f1c8bcb7d021b8cd518b8fb1f0f7412d054ea
uuid = a958ef08-85c8-4bb5-91a7-2122d90f1c8b
audio_socket_digest = f836bd3717435ccb778fb9131214a98e4052f681bb0e6d646bda37e4dfcf0666
```

### Mixed-history migration contract

Historical rows have no continuation authentication value. The migration never fabricates a key
ID, issued time, JWT, AudioSocket UUID, or digest for those rows. Before enforcing the new writer
contract, deployment pauses new call creation, stops every old writer with automatic restart
disabled, and drains every pre-migration nonterminal non-SIP CallContext. Legacy terminal rows may
retain `NULL`, and SIP rows may retain `NULL` for their full retention lifetime.

The database change uses this bounded sequence:

1. Add nullable `continuation_authentication jsonb` without a default under a five-second lock
   timeout. This expansion may coexist briefly with old writers because no constraint exists yet.
2. Create the unique partial expression index on nonnull `audioSocketDigest` concurrently with a
   bounded statement timeout. A timeout aborts for retry and is never bypassed.
3. Pause new calls, stop all old writers, and drain every nonterminal non-SIP row whose
   `continuation_authentication` is `NULL`. A zero-row preflight query is the deployment gate.
4. Add the strict shape, type, provider, status, and nullability check constraint as `NOT VALID`
   under the same lock timeout. PostgreSQL enforces it for every new insert and touched row even
   before validation. The constraint accepts `NULL` only for SIP or terminal rows and rejects a
   nonterminal non-SIP `NULL`.
5. Validate the constraint separately with a bounded statement timeout. A validation failure stops
   deployment and leaves new calls disabled. It is not replaced with a weaker constraint.
6. Deploy the new writer and enable call creation only after validation. Its create boundary
   requires every new non-SIP CallContext to carry a valid Version 1 value in the same insert; SIP
   may carry `NULL`.

Terminal state transitions update status and event state without changing
`continuation_authentication`. A valid value remains present after completion, failure, or
cancellation. The database permits terminal `NULL` only for legacy compatibility; application
updates never use that permission to erase authentication state.

CallContext retention owns cleanup of the JSON value and optional digest. Deleting the parent row
removes both and its index entry; no credential sweeper, per-token deletion, or historical backfill
exists. Legacy terminal and SIP `NULL` rows follow the existing CallContext retention policy. The
configuration owner retires a signing key only after 3660 seconds from its last issuance; expired
JSON references remain nonsecret audit metadata and do not extend key retention.

### Authentication and authorization boundary

The continuation authenticator remains after Project, Organization, Service, and User
authentication and before the Assistant policy middleware. It activates only for registered
continuation routes. A request that combines a platform Principal with a continuation JWT, places a
credential in the query, or presents a missing, malformed, expired, future, tampered, mismatched, or
unsupported token returns the existing generic `401 Unauthorized` before handler work. Token data
is never included in the response or error.

An authoritative CallContext store outage returns `503 Service Unavailable` after cryptographic
verification and before handler, policy, or provider work. An authenticated stored Principal that
lacks `project.runtime.invoke` still receives `403 Forbidden` from the existing policy owner. No
route becomes public, and the authenticator does not make an authorization decision.

The JWT is replayable on supported routes until expiry. Event and Vobiz answer retries may reuse it.
A nonterminal JWT has no individual revocation operation. The 60-minute expiry, route-specific
terminal behavior, closed provider and method matrix, policy evaluation, media claim, and event
receipt rules are the accepted compensating boundaries. Expiry is checked at WebSocket upgrade and
does not terminate an already authenticated, claimed, and established media session.

Terminal behavior remains owned by each registered route:

- Media JWT authentication rejects a terminal CallContext with generic `401 Unauthorized` before a
  claim, WebSocket upgrade, streamer construction, or media startup. AudioSocket does the same after
  UUID proof and before its claim.
- Event JWT authentication may succeed for a terminal CallContext. The unchanged event receipt and
  state owner then suppresses a duplicate, backward, or terminal-losing update and preserves its
  existing side-effect-free `204 No Content` response.
- Vobiz answer JWT authentication may succeed for a claimed or terminal CallContext. The unchanged
  answer handler retains its existing retry and side-effect-free `204 No Content` outcomes.

These route-specific rules supersede RFC 0101's contradictory sentence that a terminal CallContext
rejects every credential purpose. Authentication still precedes policy and handler work, but it
does not take terminal retry ownership away from event or answer state.

### AudioSocket protocol credential

Asterisk receives two different 60-minute bearer values at its bootstrap boundary:

- the shared continuation JWT for WebSocket, event, and other HTTP continuation paths; and
- a separate canonical UUID only for the AudioSocket first frame.

The bootstrap fields are named and ordered exactly `context ID | route JWT | AudioSocket UUID`. The
wire response is `<context-id>|<route-jwt>|<audio-socket-uuid>` with no whitespace or trailing
newline. Inbound dialplans and outbound ARI use exactly `RAPIDA_CONTEXT_ID`,
`RAPIDA_CONTINUATION_JWT`, and `RAPIDA_AUDIO_SOCKET_CREDENTIAL` for those values. Operator and UI
dialplan guidance uses `RAPIDA_CONTINUATION_JWT` only in WebSocket paths and
`RAPIDA_AUDIO_SOCKET_CREDENTIAL` only as the AudioSocket argument. Missing, extra, empty, misplaced,
or malformed fields fail before media startup. This three-field contract and the corresponding
server, UI, ARI, and operator instructions activate atomically.

The AudioSocket UUID is issued from the same persisted key ID and whole-second issued time as the
route JWT. Its lifetime is exactly 3600 seconds, with the same 60-second verifier allowance at the
issued-at and expiry boundaries. The issuing key remains retained for both bearers until at least
3660 seconds after its last issuance. Verification resolves the indexed digest from the owning
CallContext, compares proof in constant time, requires provider Asterisk, rejects terminal contexts,
reconstructs the stored Principal, and then enters the existing media-claim path. The AudioSocket
first frame remains type `0x01` with exactly 16 UUID bytes. A JWT is never accepted by that parser.

### Authentication-only cleanup boundary

Before the first release, remove the general `media`, `event`, and `answer` credential rows,
purpose abstraction, purpose lifetimes, route-handle lookup, revocation operations, and partial
multi-handle issuance cleanup. Retain only the one-to-one CallContext continuation authentication
value with its optional Asterisk digest. Event receipt state remains intact.

This cleanup does not change call creation, conversation creation, provider API calls, status
parsing, callback identity, media framing, codecs, resampling, call timeout, or teardown. It does not
change the Principal snapshot schema or reconstruction, policy actors or permissions, media-claim
state or lease behavior, event digest or deduplication, provider status ordering, or side-effect
sequencing. Non-Asterisk provider production behavior remains unchanged outside the typed
continuation boundary.

SIP receives neither JWT nor AudioSocket UUID and keeps its in-process Principal, signaling, RTP,
and media claim behavior. WebRTC registration, gRPC stream policy, Principal, and media behavior
remain unchanged. RFC 0102 continues to own claim, commit, release, recovery, conflict, and
single-media-owner semantics for WebSocket, AudioSocket, and persisted SIP paths.

Service-owned application logs, metrics, traces, errors, and test output must omit concrete JWTs,
signatures, AudioSocket UUIDs, key IDs, provider URLs, queries, and digests. Route-template status
and duration logging remains authoritative. Deployment-owned ingress, proxy, CDN, WAF, and tracing
log planes require a recorded redaction attestation before activation.

The service cannot guarantee redaction inside third-party telephony provider dashboards, support
systems, or logs because providers must receive a bearer-bearing URL or Asterisk bootstrap value to
continue the call. The provider and security owners must inventory those planes, apply available
provider-side controls, and explicitly accept the residual bearer exposure before RFC acceptance.
The 60-minute lifetime and dedicated per-call scope bound, but do not remove, that exposure.

## Contracts and Ownership

- The Assistant CallContext authentication owner owns the closed JWT contract, dedicated key ring,
  issuance, reproduction, strict verification, and generic authentication failures.
- CallContext persistence remains authoritative for provider, assistant, tenant projections,
  Principal snapshot, status, and the strict one-to-one continuation authentication value. The JWT
  does not become a second source of those facts.
- The public Assistant continuation-authentication facade owns registered-route activation, path
  extraction, CallContext agreement, Principal attachment, and transport error mapping.
- The Assistant policy catalog remains the sole owner of route actor, Project context, and
  `project.runtime.invoke` authorization. Authentication does not edit or bypass policy.
- The telephony continuation boundary owns the provider-neutral context ID, route JWT, and optional
  AudioSocket UUID value. Provider call logic does not issue or verify credentials.
- The Asterisk authentication adapter owns separation of WebSocket JWT material from AudioSocket
  UUID material. The AudioSocket ingress owner retains exact first-frame parsing.
- The media-claim Store and transport handlers retain claim, commit, release, and cleanup ownership.
  Authentication completes before a media claim is attempted.
- The event-receipt Store remains authoritative for event identity, ordering, terminal suppression,
  and deduplication before side effects.
- The Assistant configuration owner distributes the dedicated active and retained key set to every
  instance. The active key is selected only at new CallContext preparation; persisted key IDs select
  retained keys for verification and reproduction.
- The CallContext retention owner deletes continuation authentication state and its digest index
  entry with the parent row. It never backfills historical authentication evidence.
- The deployment owner owns the attestation that the opaque candidate never shipped, deployment log
  plane redaction, coordinated traffic switch, drain, key-retention window, and rollback gate.
- The provider and security owners own provider log-plane inventory, available provider-side
  controls, and explicit acceptance of unavoidable third-party bearer exposure.
- Public protobuf and SDK contracts do not change. Continuation URL credential syntax, lifetime,
  Asterisk bootstrap fields, and internal authentication persistence do change.

## Alternatives Rejected

- Keep the three opaque purpose handles: rejected because it preserves purpose rows, multiple
  lifetimes, reproduction logic, revocation paths, partial issuance cleanup, and an avoidable
  credential lookup.
- Issue one JWT per purpose: rejected because it recreates the current credential family and does
  not satisfy the single-token contract.
- Use one opaque handle for all routes: rejected because it retains server-side route credential
  persistence and lookup without providing a protocol benefit.
- Put the AudioSocket digest in a separate one-to-one credential table: rejected because its
  lifecycle is identical to CallContext, the state has no independent mutation or retention owner,
  and a strict JSON value plus one partial digest index provides the required reverse lookup with
  fewer rows, constraints, and cleanup paths.
- Store the continuation key ID, issued time, and AudioSocket digest as separate scalar columns:
  rejected because they form one versioned authentication value with one construction and
  validation boundary, while only the optional digest requires an expression index.
- Put Principal, tenant, permission, policy, media-claim, or call-state data in the JWT: rejected
  because CallContext and policy are the existing sources of truth and token copies would become
  stale authorization or business state.
- Reuse the internal service-assertion issuer: rejected because service destination and delegated
  Principal claims have different ownership, consumers, and lifetime.
- Add asymmetric signing, JWKS, introspection, refresh tokens, or a token service: rejected because
  Assistant is both issuer and verifier, and a dedicated symmetric key ring satisfies the current
  deployment contract with fewer moving parts.
- Put the JWT in AudioSocket or add another pre-media frame: rejected because Asterisk
  `res_audiosocket` owns the external exact-16-byte UUID framing contract.
- Put credentials in queries, provider bodies, or new headers: rejected because providers cannot
  use one common placement, existing parsers own those fields, and route templates already provide
  the required path slot.
- Move authentication or authorization into handlers: rejected because it would duplicate policy
  ownership and permit handler work before a uniform trust decision.
- Preserve individual route-token revocation: rejected because no current call business path uses
  revocation, while bounded expiry and existing state gates satisfy the approved continuation
  requirement without a second token-state source.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | The route templates and provider methods remain stable, but a UUID final segment becomes one JWT shared by all supported routes. Event validity contracts from 24 hours to 60 minutes, so callbacks arriving after expiry receive `401` and may leave internal terminal state stale. Asterisk changes from two bootstrap values to three and requires an atomic server, UI, ARI, and operator rollout. SIP, WebRTC, protobuf, and SDK contracts do not change. |
| Failure and recovery | Invalid route tokens fail generically before handler work except that valid event and answer authentication intentionally reaches their unchanged terminal retry owners. A CallContext store outage fails with `503`. All continuation state and values are prepared before one CallContext insert, so issuance failure cannot orphan a pending context. Bearers are reproduced from the strict value and retained keys after restart. Rollback pauses new calls and continuation ingress, drains active calls, and never makes routes public or bypasses policy. |
| Security and privacy | One stolen JWT reaches media, event, and answer routes supported for that call instead of one purpose. The JWT and AudioSocket UUID both have exact 60-minute lifetimes, strict verification, dedicated keys, CallContext agreement, the provider and method matrix, policy, route-specific terminal behavior, media claims, and event receipts. Individual JWT revocation is removed. Service-owned outputs redact bearers. Third-party providers necessarily receive them, so provider-side controls and explicit owner acceptance are required rather than an unenforceable guarantee. |
| Data and migration | The direct path reshapes the unshipped credential migration, retains event receipts, and adds one strict nullable continuation authentication JSON value plus a unique partial Asterisk digest index. Old writers stop and every pre-migration nonterminal non-SIP context drains before the `NOT VALID` constraint is added and separately validated. Legacy terminal and SIP rows may remain `NULL`; new non-SIP rows may not. No backfill fabricates authentication evidence. This path is safe only if no environment ran the candidate opaque migration or issued opaque handles. |
| Concurrency and resources | Authentication adds no goroutine, timer, channel, cache, or new media owner. JWT verification removes one general credential lookup but still requires the authoritative CallContext read. RFC 0102 media claim linearization and event receipt transactions remain unchanged, so replay does not create a second media owner or duplicate an applied event. |
| Operations and observability | Operators must distribute identical key rings, retain old keys for at least 3660 seconds after last issuance, attest deployment-owned log-plane redaction, inventory provider-side exposure, coordinate the exact Asterisk three-value rollout, and watch `401`, `403`, `409`, and `503` by route template without service-owned credential logging. Unexpected service-owned bearer exposure, unaccepted provider exposure, key disagreement, AudioSocket field mismatch, late callback rejection, or provider media regression stops rollout. |

## Rollout and Rollback

The preferred rollout is a direct replacement before first ship. It is permitted only after the
deployment owner confirms that no environment ran the opaque migration candidate or issued an RFC
0101 purpose handle. If that attestation is false or unavailable, this rollout is prohibited. The
decision must return to Draft and be revised to include a dual-verifier compatibility release,
opaque issuance cutoff evidence, active-call drain, and retention of old verification and rows for
at least 24 hours plus clock allowance after the last opaque issuance.

For the direct path:

1. Record owner acceptance of the one-token cross-purpose scope, removal of individual revocation,
   60-minute callback limit, provider callback grace assumptions, provider-side bearer exposure, and
   the deployment and provider log-plane attestations.
2. Distribute the dedicated retained key ring to every Assistant instance and configure one common
   active key only on instances allowed to prepare new calls. Prove malformed, duplicated, or unsafe
   retained key material fails startup, while absence of an active key disables new preparation but
   does not prevent verification or reproduction of an existing persisted key ID.
3. Add the nullable JSON column and concurrent partial digest index using the bounded expansion
   sequence. Do not backfill historical authentication state.
4. Pause new calls, stop old writers with restart disabled, and drain every pre-migration
   nonterminal non-SIP context. Add the constraint `NOT VALID`, verify it rejects new invalid writes,
   pass the zero-row preflight, and validate it separately before deploying the new writer.
5. Deploy the JWT-capable server with continuation ingress and new call creation still paused.
   Verify every creating instance has the same active key and every serving instance has the same
   retained set.
6. Activate the exact `context ID | route JWT | AudioSocket UUID` response,
   `RAPIDA_CONTEXT_ID`, `RAPIDA_CONTINUATION_JWT`, `RAPIDA_AUDIO_SOCKET_CREDENTIAL`, UI guidance,
   and operator dialplans as one change. Reject old two-field or mixed credential bootstrap before
   media starts.
7. Enable new calls and continuation ingress through one controlled traffic switch. Verify every
   provider route, AudioSocket, SIP, and WebRTC before widening traffic.
8. Observe for at least the 60-minute lifetime plus clock allowance. Retain superseded keys until
   that window has elapsed after their last issuance and all affected calls have drained.

Stop rollout on wrong-context or cross-provider admission, unsupported method admission, policy
bypass, two media owners, duplicate event side effects, raw credential exposure, key disagreement,
unexpected provider callback expiry, AudioSocket framing or bootstrap mismatch, unexplained
authentication error growth, or provider call and media regression.

Rollback first disables continuation ingress and pauses new calls. Stop new writers, drain or
terminate JWT-format calls and established media under the existing call owner, restore the previous
Asterisk dialplan and server contract together, and only then restore the recorded prior image. A
prior writer cannot create a non-SIP context while the new nullability constraint remains, so call
creation stays disabled until that constraint is dropped under the same five-second lock timeout.
The nullable column and partial index may remain inert during image rollback.

Keep signing keys and JSON state until every issued bearer has exceeded lifetime plus allowance and
no new image can return. A down migration may drop the concurrent index and column only after a
zero-active-context assertion, a verified backup, and confirmation that no compatible image can
return; otherwise it refuses to proceed. Rollback never converts `NULL` history into invented
authentication state and never clears valid JSON during a terminal transition. Failure to prove the
drain or schema gate leaves the JWT-compatible image deployed with ingress disabled. No rollback
path may accept an unauthenticated route or skip policy.

## Verification

Acceptance requires:

- deterministic JWT and AudioSocket UUID issue, verify, and exact-reproduction vectors, including
  byte-for-byte assertion of the normative framed input, full HMAC, adjusted UUID bytes, canonical
  UUID, and raw-byte digest above; field-order, length-width, byte-order, invalid UTF-8, invalid
  provider ASCII, zero assistant ID, negative or overflowing time, version-bit, variant-bit, and
  string-digest rejection tests;
- active and retained key tests proving new non-SIP preparation requires and uses only the configured
  active key, while existing JWT and UUID verification and reproduction use only persisted key ID
  and retained keys even when the current active key differs or is unavailable;
- exact 60-minute lifetime and 60-second clock-boundary tests for both bearers; strict header, claim,
  algorithm, duplicate-member, canonical-encoding, UUID, and digest rejection; CallContext mismatch
  tests; and service-owned secret-redaction tests;
- middleware success and failure for every supported provider, route, and method, including missing,
  query, mixed platform Principal, wrong key, wrong issuer, wrong audience, expired, future,
  mismatched, store-unavailable, policy-denied, and handler-non-entry cases;
- unchanged Principal snapshot round trips and authorization results;
- explicit per-route terminal tests proving a valid media JWT fails before claim and upgrade, a valid
  AudioSocket UUID fails before claim and media startup, a valid event JWT reaches the unchanged
  receipt and state owner for its existing no-op response, and a valid answer JWT reaches the
  unchanged handler for its existing retry or `204` response;
- media claim success, conflict, cleanup, terminal race, and single-owner tests before and after
  WebSocket and AudioSocket authentication;
- event receipt duplicate, backward, terminal, retry, side-effect, and race tests with the shared
  JWT;
- provider URL, verb, payload, callback, maximum-length, media framing, and codec parity for Twilio,
  Exotel, Vobiz, Vonage, Telnyx, and Asterisk, with no non-Asterisk production behavior change;
- Asterisk exact field-order and variable-name tests for `context ID | route JWT | AudioSocket UUID`,
  `RAPIDA_CONTEXT_ID`, `RAPIDA_CONTINUATION_JWT`, and `RAPIDA_AUDIO_SOCKET_CREDENTIAL`; UI guidance,
  UUID digest lookup, constant-time proof, exact 16-byte frame, and JWT-frame rejection tests;
- SIP Principal, claim, signaling, RTP, and session regressions plus WebRTC router, policy, Principal,
  and media regressions;
- failure injection at context ID generation, key selection, JWT signing, AudioSocket derivation,
  strict-value validation, provider URL construction, and CallContext insertion, proving every
  pre-insert failure leaves no pending CallContext or continuation state;
- fresh and mixed-history migration tests covering nullable expansion with an old writer, old-writer
  shutdown, drain detection for every nonterminal non-SIP status, accepted legacy terminal `NULL`,
  accepted SIP `NULL`, rejected nonterminal non-SIP `NULL` inserts and updates, strict nonnull JSON
  shape and type checks, provider-specific digest rules, whole-second issued time, invalid key ID and
  digest rejection, and terminal transitions that preserve valid JSON;
- migration ordering tests proving the constraint is added `NOT VALID`, applies to new and touched
  rows before validation, fails validation while one invalid historical row remains, passes after
  the required drain without a backfill, honors lock and statement timeouts, and retains the unique
  partial digest index and indexed AudioSocket lookup;
- rollback tests proving a prior writer cannot create a non-SIP row until the constraint is removed,
  the bounded constraint removal restores that writer only after drain, additive state can remain
  inert, the down migration refuses while JWT-format contexts or compatible writers remain, and no
  rollback path fabricates historical authentication state or clears valid JSON;
- AudioSocket and JWT exposure tests proving service-owned logs, metrics, traces, errors, and
  fixtures omit both bearers, provider URL and Asterisk bootstrap tests proving values appear only
  where functionally required, plus deployment and provider log-plane attestations;
- key distribution, callback-at-expiry, and rollback-drain evidence; and
- focused, race, integration, browser, style, finalization, and high-risk independent review with no
  unresolved critical or major finding.

Run:

```bash
gofmt -l api/assistant-api/callcontext api/assistant-api/config api/assistant-api/internal/callcontext api/assistant-api/internal/channel/telephony api/assistant-api/internal/type api/assistant-api/socket cmd/assistant
go test -count=1 ./api/assistant-api/internal/callcontext ./api/assistant-api/callcontext ./api/assistant-api/config ./api/assistant-api/internal/type ./api/assistant-api/internal/channel/telephony/... ./api/assistant-api/api/talk ./api/assistant-api/socket ./api/assistant-api/router ./api/assistant-api/sip/... ./cmd/assistant ./pkg/authentication/policy ./pkg/middlewares/authentication
go test -race -count=1 ./api/assistant-api/internal/callcontext ./api/assistant-api/callcontext ./api/assistant-api/internal/channel/telephony ./api/assistant-api/api/talk ./api/assistant-api/socket
(cd ui && CI=true yarn test --watch=false --runInBand src/app/components/dialogs/assistant/__tests__/assistant-phone-call-deployment-modal.test.tsx)
just ui-browser-test
just ci-telephony-callbacks
just validate-rfc-layout
git diff --check
just agent-style-check
just agent-finalize "api/assistant-api/callcontext,api/assistant-api/config,api/assistant-api/internal/callcontext,api/assistant-api/internal/channel/telephony,api/assistant-api/internal/type,api/assistant-api/socket,api/assistant-api/migrations,cmd/assistant,docker/assistant-api,env,tests/flows/create-assistant-deployment-phone-call,tests/integration/telephony/callbacks,ui/src/app/components/dialogs/assistant"
bin/agent-review --working-tree --risk high
```

## Review and Approval

- Challenger: Independent final challenger, Orca task `task_d26798f6dbfe`
- Outcome: Block
- Resolved findings: Correction round one defined route-specific terminal behavior, one-to-one persistence, atomic initial issuance, AudioSocket lifetime and bootstrap, owned-plane redaction, and focused verification. Correction round two of two defines the mixed-history migration and rollback gates, active-versus-retained key roles, cleanup ownership, and the byte-exact AudioSocket derivation with a normative vector.
- Open questions: Four owner decisions remain:
  1. The deployment owner must attest whether migration 000063 or any RFC 0101 opaque handle ran in
     any environment, attest deployment-owned log-plane redaction, and record the provider log-plane
     inventory and available controls.
  2. Access Management and Voice Platform owners must accept the shared bearer scope, removal of
     individual route-token revocation, and residual provider-side bearer exposure.
  3. The provider and operations owner must attest that the 60-minute limit and callback grace are
     safe, including the stale-terminal-state consequence of a later callback.
  4. The Asterisk owner must approve the atomic three-field server, UI, ARI, and operator rollout
     with the exact field order and variable names in this decision.
- Approval reference: Pending final re-challenge and repository-owner approval; no third RFC correction round is available
