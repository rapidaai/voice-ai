# RFC 0132: Payment Provider Contracts

- Status: Accepted
- Owner: Web API billing
- Approved by: Independent reviewer Codex (2026-12-20)
- Date: 2026-12-20
- Supersedes: RFC 0126 provider-specific proto and persistence names, subscription state vocabulary and enablement key only

## Context

[RFC 0131](0131-deployment-payment-provider-selection.md) accepted one backend-selected
gateway for a deployment, with separate subscriptions per organization. The owner now
requests the proto and migration changes. The proposed billing contracts and migrations
have not been published or applied. This decision defines their shared representation;
it does not implement or activate Stripe or Razorpay.

## Decision

Keep public billing requests independent of the gateway. Store external identifiers under
one immutable deployment binding. Preserve existing operation ownership, replay records,
Launch bootstrap values, organization contracts and informational usage from RFCs 0126-0130.
Rename the unapplied migration 000021 to `add_billing_provider_state`; retain its sequence.

### Deployment binding

`billing_provider_bindings` has one possible row: `id = 1`, `provider` (`stripe` or
`razorpay`), `provider_account_id`, `environment`, `livemode` and UTC `created_date`.
The account identifies the merchant, environment identifies the Rapida deployment
environment, and livemode distinguishes real payments from test payments. These are
provenance, not another source of routing. No credentials are stored here.

Activation verifies the account and mode against the selected provider and inserts the
binding before storing external references. The environment comes from backend config.
Concurrent activation inserts must compare the existing row after a uniqueness conflict.
A statement trigger rejects UPDATE, DELETE and TRUNCATE. No binding is seeded by migration.

The only enablement key is `billing.enabled`; `billing.provider` chooses the adapter.
The future configuration implementation rejects the old `billing.stripe.enabled` key and
conflicting per-provider enablement. Invalid enabled configuration fails validation.
A valid configuration that differs from stored provenance disables paid actions, webhook
mutation and synchronization, and alerts the operator without blocking authentication.
Only the selected provider's webhook is registered. Disabling new paid actions retains
reconciliation for the matching binding under RFC 0126's recovery rules.

### Persistence

- Plans retain optional `provider_product_id`, with nullable `provider_binding_id`;
  both are present or both absent. This preserves Stripe Enterprise entitlement mapping
  through the product even when a negotiated price has no catalog row. Razorpay mappings
  can omit a product. Do not duplicate the product on price rows.
- Accounts, operations and webhook events have required `provider_binding_id` foreign
  keys, defaulting to the singleton ID. Their customer, object and event references use
  `provider_*` names. The account binding is immutable, including before customer creation.
- Price mappings have nullable `provider_binding_id` paired with `provider_price_id`.
  This reference is a Stripe price or Razorpay plan. A sales-only display price has neither.
  Remove account/price `livemode` columns because the binding owns mode.
- Subscriptions have nullable `provider_binding_id`, `provider_subscription_id` and
  `provider_price_id`, plus NOT NULL `subscription_state` defaulting to UNLINKED.
  Local Launch rows need no binding.
  A binding is required for any external subscription facts or sync timestamp, and once
  assigned cannot be cleared. Terminal states retain it after clearing active references.
- Effects inherit provenance through their immutable operation; invoices inherit it through
  their organization account. Effects use `provider_object_id`; invoices use
  `provider_invoice_id` and `provider_subscription_id`. No repeated provider discriminator
  is added to these child records.

Existing unique external-ID constraints remain sufficient because the database has one
immutable namespace. All binding foreign keys use ON DELETE RESTRICT. Required IDs remain
nonempty. An unbound subscription is UNLINKED with no price, cancellation, pending change
or sync facts. Nonterminal linked states require a subscription reference; terminal states
clear the active subscription and price references. Existing pending-change checks remain.

The common subscription state mapping is:

