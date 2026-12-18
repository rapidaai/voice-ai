# RFC 0117: Remove Unreachable Provider Request Nil Check

- Status: Accepted
- Owner: Access Management
- Approved by: Repository owner
- Date: 2026-12-07
- Supersedes: RFC 0116 only for nil `CreateProviderCredential` request validation and testing

## Context

RFC 0116 requires the provider-credential controller to reject a nil request. The generated gRPC
handler always allocates `CreateProviderCredentialRequest` before decoding and passes that concrete
pointer to the controller. A nil request can occur only through an in-process direct method call,
not through the public gRPC transport.

The explicit nil guard and direct-call test therefore protect no supported request path and add a
branch to the primary controller flow.

## Decision

Remove the nil-request guard and its direct-call test case. Retain validation for provider and name
syntax and length, missing or empty credential objects, authentication, Project context, and route
permissions.

The generated gRPC handler remains the transport owner that constructs a non-nil request. Generated
code is not modified.

## Contracts and Ownership

- The generated gRPC handler owns request allocation and decoding.
- The Vault controller owns validation of fields on the transport-provided request.
- Public transport behavior and all authorization contracts remain unchanged.

## Alternatives Rejected

- Keep the defensive guard: rejected because it duplicates an invariant enforced by the generated
  transport and adds an unsupported direct-call contract.
- Change generated gRPC code: rejected because generated files are not implementation owners and
  already enforce the required invariant.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | N/A: public gRPC callers cannot produce a nil request pointer. |
| Failure and recovery | Decode failures remain owned by the generated handler and never enter the controller. |
| Security and privacy | No authorization or secret-handling behavior changes. All reachable malformed field cases still fail closed. |
| Data and migration | N/A: no persisted representation or migration changes. |
| Concurrency and resources | N/A: no resource or concurrency behavior changes. |
| Operations and observability | N/A: the removed branch has no reachable transport event to observe. |

## Rollout and Rollback

Ship with RFC 0116. Rollback restores the redundant guard and unit case; no data action is required.

## Verification

Acceptance requires:

- the generated handler is proven to allocate the request before controller invocation;
- every reachable malformed-field test still returns `InvalidArgument` without service invocation;
- policy and successful provider-credential flow tests remain unchanged; and
- no generated code is edited.

Run:

```bash
go test -count=1 ./api/web-api/api -run '^TestCreateProviderCredential'
git diff --check
just agent-finalize "api/web-api/api/vault.go,api/web-api/api/vault_test.go,rfcs/README.md,rfcs/0116-enable-provider-credential-creation.md,rfcs/0117-remove-unreachable-provider-request-nil-check.md"
```

## Review and Approval

- Challenger: Independent `gpt-6.2-sol` review
- Outcome: Approved after challenge and repository owner approval
- Resolved findings: confirmed generated request allocation, interceptor pointer preservation, and
  nil-safe protobuf getters
- Open questions: None
- Approval reference: Repository owner directed removal of the nil-request guard on 2026-12-07.
