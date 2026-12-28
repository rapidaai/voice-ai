# RFC 0104: CallContext Continuation Authentication

- Status: Superseded
- Owner: Access Management and Voice Platform
- Approved by: Repository owner, security risk acceptance recorded 2026-12-06
- Date: 2026-12-06
- Supersedes: RFC 0101 for continuation credential format and the unaccepted RFC 0103 proposal

## Context

Telephony providers call Assistant routes after initial inbound or outbound setup. Initial inbound
setup authenticates a Project credential, while outbound setup authenticates the existing User or
Project request. Both paths create one CallContext containing tenant facts and a Version 1 Principal
snapshot. Non-SIP CallContext creation uses `uuid.New` for a canonical random context ID. SIP keeps
its protocol-owned Call-ID and has no external continuation route.

The committed baseline uses legacy `/:telephony/ctx/:contextId` routes and scalar Principal columns.
The current working-tree candidate replaces those routes, moves the Principal snapshot into one
JSON value, and adds separate media, event, and answer credentials, a signing key ring, and a
credential table. The credential candidate is not present in repository history and must be proven
unshipped before direct cleanup.

The selected trust model treats the random non-SIP context ID as a call-scoped bearer capability.
It is delivered to the selected provider and authorized project consumers and may appear in
access-controlled service logs, project-configured webhooks, and provider systems. The UI displays
route templates, not live call IDs. Raw Project credentials, user sessions, and service assertions
remain secrets and are never persisted in CallContext or sent in continuation URLs.

This changes authentication, public HTTP routes, Asterisk integration, and database behavior. It
therefore requires a Governed plan, independent challenge, explicit owner acceptance, a stopped
writer and global active-call drain, and high-risk review before implementation can ship.

## Decision

### Initial authentication

Keep the two initial trust boundaries:

- Inbound provider answer requests use
  `/v1/talk/:telephony/call/:assistantId?x-api-key=<project-credential>`. Existing Project
  authentication and Assistant policy authorize `project.runtime.invoke` before CallContext
  creation.
- System-created outbound calls use the existing authenticated User or Project create-call API.
  The authorized Principal is captured before provider work.

Both paths store the Principal snapshot with CallContext. No presented platform credential is
stored. Principal authorities are a fixed call-start snapshot. Permission revocation during an
admitted call does not refresh that snapshot; the bounded route windows and call terminal state end
its use.

### Context ID continuation capability

Use the canonical lowercase UUID CallContext ID as the only external continuation capability:

```text
/v1/talk/calls/:contextId/media
/v1/talk/calls/:contextId/events
/v1/talk/calls/:contextId/answer
```

No continuation JWT, purpose handle, credential row, credential digest, generation, signing key,
or key identifier is issued or persisted. Provider URL builders use the same context ID for every
supported route.

Media, answer, and Asterisk AudioSocket admission ends 60 minutes after CallContext creation. Event
admission keeps RFC 0101's 24-hour window so long calls and delayed provider terminal callbacks can
complete. The admission component owns an injected UTC process clock. New non-SIP writers persist
`CreatedDate.UTC()`, and the component compares `now.UTC()` with `CreatedDate.UTC()`. The exact
boundary admits `now <= created_date + lifetime` and rejects future creation times. Admission does
not terminate an already committed media session or extend a window on retry.

### Shared authentication and single policy evaluation

One CallContext continuation resolver owns authentication for HTTP and AudioSocket. It parses one
canonical RFC 4122 UUID, loads exactly that CallContext, requires the registered operation,
provider, method, lifetime, and route matrix, reconstructs the stored Principal, and returns the
CallContext and Principal without making an authorization decision.

HTTP continuation middleware first rejects any Principal already attached by Project,
Organization, Service, or User middleware. It then calls the resolver and attaches the reconstructed
Principal once. The existing generic HTTP policy middleware evaluates `METHOD + " " + FullPath`
exactly once after attachment. Continuation middleware never evaluates policy on HTTP.

