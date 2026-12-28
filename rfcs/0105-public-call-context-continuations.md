# RFC 0105: Public CallContext Continuations

- Status: Superseded
- Owner: Access Management and Voice Platform
- Approved by: Repository owner, context-capability risk accepted 2026-12-06
- Date: 2026-12-06
- Supersedes: RFC 0102 and RFC 0104

## Context

Telephony providers call media, event, and answer routes after an authenticated inbound or
outbound request creates a CallContext. The main branch already uses the CallContext identifier to
load call state and reconstruct authentication for downstream Assistant, Vault, STT, and TTS work.

RFC 0104 added a separate continuation authentication layer, policy evaluation, route and provider
admission rules, lifetimes, media leases, and event receipts around that established flow. Those
mechanisms duplicate CallContext ownership and are not required for the selected trust model. The
random CallContext identifier is the provider continuation capability. Initial call creation remains
authenticated and authorized.

The access-management Principal contains proof, issuer, delegated actor, tenant, and authority
facts that the legacy scalar CallContext columns cannot reproduce. CallContext therefore needs one
versioned JSON Principal snapshot, but it does not need a second continuation credential.

## Decision

Expose these provider continuation routes without platform authentication or policy authorization:

```text
GET  /v1/talk/calls/:contextId/media
GET  /v1/talk/calls/:contextId/events
POST /v1/talk/calls/:contextId/events
POST /v1/talk/calls/:contextId/answer
```

The four route entries remain in the Assistant policy catalog with `authorization: public`.
Provider-generated URLs contain only the route and CallContext identifier. They contain no Project
credential, JWT, continuation token, opaque handle, query credential, or signing-key identifier.

Every non-SIP CallContext eligible for these HTTP routes uses a canonical random RFC 4122 UUID.
Writers generate that UUID and handlers reject noncanonical identifiers. SIP Call-IDs are
protocol-owned and are not eligible for the public HTTP continuation routes. Asterisk AudioSocket
uses the same generated UUID as its CallContext identifier.

Each handler loads CallContext by `contextId` and reconstructs the stored Principal before any
operation that needs authentication. Media uses the established atomic pending-to-claimed store
transition, then uses the reconstructed Principal for Vault, observability, STT, and TTS work.
Events and answer load without claiming and use the same reconstructed Principal for their existing
provider and downstream behavior. Event retries retain the main-branch behavior: while the
CallContext row exists, a repeated provider callback may repeat its current effects. This decision
deliberately adds no event receipt, terminal gate, lifetime, or retention mechanism. AudioSocket
continues to receive the CallContext UUID and uses the same store-owned resolution path.

Persist one nullable, versioned `call_contexts.auth_principal` JSON value. New call writers must set
it from the authenticated initial request. Readers reject a missing or invalid snapshot. Do not
persist raw credentials. Legacy authentication scalar columns remain only for rollback compatibility
and are not a fallback source for new continuations.

Remove the separate continuation authenticator, continuation policy branches, lifetime and provider
matrices, media-lease state, event-receipt state, continuation key configuration, and credential
tables. This decision does not change telephony media packets, codecs, streamer lifecycle, STT/TTS
provider internals, WebRTC authentication, or the authorization of initial call creation.

## Contracts and Ownership

- Assistant policy owns declaring the four continuation routes `public`. It does not authenticate
  or authorize them.
- CallContext persistence owns the random context identifier, the Principal snapshot, call state,
  and the existing atomic media claim.
- Media, event, answer, and AudioSocket entry points own loading CallContext and failing before
  downstream work when the context or Principal snapshot is invalid.
- Provider adapters own emitting context-only URLs for their supported transports.
- The reconstructed Principal is internal downstream identity. It is not authentication of the
  provider request itself.
- Initial inbound and outbound APIs retain their existing User, Project, or Service policy.

## Alternatives Rejected

- Continuation JWTs or opaque handles: rejected because CallContext already provides one random
  provider capability and authoritative lookup.
