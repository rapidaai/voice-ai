# RFC 0123: Internal Runtime Provider Execution

- Status: Accepted
- Owner: Access Management
- Approved by: Repository owner
- Date: 2026-12-08
- Supersedes: RFC 0099 only for Integration runtime-route permission predicates; rejected RFC
  0118 only for the narrower Assistant model and AgentFlow option boundary

## Context

Assistant debugger admits a Project-bound User with `project.runtime.invoke`, preserves that
Principal in a destination-bound internal service assertion, and loads the persisted provider
credential through the trusted internal Vault route. Assistant then opens Integration
`UnifiedProviderService/StreamChat` with the same delegated Principal.

Integration requires both `project.runtime.invoke` and `project.provider_credentials.use` for
Chat, StreamChat, Embedding, and Reranking. A debugger member with runtime invocation permission
therefore reaches model initialization and then receives `PermissionDenied` before provider work.

Removing the second permission without constraining runtime options is unsafe. Standard model
options can replace the persisted credential ID and endpoint, and AgentFlow options can replace
the persisted endpoint. A runtime-only caller must not be able to make Assistant send a Project
credential to a caller-selected destination.

## Decision

Integration Chat, StreamChat, Embedding, and Reranking require:

- a delegated User or Project subject;
- verified caller `internal:1`;
- nonzero Organization and Project context;
- an accepted runtime Project proof where the subject is Project; and
- `project.runtime.invoke`.

The four routes no longer require `project.provider_credentials.use`. Direct public User and
Project credentials, direct Service subjects, Organization subjects, foreign callers, missing
Project context, and missing runtime permission remain denied.

Assistant owns the boundary between persisted provider configuration and per-conversation
options:

- standard model and AgentFlow runtime use persisted credential IDs and endpoints by default;
- a caller with `project.provider_credentials.use` retains the existing standard-model canonical
  credential and endpoint overrides and the existing AgentFlow conversation endpoint override;
- a caller without that permission has sensitive conversation overrides ignored, so persisted
  credential IDs and endpoints remain authoritative;
- raw internal credential and endpoint keys cannot bypass the same permission check; and
- nonsensitive model and transport options retain their existing behavior.

Vault policy, role grants, Endpoint Invoke, provider configuration writes, Integration handlers,
internal assertion issuance, and public protobufs remain unchanged.

## Contracts and Ownership

- Integration policy owns admission for the four provider execution routes.
- Assistant standard model and AgentFlow initialization own selection of credentials and provider
  endpoints before any credential is sent to Integration.
- Internal clients continue preserving subject, tenant, and effective permissions in a
  destination-bound service assertion. They do not add permissions.
- Persisted Assistant and AgentFlow configuration remains authoritative for runtime-only callers.
- Provider credential management and configuration-write authorization remain unchanged.

## Alternatives Rejected

- Keep both permissions: rejected because a principal authorized to invoke an existing runtime
  cannot complete the internal provider call.
- Grant `project.provider_credentials.use` to runtime roles: rejected because the permission also
  authorizes unrelated public credential-aware operations and caller-selected destinations.
- Remove the credential-use predicate without option guards: rejected because runtime options
  could redirect a Project credential to a caller-selected endpoint.
- Convert the downstream call to a direct Service Principal: rejected because the verified
  internal caller predicate already establishes service trust, while preserving the initiating
  subject and runtime permission provides stronger audit and authorization context.
- Change only StreamChat: rejected because Chat, Embedding, and Reranking are the same internal
  provider-execution contract and would otherwise retain inconsistent runtime behavior.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Runtime-authorized debugger and widget calls can execute persisted providers. Existing callers with both permissions remain admitted and retain canonical sensitive overrides. |
| Failure and recovery | Missing internal caller, Project context, valid Project proof, or runtime permission fails before provider work. Unauthorized sensitive overrides are ignored before Vault or Integration receives configuration, and persisted values remain authoritative. |
| Security and privacy | Provider execution stays internal and tenant-bound. Runtime-only callers cannot select a credential or destination. No credential value is returned to the initiating client or added to telemetry. |
| Data and migration | N/A. No schema, role, assignment, credential row, or persisted representation changes. |
| Concurrency and resources | N/A. Policy and synchronous option validation add no goroutine, connection, timer, cache, or cleanup owner. |
| Operations and observability | The Integration policy denial becomes successful provider initialization for eligible internal runtime calls. Ignored unauthorized overrides add no error or option-value log; existing provider initialization telemetry remains unchanged. |

