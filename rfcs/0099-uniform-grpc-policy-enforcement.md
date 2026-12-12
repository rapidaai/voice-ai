# RFC 0099: Uniform gRPC Policy Enforcement

- Status: Accepted
- Owner: Access Management
- Approved by: Repository owner
- Date: 2026-11-29
- Supersedes: RFC 0095 method selectors, RFC 0097, and unaccepted RFC 0098 for gRPC policy placement

## Context

Web API applies one deployable policy after authentication for every registered transport route.
Assistant, Endpoint, and Integration instead have complete embedded policy catalogs but either do
not enforce them or enforce one selected operation. The repository owner requires the simpler Web
model: a valid credential constructs one Principal, the route policy makes the authorization
decision, and only an admitted request reaches its handler.

Installing the current catalogs without reconciliation is unsafe. Assistant policy disables four
live gRPC methods used by Web UI and React SDK flows. Integration policy disables StreamChat,
Embedding, and Reranking even though Assistant uses them for conversations and retrieval. Endpoint
policy admits ForkEndpoint even though its handler is unimplemented. Assistant HTTP policy also
disables seven live telephony ingress routes whose handlers reconstruct call-context authentication
only after routing, so global Assistant HTTP enforcement would stop phone calls.

## Decision

Assistant, Endpoint, and Integration commands each construct their embedded deployable policy
before server creation. Their unary and stream interceptor chains apply the policy middleware once,
after Project, Organization, Service, and User authentication and before handler work. Commands
contain no generated method name, selector, or route-specific authorization code. Native gRPC and
gRPC-Web therefore share the same path:

```text
credential -> authenticated Principal -> deployable route policy -> handler
```

The command lifecycle is uniform with Web: initialize dependencies, load exactly one deployable
policy, construct transport middleware, register routes, then open listeners. No API router loads a
policy or attaches route authorization. Resolver order may remain deployable-specific, but policy
always runs once after every configured credential resolver.

Supplied invalid credentials fail authentication with `Unauthenticated` before policy, including on
public or disabled routes. With no credential, authentication passes no Principal to policy. Public
registered routes then remove any attached Principal before handler work, protected routes return
`Unauthenticated`, and disabled routes return `Unavailable`. A registered route with a missing or
invalid catalog entry returns `PermissionDenied`. A transport-unknown service or method never
enters an interceptor and retains grpc-go `Unimplemented`. Native gRPC and gRPC-Web tests cover
this precedence.

The catalogs are corrected before activation:

- Assistant enables both GetAllConversationMessage aliases with
  `project.conversations.read` and both metric methods with `project.runtime.invoke`, using the
  established direct User, direct management Project, and delegated runtime Project alternatives.
- Assistant WebTalk removes `direct_subject`. A valid direct or service-delegated User can satisfy
  its User alternative. Project alternatives continue accepting direct management and delegated
  runtime Project credentials. Direct Service and Organization remain denied.
- Endpoint marks ForkEndpoint disabled until its handler is implemented. Probe and Update remain
  disabled.
- Integration audit reads retain RFC 0095 delegated-internal-only admission for User or Project
  subjects with `project.audit.read`.
- Integration Chat, StreamChat, Embedding, and Reranking retain delegated-internal-only User or
  Project admission and require both `project.provider_credentials.use` and
  `project.runtime.invoke`. Direct public credentials remain denied on Integration.
- Integration CreateMetadata and VerifyCredential remain disabled because no production gRPC
  caller exists.

The temporary WebRTC router decorator and the `direct_subject` policy predicate are removed. No
other policy uses that predicate.

Generic unary and stream request logging records the final canonical gRPC status code (`OK`,
`Unauthenticated`, `PermissionDenied`, `Unavailable`, or another returned code) together with the
existing service and full method. Policy middleware adds a route-scoped disabled-policy message.
Focused logger tests assert unary and stream success and failure codes without logging request,
credential, Principal, or authority data.

This RFC activates gRPC and gRPC-Web only. Assistant REST remains on its current authentication and
handler-owned telephony ingress behavior. Global Assistant HTTP policy requires a separately
accepted call-context or capability authenticator that runs before policy. Endpoint and Integration
HTTP contain only public health routes and remain unchanged in this release. Document's obsolete
provider-specific Integration bridge and a future Unified Embedding Service alternative are also
out of scope.

## Contracts and Ownership

