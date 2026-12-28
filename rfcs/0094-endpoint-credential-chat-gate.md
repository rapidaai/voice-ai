# RFC 0094: Endpoint Credential and Chat Gate

- Status: Superseded
- Owner: Access Management
- Approved by: Repository owner
- Date: 2026-11-26
- Supersedes: Draft RFC 0093; RFC 0109 for trusted-source RPC binding, Web Vault sources,
  and delegated caller policy; draft RFC 0088 only for Endpoint Invoke and Integration Chat

## Context

The supported React SDK Endpoint invocation flow reaches Web, which delegates the caller to
Endpoint. Endpoint loads the selected provider credential from Web Vault and then calls
Integration Chat. RFC 0109 safely enabled Assistant credential use, but Endpoint still uses the
legacy shared assertion for both downstream calls. Web denies the Vault call, so React currently
passes 11 of 12 flows. Node's supported flows and both phone-call paths pass.

Draft RFC 0093 proposed unique Endpoint keys and a restricted Chat policy. Its final challenge
found that installing Integration's ordinary policy middleware would enforce the whole embedded
catalog. Integration currently installs authentication but no policy middleware, so the catalog's
disabled provider routes do not affect runtime behavior. Global activation would immediately stop
Assistant StreamChat, Embedding, and Reranking and would change audit and verification behavior
before those callers migrate.

Three independent code-grounded reviews agreed that Chat can be gated alone without activating the
other Integration routes. The security review found two additional requirements. First, a trusted
source must bind its public key to an allowed RPC; comparing only a caller-signed `rpc` claim with
the current method lets a stolen key authenticate to another method. Second, Endpoint must gate
Invoke before it may re-sign delegated tenant and authority facts for Vault and Chat. Otherwise any
holder of the shared legacy key can make Endpoint act as an authority-laundering deputy.

This is a Governed authentication, authorization, and cross-service secret-use decision. It uses
scoped gates as a compatibility bridge. It does not activate any second Endpoint or Integration
policy route and does not approve the remaining draft RFC 0088 rollout.

## Decision

### RPC-bound source identity

Extend the source-specific Ed25519 contract from RFC 0109 so every immutable receiver trust entry
is exactly:

```text
{key_id, issuer, actor_id, rpc, public_key}
```

The trusted `rpc`, signed `rpc`, and receiver-supplied canonical gRPC full method must all be
identical before Principal construction. A key is valid for exactly one receiver and one RPC.
Wrong-route use fails authentication even if the assertion has a valid signature and signs the
method on which it is presented. Key IDs and public keys are unique within one receiver config.
Rotation may add another key only for the same receiver-derived actor and RPC. Legacy HS256
assertions retain their route-independent behavior on routes outside the two scoped gates.

The existing closed EdDSA header, exact claim set, audience check, 55-second issue lifetime,
60-second receiver maximum, strict JSON parsing, canonical key encoding, receiver-derived actor,
and no-clock-allowance rules remain unchanged.

Repository development and CI use distinct key pairs for these source, destination, and RPC
tuples:

| Source | Destination | RPC |
| --- | --- | --- |
| `web-api:9001` | `endpoint-api` | `/endpoint_api.Deployment/Invoke` |
| `workflow-api:9007` | `endpoint-api` | `/endpoint_api.Deployment/Invoke` |
| `endpoint-api:9005` | `web-api` | `/vault_api.VaultService/GetCredential` |
| `endpoint-api:9005` | `integration-api` | `/integration_api.UnifiedProviderService/Chat` |

These four keys are distinct from each other and from Assistant's Web Vault key. Production
startup rejects every repository fixture fingerprint applicable to that process. Production keys
are deployment-owned and are never committed.

### Endpoint Invoke gate

Endpoint installs a unary selector for exactly the generated
`Deployment_Invoke_FullMethodName`. The selected interceptor is the existing immutable policy
middleware using Endpoint's embedded catalog. It runs after Project, Organization, Service, and
User Principal resolution and before controller invocation. The selector passes every non-Invoke
unary method unchanged. Endpoint installs no global unary, stream, or HTTP policy middleware in
this decision.

Replace the Endpoint Invoke catalog entry with exactly one permission policy:

```yaml
authorization: permission
actors: [user, project]
context: project
caller_services:
  - issuer: web-api
    actor_id: 9001
  - issuer: workflow-api
    actor_id: 9007
project_token:
  audience: runtime
  binding: project
permissions:
  - project.runtime.invoke
  - project.provider_credentials.use
```

Web and Assistant each use their own Endpoint-bound issuer only in the command-owned Deployment
client. The source assertion preserves the delegated non-Service subject, tenant, and effective
permissions. Direct User and Project credentials, Organization credentials, direct Service
subjects, tenantless subjects, legacy `internal:1`, foreign sources, and either missing permission
are denied before Endpoint lookup, log creation, Vault, or Integration work.

The gate admits an Assistant call only when Assistant carries an initiating delegated User or
Project Principal with both permissions. Direct Assistant SIP Service work remains ineligible for
Endpoint Invoke. RFC 0109's direct Assistant exception remains limited to Web Vault credential use
for Assistant-owned SIP processing.

The selector has one compile-time full-method target and no runtime bypass. It may not gain a
second target. Activating any second Endpoint policy route requires the accepted full Endpoint
policy decision and removes this selector in the same release.

### Exact configuration

All four deployables decode the selected subsection exactly and reject unknown or missing fields.
Caller sections contain exactly `key_id` and `private_key_file`. Receiver sections contain exactly
`trusted_sources`, whose entries contain exactly `key_id`, `issuer`, `actor_id`, `rpc`, and
`public_key`:

```yaml
# web-api and workflow-api callers
endpoint_invoke_assertion:
  key_id: <unique-key-id>
  private_key_file: <read-only-file>

# endpoint-api receiver
endpoint_invoke_assertion:
  trusted_sources:
    - key_id: <unique-key-id>
      issuer: web-api
      actor_id: 9001
      rpc: /endpoint_api.Deployment/Invoke
      public_key: <canonical-public-key>
    - key_id: <unique-key-id>
      issuer: workflow-api
      actor_id: 9007
      rpc: /endpoint_api.Deployment/Invoke
      public_key: <canonical-public-key>

# endpoint-api callers
web_vault_assertion:
  key_id: <unique-key-id>
  private_key_file: <read-only-file>
integration_chat_assertion:
  key_id: <unique-key-id>
  private_key_file: <read-only-file>

# integration-api receiver
integration_chat_assertion:
  trusted_sources:
    - key_id: <unique-key-id>
      issuer: endpoint-api
      actor_id: 9005
      rpc: /integration_api.UnifiedProviderService/Chat
      public_key: <canonical-public-key>

# web-api receiver extends its existing section
web_vault_assertion:
  trusted_sources:
    - key_id: <unique-key-id>
      issuer: workflow-api
      actor_id: 9007
      rpc: /vault_api.VaultService/GetCredential
      public_key: <canonical-public-key>
    - key_id: <unique-key-id>
      issuer: endpoint-api
      actor_id: 9005
      rpc: /vault_api.VaultService/GetCredential
      public_key: <canonical-public-key>
```

Endpoint receiver configuration requires at least one Web and one Assistant trust entry for the
exact Invoke RPC. Integration requires at least one Endpoint entry for the exact Chat RPC. Web
requires at least one Assistant and one Endpoint entry for the exact Vault RPC. No other identity
or RPC is accepted. Rotation may add another entry with the same actor and RPC, but key ID and
public key remain unique. Each caller's command-owned AppConfig identity must match the fixed
source named above before its private key is loaded.

Development and CI fixture files are exactly
`web-endpoint-invoke-ed25519.key`, `workflow-endpoint-invoke-ed25519.key`,
`endpoint-web-vault-ed25519.key`, and `endpoint-integration-chat-ed25519.key`. Compose mounts each
private key read-only only into its owning caller. Receiver containers receive only public keys in
configuration. Assistant retains its separate `workflow-web-vault-ed25519.key` fixture.

### Endpoint downstream clients and Web Vault

Endpoint constructs two distinct outbound issuers during startup:

- `web_vault_assertion: {key_id, private_key_file}` for Web GetCredential;
- `integration_chat_assertion: {key_id, private_key_file}` for Integration Chat.