The HTTP middleware order remains Project, Organization, Service, and User authentication,
CallContext continuation authentication, then generic policy authorization. A continuation request
with any valid platform credential reaches the continuation middleware with an attached Principal
and is rejected before CallContext lookup. Invalid platform credentials retain their existing
authentication failure behavior.

AudioSocket calls the resolver after its UUID frame. It then looks up exactly
`GET /v1/talk/calls/:contextId/media` from the same Assistant `ServicePolicy` used by HTTP, validates
that catalog entry, and calls `RouteAuthorizer.Authorize` exactly once. Missing policy, invalid
policy, or denial closes the connection before Vault access, media claim, streamer construction, or
media startup. Socket code does not copy `project.runtime.invoke` or maintain a second policy.

A missing, malformed, noncanonical, unknown, expired, provider-ineligible, operation-ineligible, or
Principal-invalid context returns the existing generic `401 Unauthorized` before handler work. An
authoritative store failure returns `503 Service Unavailable`. Policy denial returns `403
Forbidden`. AudioSocket closes without a response and records only the failure class. These
failures never call Vault or expose whether a particular context exists. A request combining a
context capability with any platform authentication always fails before CallContext lookup.

Vault, STT, and TTS calls use the reconstructed Principal. This RFC does not broaden Vault policy.
A delegated User or Project still needs `project.provider_credentials.use`, while an accepted direct
internal Service branch remains subject to its existing tenant and caller restrictions.

### Route-owned state and provider identity

Continuation admission does not replace business state ownership:

- Media rejects terminal contexts and enters RFC 0102's atomic prepare, commit, release, and lease
  recovery lifecycle. HTTP WebSocket and AudioSocket race through the same claim owner, so only one
  media request wins.
- Vobiz answer retains its current repeatable pending-answer response. It does not claim media or
  pretend to own an atomic answer transition. Nonpending retries remain side-effect free.
- Events retain receipt digest, ordering, terminal suppression, and retry behavior. Before the
  receipt transaction, every supported provider parser must return a nonempty `ChannelUUID` equal
  to the stored CallContext `ChannelUUID`. An empty value or mismatch performs no state transition
  or side effect.

### Asterisk contract

Asterisk uses the same CallContext UUID for WebSocket and AudioSocket:

- The inbound setup response is exactly one canonical context UUID with no delimiter or trailing
  newline.
- The dialplan stores only `RAPIDA_CONTEXT_ID`.
- WebSocket uses `/v1/talk/calls/${RAPIDA_CONTEXT_ID}/media`.
- AudioSocket sends that UUID as the existing type `0x01`, two-byte length `16`, raw UUID frame.
- Outbound ARI receives only `RAPIDA_CONTEXT_ID`; `RAPIDA_MEDIA_CREDENTIAL` is removed.

The Assistant UI dialplan, provider adapter, ARI mock, and flow tests change atomically. A legacy
two-field response or media-credential variable fails before media startup.

### Persistence and direct cutover

Keep `call_contexts.auth_principal`, `call_contexts.media_claim`, and
`call_context_event_receipts`. Remove the unshipped `call_context_credentials` table candidate and
all credential issuance, verification, reproduction, revocation, digest, expiry-index, and key-ring
code.

Migration ownership is:

1. Migration 000062 adds the nullable Version 1 `auth_principal` JSON value. The release stops every
   old writer, pauses new calls, and requires zero nonterminal CallContexts before it runs. Terminal
   legacy history may remain without a JSON snapshot and is never eligible for a new continuation.
   Legacy scalar columns remain during the rollback window; the new writer uses only JSON.
2. Rewritten, unshipped migration 000063 creates only `call_context_event_receipts`. Its up file,
   down file, and `api/assistant-api/internal/callcontext/migration_test.go` change as one reviewed
   unit. The up migration creates only the receipt table and its receipt indexes. The down migration
   drops only the receipt table. A static migration test rejects any credential table or credential
   index in either direction.
