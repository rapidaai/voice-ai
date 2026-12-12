# RFC 0106: Store-Owned CallContext Continuation Lookup

- Status: Superseded
- Owner: Access Management and Voice Platform
- Approved by: Repository owner, requested read-side validation removal 2026-12-06
- Date: 2026-12-06
- Supersedes: RFC 0105

## Context

RFC 0105 requires every non-SIP CallContext writer to persist a canonical random UUIDv4 and also
requires each continuation reader to validate that identifier format. The read-side format check
duplicates the authoritative CallContext lookup. It does not establish identity, tenant, provider,
state, or existence, and every handler must still query the Store.

The `context_id` lookup is parameterized and uniquely indexed. Unknown values already fail through
`Store.Get` or `Store.Claim`. The duplicate request guard adds validation ownership to HTTP handlers
and the telephony dispatcher without changing the final authorization outcome.

## Decision

CallContext persistence remains responsible for generating and validating canonical UUIDv4 values
for every non-SIP context. Continuation readers do not validate the path value's UUID shape.
Media, event, and answer handlers pass the route value to the CallContext Store, and the stored row
is the sole authority for whether a continuation exists.

An unknown or malformed value fails as a missing CallContext. A resolved SIP row remains ineligible
for public HTTP media and event handling. Principal reconstruction, media claim ordering, provider
checks, public route policy, and context-only URLs remain unchanged.
Every RFC 0105 decision not explicitly changed here is incorporated unchanged.

## Contracts and Ownership

- CallContext writers own canonical UUIDv4 generation and non-SIP persistence validation.
- `Store.Get` and `Store.Claim` own continuation existence and media claim decisions.
- Continuation handlers own mapping lookup or claim failures to their existing public error behavior.
- Telephony dispatch owns rejecting a resolved SIP context before Principal or downstream work.
- This decision changes validation ownership only. It does not broaden which persisted rows can run.

## Alternatives Rejected

- Retain UUID checks in every reader: rejected because they duplicate Store authority and spread one
  validation rule across unrelated entry points.
- Add a router regex or shared read middleware: rejected because it adds another layer without
  removing the required Store lookup.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Existing UUID continuation URLs are unchanged. Event and answer lookup failures retain HTTP errors. Unknown media values now complete the WebSocket handshake and are then closed after Store rejection. |
| Failure and recovery | Lookup and claim failures perform no downstream work. The media failure-contract change is intentional and adds no retry or recovery state. |
| Security and privacy | Parameterized Store queries prevent path values from becoming SQL. Missing-context errors omit the untrusted path value, and only an existing eligible row can restore a Principal or reach downstream work. |
| Data and migration | N/A. Writer validation and the schema remain unchanged. |
| Concurrency and resources | Media keeps the atomic pending-to-claimed transition. Unknown media WebSockets may perform one Store lookup before closure. |
| Operations and observability | Missing-context logs contain the operation and database cause but not the untrusted route value. No configuration, key, metric, or deployment dependency changes. |

## Rollout and Rollback

Deploy the reader cleanup with the existing RFC 0105 implementation. Stop rollout if an unknown
identifier reaches Principal reconstruction or downstream work. Rollback restores the redundant
read-side checks; no migration, drain, or data conversion is required.

## Verification

Acceptance criteria:

- No media, event, answer, or dispatcher reader calls `IsPublicContextID`.
- Non-SIP `Store.Save` continues to require canonical UUIDv4 context identifiers.
- Unknown identifiers fail through Store lookup without claim or downstream credential lookup.
- Unknown media identifiers complete the WebSocket handshake and are then closed without a claim.
- Missing-context Store errors and callback logs do not contain the request path value.
- Existing media claim, answer retry, event callback, Principal restoration, and SIP exclusion tests
  continue to pass.

Verification commands:

```text
go test ./api/assistant-api/api/talk ./api/assistant-api/internal/channel/telephony -count=1
go test ./api/assistant-api/internal/callcontext -count=1
just agent-finalize "api/assistant-api/api/talk/inbound_call.go,api/assistant-api/api/talk/inbound_call_test.go,api/assistant-api/api/talk/callback.go,api/assistant-api/api/talk/callback_test.go,api/assistant-api/internal/channel/telephony/inbound.go,api/assistant-api/internal/channel/telephony/inbound_test.go,rfcs/0105-public-call-context-continuations.md,rfcs/0106-store-owned-call-context-continuation-lookup.md"
```

## Review and Approval

- Challenger: Independent Codex RFC challenger
- Outcome: Approved after one revision
- Resolved findings: Documented the media handshake failure contract, removed untrusted context IDs from missing-row errors and logs, added WebSocket and Store regressions, and incorporated unchanged RFC 0105 decisions.
- Open questions: None
- Approval reference: Repository owner request in this worktree conversation on 2026-12-06