| Shared state | Stripe state | Razorpay state |
| --- | --- | --- |
| UNLINKED | No active provider subscription | No active provider subscription |
| PENDING | incomplete | created, authenticated |
| ACTIVE | active | active |
| TRIALING | trialing | N/A |
| PAST_DUE | past_due | pending |
| SUSPENDED | unpaid | halted |
| PAUSED | paused | paused |
| CANCELED | canceled | cancelled |
| EXPIRED | incomplete_expired | expired |
| COMPLETED | N/A | completed |
| UNKNOWN | Unrecognized state | Unrecognized state |

CANCELED, EXPIRED and COMPLETED are terminal. UNKNOWN retains the reference, blocks new
checkout, does not grant paid entitlements and requires operator attention. No raw provider
state column duplicates this projection. Stripe's existing entitlement rules otherwise
remain unchanged. The Razorpay mapping establishes vocabulary only; its full lifecycle,
finite subscription duration and mandate restrictions require review before activation.

### Public API

- Rename unpublished `BillingSubscription.providerStatus` field 11 to `subscriptionState`,
  using the shared states above. Local record `status` field 4 retains its existing meaning.
- Replace the unpublished portal RPC and its messages with `CreateBillingManagementSession`.
  Request field 1 becomes `action`; UUID `idempotencyKey` remains field 2. Response `url`
  remains field 3. Actions are MANAGE_BILLING, PAYMENT_METHOD_UPDATE, SUBSCRIPTION_UPDATE,
  SUBSCRIPTION_CANCEL and BILLING_DETAILS_UPDATE. Each opens a supported hosted flow.
- Add `BillingOverview.supportedActions` field 15. Its values are CHECKOUT and the management
  actions above, filtered for the selected organization, current subscription, permissions,
  configuration and verified provider capabilities. It is not a provider selector.
  Unknown actions return INVALID_ARGUMENT. Known but unavailable actions return HTTP 412,
  code 12617 BILLING_ACTION_UNAVAILABLE on new-operation admission, before creating an
  operation or provider effect. Existing-key replay does not recheck current capabilities.
  The backend rechecks eligibility on submission; the list is not an authorization token.
- Retain card summary fields 1-4. Add `PaymentMethodSummary.type` field 5
  (CARD, UPI, BANK_ACCOUNT, OTHER) and `displayLabel` field 6 for a masked non-card label.
  CARD uses its existing fields and an empty displayLabel; non-card methods leave card
  fields empty. Never return full account numbers, mandate credentials or payment secrets.
- Add UNSUPPORTED to `upcomingInvoiceState`, distinct from a transient UNAVAILABLE result.
  Money uses currency minor units. Tax absent from the provider remains absent, with
  UNAVAILABLE; the invoice schema permits that tax state only with NULL tax.
  CALCULATED still requires a tax amount, including calculated zero.
- Add EXPIRED as an issued invoice status. Keep OPEN for partially paid invoices with
  the provider's amountPaid and amountRemaining. Payment failure remains an OPEN invoice
  projection. Provider mappings must quarantine unrecognized invoice states instead of
  inventing amounts or silently treating them as paid. Links may be absent if unsupported.

No provider name, merchant reference or payment credentials are added to requests.
Retain Criteria filtering, response envelopes, field numbers, published usage contracts and
`authentication.BillingPlan.stripeUrl`. The removed billing-plan stripeUrl remains reserved.
No deprecated aliases are introduced for unpublished messages.

### Operations and unsupported provider behavior

Rename operation kind `portal` to `management` and effect `portal_session` to
`management_session`. Existing reservations, request hashes, durable attempt records and
terminal replay guards remain. Verify authorization and configuration/provenance first,
then look up the organization-scoped key and enforce the original request hash. Existing
keys retain their stored replay outcome or original recovery path even if that action is
no longer advertised. Only a new key undergoes current capability and eligibility checks
before admission. A provenance mismatch prevents replaying hosted actions or running
effects against a different gateway; it leaves the stored operation intact for recovery
after the operator restores matching configuration.