3. Migration 000064 adds and separately validates `media_claim` constraints.

Migrations 000062 through 000064 set bounded transaction-local lock and statement timeouts. A lock
timeout, statement timeout, or dirty migration state stops the rollout for operator resolution. The
release process never forces a migration version automatically.

There is no rolling or mixed-writer deployment. The committed legacy routes are removed only after
the same global drain and provider callback gate. If migration 000063, credential-bearing routes,
or purpose handles ran in any environment, this direct path is prohibited. A replacement decision
must provide additive schema and route compatibility.

## Contracts and Ownership

- CallContext persistence owns context ID, Principal snapshot, provider, assistant, tenant
  projections, status, creation time, ChannelUUID, and media claim state.
- The continuation admission component owns strict capability parsing, store lookup, route lifetime,
  provider and operation admission, Principal reconstruction, and transport failure mapping. It
  does not own authorization.
- Generic HTTP policy middleware owns the single HTTP policy evaluation. The AudioSocket policy
  adapter owns the single non-HTTP evaluation of the exact media route from the same policy catalog.
- The Assistant policy catalog remains the sole owner of actors, Project context, and
  `project.runtime.invoke`; the Web Vault policy remains the provider-secret authorization owner.
- The media claim store owns single-media admission and recovery as defined by RFC 0102.
- The answer handler owns repeatable pending-answer output and no-op retry responses.
- The event receipt store owns callback identity, ordering, deduplication, and side-effect gating
  after the handler verifies stored provider call identity.
- Provider adapters own URL, payload, and ChannelUUID parsing but do not authenticate or authorize.
- Asterisk ingress owns exact UUID framing and delegates admission before Vault or media work.
- Operations owns stopped writers, global drain, database migration order, callback drain evidence,
  and rollback gates. UI and Asterisk owners own the customer dialplan and ARI contract.
- Public protobuf and SDK contracts do not change. Public continuation routes and Asterisk setup do.

## Alternatives Rejected

- One continuation JWT: rejected because it adds issuance, signing configuration, verification,
  rotation, and route transport when CallContext already owns a random call-scoped capability under
  the accepted trust model.
- Separate media, event, and answer handles: rejected because they add a credential family and
  lifecycle without owning call business state.
- One stored opaque handle: rejected because it adds another lookup and persistence owner with the
  same bearer-capability semantics.
- Authorization-public continuation routes: rejected because every transport must reconstruct a
  Principal and pass policy before provider, Vault, or media work.
- Provider-specific signatures: rejected because support is inconsistent across HTTP, WebSocket,
  and AudioSocket and would create multiple authentication contracts.
- Rolling deployment and dual schema reads: rejected because migration 000062 already requires zero
  nonterminal contexts. A stopped-writer global drain is smaller and has one active contract.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Provider routes lose the legacy `/:telephony/ctx/:contextId` shape and any final credential segment. Asterisk changes from two response fields to one. The direct cutover requires stopped writers, a global nonterminal drain, and provider confirmation that old callbacks are exhausted. Initial APIs, protobufs, SDKs, SIP, and WebRTC remain unchanged. |
| Failure and recovery | Invalid capabilities fail before handlers; store outages return `503`; policy denies with `403`; AudioSocket closes before Vault or claim. Media retains lease recovery. Answer and event retries remain state-owner decisions. |
| Security and privacy | Possession of a random context UUID grants operation-limited admission for one call for 60 minutes on media and answer and 24 hours on events. Provider systems, authorized project webhooks, and access-controlled internal observability may contain the UUID. TLS, strict route and provider admission, policy, ChannelUUID binding, media claims, event receipts, terminal checks, bounded retention, and access control are required. Principal authority is a bounded call-start snapshot rather than live revocation state. |
| Data and migration | Migration 000062 is additive and requires a global active-call drain. Rewritten 000063 retains only event receipts; 000064 retains media claim state. Legacy scalar columns remain through rollback. Any evidence that credential migrations shipped blocks this direct path. |
| Concurrency and resources | No new goroutine, timer, cache, or connection owner is added. One credential lookup is removed. Database-owned media claims and event receipts remain the linearization points. |
| Operations and observability | Call credential key distribution is removed. Operators must coordinate a non-rolling outage, old-writer shutdown, callback drain, UI and dialplan activation, a 24-hour event observation window, and gated rollback. Metrics identify route template, provider, failure class, and status without platform credentials. |

