# RFC 0095: Shared Internal Service Authentication

- Status: Accepted
- Owner: Access Management
- Approved by: Repository owner
- Date: 2026-11-26
- Supersedes: RFC 0094, and RFC 0109 only for source-specific service assertions and caller identity restrictions

## Context

Internal clients already issue short-lived, destination-bound HS256 service assertions with the
repository service-authentication key. Every receiving service verifies that key and derives the
same `internal:1` actor. Delegated assertions preserve the initiating User or Project subject,
tenant, and effective permissions. Direct assertions create a tenant-bound Service subject.

RFC 0109 introduced a separate Assistant-to-Web Ed25519 key and RFC 0094 proposed four more
source- and RPC-specific key pairs. The repository owner has clarified the intended authentication
contract: every internal service presenting a valid internal-service assertion is trusted. Service
or RPC allowlists do not belong in authentication configuration. Authorization remains responsible
for deciding what an authenticated Principal may do.

The React Endpoint flow currently fails when Endpoint calls Web Vault with the established shared
assertion because Web policy accepts only the source-specific Assistant identity. Assistant phone
and provider paths need the same Vault operation. The source-specific design adds configuration,
key distribution, and client variants that contradict the clarified shared-trust contract.

This is a Governed authentication and authorization decision. It changes an accepted trust model
and therefore supersedes it instead of rewriting it.

## Decision

Use the existing destination-bound HS256 service assertion as the only internal-service
authentication protocol for these flows. A receiver authenticates any valid assertion signed with
the configured internal service key for its own audience and derives the shared `internal:1`
Service actor. Authentication does not distinguish the calling service and does not bind a trusted
key to one RPC.

Delegated assertions continue carrying only the verified initiating subject, tenant, and sorted
effective permissions. Direct assertions continue producing a tenant-bound Service Principal.
The existing closed claim set, exact HS256 algorithm, destination audience, 55-second issue
lifetime, 60-second receiver maximum, strict decoding, and receiver-derived actor remain
unchanged. Invalid signatures, audiences, lifetimes, claim shapes, and credentials fail
Unauthenticated.

Remove the unshipped source-specific Ed25519 implementation, mixed verifier, private/public key fixtures,
`web_vault_assertion` configuration, RPC plumbing in the service resolver and middleware, and
issuer-specific internal-client variants introduced for RFC 0109. Endpoint and Integration keep
their existing shared internal-service authentication. RFC 0094's proposed per-RPC authentication
configuration and downstream key pairs are not implemented.

Keep Web Vault authorization separate from authentication. `VaultService/GetCredential` has two
alternatives for the shared authenticated internal actor:

```yaml
authorization: any_of
any_of:
  - actors: [user, project]
    context: project
    caller_services:
      - issuer: internal
        actor_id: 1
    project_token:
      audience: runtime
      binding: project
    permissions: [project.provider_credentials.use]
  - authenticated: true
    actors: [service]
    context: project
    caller_services:
      - issuer: internal
        actor_id: 1
```

The delegated branch admits an internal service only while preserving an initiating User or
Project Principal with `project.provider_credentials.use`. The direct branch admits any
tenant-bound internal Service Principal. This broad direct trust is intentional: possession of the
shared internal key is the service trust boundary. Public User, Project, and Organization
credentials do not satisfy either branch without an internal service assertion.

Retain RFC 0109's Vault data protections: Web performs one active credential lookup constrained by
credential ID, Organization ID, and Project ID. The shared client performs one synchronous call,
does not read or write plaintext Redis cache entries, preserves caller cancellation and an earlier
deadline, and otherwise applies a five-second maximum. Assistant's audio socket reuses the
command-owned Vault client.

Authentication trust does not grant operation access. Retain RFC 0094's exact scoped authorization
gates, replacing source-specific callers with the shared `internal:1` actor:

- Endpoint installs a unary selector only for `/endpoint_api.Deployment/Invoke`, after all
  authentication resolvers. Its permission policy admits delegated User or Project subjects in a
  Project context with both `project.runtime.invoke` and
  `project.provider_credentials.use`, a runtime Project binding when applicable, and caller
  `internal:1`. Direct Service and Organization subjects are denied before controller work.
- Integration installs a unary selector only for
  `/integration_api.UnifiedProviderService/Chat`, after all authentication resolvers. It requires
  the same delegated subject, context, permissions, runtime Project binding, and shared caller.
  Direct Service and Organization subjects are denied before provider construction.
