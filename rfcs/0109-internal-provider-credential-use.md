# RFC 0109: Assistant Provider Credential Use

- Status: Accepted
- Owner: Access Management
- Approved by: Repository owner
- Date: 2026-11-26
- Supersedes: RFC 0053 for `VaultService/GetCredential`, and RFC 0026 only for the direct Assistant
  workload exception defined here

## Context

Assistant runtime operations need the plaintext value of a selected provider or telephony
credential. User-initiated operations delegate their Principal, while inbound SIP routing and the
SIP registration watcher construct a tenant-bound direct Assistant Service principal after loading
the Assistant and deployment from the Assistant database. Both paths call
`VaultService/GetCredential`, but Web policy currently disables that route before its controller
runs. Outbound phone calls therefore persist their call context and then fail when they attempt to
load the selected telephony credential; inbound and background SIP credential resolution are also
ineligible.

The existing route handler requires a Project context, and its service query constrains the active
Vault row by credential ID, Organization ID, and Project ID. The service assertion preserves the
delegated User or Project subject, tenant, and effective authorities. It does not currently prove
which internal service made the call: every non-Integration service assertion uses one shared
HS256 key and Web derives the caller as `internal:1`.

The shared Vault client also caches plaintext credentials in Redis without a TTL and returns a
cache hit before Web authentication, authorization, and tenant lookup run. Its cache key contains
the Organization and credential IDs but omits the Project. Enabling the route while retaining that
cache would permit stale authorization and tenant checks to be bypassed.

This is a Governed authorization and cross-service secret-access change. RFC 0053 requires a
separately accepted response and permission contract before this route can be enabled.

## Decision

Enable `VaultService/GetCredential` with exactly two alternatives for the same verified Assistant
caller:

```yaml
authorization: any_of
any_of:
  - actors: [user, project]
    context: project
    caller_services:
      - issuer: workflow-api
        actor_id: 9007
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

The first alternative admits only a Project-bound User or Project subject delegated through the
verified Assistant caller with `project.provider_credentials.use`. The runtime Project-token rule
accepts the existing service-delegated Project proof and does not create a public runtime route.

The second alternative admits only the direct `workflow-api:9007` subject and caller with nonzero
Organization and Project, empty authorities, and the same source- and route-bound assertion. It is
the narrow workload exception for inbound SIP routing and SIP registration, where no initiating
User or Project credential exists. This exception supersedes RFC 0026 only for direct Assistant
workload use of this one route. The tenant and credential ID come from Assistant-owned deployment
records before the RPC. They remain untrusted lookup inputs at Web, whose single query must match
credential ID, Organization, Project, and active status.

A direct User, direct Project credential, Organization credential, foreign or tenantless Service,
delegated subject without `project.provider_credentials.use`, missing Principal, legacy
`internal:1` caller, and any other source are denied before controller invocation.

### Web-bound Assistant assertion

Add a source-specific assertion protocol only for Assistant Vault calls whose audience is exactly
`web-api` and whose RPC is exactly `/vault_api.VaultService/GetCredential`. Assistant's other
outbound clients and all other destinations retain the accepted legacy HS256 assertion contract
byte-for-byte. Web accepts both protocols at authentication time, but the Vault policy branch
accepts only the receiver-derived `workflow-api:9007` source.

The source-specific protocol is closed:

- The protected header is exactly `{"alg":"EdDSA","kid":"<key-id>","typ":"JWT"}`. `kid` is 1
  to 100 characters and matches `[a-z0-9][a-z0-9._/-]{0,99}`.
- Claims are exactly `aud`, `exp`, `rpc`, and `authentication`. `aud` is exactly `web-api` and
  `rpc` is exactly `/vault_api.VaultService/GetCredential`.
  `authentication` contains exact tenant keys `organization_id` and `project_id`, sorted unique
  `permissions`, and an optional non-Service `subject` with exact `type` and `id` keys.
- Assistant emits `exp = now + 55` using UTC whole seconds. Web requires `exp > now`, rejects
  `exp > now + 60`, and permits no clock allowance, `iat`, `jti`, `iss`, or caller-supplied actor
  claim.
- Web uses `kid` only to select an immutable receiver-owned trust entry, verifies Ed25519, and
  derives issuer `workflow-api` and actor ID `9007` from that entry. The token cannot select or
  claim its caller identity.
- The Web Service authentication middleware supplies its canonical gRPC full method to the
  resolver. The resolver compares that method with signed `rpc` before Principal construction.
  Source-specific assertions presented over HTTP, to another gRPC method, or without an exact
  route fail authentication. Legacy assertions retain their current route-independent behavior.
- The proof reference is unpadded base64url SHA-256 of the trusted 32-byte public key.
- The private-key file contains canonical unpadded base64url for exactly 64 Ed25519 private-key
  bytes. The trusted public-key value contains canonical unpadded base64url for exactly 32 bytes.
  Private material never enters YAML, logs, metrics, traces, or errors.
- Assistant configuration is exactly
  `web_vault_assertion: {key_id, private_key_file}`. Web configuration is exactly
  `web_vault_assertion: {trusted_sources: [{key_id, issuer, actor_id, public_key}]}`. The caller
  issuer and actor ID come from Assistant's command-owned `AppConfig.Name` and
  `AppConfig.ServiceID`; duplicate caller identity configuration is not accepted.
- Assistant startup requires its configured identity to be exactly `workflow-api:9007`. Web
  startup requires the corresponding trust entry and rejects missing, malformed, duplicate,
  ambiguous, inconsistent, or unknown fields before listening. Key IDs and public keys are each
  unique.
- Duplicate JSON members, unknown header or claim members, unknown `kid`, wrong audience, wrong
  RPC, wrong algorithm, invalid signature, expiry, and overlong lifetime fail closed.
- Web's mixed verifier selects only the exact legacy `{"alg":"HS256","typ":"JWT"}` path or the
  exact EdDSA path. `kid` never selects an algorithm, and an Ed25519 public key is never tried as
  an HMAC key.

Assistant constructs this issuer during startup and injects it only into the Vault client. The
Assistant audio-socket engine reuses the command-owned Vault client instead of constructing a
second legacy client. Endpoint and every other service remain ineligible for this route. Extending
credential use to another source requires a separately reviewed caller row and its own key pair.

### Credential retrieval

The controller continues to require a nonzero selected Project. The Vault service remains the sole
owner of the active credential lookup and must match credential ID, Organization ID, and Project ID
in one query before returning the value.

Remove plaintext credential caching from the shared `GetCredential` client path. Every call uses
the caller Principal, creates a fresh route-bound assertion, performs the Web RPC synchronously,
and returns only the current authorized response. If the caller has no deadline or a deadline more
than five seconds away, the client derives a five-second timeout; an earlier caller deadline is
preserved. Cancellation and deadlines propagate to Web. The client does not read or write Redis
for this operation and does not start background work.

`VaultService/GetOauth2Credential` remains disabled. Public request and response protobufs remain
unchanged. Credential values must not enter logs, metrics, traces, cache keys, or errors.

## Contracts and Ownership

- Web policy owns static admission for `VaultService/GetCredential`, including the delegated
  permission branch and direct Assistant workload branch.
- Assistant owns its Ed25519 private key, the `web-api` audience, the exact signed RPC, and
  injection of its issuer into its command-owned Vault client.
- Web authentication owns the trusted public-key set and derives the immediate caller from the
  verified trust entry. Policy does not infer caller identity from claims, headers, hostnames,
  request fields, or credential IDs.
- The Vault controller owns Principal presence and selected-Project validation.
- The Vault service owns the active credential lookup by credential ID, Organization ID, and
  Project ID.
- The shared Web Vault client owns request context propagation and response handling. It no longer
  owns secret caching or a background refresh lifecycle for `GetCredential`.
- Callers retain ownership of the initiating Principal and selected credential ID. A credential ID
  is never tenant proof or authority.
- Public protobuf, generated SDK, database, and credential-value formats remain unchanged.

## Alternatives Rejected

- Keep the route disabled: rejected because Assistant provider and telephony runtimes cannot use
  configured credentials.
- Admit legacy `internal:1`: rejected because every holder of the shared key could impersonate the
  allowed caller to a secret-returning route.
- Use a pairwise HS256 key: rejected because Web would also hold signing material. Ed25519 lets Web
  verify Assistant without gaining the ability to mint Assistant assertions.
- Put `iss` or actor ID in claims: rejected because a caller-controlled identity claim does not
  establish the source. Web derives identity from its trusted public-key entry.
- Apply the new issuer to every Assistant Web client: rejected because it would broaden this
  decision and alter authentication and billing routes unrelated to credential retrieval.
- Allow every direct internal Service: rejected because it would discard source identity and
  Project-use authority. The selected direct workload exception is route-bound to the verified
  Assistant and exists only for SIP work with no initiating delegated subject.
- Allow direct Users or Project credentials: rejected because this route returns plaintext secrets
  and is an internal runtime dependency, not a public secret-read API.
- Use `project.provider_credentials.read_metadata`: rejected because metadata authority does not
  authorize using or disclosing a credential value.
- Retain the Redis cache with a Project key or TTL: rejected because either option still permits a
  secret read without current Web authorization and introduces a permission-revocation window.
- Enable `GetOauth2Credential` at the same time: rejected because token refresh, persistence, and
  provider-specific failure behavior are not required for the phone-call path.
- Depend on draft RFC 0088: rejected. This RFC uses the same source-verification principles, but
  its Web-bound protocol, configuration, rollout, and approval stand independently.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Eligible delegated Assistant calls and tenant-bound direct Assistant SIP workloads change from policy `Unavailable` to the existing success or controller-owned failure. Legacy internal, public, tenantless Service, and other service callers remain denied. Request and response shapes do not change. |
| Failure and recovery | Every former cache hit becomes a synchronous Web dependency. Missing or invalid key configuration prevents startup. Authentication, policy, cancellation, deadline, transport, absent credential, and tenant mismatch failures return no secret. |
| Security and privacy | A unique asymmetric key proves the Assistant source and is cryptographically bound to the one secret-returning RPC. Delegated calls require exact use permission; direct SIP workloads require the exact tenant-bound Assistant identity. Organization/Project query predicates protect the plaintext value, and removing cache prevents stale authorization and cross-Project cache reuse. A stolen Assistant private key can mint either allowed Principal shape with arbitrary tenant and authority facts and retrieve matching credentials through this route until Web revokes the public key. It cannot authenticate to another Web route because `rpc` is verified before Principal construction. |
| Data and migration | No schema or persisted-data migration occurs. Existing Redis credential entries may remain until ordinary cache cleanup, but the changed client never reads them. Operations may delete those keys after all callers deploy. |
| Concurrency and resources | Removing the refresh goroutine and response channel gives each caller one synchronous RPC. Caller cancellation and earlier deadlines are preserved, and the client owns a five-second maximum when the caller has no tighter deadline. |
| Operations and observability | Web request and policy logs identify route, receiver-derived caller, key ID or public-key fingerprint, and outcome without credential values or full assertions. Removing cache increases Web and database read volume; operators monitor latency, error rate, and database load. |

## Rollout and Rollback

Provision one Assistant Ed25519 key pair out of band. Mount the private key read-only only in
Assistant and place only its public key in Web configuration. Do not commit production key
material.

Local development and CI use one clearly named nonproduction fixture key pair. The fixture private
key is stored outside YAML, mounted read-only into Assistant, and is never accepted as a production
deployment key. Docker Compose and CI-stack configuration own that mount. Production deployment
configuration and secret-manager wiring remain deployment-owned and must supply a different key.
Assistant and Web reject the fixture public-key fingerprint at startup when `env` is `production`.

Deploy Web first with the mixed verifier, trust entry, and new policy. The route remains unusable
because no deployed caller yet produces the accepted source identity. Deploy Assistant second with
the new Vault issuer and reused command-owned Vault client. Before production rollout, prove one
User-delegated, one Project-delegated, and one tenant-bound direct Assistant call succeed, then
exercise missing permission, tenantless Service, legacy caller, foreign source, wrong RPC, wrong
tenant, absent credential, cancellation, and deadline failures without secret disclosure.

Rotation adds a unique trust entry and deploys Web first. Assistant then moves to the new private
key and `kid`. Web observes the new key for 60 minutes with zero old-key use and retains both trust
entries through Assistant's 24-hour full-rollout gate. A later Web-only release removes the old
entry. Emergency revocation removes the compromised public key and restarts Web; credential use
fails closed until replacement trust and caller keys are deployed.

Stop rollout on any direct public admission, legacy or foreign source admission, cross-Project or
cross-Organization result, secret in telemetry, stale cache read, missing cancellation, sustained
database saturation, or unresolved Critical or Major finding.

Rollback Assistant first so it stops producing the source assertion, then restore the disabled Web
policy and legacy-only verifier. Rollback does not change or delete Vault rows. Do not restore
plaintext caching during an incident involving stale authorization or tenant leakage. Existing
Redis entries are operational residue and are not read by the new client.

## Verification

Acceptance criteria are:

- the route has exactly one delegated User-or-Project Project-context alternative with caller
  `workflow-api:9007` and `project.provider_credentials.use`, plus one authenticated direct
  `workflow-api:9007` Project-context workload alternative with empty authorities;
- only a valid Web-bound Assistant EdDSA assertion derives `workflow-api:9007`; spoofed claims,
  legacy assertions, foreign keys, unknown keys, algorithm confusion, wrong-route replay, and
  malformed assertions do not;
- delegated User and runtime Project subjects with the permission, plus tenant-bound direct
  Assistant SIP workloads, are admitted;
- direct User, direct Project, Organization, tenantless or foreign Service, wrong caller, missing
  permission, missing Principal, and wrong-tenant requests return no secret;
- the Vault query retains active status plus credential, Organization, and Project predicates;
- `GetCredential` performs no Redis operation or background work, propagates cancellation and
  earlier deadlines, and applies a five-second maximum without an earlier caller deadline;
- Assistant's command-owned Vault client is used by HTTP, SIP, and audio-socket paths;
- `GetOauth2Credential`, Endpoint access, and unrelated policy routes remain unchanged; and
- Node and React phone-call flows complete and their persisted call-context assertions pass.

Expected implementation paths are:

```text
pkg/authentication/jwt/
pkg/authentication/resolver/
pkg/middlewares/authentication/
pkg/clients/internal_client.go
pkg/clients/rapida/client.go
pkg/clients/web/vault_client.go
api/assistant-api/config/
api/assistant-api/sip/
api/assistant-api/socket/socket.go
api/web-api/config/
cmd/assistant/
cmd/web/
pkg/authentication/policy/v1/web-api.yaml
pkg/authentication/policy/
env/assistant.yaml
env/web.yml
docker/assistant-api/
docker/web-api/
docker-compose.yml
docker-compose.ci.yml
tests/fixtures/service-assertion/
api/web-api/README.md
```

Run:

```text
go test -count=1 ./pkg/authentication/jwt ./pkg/authentication/resolver ./pkg/authentication/policy ./pkg/middlewares/authentication
go test -count=1 ./pkg/clients ./pkg/clients/rapida ./pkg/clients/web
go test -count=1 ./api/assistant-api/config ./api/assistant-api/sip/... ./api/assistant-api/socket ./api/web-api/config ./api/web-api/api ./api/web-api/internal/service/vault
go test -count=1 ./cmd/assistant ./cmd/web
go test -race -count=1 ./pkg/authentication/jwt ./pkg/authentication/resolver ./pkg/clients/web ./api/web-api/internal/service/vault
just ci-flows-node
just ci-flows-react
git diff --check
just agent-style-check
just agent-finalize "pkg/authentication/jwt,pkg/authentication/resolver,pkg/middlewares/authentication,pkg/clients/internal_client.go,pkg/clients/rapida/client.go,pkg/clients/web,api/assistant-api/config,api/assistant-api/sip,api/assistant-api/socket/socket.go,api/web-api/config,cmd/assistant,cmd/web,pkg/authentication/policy,env/assistant.yaml,env/web.yml,docker/assistant-api,docker/web-api,docker-compose.yml,docker-compose.ci.yml,tests/fixtures/service-assertion,api/web-api/README.md"
bin/agent-review --working-tree --risk high --allow-external
```

## Review and Approval

- Challenger: Independent Codex design challenger
- Outcome: Approved
- Resolved findings: Added the direct Assistant SIP workload alternative, exact signed RPC binding
  before Principal construction, accurate key-compromise impact, and a five-second client-owned
  maximum timeout.
- Open questions: None
- Approval reference: Repository owner approved the Assistant-specific internal credential-use
  direction in this conversation on 2026-11-26; independent challenge corrections were
  incorporated before acceptance.