- Each deployable YAML catalog remains the sole source of active registered gRPC route
  authorization. Assistant Knowledge and Document routes are an inactive catalog subset when
  OpenSearch is absent and become active only when their services register.
- Each command owns generic policy construction and ordering after generic authentication. It owns
  no route-specific authorization decision.
- Web, Assistant, Endpoint, and Integration use the same command-owned policy lifecycle; service
  routers own registration only.
- Principal constructors and resolvers remain the sole authentication and proof owners.
- A verified delegated User may satisfy a User actor branch only when all route predicates match.
  Assistant and Endpoint management branches admit it; Endpoint Invoke and every protected
  Integration branch additionally require the verified internal caller. Direct User and Project
  credentials are supported only on routes whose policy omits that caller requirement.
- Project token policy continues distinguishing direct management proof from delegated runtime
  proof.
- Handlers retain typed input, tenant ownership, transaction, cancellation, and cleanup checks.
- Public protobuf, SDK, credential, database, and assistant custom authentication contracts do not
  change.

## Alternatives Rejected

- Keep exact-method selectors or service decorators: rejected because route selection is already
  owned by the complete deployable catalog and partial enforcement creates two authorization models.
- Keep `direct_subject`: rejected because a verified internal service is trusted to delegate a User
  under the accepted shared-key trust model.
- Activate existing catalogs without correction: rejected because it breaks active conversation,
  retrieval, Web UI, and React SDK paths and admits an unimplemented Endpoint route.
- Activate Assistant HTTP now: rejected because provider callbacks carry no platform token and need
  call-context or capability authentication before policy; marking them public would widen
  unauthenticated side effects.
- Permit direct Service or Organization subjects on runtime provider routes: rejected because those
  shapes do not carry the end-user or Project ownership and permission contract.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | All active registered gRPC and gRPC-Web routes begin enforcing their catalogs. Proven live disabled entries are corrected first. Route-specific direct/delegated User and management/runtime Project SDK paths remain supported. Integration and Endpoint Invoke remain delegated-internal-only. Disabled routes fail before handlers. Assistant REST and telephony are unchanged. |
| Failure and recovery | Invalid supplied credentials fail before policy. With no credential, protected policy returns `Unauthenticated`, denied or invalid registered-route policy returns `PermissionDenied`, and disabled policy returns `Unavailable`. Transport-unknown methods remain `Unimplemented`. Policy construction failure prevents listener startup. No protected registered route has an unprotected fallback. |
| Security and privacy | Policy precedes handler side effects. Shared-key services may delegate User facts, which is explicitly accepted. Tenant and permission predicates remain mandatory. Credentials, assertions, Principal details, and authority sets are not logged. |
| Data and migration | N/A. No schema, migration, stored data, or persisted representation changes. |
| Concurrency and resources | Policies are immutable and interceptors add no goroutine, timer, connection, cache, or mutable shared state. Cancellation is checked before policy evaluation and propagates to handlers. |
| Operations and observability | Authentication rejection, authorization denial, disabled policy, and handler failure have separate route-scoped log messages and canonical gRPC status evidence. This change adds final status-code logging to generic unary and stream request middleware plus the missing disabled-policy log, without request, Principal, credential, or authority data. Active route inventory tests prevent registered/catalog drift. Rollout queries count `status:<Code>` by the existing service and full-method fields and correlate disabled decisions with the dedicated policy message. |

## Rollout and Rollback

Deploy independently in dependency order: Integration, Endpoint, then Assistant. Before each
deployment, record the previous image digest and exercise every newly enabled live route with its
actual caller. Stop rollout on any admitted request without required tenant/permission, any denial
that reaches handler work, any active SDK path returning `Unavailable`, or any phone-flow change.

Rollback restores the recorded prior image for that service. Because prior images do not enforce
the complete catalog, disable every affected external and internal gRPC and gRPC-Web ingress during
rollback and keep it disabled until a policy-enforcing image is live. Directly restoring the prior
unprotected authorization behavior is prohibited. No data rollback is required.

## Verification

Acceptance requires:

- Web retains, and all three changed commands adopt, exactly one command-owned policy loaded before
  route registration/listening; unary and stream policy run once after all configured authentication
  resolvers without router policy construction, selector, or generated route symbols;
- Assistant and Endpoint management routes admit direct or delegated User and direct-management or
  delegated-runtime Project only with route tenant and permission predicates;
- Endpoint Invoke and protected Integration routes admit only internally delegated User or Project
  subjects with their route tenant and permission predicates and deny direct public credentials;