- Assistant installs a stream selector only for `/talk_api.WebRTC/WebTalk`, after all
  authentication resolvers. It delegates to the existing embedded WebTalk policy, which admits a
  Project-context User session, a direct management-audience Project key, or an internally
  delegated runtime-audience Project Principal, each with `project.runtime.invoke`.

Each selector has one generated full-method target. Non-target methods and streams keep their
current runtime behavior. No global policy activation occurs. Adding another selected route or
activating a complete catalog requires a separate accepted authorization decision.

WebRTC entry authentication is unchanged. The Web UI authenticates with the existing User session
credential and the web widget authenticates with the existing direct management-audience Project
API key carrying `project.runtime.invoke`. The runtime-audience Project proof remains limited to an
internally delegated Project Principal. Neither platform credential is assistant custom
authentication. Once platform authentication succeeds, internal calls use the shared service
assertion while preserving that public Principal where delegation is required.

Assistant custom HTTP authentication remains a separate, assistant-configured conversation stage.
When configured, it runs after WebTalk platform entry and may still emit
`session_authentication: authentication: unauthenticated` if that external endpoint rejects the
session. That result does not mean the User session or Project API key failed. This decision does
not bypass, reinterpret, or change the custom authentication result.

## Contracts and Ownership

- `pkg/authentication/jwt` remains the sole issuer and verifier for internal service assertions.
- Receiver command middleware owns validation with its configured audience and shared internal
  service key.
- Internal clients own destination-bound assertion creation and delegated Principal propagation.
- Web policy owns Vault admission. Authentication only establishes the shared internal actor.
- Web Vault owns tenant-constrained active credential lookup.
- The Web Vault client owns synchronous timeout and cancellation behavior and never caches the
  plaintext credential.
- Assistant socket owns reuse of the command-created Vault client.
- Endpoint, Integration, and Assistant commands own their exact method selectors. Embedded policy
  catalogs remain the single source of authorization rules.
- Public protobuf, SDK, database, user-session, runtime Project-token, and assistant custom
  authentication contracts do not change.

## Alternatives Rejected

- Keep source- and RPC-specific Ed25519 keys: rejected because the owner requires all internal
  services to share the authentication trust boundary, and the extra identity and key distribution
  have no accepted authorization use.
- Add every service to receiver trust configuration: rejected because it duplicates the shared
  trust root and makes service deployment depend on per-receiver configuration edits.
- Mark Vault merely `authenticated`: rejected because public authentication would then be enough.
  The policy must still require the shared internal caller and the appropriate subject shape.
- Omit scoped operation authorization because internal services authenticate successfully:
  rejected because shared trust proves an internal caller but does not grant provider execution or
  WebRTC access. Exact selectors preserve the existing non-target routes.
- Restore plaintext credential caching: rejected because it bypasses current authorization and
  tenant lookup and creates stale secret access.
- Change assistant custom authentication: rejected because it is a separate user-configured
  conversation contract and is not the platform credential used to enter WebRTC.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Existing internal clients continue using their current assertion format. Web UI User and widget Project authentication are unchanged. Vault calls from valid internal services can pass the appropriate policy branch. Endpoint Invoke, Integration Chat, and WebTalk begin enforcing their existing or revised route policies; all non-target routes bypass the selectors. |
| Failure and recovery | Invalid shared assertions fail authentication. Missing delegated permission or tenant context fails authorization. Vault and database failures return no credential. Removing source-specific startup configuration removes key-file startup failures. |
| Security and privacy | Any holder of the shared internal key can mint the shared actor and delegated facts, and a tenant-bound direct service assertion can request a matching credential. This is the explicitly accepted internal trust boundary. Public credentials alone cannot call Vault. Credentials and assertions remain excluded from logs and caches. |
| Data and migration | No schema or stored-data migration occurs. Existing Redis credential residue is not read and can expire or be removed operationally. |
| Concurrency and resources | One synchronous bounded Vault RPC replaces the old background refresh and cache channel. Reusing the command-owned client avoids another connection owner. |
| Operations and observability | Existing authentication and policy outcomes remain observable by destination and route, but individual internal services cannot be attributed from the shared assertion. No new key manifests or mounts are required. |

## Rollout and Rollback

RFC 0109 and RFC 0094 have not been shipped from this working tree. From the repository's legacy
HS256 release, deploy Web with the shared-actor Vault policy first; existing callers already emit
the accepted assertion. Verify delegated and direct Vault calls, then deploy Integration's Chat
gate, Endpoint's Invoke gate, and Assistant's WebTalk gate after their eligible callers carry the
required permissions. Assistant and Endpoint need no new keys or authentication configuration.

