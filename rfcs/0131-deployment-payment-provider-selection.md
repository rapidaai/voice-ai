# RFC 0131: Deployment Payment Provider Selection

- Status: Accepted
- Owner: Web API billing
- Approved by: Independent reviewers Codex and Claude Opus 5.5 (2026-12-20)
- Date: 2026-12-20
- Supersedes: RFC 0126 fixed Stripe provider selection only

## Context

The owner clarified that the deployment operator chooses the payment gateway when deploying
Rapida for a customer. It is not an organization or end-user preference. The existing Web API
loads backend YAML configuration through Viper in api/web-api/config/config.go. Other backend
services already use a provider field in their configuration, such as EmailerConfig.

Billing currently reads local subscription records. Payment integrations remain proposed;
the Stripe migration and proto changes have not been applied or generated. This decision
records the selection boundary and does not claim that Razorpay is implemented.

## Decision

Select one payment provider for the entire deployment through backend configuration:

```yaml
billing:
  provider: stripe
```

The intended provider values are stripe and razorpay. A provider can be enabled only after
its implementation and configuration have been validated. All organizations in a deployment
use that provider, while each organization retains its own subscription and billing account.

Do not add a gateway selector to organization settings, the frontend or public requests.
The deployment operator supplies the selected provider's credentials and webhook configuration
through the backend's existing configuration mechanism.

## Contracts and Ownership

Web API billing constructs one provider implementation at startup and uses it for all billing
requests and background synchronization in that deployment. Configuration is the sole source
of selection. When provider-backed billing is enabled, missing, unknown or unimplemented
provider selection fails validation. There is no automatic fallback to another provider.

Keep the application billing API independent of the provider. The backend supplies the
billing information and supported actions; the frontend renders them without choosing a
gateway or receiving credentials. Provider-specific payment authorization may still use
the selected provider's hosted page or supported client flow.

Stored external references must retain enough provider, account and environment provenance
to reject configuration mismatches. That provenance identifies existing financial records;
it is not an organization setting or another routing source. Selecting a different provider
must not reinterpret existing references or silently move subscriptions between gateways.

RFC 0126's Stripe payment and recovery rules still govern the Stripe implementation.
Razorpay needs its own reviewed lifecycle, retry, tax, invoice and supported-action mapping
before activation. No assumption of equivalent Customer Portal behavior is introduced here.
Existing local authentication and separate organization billing ownership remain unchanged.

## Alternatives Rejected

- Per-organization gateway selection conflicts with the deployment-level ownership decision.
- A provider parameter in checkout or portal requests would let a client influence routing.
- Automatic provider fallback could create unrelated customers or subscriptions after a failure.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | No runtime config field, public request or generated client changes in this documentation step. Provider support will require a coordinated backend/schema/API implementation. |
| Failure and recovery | Invalid enabled-provider configuration must fail validation. Provider failures stay with the configured implementation and its recovery rules. |
| Security and privacy | Credentials remain backend-only. The browser cannot select a gateway, merchant account or external customer. |
| Data and migration | Configuration changes alone cannot migrate billing history. Existing provider-bound records require an explicit reviewed transition before a gateway/account change. |
| Concurrency and resources | One provider implementation serves a deployment. Per-organization billing isolation and durable operation ownership remain. |
| Operations and observability | Deployment operators own provider selection and credentials; billing owners verify the selected provider's capabilities before activation. |

## Rollout and Rollback

Record this boundary before implementing provider adapters or revising payment persistence.
Implement and validate the selected adapter and its configuration together. Keep paid actions
disabled until that provider's integration prerequisites pass. Razorpay remains unavailable
until its own contract and implementation are reviewed.

Rollback disables new paid actions while preserving history and the selected provider's
reconciliation rules. It does not switch gateways or cancel external subscriptions. A gateway
or merchant-account change with existing financial data needs an explicit migration decision.

## Verification

- Verify the Web API Viper configuration and existing backend provider-selection pattern.
- Run `python3 bin/validate-rfc-layout` and check this document for whitespace errors.
- Independent review confirms deployment-wide selection, separate organization subscriptions,
  no client override, backend-only credentials and no claims of implemented provider support.
- Config, API, adapter and migration behavior checks belong to implementation. No tests or
  database actions are run while the owner's test pause remains active.

## Review and Approval

- Challenger: Codex /root/proto_contract_challenge and Claude Opus 5.5, independent read-only reviews
- Outcome: Approved
- Resolved findings: No Critical or Major findings. Both reviewers approved the deployment-selection boundary only. The follow-ups below belong to the later configuration, persistence and API work.
- Open questions: None
- Approval reference: Both reviewers verified SHA-256 `a4cf4000556bb1d724bb8336a5d6868b189f5af6f41590fed9c2134566e5dc48`. Claude review: Orca task `task_bf581e0646d9`, dispatch `ctx_c15844aa6c2a`. This update records approval metadata only; the reviewed decision is unchanged.

Implementation follow-ups outside this approval:

- Define one billing enablement rule and explicit provider validation. Do not copy the emailer's silent provider fallback.
- Review provider, merchant-account and environment provenance in persistence before applying payment migrations.
- A stored-reference mismatch should disable paid actions and alert without blocking authentication.
- Register only the selected provider's webhook and review common API statuses/actions independently of Stripe-specific flows.

No adapter, concrete config/schema/API change, Razorpay activation or runtime behavior is
approved by this review. Tests and database actions remain paused by the owner.
