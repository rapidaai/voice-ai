# RFC 0107: CallContext and Outbound Provider Boundaries

- Status: Superseded
- Owner: Access Management and Voice Platform
- Approved by: Repository owner, requested boundary cleanup 2026-12-06
- Date: 2026-12-06
- Supersedes: RFC 0106

## Context

CallContext readers now treat the persisted row as the continuation authority. `Store.Save` still
uses a UUID parsing function to reject explicitly supplied non-SIP identifiers even though current
non-SIP production writers leave the identifier empty and the Store generates it. SIP remains the
only production writer that supplies a protocol-owned identifier.

The telephony `OutboundCall` interface also receives an authenticated Principal. The outbound
dispatcher already uses that Principal to load the assistant and Vault credential before selecting
a provider. Twilio, Exotel, Telnyx, Vobiz, Vonage, Asterisk, and SIP do not read the Principal in
their `OutboundCall` implementations. Passing it across the provider boundary adds unused authority
and implies provider ownership that does not exist.

## Decision

Remove `IsPublicContextID` and UUID parsing from `Store.Save`. The Store always generates a random
UUID for non-SIP contexts, replacing any caller-supplied value. SIP alone may preserve a nonempty
protocol-owned Call-ID; an empty SIP identifier also receives a generated UUID. Continuation readers
continue to resolve the persisted value by exact parameterized Store lookup.

Remove `authentication.Principal` from the telephony `OutboundCall` interface, every provider
implementation, the dispatcher call, and direct tests. The outbound dispatcher remains the sole
owner of Principal reconstruction and uses it for Assistant and Vault access. Providers receive only
the resolved assistant, Vault credential, call values, status reporter, and options needed to place
the external call.

Every RFC 0106 decision not explicitly changed here is incorporated unchanged.

## Contracts and Ownership

- `Store.Save` owns every non-SIP identifier and generates it without accepting caller input.
- SIP owns a nonempty protocol Call-ID supplied to `Store.Save`.
- The outbound dispatcher owns authentication, Assistant access, and Vault access.
- Telephony providers own provider authentication derived from the resolved Vault credential. They
  do not receive the platform Principal for outbound calls.
- `InboundCall` and `StatusCallback` signatures are unchanged and outside this decision.

## Alternatives Rejected

- Retain writer-side UUID parsing: rejected because the Store can own non-SIP generation completely
  and avoid both parsing and unsafe caller-supplied URL values.
- Persist arbitrary non-SIP identifiers: rejected because provider URL builders interpolate the
  persisted value as a path segment.
- Keep the Principal parameter for possible future providers: rejected because no current provider
  uses it and future authority should be added only with a concrete need.
- Move Assistant or Vault lookup into providers: rejected because it would duplicate authentication
  and tenant-access ownership across every provider.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Generated non-SIP IDs and all provider HTTP payloads are unchanged. Caller-supplied non-SIP IDs are intentionally replaced. The internal Go provider interface changes atomically with every implementation and caller. |
| Failure and recovery | Existing database, Assistant, Vault, and provider errors are unchanged. No new partial state or retry path is introduced. |
| Security and privacy | Providers receive less authority. Store-generated non-SIP IDs remain safe provider path segments, and parameterized queries prevent SQL injection. |
| Data and migration | N/A. No schema or persisted production value changes. |
| Concurrency and resources | N/A. Claim ordering, goroutines, connections, and cleanup are unchanged. |
| Operations and observability | N/A. No configuration, key, log, metric, or deployment dependency changes. |

## Rollout and Rollback

Deploy the interface and all implementations in one assistant-api build. Stop rollout on any provider
compile failure or outbound-path regression. Rollback restores the unused Principal parameter and
writer-side UUID check; no data migration or drain is required.

## Verification

Acceptance criteria:

- `IsPublicContextID` and UUID parsing/validation no longer exist; UUID generation remains.
- Non-SIP CallContext identifiers are always generated, replacing supplied values.
- Nonempty SIP Call-IDs are preserved, while empty SIP identifiers receive a generated UUID.
- No telephony `OutboundCall` signature or invocation accepts a Principal.
- The dispatcher still reconstructs the Principal before Assistant and Vault access.
- All telephony providers and outbound dispatcher tests pass.

Verification commands:

```text
go test ./api/assistant-api/internal/callcontext -count=1
go test ./api/assistant-api/internal/channel/telephony/... -count=1
go test ./api/assistant-api/internal/channel/pipeline/... -count=1
go test ./api/assistant-api/api/talk ./api/assistant-api/router -count=1
just agent-finalize "api/assistant-api/internal/callcontext/store.go,api/assistant-api/internal/callcontext/store_test.go,api/assistant-api/internal/type/telephony.go,api/assistant-api/internal/channel/telephony,rfcs/0106-store-owned-call-context-continuation-lookup.md,rfcs/0107-call-context-and-outbound-provider-boundaries.md"
```

## Review and Approval

- Challenger: Independent Codex RFC challenger
- Outcome: Approved after one revision
- Resolved findings: Kept non-SIP identifiers Store-generated to preserve provider path safety and clarified that UUID generation remains while parsing is removed.
- Open questions: None
- Approval reference: Repository owner request in this worktree conversation on 2026-12-06