The Endpoint command injects them only into the command-owned Vault and Integration clients in
RapidaClient. The invoke router receives those clients. It no longer constructs route-local Vault
or Integration clients or owns unclosed gRPC connections.

Web adds `endpoint-api:9005` only to RFC 0109's delegated User-or-Project Vault alternative:

```yaml
authorization: any_of
any_of:
  - actors: [user, project]
    context: project
    caller_services:
      - issuer: workflow-api
        actor_id: 9007
      - issuer: endpoint-api
        actor_id: 9005
    project_token:
      audience: runtime
      binding: project
    permissions: [project.provider_credentials.use]
  - authenticated: true
    actors: [service]
    context: project
    caller_services:
      - issuer: workflow-api
        actor_id: 9007
```

The direct tenant-bound Service branch remains exclusive to Assistant. Vault continues matching
credential ID, Organization ID, Project ID, and active status in one query. It retains RFC 0109's
synchronous five-second maximum, caller cancellation, no plaintext cache, and no background work.

### Integration Chat gate

Integration installs a unary selector for exactly the generated
`UnifiedProviderService_Chat_FullMethodName`. The selected interceptor is the existing immutable
policy middleware using Integration's embedded catalog. It runs after all Principal resolvers and
before controller invocation. The selector passes every other unary method unchanged and no stream
policy middleware is installed.

Replace only the Chat catalog entry with this permission policy:

```yaml
authorization: permission
actors: [user, project]
context: project
caller_services:
  - issuer: endpoint-api
    actor_id: 9005
project_token:
  audience: runtime
  binding: project
permissions:
  - project.runtime.invoke
  - project.provider_credentials.use
```

Direct Endpoint Service, legacy `internal:1`, direct public credentials, foreign sources, wrong
RPC, missing tenant, and missing authority are denied before provider construction or invocation.
Every other Integration route, including StreamChat, Embedding, Reranking, VerifyCredential,
CreateMetadata, and audit reads, retains its current runtime behavior byte-for-byte even though its
embedded catalog remains unchanged.

The Chat selector has one compile-time target and no runtime bypass. It must be removed in the same
release that activates any second Integration policy route or the complete Integration policy,
whichever happens first.

## Contracts and Ownership

- Receiver configuration owns the mapping from one public key to one source actor and one RPC.
- Web and Assistant commands own their Endpoint private keys and inject issuers only into their
  command-owned Deployment clients.
- Endpoint authentication owns the mixed verifier for Invoke. Endpoint policy owns the exact
  Invoke branch, and its command owns both outbound issuers and client connections.
- Web authentication owns Assistant and Endpoint Vault trust entries. Web policy owns the Vault
  alternatives, and Vault service owns the tenant-constrained active credential query.
- Integration authentication owns the Endpoint Chat trust entry. Integration policy owns the
  exact Chat branch.
- Endpoint's router consumes command-owned clients and owns no outbound connection.
- The selector in each receiver owns only method selection. It delegates authorization to the
  embedded catalog and never duplicates the route policy.
- Public protobufs, SDK contracts, database schemas, and credential formats do not change.

## Alternatives Rejected

- Activate the full Integration catalog now: rejected because unmigrated Assistant, Web, and
  Document traffic currently depends on routes that the catalog marks disabled.
- Use a generic configurable scoped-policy framework: rejected because two compile-time selectors
  are sufficient and a general runtime routing layer adds unnecessary policy surface.
- Check authorization in Endpoint or Integration controllers: rejected because it duplicates the
  embedded policy owner and runs after side effects can begin.
- Trust a signed RPC without binding it in receiver configuration: rejected because a stolen key
  could sign a different method and authenticate there.
- Admit legacy `internal:1`: rejected because the shared key cannot prove which service called.
- Share keys across sources, receivers, or RPCs: rejected because it erases attribution and
  independent revocation boundaries.
- Add Endpoint to Web Vault's direct Service branch: rejected because Endpoint invocation always
  has an initiating delegated Principal and must retain its permissions.
- Permit direct Assistant Service Invoke for SIP: rejected because it would let a background
  workload select arbitrary Endpoint provider execution without delegated authority.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Endpoint Invoke and Integration Chat change from permissive legacy controller admission to exact source and permission gates. Existing supported SDK callers with both permissions continue. Every non-target Endpoint and Integration route bypasses the selectors and retains current behavior. |