## Rollout and Rollback

Before acceptance, owners confirm that migration 000063, credential-bearing routes, and purpose
handles never shipped, and accept context IDs in the stated provider, project, and internal planes.

Direct rollout order:

1. Deploy no code. Pause new calls, stop every old writer with automatic restart disabled, and drain
   every nonterminal CallContext plus all known legacy provider retries.
2. Prove the zero-row drain and take a verified backup. Run 000062, rewritten 000063, and 000064 in
   order with their lock and statement timeouts. Local and CI environments use
   `docker compose -f docker-compose.yml -f docker-compose.ci.yml run --rm migrate-assistant up`.
   Production uses the equivalent dedicated migration job. Assistant instances start with
   `-skip-migration`; application startup does not run or repair migrations.
3. Deploy all Assistant instances with continuation ingress and new call creation still disabled.
   Rolling mixed-version traffic is forbidden.
4. Activate provider-neutral routes, policy entries, Asterisk one-field response, UI dialplan, ARI
   variables, and provider callback URLs as one controlled switch.
5. Enable new calls only after every instance reports the new contract. Run inbound and outbound
   calls for every supported provider and verify Principal, Vault, STT, TTS, media, answer, event,
   and terminal behavior.
6. Observe at least 24 hours. Stop on wrong-context admission, unsupported method admission, policy
   bypass, Vault access before authorization, ChannelUUID mismatch acceptance, two media owners,
   duplicate event effects, provider callback loss, Asterisk framing failure, or unexplained `401`,
   `403`, `409`, or `503` growth.

Rollback first pauses new calls and continuation ingress. Drain or terminate every context written
by the new image. Restore the prior Asterisk dialplan and provider route contract, then restore the
prior image. The additive JSON, receipt, and media-claim schema may remain inert. Schema rollback
requires old writers stopped, zero nonterminal contexts, and the down-migration preconditions. If
the drain or prior-image readability cannot be proven, keep the new image deployed with ingress
disabled. Rollback never makes a route public or fabricates legacy Principal state.

## Verification

Acceptance requires tests proving:

- initial Project and User or Project boundaries authorize before CallContext creation;
- canonical non-SIP UUID creation and strict rejection of missing, malformed, noncanonical,
  unknown, future, and expired capabilities using the injected UTC process clock;
- media and answer reject at 60 minutes while events remain admissible through 24 hours;
- Principal reconstruction and exactly one policy evaluation precede HTTP handler work and all
  AudioSocket Vault, claim, streamer, and media work;
- HTTP continuation rejects a preattached Project, Organization, Service, or User Principal before
  CallContext lookup, including requests combining a valid context ID with each credential type;
- missing `project.runtime.invoke` and `project.provider_credentials.use` produce no provider secret;
- every supported provider parser rejects empty and mismatched event ChannelUUID values before the
  receipt transaction; duplicate, backward, terminal, and retry cases produce no incorrect state
  transition or repeated side effect;
- WebSocket and AudioSocket claim races produce exactly one media owner;
- Vobiz answer success and repeat behavior match the documented non-atomic contract;
- every provider URL, method, payload, and callback matches the closed support matrix;
- Asterisk response, `RAPIDA_CONTEXT_ID`, WebSocket URL, ARI variable, and exact AudioSocket raw UUID
  frame match the one-value contract, while legacy two-value inputs fail. Constructor coverage
  proves `NewHTTPAuthenticator` accepts only Postgres and logger dependencies;
