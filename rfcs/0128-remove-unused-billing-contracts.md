# RFC 0128: Remove Unused Billing Contracts

- Status: Accepted
- Owner: Web API billing
- Approved by: Independent design challenger /root/proto_contract_challenge (2026-12-20)
- Date: 2026-12-20
- Supersedes: RFC 0126 retention of unused billing APIs/field and RFC 0127 compatibility guarantees for those contracts only

## Context

The owner requested removal of unused billing contracts instead of deprecation during the
proto review. `BillingService.UpdateSubscription` has no implementation or application caller
in this repository, and BillingService is not registered. `UpdateBillingInformation` has a
registered no-op handler, permission policy, and tests but no UI caller. The billing-service
`BillingPlan.stripeUrl` has no application consumer; the separate authentication message's
field does have consumers. The current work remains a proto-source review, without client
generation or runtime implementation.

## Decision

Remove the two obsolete mutation RPCs and their dedicated messages. Remove the unused
billing-plan URL field instead of retaining a deprecated value. Stripe Checkout and Customer
Portal session RPCs are the only proposed payment/subscription mutation entry points.

## Contracts and Ownership

Web API billing owns the removal and the coordinated SDK/backend cutover.

| Source | Removal |
| --- | --- |
| `billing-api.proto` | `BillingService.UpdateSubscription`, `UpdateSubscriptionRequest`, `UpdateSubscriptionResponse` |
| `web-api.proto` | `OrganizationService.UpdateBillingInformation`, `UpdateBillingInformationRequest`, including its nested `BillingInterval` enum |
| `billing-api.proto` | `BillingPlan.stripeUrl` field 11; reserve its number and name against accidental reuse |

No deprecation annotation, forwarding alias, compatibility handler, or unused request/response
message remains for these entries. Remaining fields and RPCs retain their names, numbers, and
types. `authentication.BillingPlan.stripeUrl`, its serializers, and the database column remain
unchanged because they are outside this unused billing-service surface and have consumers.
RFCs 0126 and 0127 otherwise remain in effect. RFC 0126's proposed policy entry and
Unimplemented implementation for `UpdateSubscription` are no longer required.

## Alternatives Rejected

- Keeping deprecated RPCs leaves unusable APIs in the SDK, contrary to the owner's decision.
- Removing the authentication field too expands this cleanup into an actively used contract.
- Removing runtime references before coordinated generation would leave the current generated
  OrganizationService interface and its handler implementation inconsistent.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Intentional source/API removal authorized by the owner. Older generated clients lose these methods at cutover; no application caller was found locally. Removed field 11 cannot be reused. |
| Failure and recovery | After cutover old RPC names are unknown to gRPC. No custom Unimplemented handler or silent no-op remains. |
| Security and privacy | Remove the obsolete billing-information permission route at backend cutover. Authentication projections and remaining billing permissions stay unchanged. |
| Data and migration | N/A: this source cleanup changes no database schema, stored subscription, Stripe resource, or authentication data. |
| Concurrency and resources | N/A: no new writer, provider call, background task, or resource is introduced. |
| Operations and observability | Generated artifacts and backend references must change together before deployment. This proto review makes no runtime-readiness claim. |

## Rollout and Rollback

Review and compile canonical proto sources first. During the later SDK/backend integration,
regenerate clients and remove the obsolete organization handler, policy entry, obsolete method
tests/flow call, and current API documentation in one coordinated change. Replace relevant
authorization coverage with coverage for the hosted billing-session endpoints as they are
implemented. Do not add a replacement stub to satisfy the generated interface.

Until generation, existing generated/runtime files remain unchanged. Before publication this
proposal can be reverted at the source layer. After publication, rollback requires matching
SDK/server versions; no data rollback is needed. The billing owner controls that cutover.

## Verification

- Confirm the only removed published contracts are the two named RPCs, their three dedicated
  messages, the nested enum, and billing-service plan field 11.
- Confirm removed message and RPC names have no references in canonical proto sources and
  the three reviewed proto files contain no deprecation annotations.
- Run `protoc -I protos/artifacts --include_imports --descriptor_set_out=/tmp/rapida-billing-clean.pb protos/artifacts/*.proto`.
- Run `git -C protos/artifacts diff --check` and `python3 bin/validate-rfc-layout`.
- Compare the descriptor against the pinned internal-bridge baseline, allowing only the
  explicit removals above plus the accepted additions from RFCs 0126 and 0127. Authentication
  descriptors must be unchanged. Tests remain paused by owner instruction; runtime and SDK
  cutover verification follows during implementation.

## Review and Approval

- Challenger: /root/proto_contract_challenge, independent read-only design review
- Outcome: Approved
- Resolved findings: No blocking findings. Checked explicit removals, reserved field identity, retained authentication consumers, and coordinated SDK/backend cutover.
- Open questions: None
- Approval reference: Owner's removal request and independent approval of SHA-256 `45da501deac032e9897edab55a5c9268b01d4c0b1f65847fda1b070969ba0738`. Approval covers the proto-source proposal only.
