# RFC 0127: Billing Proto Contract Alignment

- Status: Accepted
- Owner: Access Management and Web API billing
- Approved by: Independent design challenger /root/proto_contract_challenge (2026-12-20)
- Date: 2026-12-20
- Supersedes: RFC 0126 filtering, organization contact/type fields, public plan pricing additions, and the add-on read contract only

## Context

The owner reviewed the ungenerated proto proposal from RFC 0126 and requested the existing
`Criteria` filtering convention, reuse of existing pricing fields, and removal of duplicated
organization fields. The owner also confirmed add-ons for both Launch/pay-as-you-go and paid
subscriptions, with usage charging deferred.

`GetAllProjectRequest` and `GetOrganizationUsagesRequest` already use `Paginate` and
`repeated Criteria criterias`. `BillingPlan` already owns monthly/yearly prices and currency;
`BillingSubscription` already contains its plan. `Organization.contact` stores the email and
`Organization.size` stores the UI type (`agency`, `in-house`, `enterprise`). No add-on contract
exists. The revised definitions remain unpublished, against internal-bridge commit
`9a1143979764c8f656afcc8bf3f5c637891219fa`.

## Decision

1. Use `criterias` for new list and usage-summary filters. Do not expose a second filtering
   mechanism through `query`, `status`, date fields, or project-ID arrays.
2. Keep `Organization.size` and `contact` as the existing authoritative fields. Add only the
   missing contact name and phone. Do not add `type` or a second email in a contact object.
3. Reuse `BillingPlan.priceMonthly`, `priceYearly`, `currency`, and `quotas`. Remove proposed
   `purchaseMode`, `prices`, `isCurrent`, `priceKind`, and `PlanPrice`. The current plan is the
   subscription's `billingPlanId`; do not add another current-plan flag.
4. Keep subscription lifecycle fields that carry distinct Stripe facts. Remove `renewsAt`:
   its display value is `currentPeriodEnd` only when the subscription renews under RFC 0126's
   provider-status and cancellation rules. Remove `UpcomingInvoice.taxCalculated`; derive it
   from `taxStatus == CALCULATED`. Keep `unmeasuredMeasures` only on the usage summary.
5. Define a read-only add-on catalog and the add-ons attached to a subscription. Both Launch
   and paid organizations can read the same catalog. No additional subscription/price-kind
   discriminator or eligibility copy is required.
6. This amendment does not activate add-on purchases, Stripe subscription items, or usage
   charging. RFC 0126's one-product Checkout/Portal contract stays in force. A later accepted
   activation decision must resolve Stripe's multi-product Portal limitations before attaching
   add-ons. Until then, subscription add-ons are empty and the UI offers no purchase action.

## Contracts and Ownership

Access Management owns organization values and tenant-safe filtering. Web API billing owns
catalog and subscription projections. Stripe remains the authority for charged amounts and
payment/subscription changes. All unchanged parts of RFC 0126 remain in effect, including
permissions, idempotency, webhooks, tax, error envelopes, and tenant isolation.

### Organization fields

Existing fields and field numbers are preserved. The unpublished contact object is replaced
with fields matching the existing flat organization request style:

| Message | New fields |
| --- | --- |
| `Organization` | `string contactName = 7; string contactPhone = 8;` |
| `CreateOrganizationRequest` | `string idempotencyKey = 5; optional string organizationContactName = 6; optional string organizationContactPhone = 7;` |
| `UpdateOrganizationRequest` | `optional string organizationSize = 5; optional string organizationContactName = 6; optional string organizationContactPhone = 7;` |
| `OrganizationSummary` | Rename unpublished `type = 3` to `size = 3`. |

`organizationContact` remains the email input and `Organization.contact` remains its output.
Absent update fields remain unchanged. A provided contact name is trimmed and must contain
1..120 characters. A provided phone allows 0..32 characters using digits, spaces and
`+ - ( )`; an empty phone clears it. Existing email validation applies to
`organizationContact`. Missing names on legacy organizations remain empty. Contact changes
are audited as `contact`, `contactName`, or `contactPhone`, with values redacted and no PII
in summaries or target labels. Actor display restrictions are unchanged.

### Filtering