- Continuation authentication middleware plus policy authorization: rejected because it reloads
  and reauthorizes state that the handler must load for call execution anyway.
- Provider, method, and lifetime admission matrices: rejected because provider behavior belongs in
  provider handlers and current requirements do not need another authorization system.
- Reconstructing Principal from legacy scalar columns: rejected because those columns omit proof,
  issuer, delegated actor, and effective authorities.
- Media leases and event receipts in this change: rejected as separate reliability features that
  are not required for context-based authentication.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Provider continuation URLs move to the context-only route templates. Initial call APIs, protobufs, SDKs, WebRTC, SIP media, and provider payload semantics do not change. |
| Failure and recovery | Unknown, already-claimed, or Principal-invalid contexts fail before Vault or media construction. Events and answer retain existing handler retry behavior. |
| Security and privacy | Possession of a random CallContext UUID grants access to its public continuation routes for as long as the row remains. Event requests may repeat current side effects. The repository owner accepts this main-branch-equivalent risk for the simpler design. No platform credential or raw proof secret is stored or placed in a URL. |
| Data and migration | One additive JSON column is required. Existing rows without a snapshot cannot use new continuation routes. Media-lease and event-receipt migrations are removed before shipment. |
| Concurrency and resources | Media retains the main-branch pending-to-claimed database transition. No new timers, caches, goroutines, locks, leases, or credential resources are introduced. |
| Operations and observability | No signing-key distribution or continuation-token rotation is needed. Logs may contain context IDs under existing internal access controls but must not contain platform credentials. |

## Rollout and Rollback

Confirm that the uncommitted media-lease, event-receipt, and continuation-authenticator changes have
not shipped. Pause new calls, stop old writers, and drain every nonterminal CallContext before
applying the additive Principal JSON migration. Deploy new writers and readers together, then update
provider-generated URLs in the same release. Stop rollout if a new call is persisted without an
`auth_principal` snapshot or a provider emits a credential-bearing continuation URL.

Rollback first pauses new calls and drains every nonterminal context created by the JSON-only
writer. It then restores the previous application version and route templates. The additive JSON
column may remain, but old readers cannot revive authentication for rows created only with JSON.
No credential or lease data requires conversion. If context-only routes have already been issued,
keep them available until active calls and provider retries drain before removing them.

## Verification

Acceptance criteria:

- Every continuation route is `public` in the Assistant policy.
- Every provider URL contains the expected context ID and no credential or token.
- Non-SIP writers generate canonical random UUIDs, HTTP routes reject noncanonical IDs, and SIP
  contexts are ineligible for these HTTP routes.
- Media, event, answer, and AudioSocket restore the exact stored Principal.
- Missing, invalid, or already-claimed contexts fail before Vault, streamer, observer, or callback
  side effects as applicable.
- Initial call creation remains policy protected.
- Event retry and post-terminal tests preserve the documented main-branch behavior without a receipt
  or lifetime layer.
- No continuation authenticator, credential key, media lease, or event receipt remains in the
  candidate diff.

Verification commands:

```text
go test ./api/assistant-api/internal/callcontext/...
go test ./api/assistant-api/api/talk/...
go test ./api/assistant-api/internal/channel/telephony/...
go test ./api/assistant-api/socket/...
go test ./api/assistant-api/router/...
go test ./cmd/assistant/...
go test ./pkg/authentication/policy/...
go test ./pkg/middlewares/authentication/...
just agent-finalize "api/assistant-api,cmd/assistant,pkg/authentication/policy/v1/assistant-api.yaml,rfcs/0105-public-call-context-continuations.md"
```

## Review and Approval

- Challenger: Independent Codex plan challenger
- Outcome: Approved after one revision
- Resolved findings: Added cutover and rollback drains; recorded event replay and unbounded row-lifetime risk acceptance; enforced canonical random non-SIP UUID eligibility and excluded SIP HTTP continuation; clarified that route policy entries become public.
- Open questions: None
- Approval reference: Repository owner direction in this worktree conversation on 2026-12-06
