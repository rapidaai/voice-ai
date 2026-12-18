# RFC 0098: Router-Owned Operation Authorization

- Status: Superseded
- Owner: Access Management
- Approved by: N/A. Superseded before acceptance
- Date: 2026-11-29
- Supersedes: RFC 0095 only for Endpoint Invoke and Integration Chat policy enforcement placement

## Context

RFC 0095 places exact-method authorization selectors for Endpoint Invoke and Integration Chat in
their commands. The repository owner now requires these operation gates to follow the accepted
WebRTC design: embedded policy owns admission, the API registration boundary attaches policy, and
commands retain only generic authentication middleware.

The pending implementation constructs Endpoint and Integration policies in their commands and
duplicates each selected generated full-method name in a command-level selector. Both target RPCs
are registered behind separate generated service interfaces, so their owning routers can attach
policy without activating either complete policy catalog. Endpoint `Deployment` also exposes
`Update` and `Probe`. Integration `UnifiedProviderService` also exposes `StreamChat`, `Embedding`,
`Reranking`, and `VerifyCredential`. Those non-target methods must retain their current behavior.

## Decision

Remove Endpoint and Integration policy construction, selector functions, selector middleware, and
selector tests from `cmd/endpoint` and `cmd/integration`. Their established authentication chains
remain unchanged.

Endpoint registers `DeploymentServer` through a private router-owned decorator with a named
delegate. The decorator evaluates `Deployment_Invoke_FullMethodName` through the embedded Endpoint
policy before invoking the delegate. `Update` and `Probe` pass directly to the delegate.

Integration registers `UnifiedProviderServiceServer` through a private router-owned decorator with
a named delegate. The decorator evaluates `UnifiedProviderService_Chat_FullMethodName` through the
embedded Integration policy before invoking the delegate. `StreamChat`, `Embedding`, `Reranking`,
and `VerifyCredential` pass directly to the delegate.

Each router loads its embedded policy and validates that its target route exists, is valid, and is
not public before service registration. A missing, invalid, or public target policy causes an
explicit panic during router registration before the command opens a listener. Disabled target
policy remains valid and returns `Unavailable` at request time. There is no unprotected fallback.

The existing unary policy middleware remains the single evaluator and status owner. The decorators
reconstruct the generated unary call from the context and request supplied by that middleware.
Public target policy is unsupported because both business handlers require an authenticated
Principal for tenant ownership and downstream work.

## Contracts and Ownership

- `pkg/authentication/policy/v1/endpoint-api.yaml` remains the sole source of Invoke admission.
- `pkg/authentication/policy/v1/integration-api.yaml` remains the sole source of Chat admission.
- Endpoint and Integration routers own policy attachment at their generated service registration
  boundaries.
- Existing command middleware owns authentication only and contains no target-specific policy code.
- Non-target methods on both decorated services retain direct delegation and existing behavior.
- Public protobuf, SDK, credential, Principal, database, and transport contracts do not change.

## Alternatives Rejected

- Keep command selectors: rejected because they duplicate route selection outside the owning policy
  and make commands owners of operation-specific authorization.
- Activate each complete policy in its command: rejected because that changes every registered
  route rather than only the two accepted targets.
- Authorize inside the business handlers: rejected because admission must precede endpoint lookup,
  logging, Vault access, provider allocation, and other handler work.
- Build a generic service registrar: rejected because explicit generated decorators keep the two
  affected services and all pass-through methods visible and compile-checked.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Invoke and Chat preserve their RFC 0095 policy results. Every non-target RPC retains direct delegation, and both commands retain their current generic authentication order. |
| Failure and recovery | Missing authentication returns `Unauthenticated`, policy denial returns `PermissionDenied`, disabled policy returns `Unavailable`, and invalid target policy prevents startup before listening. Denial never reaches the delegate. |
| Security and privacy | Authentication precedes policy, and policy precedes target handler work. Missing or invalid policy fails closed. No Principal, credential, assertion, or authority set is logged. |
| Data and migration | N/A. No schema, stored data, migration, or persisted representation changes. |
| Concurrency and resources | Decorators and embedded policies are immutable. No goroutine, connection, timer, cache, or mutable shared state is introduced. |
| Operations and observability | Existing authentication and policy logs remain authoritative. Startup failures identify policy construction without exposing authentication material. |

## Rollout and Rollback

Deploy Endpoint and Integration independently after their eligible internal callers carry the
required permissions already defined by RFC 0095. Verify an allowed delegated call, missing
permission, absent credential, disabled target, and a non-target RPC before serving production
traffic. Stop rollout if denial reaches a target delegate or any non-target behavior changes.

Record an exact selector-enforcing image for each service before rollout. Rollback may use only that
recorded image. If no selector-enforcing image exists, disable the affected target operation at all
external and internal ingress before restoring an older image, and keep it disabled until a
policy-enforcing image is live. There is no data or configuration rollback.

## Verification

Acceptance requires:

- `cmd/endpoint` and `cmd/integration` contain no target selector or policy construction change;
- Endpoint Invoke and Integration Chat evaluate their generated full-method names after
  authentication and before delegate work;
- supported delegated Principals reach the target delegates with the same policy-provided context;
- absent, denied, and disabled decisions return exact gRPC codes without delegate work;
- missing, invalid, or public target policy panics during router registration before listening;
- all non-target methods on both generated services delegate directly; and
- focused tests, race tests, diff checks, style checks, and scoped finalization pass.

Run:

```bash
go test -count=1 ./api/endpoint-api/router ./api/integration-api/router ./pkg/authentication/policy ./pkg/middlewares/authentication ./cmd/endpoint ./cmd/integration
go test -race -count=1 ./api/endpoint-api/router ./api/integration-api/router
git diff --exit-code HEAD -- cmd/endpoint/endpoint.go cmd/endpoint/authentication_middleware_test.go cmd/integration/integration.go cmd/integration/authentication_middleware_test.go
git diff --check
just agent-style-check
just agent-finalize "api/endpoint-api/router/endpoint.go,api/endpoint-api/router/deployment_authorization.go,api/endpoint-api/router/deployment_authorization_test.go,api/integration-api/router/provider.go,api/integration-api/router/provider_authorization.go,api/integration-api/router/provider_authorization_test.go,cmd/endpoint/endpoint.go,cmd/endpoint/authentication_middleware_test.go,cmd/integration/integration.go,cmd/integration/authentication_middleware_test.go,rfcs/0098-router-owned-operation-authorization.md"
```

## Review and Approval

- Challenger: Pending independent compatibility and security review
- Outcome: Superseded before acceptance
- Resolved findings: None
- Open questions: None
- Approval reference: Repository owner direction on 2026-11-29 to apply the policy-owned,
  command-unchanged authorization design to the other pending command selectors