If an environment is running the intermediate RFC 0109 Web and Assistant artifacts, there is no
compatible side-first order because their Vault policy requires the Ed25519-derived actor. Take a
maintenance window and replace Web and Assistant as one release set before restoring traffic.
Stop rollout on public Vault admission,
cross-tenant credential return, missing delegated permission enforcement, secret telemetry, or
unresolved Critical or Major review findings.

Rollback restores the disabled Vault policy if secret access must be stopped. If the shared key is
suspected compromised, disable Vault first, stop dependent internal traffic, then use the
deployment-owned coordinated procedure to rotate the shared root across every issuer and verifier
before re-enabling traffic. The protocol has no overlapping-key compatibility window, so partial
rotation is not permitted. Rollback does not restore plaintext caching. No irreversible effects or
data migrations exist.

## Verification

Acceptance criteria:

- valid shared internal assertions authenticate on every service without per-service or per-RPC
  trust configuration;
- invalid signature, wrong destination, expired assertion, malformed claims, and missing assertion
  fail authentication;
- delegated User and runtime Project Principals with
  `project.provider_credentials.use` can retrieve only a tenant-matching active credential through
  an internal service;
- delegated calls without the permission, public direct credentials, missing tenant, absent
  credential, and tenant mismatch return no secret;
- any tenant-bound direct internal Service can use the direct Vault branch;
- Endpoint Invoke and Integration Chat admit a delegated User or Project Principal from the shared
  internal actor only with both required permissions, and deny either missing permission, direct
  Service, Organization, and direct public Principals before controller work;
- each selector runs only for its generated full-method target; non-target Endpoint and Integration
  unary methods, non-WebTalk Assistant streams, and all unrelated streams retain their current
  behavior;
- Web UI User-session and widget direct management-audience Project API-key credentials enter
  Assistant WebRTC through the existing platform authentication middleware and produce the
  corresponding Principal;
- missing or invalid WebTalk platform credentials, Organization credentials, and direct Service
  assertions are denied before WebTalk handler work;
- configured assistant custom authentication is exercised separately, and its external rejection
  remains a session-stage failure rather than being treated as a platform credential failure;
- `GetCredential` has no Redis operation or background work and preserves cancellation and bounded
  deadline behavior; and
- all supported Node and React SDK flows pass.

Run:

```text
go test -count=1 ./pkg/authentication/jwt ./pkg/authentication/resolver ./pkg/authentication/policy ./pkg/middlewares/authentication
go test -count=1 ./pkg/clients ./pkg/clients/rapida ./pkg/clients/web
go test -count=1 ./api/assistant-api/config ./api/assistant-api/socket ./api/assistant-api/internal/authentication/http ./api/assistant-api/internal/adapters/internal ./api/assistant-api/internal/channel/webrtc ./api/web-api/config ./api/web-api/api ./api/web-api/internal/service/vault
go test -count=1 ./cmd/assistant ./cmd/web ./cmd/endpoint ./cmd/integration
go test -race -count=1 ./pkg/authentication/jwt ./pkg/authentication/resolver ./pkg/clients/web ./api/web-api/internal/service/vault
just ci-flows-node
just ci-flows-react
just ui-test ui/src/clients/__tests__/runtime.client.test.ts
docker compose config --quiet
docker compose -f docker-compose.ci.yml config --quiet
git diff --check
just agent-style-check
just agent-manifest-check
just agent-drift-check
just agent-finalize "pkg/authentication/jwt,pkg/authentication/resolver,pkg/middlewares/authentication,pkg/clients/internal_client.go,pkg/clients/rapida/client.go,pkg/clients/web,api/assistant-api/config,api/assistant-api/socket,api/web-api/config,cmd/assistant,cmd/web,cmd/endpoint,cmd/integration,pkg/authentication/policy,env/assistant.yaml,env/web.yml,docker/assistant-api,docker/web-api,docker-compose.yml,tests/fixtures/service-assertion,rfcs/0095-shared-internal-service-authentication.md"
```

## Review and Approval

- Challenger: Three independent Codex challengers
- Outcome: Approved
- Resolved findings: Corrected direct Project audience, separated custom session authentication,
  retained exact operation authorization selectors with shared caller identity, added intermediate
  rollout and shared-key rotation, and completed gate, adapter, UI, and finalization verification
- Open questions: None
- Approval reference: Repository owner direction on 2026-11-26 to trust all internal services and proceed with review