| Failure and recovery | Missing, malformed, duplicate, ambiguous, wrong-identity, wrong-RPC, cross-destination, or production-fixture key configuration prevents the owning process from listening. Atomic release sets prevent image/config/key-manifest skew. Assertion failure returns Unauthenticated; policy denial returns PermissionDenied; a disabled selected policy returns Unavailable. An untrusted gate withdraws the receiver from service. No secret or provider result is returned. |
| Security and privacy | Receiver-derived, RPC-bound identities close legacy caller ambiguity and prevent cross-route use of a valid key. A stolen key can exercise only its configured source, receiver, and RPC policy until revocation. Logs and metrics exclude assertions, claims, private keys, credentials, and provider payloads. |
| Data and migration | No schema or stored-data migration occurs. Existing Redis credential residue remains unread by GetCredential. |
| Concurrency and resources | Command-owned RapidaClient connections have one close path, including partial startup. Vault calls remain synchronous and bounded. Selectors add no goroutine, stream, timer, or mutable policy state. |
| Operations and observability | Operators can distinguish assertion verification and authorization by destination, RPC, derived source, protocol, outcome, and bounded reason without secret data. Existing request, denial, controller, provider, latency, and error signals establish rollout health. |

## Rollout and Rollback

Before rollout, record 24-hour baselines for target route volume, legacy assertion use,
authorization denial, latency, 5xx rate, and provider completion rate. Provision production keys
out of band.

Every staged or rollback deployable artifact is one immutable release set containing:

- the container image digest;
- the SHA-256 digest of the exact mounted YAML configuration; and
- a mounted-key manifest containing secret version, owning process, destination, RPC, mount path,
  and read-only mode, but no private key material.

Deployment owners retain the matching pre-change set and every staged post-change set for Web,
Assistant, Endpoint, and Integration. An image is never deployed or rolled back with configuration
or a key manifest from another set. Startup validation and `docker compose config --quiet` prove
local composition, but production rollout and rollback use the deployment system's atomic release
set. Release evidence records all three digests or versions.

Deploy one receiver, caller, or gate artifact per release in this order:

1. Endpoint mixed verification, both inbound trust entries, and strict startup validation, with
   Invoke still ungated.
2. Web's Endpoint Invoke issuer, then Assistant's Endpoint Invoke issuer. Observe each derived
   source on only Invoke and zero legacy Invoke for 60 minutes.
3. Endpoint's Invoke selector and exact catalog branch. Endpoint still lacks downstream signing
   authority, so any unexpected admission fails at Vault.
4. Web's Endpoint Vault trust and delegated policy branch. Endpoint still emits no accepted
   outbound source assertion.
5. Integration mixed verification, Endpoint Chat trust, and strict startup validation without the
   Chat selector. This complete image, config, and key-manifest set is retained as the operational
   rollback artifact.
6. Endpoint's destination-specific outbound issuers and command-owned client wiring. During this
   observation stage, the already-gated Invoke route is the only path that can produce Endpoint
   Chat traffic. Observe the derived Endpoint source on only Vault and Chat for 60 minutes.
7. Integration's Chat selector and exact permission policy. This is the final enforcement release.

Each stage uses one instance or 10 percent for at least 60 minutes and 100 target requests before
full rollout, followed by 24 hours of full observation. Stop and roll back on any wrong-source,
wrong-RPC, legacy gated-route, direct Service, cross-tenant, or under-permissioned admission; any
secret or provider payload in telemetry; any non-target route behavior change; more than 0.1
percentage-point authorization-denial increase on eligible traffic; more than 5 percent p95
latency regression; more than 0.5 percentage-point 5xx increase; or more than 1 percentage-point
provider completion-rate drop. Stop on any unresolved Critical or Major finding.

For a demonstrated non-security operational regression, atomically roll back Integration to the
retained mixed-receiver-with-trust release set first, while Endpoint Invoke remains gated. Remove
Endpoint's outbound issuers by restoring its preceding complete release set, then atomically roll
back Web Vault's Endpoint branch. Roll back Endpoint Invoke gating only after Endpoint has no
downstream signing authority, then atomically roll back Assistant and Web Invoke issuers. Every
step restores a matching image, configuration, and mounted-key manifest in reverse deployment
order. Retain receiver trust until the corresponding source reports zero use for 60 minutes.