- migration 000062 rejects a nonterminal Version 61 row and succeeds after that row becomes terminal;
  000063 up creates only receipts, down drops only receipts, and its static test rejects credential
  tables and indexes; 000064 fails within its lock timeout while a legacy writer holds the table and
  succeeds after the writer stops;
- existing media-claim compatibility tests assert stopped writers and the global drain, never a
  concurrent legacy writer or mixed-writer upgrade;
- committed legacy routes and scalar auth behavior are covered by drain and rollback tests rather
  than silently treated as compatible;
- call-credential configuration and every `RAPIDA_MEDIA_CREDENTIAL` reference are removed; and
- SIP and WebRTC behavior remain unchanged.

Exact commands:

```text
go test -count=1 ./api/assistant-api/callcontext ./api/assistant-api/internal/callcontext
go test -count=1 ./api/assistant-api/internal/channel/telephony/... ./api/assistant-api/socket/...
go test -count=1 ./api/assistant-api/api/talk ./api/assistant-api/router ./cmd/assistant
go test -count=1 ./api/assistant-api/config ./api/assistant-api/internal/type
go test -count=1 ./pkg/authentication/policy ./pkg/clients/web
go test -count=1 ./api/assistant-api/sip/...
go test -race -count=1 ./api/assistant-api/callcontext ./api/assistant-api/internal/callcontext ./api/assistant-api/api/talk ./api/assistant-api/socket
CALLCONTEXT_POSTGRES_TEST_DSN='<dsn>' go test -tags integration -count=1 ./api/assistant-api/internal/callcontext
(cd ui && CI=true yarn test --watch=false --runInBand src/app/components/dialogs/assistant/__tests__/assistant-phone-call-deployment-modal.test.tsx)
bash tests/flows/run-local.sh nodejs create-assistant-deployment-phone-call
bash tests/flows/run-local.sh react create-assistant-deployment-phone-call
just ci-telephony-callbacks
just ui-browser-test
just validate-rfc-layout
git diff --check
just agent-style-check
if grep -RniE --exclude-dir=node_modules --exclude-dir=.git \
  'call.?credential|credential.?key|media.?credential|call_context_credentials' \
  api/assistant-api cmd/assistant docker/assistant-api ui tests; then
  echo 'residual credential references' >&2
  exit 1
fi
just agent-finalize "api/assistant-api/callcontext,api/assistant-api/internal/callcontext,api/assistant-api/internal/channel/telephony,api/assistant-api/internal/type,api/assistant-api/api/talk,api/assistant-api/router,api/assistant-api/socket,api/assistant-api/sip,api/assistant-api/config,api/assistant-api/migrations,cmd/assistant,docker/assistant-api,pkg/authentication/policy,pkg/clients/web,ui/src/app/components/dialogs/assistant,tests/flows/create-assistant-deployment-phone-call,tests/integration/telephony/callbacks"
bin/agent-review --working-tree --risk high --allow-external
```

The final `bin/agent-review` command runs only after explicit user authorization for external egress.
Without that authorization, record the limitation and leave the change unapproved.

## Review and Approval

- Challenger: Security `task_82bfd9245085` and operations `task_a861aeb9d62d`
- Outcome: Approved
- Resolved findings: The corrections separate continuation authentication from exactly one policy
  evaluation per transport, reject mixed platform credentials, require nonempty provider identity,
  define process-clock ownership, preserve accurate answer semantics, scope UUIDs to non-SIP calls,
  define bounded snapshot revocation semantics, make migrations 000062 through 000064 explicit,
  require a non-rolling global drain, define route and rollback compatibility, retain 24-hour event
  admission, define exact Asterisk/UI/ARI contracts, add executable migration and cleanup gates, and
  keep external high-risk review explicitly gated. Operations approved the R1 through R6 re-check.
  Security found the technical contract complete, and the owner accepted the remaining documented
  bearer-capability risk.
- Open questions: None
- Approval reference: Owner instruction on 2026-12-06 after `task_a861aeb9d62d` and
  `task_82bfd9245085`