```proto
message ListOrganizationsRequest {
  Paginate paginate = 1;
  repeated Criteria criterias = 2;
}
message ListInvoicesRequest {
  Paginate paginate = 1;
  repeated Criteria criterias = 2;
}
message GetOrganizationUsageSummaryRequest {
  repeated Criteria criterias = 1;
}
```

| Request | Supported criteria |
| --- | --- |
| `ListOrganizations` | `name` with `contains` |
| `ListInvoices` | `number` or `planName` with `contains`; `status` with `=`; `issuedAt` with `>=` and `<` |
| `GetOrganizationUsageSummary` | `projectId` with `=`; `usageType` or `unit` with `=`; `occurredAt` with `>=` and `<` |
| `GetAllAddons` | `name` with `contains`; `slug` with `=` |

All criteria are combined with AND. At most one of each `(key, logic)` pair is accepted;
duplicate equality/contains criteria are invalid. Empty equality logic is interpreted as `=`
before detecting duplicates, consistent with existing usage filters. Null criteria, blank
values, unsupported keys/operators, and invalid status values return `INVALID_ARGUMENT`.
Text contains is case-insensitive and literal, with SQL wildcard characters escaped. Project
IDs are positive decimal IDs and must belong to the selected organization. A missing project
filter means all projects in that organization. No organization-ID filter is accepted.

Date values are RFC3339 timestamps interpreted in UTC, with inclusive lower and exclusive
upper bounds. Usage summary requires both date bounds, an increasing range, and at most
366 days. Invoice dates are optional; if both exist they must form an increasing range.
Pagination defaults, maximum sizes, sort order, and error conventions from RFC 0126 remain.
The summary is still an aggregate result without pagination. Existing raw-usage RPCs do not
change. The audit list already uses criteria and keeps its approved contract.

### Plan pricing and subscription display

There is one catalog price representation: the existing integer monthly/yearly amounts and
currency, in Stripe's smallest currency unit. They represent published list prices, not an
organization's negotiated invoice amount. Stripe invoices/preview remain authoritative for
what an organization pays. The existing fixed catalog presentation identifies Launch as
free and Enterprise as custom; a zero catalog amount alone must never imply a free plan.
No yearly purchase is offered until a verified Stripe yearly price exists.

The public purchase-mode field is removed. The billing service still validates the approved
self-serve plan and verified interval against its internal Stripe mapping. Scale is initially
self-serve; Grow and Enterprise keep their existing sales actions. Unknown catalog plans must
not be assumed purchasable. The client cannot authorize checkout using displayed prices or
the subscription's current plan. Catalog visibility stays as defined in RFC 0126; its
internal sales/checkout eligibility is not duplicated in a public proto classification.

`BillingPlanQuota.allowanceKind` remains because CUSTOM and STARTER cannot be represented
by a numeric limit. `BillingSubscription.providerStatus` remains because the legacy `status`
is a local record state. These fields represent distinct facts, not aliases.

### Add-ons

The catalog follows the existing `BillingPlan` naming and price conventions and reuses
`BillingPlanQuota`. A subscription entry references its add-on once and stores its quantity
and selected interval. There is no duplicated `addonId`, price, or plan restriction.

```proto
message BillingAddon {
  uint64 id = 1 [ jstype = JS_STRING ];
  string name = 2;
  string slug = 3;
  string description = 4;
  bool isActive = 5;
  int32 sortOrder = 6;
  int64 priceMonthly = 7;
  int64 priceYearly = 8;
  string currency = 9;
  repeated BillingPlanQuota quotas = 10;
}
message BillingSubscriptionAddon {
  uint64 id = 1 [ jstype = JS_STRING ];
  BillingAddon addon = 2;
  int64 quantity = 3;
  string billingInterval = 4;
}
message GetAllAddonsRequest {
  Paginate paginate = 1;
  repeated Criteria criterias = 2;
}
message GetAllAddonsResponse {
  int32 code = 1;
  bool success = 2;
  repeated BillingAddon data = 3;
  Error error = 4;
  Paginated paginated = 5;
}
// BillingSubscription: repeated BillingSubscriptionAddon addons = 15;
// BillingService: rpc GetAllAddons(GetAllAddonsRequest) returns (GetAllAddonsResponse);
```

