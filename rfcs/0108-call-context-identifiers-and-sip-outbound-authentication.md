# RFC 0108: CallContext Identifiers and SIP Outbound Authentication

- Status: Accepted
- Owner: Access Management and Voice Platform
- Approved by: Repository owner, requested UUID-helper cleanup 2026-12-06
- Date: 2026-12-06
- Supersedes: RFC 0107

## Context

RFC 0107 concluded from provider method bodies that `authentication.Principal` was unused by every
telephony `OutboundCall`. Compilation exposed a missed SIP dependency: SIP passes the Principal to
`sharedServer.MakeCall` in `sip_runtime.MakeCallOptions`. The outbound SIP session uses that explicit
authentication context after the provider boundary. Removing it requires a separate redesign of SIP
session ownership and cannot be treated as unused-parameter cleanup.

The independent CallContext identifier decision remains valid. UUID parsing is unnecessary when the
Store generates every non-SIP identifier and preserves only protocol-owned SIP Call-IDs.

## Decision

Remove `IsPublicContextID` and UUID parsing from CallContext persistence. `Store.Save` always
generates a UUID for non-SIP contexts, replacing caller input. SIP preserves a nonempty Call-ID and
receives a generated UUID only when its identifier is empty.

Retain `authentication.Principal` in the shared telephony `OutboundCall` interface and dispatcher
invocation because SIP consumes it for session construction. Non-SIP implementations may leave the
parameter unused. Do not hide the Principal in generic options or add a SIP-only type assertion.

Every RFC 0107 decision not explicitly changed here is incorporated unchanged.

## Contracts and Ownership

- `Store.Save` owns every non-SIP identifier and generates it without accepting caller input.
- SIP owns its nonempty protocol Call-ID.
- The outbound dispatcher owns Principal reconstruction and passes the Principal explicitly through
  the provider contract.
- SIP owns consuming that Principal for outbound session construction. Other providers receive it
  for interface consistency but do not gain new behavior.

## Alternatives Rejected

- Remove the Principal from every provider: rejected because SIP requires it for `MakeCallOptions`.
- Hide the Principal inside `utils.Option`: rejected because authentication dependencies must remain
  typed and explicit.
- Split the telephony interface only for this parameter: rejected because one concrete difference
  does not justify parallel provider contracts in this change.
- Retain UUID parsing: rejected because Store-owned non-SIP generation prevents unsafe supplied IDs
  without parsing.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Provider signatures remain compatible. Generated non-SIP IDs and SIP Call-IDs retain current production behavior. |
| Failure and recovery | Existing Store, SIP session, and provider failure behavior is unchanged. |
| Security and privacy | SIP receives only the Principal it already requires. Store-generated non-SIP IDs remain safe URL path segments. |
| Data and migration | N/A. No schema or existing persisted production value changes. |
| Concurrency and resources | N/A. Session, claim, connection, and cleanup ownership are unchanged. |
| Operations and observability | N/A. No configuration, log, metric, or deployment dependency changes. |

## Rollout and Rollback

Deploy as one assistant-api build. Stop rollout if Store generation, SIP Call-ID persistence, or SIP
outbound session tests fail. Rollback restores UUID parsing; no data migration or drain is required.

## Verification

Acceptance criteria:

- `IsPublicContextID` and UUID parsing no longer exist; UUID generation remains.
- Non-SIP supplied identifiers are replaced with generated UUIDs.
- Nonempty SIP Call-IDs are preserved.
- `OutboundCall` retains its typed Principal and SIP passes it to `MakeCallOptions`.
- All CallContext, telephony, SIP, and outbound pipeline tests pass.

Verification commands:

```text
go test ./api/assistant-api/internal/callcontext -count=1
go test ./api/assistant-api/internal/channel/telephony/... -count=1
go test ./api/assistant-api/sip/... -count=1
go test ./api/assistant-api/internal/channel/pipeline/... -count=1
just agent-finalize "api/assistant-api/internal/callcontext/store.go,api/assistant-api/internal/callcontext/store_test.go,rfcs/0107-call-context-and-outbound-provider-boundaries.md,rfcs/0108-call-context-identifiers-and-sip-outbound-authentication.md"
```

## Review and Approval

- Challenger: Independent Codex RFC challenger
- Outcome: Approved
- Resolved findings: Confirmed SIP propagates the Principal through `MakeCallOptions` into session authentication and required focused SIP Call-ID persistence coverage.
- Open questions: None
- Approval reference: Repository owner request and implementation evidence in this worktree conversation on 2026-12-06