For a security trigger where both gates are proven to enforce, keep them active or deploy a
matching release set whose selected policy is disabled. Revoke the affected receiver trust entry,
remove the caller issuer, and restart the receiver before any permissive release can run.

Selector bypass, legacy admission on Invoke or Chat, or policy-path failure means the gate is not
trusted. The deployment operator immediately withdraws every affected Endpoint or Integration
instance from service and proves zero ready instances and zero target-route traffic before key,
trust, issuer, image, or configuration cleanup. The service remains unavailable until a known-good
atomic release set with the exact route gated or disabled passes startup validation and the full
negative admission suite. Only then may instances re-enter service. Ed25519 revocation alone is
not a remedy because legacy HS256 verification remains available for non-target compatibility.

A security rollback never restores legacy Invoke or Chat admission while an affected source key
is live or a gate is untrusted. Rollback does not alter Vault rows, Endpoint rows, logs, or SDK
data.

The owner must remove each scoped selector in the same release that activates a second policy
route on that receiver. A later accepted full-policy RFC owns that replacement.

## Verification

Acceptance requires:

- every trust entry binds one public key to one receiver-derived source and one canonical RPC;
- forged arbitrary-RPC assertions, wrong-route replay, cross-key use, cross-destination use,
  malformed input, unknown keys, expiry, and production fixture keys fail before Principal
  construction;
- Endpoint Invoke admits only delegated User or Project subjects from Web or Assistant with
  Project context and both required permissions;
- denied Invoke cases produce no endpoint lookup, log goroutine, Vault call, Integration call, or
  other controller side effect;
- Web Vault admits Endpoint only through its delegated branch and retains both existing Assistant
  branches;
- Integration Chat admits only the delegated Endpoint source with both required permissions and
  denied cases never construct or call a provider;
- selectors match exactly one generated full-method constant, run after Principal resolution, and
  pass every non-target unary method unchanged;
- Endpoint non-Invoke unary methods and Integration Embedding, Reranking, VerifyCredential, audit
  unary methods, and unknown non-target methods pass through unchanged;
- Integration StreamChat behavior remains unchanged because no stream selector is installed;
- commands own issuer creation, RapidaClient connection lifetime, partial-startup cleanup, and
  final close; route-local Vault and Integration construction is absent;
- tenant-constrained Endpoint and Vault queries, cancellation, Vault deadline, rotation,
  revocation, and secret-safe telemetry retain their contracts;
- release evidence contains matching image, configuration, and mounted-key-manifest identities for
  every stage and rollback target, and rejects a mismatched set before listening;
- a security exercise for selector bypass, legacy gated-route admission, and policy-path failure
  proves receiver withdrawal and zero target-route traffic before cleanup or restoration;
- all supported Node and React SDK flows pass, including project-API-key Invoke and both phone
  calls; and Assistant endpoint-tool and analysis Invoke paths pass for eligible delegated
  User and Project Principals, preserve the Principal into the command-owned Deployment client,
  deny direct Service and either missing permission before controller side effects, emit the tool
  failure packet on denial, and propagate the analysis error.

Allowed implementation paths are exactly:

```text
rfcs/0094-endpoint-credential-chat-gate.md
pkg/authentication/jwt/
pkg/authentication/resolver/
pkg/authentication/policy/v1/web-api.yaml
pkg/authentication/policy/v1/endpoint-api.yaml
pkg/authentication/policy/v1/integration-api.yaml
pkg/authentication/policy/service_policy_test.go
pkg/middlewares/authentication/
pkg/clients/
pkg/clients/endpoint/
pkg/clients/integration/
pkg/clients/rapida/
pkg/clients/web/
api/web-api/config/
api/assistant-api/config/
api/assistant-api/internal/tool/internal/local/
api/assistant-api/internal/analysis/endpoint/
api/endpoint-api/config/
api/endpoint-api/api/invoker-endpoint.go
api/endpoint-api/router/endpoint.go
api/integration-api/config/
cmd/web/
cmd/assistant/
cmd/endpoint/
cmd/integration/
env/web.yml
env/assistant.yaml
env/endpoint.yml
env/integration.yml
docker/web-api/
docker/assistant-api/
docker/endpoint-api/
docker/integration-api/
docker-compose.yml
docker-compose.ci.yml
tests/fixtures/service-assertion/
```