## Rollout and Rollback

Deploy and verify the option guards on every Assistant instance before relaxing Integration
policy. Only after no old Assistant instance can accept an unauthorized sensitive override may
Integration deploy the runtime-only policy. Then verify debugger User and widget Project execution
using persisted standard model and AgentFlow configuration. Stop rollout on any old Assistant
instance, direct public Integration admission, tenant mismatch, sensitive override reaching
Integration, credential telemetry, or unresolved Critical or Major finding.

Rollback restores both Integration permissions before removing the Assistant guards. No data
cleanup is required. If a credential may have reached an untrusted endpoint, disable affected
runtime traffic, rotate the credential, and follow the deployment-owned incident process before
re-enabling it.

## Verification

Acceptance criteria:

- debugger User and widget Project principals carrying `project.runtime.invoke` pass real internal
  assertion issue, resolution, and all four Integration runtime policies;
- missing runtime permission, direct public credentials, direct Service, Organization, foreign
  caller, invalid Project proof, and missing tenant remain denied;
- standard model and AgentFlow use persisted credential IDs and endpoints for runtime-only
  principals;
- runtime-only canonical or raw sensitive overrides are ignored and cannot change the selected
  credential or endpoint, while a principal with `project.provider_credentials.use` retains the
  existing standard-model and AgentFlow override behavior;
- malformed Project assertions fail during authentication resolution, while policy tests cover
  valid direct-management and delegated-runtime Project proof shapes;
- nonsensitive model and transport options remain compatible; and
- Vault policy, role catalog, Endpoint policy, Integration handlers, public messages, and stored
  data remain unchanged.

Run:

```bash
go test -count=1 ./pkg/authentication/policy
go test -count=1 ./api/assistant-api/internal/llm/model ./api/assistant-api/internal/llm/agentflow/internal/node
go test -count=1 ./pkg/clients/integration ./api/integration-api/api
go test -race -count=1 ./pkg/authentication/policy ./api/assistant-api/internal/llm/model ./api/assistant-api/internal/llm/agentflow/internal/node
test "$(shasum -a 256 pkg/authentication/policy/v1/web-api.yaml | awk '{print $1}')" = "91f1a10f058c8d5af0e73866480e1b339495bf41c6f0e31c3d7605985be49567"
test "$(shasum -a 256 pkg/authentication/policy/v1/endpoint-api.yaml | awk '{print $1}')" = "2818ecec44154a21cac4d742fb7170d084ee03199213db0ce66ac4ac3cf1f292"
test "$(shasum -a 256 api/web-api/migrations/000014_create_role_catalog.up.sql | awk '{print $1}')" = "8da407ba0ad188a34cb13d9514347d837471ab45af209159ad404a440f5f4c0a"
git diff --check
python3 bin/validate-rfc-layout
just agent-finalize "pkg/authentication/policy/v1/integration-api.yaml,pkg/authentication/policy/service_policy_test.go,api/assistant-api/internal/llm/model/provider_overrides.go,api/assistant-api/internal/llm/model/model.go,api/assistant-api/internal/llm/model/model_test.go,api/assistant-api/internal/llm/model/model_smoke_helpers_test.go,api/assistant-api/internal/llm/model/model_smoke_user_turn_test.go,api/assistant-api/internal/llm/model/model_stream_test.go,api/assistant-api/internal/llm/agentflow/internal/node/agent.go,api/assistant-api/internal/llm/agentflow/internal/node/node_test.go,rfcs/0123-internal-runtime-provider-execution.md,rfcs/README.md"
```

## Review and Approval

- Challenger: Independent Codex design and security challengers
- Outcome: Approved
- Resolved findings: Defined compatible standard-model and AgentFlow override behavior, selected
  persisted-value fallback for runtime-only sensitive overrides, assigned malformed proof coverage
  to assertion resolution, and required strict two-phase rollout with every Assistant instance
  guarded before Integration policy relaxation.
- Open questions: None
- Approval reference: Repository owner approval on 2026-12-08