- Service, Organization, absent Principal, missing tenant, and missing permission fail before
  handler work where policy excludes them;
- invalid supplied credentials, absent credentials on public/protected/disabled routes, missing or
  invalid catalog entries on registered routes, and transport-unknown methods follow the documented
  precedence on native gRPC and gRPC-Web;
- Assistant conversation-message and metric SDK paths, Integration Chat/StreamChat/Embedding/
  Reranking, and Endpoint management/Invoke paths remain operational;
- Assistant REST and phone-call implementation paths remain unchanged, install no HTTP policy, and
  pass REST plus telephony callback suites;
- each active registered route inventory equals its catalog subset, including both Assistant
  OpenSearch registration states;
- route-scoped tests distinguish authentication rejection, authorization denial, disabled policy,
  and handler failure evidence, and request-logger tests assert canonical unary/stream status codes;
  and
- focused tests, race tests, all Node/React/REST SDK flows, telephony callbacks, style checks, and
  scoped finalization pass.

Run:

```bash
go test -count=1 ./pkg/authentication/authorizer ./pkg/authentication/policy ./pkg/middlewares ./pkg/middlewares/authentication
go test -count=1 ./api/assistant-api/router ./api/assistant-api/api/... ./api/endpoint-api/router ./api/endpoint-api/api ./api/integration-api/router ./api/integration-api/api
go test -count=1 ./pkg/clients/endpoint ./pkg/clients/integration ./cmd/web ./cmd/assistant ./cmd/endpoint ./cmd/integration
go test -race -count=1 ./pkg/authentication/authorizer ./pkg/authentication/policy ./pkg/middlewares ./pkg/middlewares/authentication ./cmd/assistant ./cmd/endpoint ./cmd/integration
just ci-flows-node
just ci-flows-react
just ci-flows-rest
just ci-telephony-callbacks
test "$(shasum -a 256 api/assistant-api/api/talk/inbound_call.go | awk '{print $1}')" = "51f0cbc9cd94f31ecd7e7534f0e44ee83221ce0ac1fd602f27389c3cd655ddb0"
test "$(shasum -a 256 api/assistant-api/api/talk/callback.go | awk '{print $1}')" = "78f9e4d0ed5876bb5204711b6751cdabb99bdad3ca5ba106b3f10c91c74915e8"
test "$(shasum -a 256 tests/integration/telephony/callbacks/run.sh | awk '{print $1}')" = "f2aa6bf166159deee0238888c5c0bccf4d7f22df5c413b0827176ee44d4ff9f0"
git diff --check
just agent-style-check
just agent-finalize "cmd/assistant/assistant.go,cmd/assistant/authentication_middleware_test.go,cmd/endpoint/endpoint.go,cmd/endpoint/authentication_middleware_test.go,cmd/integration/integration.go,cmd/integration/authentication_middleware_test.go,pkg/authentication/authorizer/policy.go,pkg/authentication/authorizer/route_authorizer.go,pkg/authentication/authorizer/route_authorizer_test.go,pkg/authentication/policy/v1/assistant-api.yaml,pkg/authentication/policy/v1/endpoint-api.yaml,pkg/authentication/policy/v1/integration-api.yaml,pkg/authentication/policy/service_policy_test.go,pkg/middlewares/request_logger_middleware.go,pkg/middlewares/request_logger_middleware_test.go,pkg/middlewares/authentication/grpc.go,pkg/middlewares/authentication/grpc_test.go,api/assistant-api/router/assistant.go,api/assistant-api/router/webrtc_authorization.go,api/assistant-api/router/webrtc_authorization_test.go,rfcs/0097-policy-owned-webrtc-authorization.md,rfcs/0098-router-owned-operation-authorization.md,rfcs/0099-uniform-grpc-policy-enforcement.md"
```

## Review and Approval

- Challenger: Independent Codex security and OpenCode compatibility reviewers
- Outcome: Approved
- Resolved findings: Retained RFC 0095 delegated-only Integration admission, prohibited rollback to
  unenforced internal or external ingress, added REST and telephony regression gates, specified
  owned disabled-policy observability, documented authentication and unknown-method precedence,
  defined the conditional Assistant active inventory, and added owned canonical gRPC status logging
  with unary and stream tests.
- Open questions: None
- Approval reference: Repository owner direction on 2026-11-29 to use the Web API model where a
  valid token constructs a Principal and deployable policy alone decides whether the route runs