`GetAllAddons` requires organization context, a user actor, and
`organization.billing.read`, like `GetAllPlans`. It returns active catalog entries in
`sortOrder ASC, id ASC` order, equally for Launch/pay-as-you-go and paid plans. No actual
add-ons or prices are invented or seeded by this change. Until an operator defines verified
catalog offerings, the catalog is empty. An empty catalog is a successful paginated result.
Offering prices follow the same monthly/yearly convention as plans; this does not define
per-usage rates, credits, or a usage charge. Each enabled attachment has quantity >= 1 and
interval `monthly` or `yearly`, sourced from Stripe once activation is designed. Do not
manufacture attachments from quotas. There are no add-on mutation RPCs in this phase.

## Alternatives Rejected

- Retaining query/date filters alongside criteria creates conflicting inputs and two validators.
- Keeping a second plan price array or a current-plan flag duplicates existing plan and
  subscription facts. New organization type/email aliases have the same problem.
- Treating add-ons as plans confuses an optional purchase with the organization's base plan.
- Enabling add-on purchases now would bypass unresolved Stripe multi-product behavior and
  expand a proto review into payment implementation. Eligibility is defined now; activation
  and metered pricing remain separate work.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Published field numbers and RPC signatures stay intact. Only ungenerated, unpublished RFC 0126 additions are reshaped. If any consumer has used that proposal, publication must stop and compatibility be reassessed. |
| Failure and recovery | Unsupported criteria and invalid ranges fail explicitly. Empty catalogs/attachments are valid. Unknown tax stays absent and never becomes a fabricated zero. |
| Security and privacy | Criteria cannot change tenant context; contact values remain redacted. Add-on reads use billing permission and cannot cause a purchase. |
| Data and migration | The contact schema remains RFC 0126's email/name/phone columns. No database change occurs in this proto pass. Catalog persistence and Stripe item projection must be designed before add-on activation. |
| Concurrency and resources | No new writer, background task, or provider call. Usage windows retain the 366-day bound and list endpoints remain paginated. |
| Operations and observability | Checkout eligibility remains a server decision. No add-on purchase button or mutation path may be enabled by catalog availability alone. Existing Stripe logging/metrics rules remain. |

## Rollout and Rollback

Review these source definitions before generating or publishing SDKs. Backend, database,
policy, and UI integration are separate subsequent work under the accepted contracts.
Deploy readers and their permissions before enabling UI calls. Keep add-on activation off
until its separate decision resolves Stripe item ownership and Portal behavior. Roll back
this unpublished proposal by reverting only its three source-file changes; no runtime data
or provider state is affected. Web API billing owns the activation gate.

## Verification

- Existing fields, services, RPC inputs/outputs, and reserved ranges match the pinned
  internal-bridge descriptor. Only explicit deprecation annotations may differ.
- New list filters use `Criteria`, there is one organization contact email and size field,
  and plan prices are not duplicated in a second structure.
- Add-on catalog and subscription attachment shapes are distinct and reusable for both
  Launch and paid organizations, with no charging/mutation API.
- Run `protoc -I protos/artifacts --include_imports --descriptor_set_out=/tmp/rapida-billing-revised.pb protos/artifacts/*.proto`.
- Run `git -C protos/artifacts diff --check` and `python3 bin/validate-rfc-layout`.
- Compare compiled descriptors to the pinned baseline; do not generate clients. No tests
  run during this contract review, per the owner's instruction. Implementation later needs
  success, invalid-criteria, tenant isolation, empty-catalog, and compatibility coverage.

## Review and Approval

- Challenger: /root/proto_contract_challenge, independent read-only design review
- Outcome: Approved
- Resolved findings: No blocking findings. Reviewed published-field compatibility, tenant-safe criteria, existing catalog presentation, and the separate add-on activation gate.
- Open questions: None
- Approval reference: Challenger approved candidate SHA-256 `c722c6c83c4a87fd0f32503fd1aec311a74b8c557108f551c91d111362c16b51` against internal-bridge baseline `9a1143979764c8f656afcc8bf3f5c637891219fa`. Approval covers the design only; backend implementation and tests were not performed.