An adapter must support a safe hosted session and reviewed recovery before advertising an
action. A provider without an equivalent customer portal simply omits those actions; do
not synthesize a native subscription mutation behind this session RPC. A checkout expiry
is returned only when known. Durable `result_expires_at` is the safe replay deadline and
must not exceed a known hosted expiry. Its calculation must be reviewed per adapter.
Stripe's idempotency retention and recovery timings apply only to Stripe. Razorpay is not
activated by these names and needs its own retry, tax, invoice and hosted-flow contract.
Add-on activation and metered charging remain deferred.

## Contracts and Ownership

Web API billing owns the common API projection, permission checks, organization isolation
and durable operations. The selected adapter owns verified external mappings and hosted
flows. Deployment operators own configuration and verified activation. SQL owns uniqueness,
immutable provenance and rollback guards. Frontend consumers render backend-supported
actions without gateway logic. This scope changes source contracts and unapplied SQL only;
generated clients, runtime config/adapters, database execution and UI wiring are deferred.

## Alternatives Rejected

- Repeat provider, merchant and mode on every record: duplicates deployment provenance.
- Keep only configured provider: loses the ability to detect a changed merchant or environment.
- Put product identity only on price rows: breaks negotiated Enterprise price recognition.
- Assume all gateways offer Stripe Portal: promises actions that may be unsupported.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Renames affect unpublished billing additions only. Published usage and authentication projections remain unchanged. Generate SDKs and update future handlers together before release. |
| Failure and recovery | UNKNOWN states and provenance mismatches fail closed for paid changes. Authentication remains local. No generic retry guarantee is inferred for Razorpay. |
| Security and privacy | Client routing is impossible. Persist only masked summaries and verified references, with no secrets or raw webhook payloads. |
| Data and migration | The singleton deliberately prevents gateway or merchant switching. A later reviewed migration is required once bound. No real provider IDs are seeded. |
| Concurrency and resources | Unique singleton insertion, existing organization reservations and immutable effect records retain one owner. Foreign keys prevent external records before activation. |
| Operations and observability | Operators need alerts for binding mismatch, UNKNOWN states and quarantined invoices. Such runtime wiring is a later implementation prerequisite. |

## Rollout and Rollback

Revise unapplied 000021 and 000022 together; leave historical migrations and organization
000020 unchanged. Bootstrap must run before any provider binding exists. Keep Launch,
Scale, Grow and Enterprise prices, allowances, snapshot provenance and restoration rules.
The Grow display price keeps its provider reference and binding NULL.

Both rollback paths lock the binding table and refuse to proceed once any binding exists,
even if no customer has yet been created. Existing billing history and bootstrap drift
guards remain. Apply 000020, 000021, then 000022 only in a later authorized verification
step. If binding or billing activity exists, disable paid actions and retain the schema;
do not drop history or imply external subscriptions have been canceled.

## Verification

- `protoc -I protos/artifacts --include_imports --descriptor_set_out=/tmp/rapida-billing-provider.pb protos/artifacts/*.proto`
- Compare descriptors with `/tmp/rapida-billing-audit-summary.pb`; only the specified billing
  fields and management RPC may change. Organization and usage descriptors must match.
- Parse each 000020-000022 SQL file with pglast `parse_sql` and `parse_plpgsql`; this compiles
  grammar without opening a database. Inspect paired rollback names and bootstrap guards.
- Run `python3 bin/validate-rfc-layout`, scoped whitespace checks and independent source review.
- Tests, `just agent-finalize`, SDK generation and SQL execution remain paused at the owner's
  direction. Static checks do not establish runtime readiness. After the pause, verify binding
  mismatch, constraint failures, concurrent activation and forward/rollback behavior before release.

## Review and Approval

- Challenger: Codex /root/proto_contract_challenge
- Outcome: Approved
- Resolved findings: Product identity remains on plans for negotiated Enterprise prices. Capability checks apply only to new keys, preserving existing-key replay and recovery after a subscription changes.
- Open questions: None
- Approval reference: `/tmp/rapida-rfc-0132-codex-approval.md`, reviewed SHA-256 `8b101777800ea8ce82ce2fcf8cb4781676edc64bd1962ad454ede1a803b2879b`. Approval covers the source contract design, not runtime readiness or provider activation. This update records approval metadata only.