Exact verification commands are:

```text
go test -count=1 ./pkg/authentication/jwt ./pkg/authentication/resolver ./pkg/authentication/authorizer ./pkg/authentication/policy ./pkg/middlewares/authentication
go test -count=1 ./pkg/clients ./pkg/clients/endpoint ./pkg/clients/integration ./pkg/clients/rapida ./pkg/clients/web ./api/web-api/config ./api/assistant-api/config ./api/assistant-api/internal/tool/internal/local ./api/assistant-api/internal/analysis/endpoint ./api/endpoint-api/config ./api/integration-api/config ./cmd/web ./cmd/assistant ./cmd/endpoint ./cmd/integration
go test -count=1 ./api/endpoint-api/api ./api/endpoint-api/internal/service/endpoint ./api/endpoint-api/router ./api/web-api/api ./api/web-api/internal/service/vault ./api/integration-api/api ./api/integration-api/router
go test -race -count=1 ./pkg/authentication/jwt ./pkg/authentication/resolver ./pkg/authentication/authorizer ./pkg/middlewares/authentication ./pkg/clients/endpoint ./pkg/clients/integration ./api/assistant-api/internal/tool/internal/local ./api/assistant-api/internal/analysis/endpoint ./api/endpoint-api/api ./api/web-api/internal/service/vault ./api/integration-api/api ./cmd/web ./cmd/assistant ./cmd/endpoint ./cmd/integration
docker compose config --quiet
docker compose -f docker-compose.yml -f docker-compose.ci.yml config --quiet
just ci-flows-node
just ci-flows-react
git diff --check
just agent-style-check
just agent-manifest-check
just agent-drift-check
just agent-finalize "rfcs/0094-endpoint-credential-chat-gate.md,pkg/authentication/jwt,pkg/authentication/resolver,pkg/authentication/policy/v1/web-api.yaml,pkg/authentication/policy/v1/endpoint-api.yaml,pkg/authentication/policy/v1/integration-api.yaml,pkg/authentication/policy/service_policy_test.go,pkg/middlewares/authentication,pkg/clients,pkg/clients/endpoint,pkg/clients/integration,pkg/clients/rapida,pkg/clients/web,api/web-api/config,api/assistant-api/config,api/assistant-api/internal/tool/internal/local,api/assistant-api/internal/analysis/endpoint,api/endpoint-api/config,api/endpoint-api/api/invoker-endpoint.go,api/endpoint-api/router/endpoint.go,api/integration-api/config,cmd/web,cmd/assistant,cmd/endpoint,cmd/integration,env/web.yml,env/assistant.yaml,env/endpoint.yml,env/integration.yml,docker/web-api,docker/assistant-api,docker/endpoint-api,docker/integration-api,docker-compose.yml,docker-compose.ci.yml,tests/fixtures/service-assertion"
bin/agent-review --working-tree --risk high --allow-external
```

The external high-risk review command requires separate explicit egress authorization before use.

## Review and Approval

- Challenger: Three independent Orca architecture, compatibility, and security reviewers
- Outcome: Approved
- Resolved findings: RFC 0093's global Integration activation conflict is replaced with exact
  Chat-only selection. Planning reviews also required a matching Invoke gate, receiver-owned RPC
  binding, four destination-specific keys, command-owned clients, non-target compatibility tests,
  numeric rollout gates, and an explicit selector removal condition. Revision 1 adds explicit
  permission policy modes, exact caller and receiver schemas, reversible receiver and gate
  artifacts, fail-closed security rollback, accepted-RFC immutability, complete implementation
  paths, and executable Assistant caller coverage. Revision 2 makes every deployable artifact an
  atomic image, configuration, and mounted-key-manifest set and requires immediate service
  withdrawal when selector or policy enforcement itself is suspect.
- Open questions: None
- Approval reference: Repository owner requested review and completion of the implementation on
  2026-11-26
