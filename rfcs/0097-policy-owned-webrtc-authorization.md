# RFC 0097: Policy-Owned WebRTC Authorization

- Status: Superseded
- Owner: Access Management
- Approved by: Repository owner
- Date: 2026-11-29
- Supersedes: RFC 0095 only for Assistant WebTalk policy enforcement placement

## Context

RFC 0095 installs a command-owned gRPC selector for the single WebTalk method. The repository
owner requires WebRTC authorization to be managed by the embedded Assistant policy without a
WebTalk-specific change in `cmd/assistant`. The current selector duplicates the route choice in Go
and YAML and makes the command an additional owner of WebTalk admission.

Assistant authentication already runs in the server-wide stream interceptor chain and attaches one
validated Principal before the registered WebRTC handler executes. The generated WebRTC service is
a separate registration boundary with one bidirectional stream method. This permits policy
enforcement at registration without activating the complete Assistant policy catalog.

## Decision

Remove the WebTalk selector, policy construction, and related tests from `cmd/assistant`. The
command retains its established Project, Organization, Service, and User authentication
interceptors unchanged.

Register the generated WebRTC server through a private router-owned decorator. The decorator owns
the concrete `WebRTCServer` delegate as a named field and implements `WebTalk` explicitly. It calls
the existing policy stream middleware with `WebRTC_WebTalk_FullMethodName`, then invokes the
delegate only when the embedded Assistant policy admits the authenticated Principal.

The delegate receives a typed WebTalk stream reconstructed from the stream supplied by the policy
middleware. The original typed stream is not reused after policy evaluation.

The router loads and validates the embedded Assistant policy before registering WebRTC and checks
that the WebTalk route exists and is not public. A missing, invalid, or public WebTalk policy causes
an explicit panic during router registration, before the listener starts. This is the only
startup-failure mechanism compatible with the existing router signature and the requirement not to
change `cmd/assistant`. There is no unprotected fallback. TalkService and every non-WebRTC service
continue registering directly and retain their current behavior. This decision does not activate
the other Assistant policy routes.

The YAML policy remains the sole owner of whether WebTalk is disabled, authenticated, or
permission-gated and of every admitted actor, tenant context, proof constraint, caller, and
permission. Public WebTalk is intentionally unsupported because conversation setup requires an
authenticated Principal for tenant ownership, observability, billing, and downstream calls. Adding
a future WebRTC RPC requires the decorator to implement it explicitly and route it through policy
before the generated interface can compile.

## Contracts and Ownership

- `pkg/authentication/policy/v1/assistant-api.yaml` owns the WebTalk authorization decision.
- WebTalk policy may be disabled or protected but never public.
- `pkg/middlewares/authentication.NewPolicyStreamMiddleware` owns transport status and policy
  evaluation semantics.
- `api/assistant-api/router` owns WebRTC policy attachment and typed stream delegation.
- Existing command middleware owns authentication only and receives no WebTalk-specific policy
  code.
- Public protobuf, SDK, credential, Principal, database, and assistant custom authentication
  contracts do not change.

## Alternatives Rejected

- Keep the command selector: rejected because it duplicates WebTalk route ownership outside policy
  and violates the repository owner's command boundary.
- Install the complete Assistant policy in the command: rejected because it changes the command and
  activates 77 non-target gRPC routes.
- Wrap every registered service through a policy-aware `grpc.ServiceRegistrar`: rejected because
  it activates non-target routes and depends on copying or inspecting generated service
  descriptors that generated code declares unsuitable for that use.
- Authorize inside the WebTalk business handler: rejected because transport admission belongs
  before observer, streamer, talker, or conversation work.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | WebTalk keeps the RFC 0095 policy result. All non-WebRTC routes retain their current behavior because only the WebRTC registration is decorated. |
| Failure and recovery | Missing authentication fails Unauthenticated, policy denial fails PermissionDenied, disabled policy fails Unavailable, and a missing, invalid, or public WebTalk policy panics during router registration before listening. The delegate is never called on denial. |
| Security and privacy | Policy runs after authentication and before WebTalk handler work. Unknown or invalid policy fails closed. No credential, Principal, or authority set is logged. |
| Data and migration | N/A. No schema, stored data, migration, or persisted representation changes. |
| Concurrency and resources | The decorator and embedded policy are immutable. No goroutine, timer, connection, cache, or mutable shared state is introduced. |
| Operations and observability | Existing authentication and policy logs remain authoritative. Startup failure identifies policy construction without exposing credentials. |

## Rollout and Rollback

Deploy Assistant as one code-only release. Verify direct User, direct management Project, delegated
runtime Project, absent credential, denied permission, and disabled-policy fixtures before serving
traffic. Stop rollout if any denial reaches the WebTalk delegate, any admitted Principal is changed,
or a non-WebRTC route changes behavior.

The rollout owner records the exact selector-enforcing Assistant image before replacing command
enforcement with router enforcement. Rollback uses only that recorded image. If no
selector-enforcing image has been deployed, all WebTalk traffic is disabled at every external and
internal ingress before restoring an older image and remains disabled until a policy-enforcing
image is live. Rolling back directly to an image that admits missing-permission or direct-Service
WebTalk is prohibited. There is no data or configuration rollback.

## Verification

Acceptance requires:

- `cmd/assistant` contains no WebTalk selector or Assistant policy construction;
- the registered WebRTC server evaluates `WebRTC_WebTalk_FullMethodName` through the embedded policy
  after authentication and before delegate work;
- allowed Principals reach the delegate with the policy-provided context;
- absent, denied, and disabled decisions return their exact gRPC codes without delegate
  work;
- a missing, invalid, or public WebTalk policy panics during router registration before listening;
- TalkService and other Assistant registrations remain undecorated; and
- focused tests, race tests, diff checks, style checks, and scoped finalization pass.

Run:

```bash
go test -count=1 ./api/assistant-api/router ./pkg/authentication/authorizer ./pkg/authentication/policy ./pkg/middlewares/authentication ./cmd/assistant
go test -race -count=1 ./api/assistant-api/router
git diff --check
just agent-style-check
just agent-finalize "api/assistant-api/router/assistant.go,api/assistant-api/router/webrtc_authorization.go,api/assistant-api/router/webrtc_authorization_test.go,cmd/assistant/assistant.go,cmd/assistant/authentication_middleware_test.go,pkg/authentication/authorizer/policy.go,pkg/authentication/authorizer/route_authorizer.go,pkg/authentication/authorizer/route_authorizer_test.go,pkg/authentication/policy/v1/assistant-api.yaml,pkg/authentication/policy/service_policy_test.go,rfcs/0097-policy-owned-webrtc-authorization.md"
```

## Review and Approval

- Challenger: Independent compatibility and security reviewers
- Outcome: Approved
- Resolved findings: Prohibited public WebTalk, specified pre-listener panic for invalid policy,
  constrained rollback to a policy-enforcing image or WebTalk disabled at every ingress, and
  replaced directory finalization tokens with exact touched files plus policy-package tests.
- Open questions: None
- Approval reference: Repository owner direction on 2026-11-29 that WebRTC authorization be
  policy-managed with no `cmd/assistant` change
