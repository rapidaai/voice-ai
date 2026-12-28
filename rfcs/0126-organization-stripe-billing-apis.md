# RFC 0126: Organization and Stripe Billing APIs

- Status: Accepted
- Owner: Access Management (organization APIs) and Web API billing (billing APIs)
- Approved by: Codex, independent challenger, Orca review task `task_1593650e849c` (2026-12-20)
- Date: 2026-12-20
- Supersedes: RFC 0015 organization-present `CreateOrganization` rejection only; RFC 0075 exclusions of a billing controller and subscription mutation only

## Context

The uncommitted organization and billing screens use fixtures and local state. This RFC defines
the backend contracts they need and how Stripe fits in. Facts below were verified on HEAD
`eb7f7afd`. The owner's decisions are recorded under Decision; everything else in Decision and
Contracts is the proposed design, and launch values are guarded prerequisites under Rollout.

| # | Current fact | Source |
| --- | --- | --- |
| F1 | `billing_plans` (with `is_default`, at most one), `billing_plan_quotas`, and `billing_subscriptions` exist. `organization_id` is unique on subscriptions. `status` is the record status (`ACTIVE`/`ARCHIEVE`), not a Stripe lifecycle. `current_period_start` is `NOT NULL`; `billing_interval` is checked to `monthly`/`yearly`. There are no Stripe IDs; `stripe_url` is unused. | `api/web-api/migrations/000018_create_billing_tables.up.sql`, `api/web-api/internal/entity/billing.go` |
| F2 | Seed: `free` (default, 0), `pro` (9900/99000 `usd`), `enterprise` (0, all quotas `-1`). Every organization present at migration time got `free`. The down migration fails closed if seeded rows changed. | `000019_seed_billing_catalog.up.sql`, `.down.sql` |
| F3 | `GetSubscriptions` preloads plans with `is_active = true` and fails when an active subscription references an inactive plan. Authentication uses it (RFC 0075: local batch read, missing subscription allowed, no Stripe calls). No code enforces quotas. | `api/web-api/internal/service/billing/service.go`, `api/web-api/internal/service/user/authentication.go` |
| F4 | `BillingService` (`GetAllPlans`, `GetSubscription`, `UpdateSubscription(planSlug=1)`) is generated but not registered. `BillingPlanQuota` has `id`, `resourceType`, `quotaLimit` (`-1` = unlimited), `unit`. | `protos/billing-api*.pb.go`, `api/web-api/router/web.go` |
| F5 | Canonical `.proto` sources are the uninitialized `protos/artifacts` submodule (`internal-bridge`). `bin/artifacts-generate.sh` generates Go and Python. The UI uses the published `@rapidaai/react` 1.1.95. | `.gitmodules`, `ui/package.json` |
| F6 | gRPC `CreateOrganization` rejects a selected tenant. Organization insert and owner-role insert are separate, and no subscription is created. The REST handler (`NewOrganizationRPC`) is never routed. `UpdateOrganization` updates name, industry, and the `contact` string, and always writes `status = ACTIVE`. It cannot set `size`. Its response has no `data`. `UpdateBillingInformation` returns `nil, nil`. | `api/web-api/api/organization.go`, `internal/service/organization/service.go` |
| F7 | `organizations.size` stores the UI organization type (`agency`, `in-house`, `enterprise`). The contact dialog collects name, email, and optional phone, but only one `contact` column exists. | `ui/src/app/components/domain/forms/organization-fields.tsx`, `ui/src/app/pages/workspace/organizations/edit-contact.tsx` |
| F8 | `x-organization-id` selects the tenant for each request. The resolver accepts only active assignments (user, organization, role, role definition). The Authentication `Organization` has no type, industry, or contact. | `pkg/types/rapida_client_info.go`, RFC 0085, RFC 0092 |
| F9 | Policy: `CreateOrganization` is `authenticated` in `user` context; `GetOrganization` needs `organization.read`; `UpdateOrganization` needs `organization.update`; `UpdateBillingInformation` needs `organization.billing.manage`; `GetOrganizationUsages` needs `organization.billing.read`. HTTP routes may be `public`. | `pkg/authentication/policy/v1/web-api.yaml` |
| F10 | `billing_admin` holds `organization.read` and both billing permissions. `organization_admin` has neither billing permission. `organization_auditor` holds billing read and audit read. Custom roles can grant `organization.audit.read` without `organization.read`. | `000014_create_role_catalog.up.sql` |
| F11 | `GetOrganizationUsages` returns raw rows with criteria and pagination. `pageSize = 0` is unbounded, values above 100 are clamped, and errors are gRPC `InvalidArgument`/`PermissionDenied`/`Internal`. Only six nanosecond processing durations exist; nothing measures connected minutes. | `api/web-api/api/product_usage.go`, `pkg/models/gorm/paginated.go`, `pkg/types/product_usage.go` |
| F12 | Organization audit UI is a fixture. `AuditLoggingService` covers project invocation logs. Actor columns hold only the latest writer. | `ui/src/app/components/domain/organization-audit-log.tsx` |
| F13 | UI catalog (published pricing page), monthly only: Launch $0; Scale USD 500 per month; Grow USD 2000 per month; Enterprise Custom. Grow and Enterprise route to sales. Launch: 1 assistant, 3 endpoints, 1 project, 10-day log retention, `Starter` audio minutes and concurrent sessions. The billing screens edit card and tax details in local dialogs. | `ui/src/app/pages/workspace/billing-payments/billing.ts`, `payment-dialogs.tsx` |
| F14 | Stripe: the Customer Portal can switch plans, cancel (immediately or at period end), update payment methods, billing details and tax IDs; it cannot update multi-product or usage-based subscriptions, offers at most ten products per configuration, and schedules end-of-period downgrades as subscription schedules. Proration and downgrade timing are portal settings, and switching plans is off by default. Portal sessions expire 5 minutes after creation if unused. Checkout does not stop a second subscription by itself; Stripe recommends checking existing subscriptions first. Stripe Tax collects only where a registration exists. | https://docs.stripe.com/customer-management, https://docs.stripe.com/customer-management/configure-portal, https://docs.stripe.com/payments/checkout/limit-subscriptions, https://docs.stripe.com/tax/checkout |

A durable decision is needed because this involves money movement, a new external trust boundary,
additive public contracts, new persistent state, a catalog migration, and narrow changes to two
accepted RFC restrictions.

## Decision

**Owner decisions (2026-12-20, recorded in Review and Approval).** These are settled and are not
reopened by this RFC:

- There are no existing customers or paid entitlements to preserve. Every current organization and
  every new organization starts on Launch; no `free`, `pro`, or `enterprise` grandfathering
  remains.
- Stripe handles upgrades, downgrades, and cancellation. Stripe calculates tax. Usage charges come
  later, in a separate RFC.
- Initial fixed-price subscriptions use Stripe Checkout for the first paid signup and the Stripe
  Customer Portal for everything after it.

**Design.**

1. **Ownership.** Stripe is authoritative for amounts, prices, invoices, proration, the timing of
   upgrades, downgrades and cancellations, payment recovery, and tax. Web API owns organization
   provisioning, the plan catalog and its Stripe product and price mapping, local entitlements,
   audit events, and a read projection of the Stripe facts the UI shows. The projection never
   calculates a charge and is not a payment ledger; its per-currency invoice aggregates (section
   C) only add up amounts Stripe issued. Authentication stays exactly as RFC 0075
   defines it.
2. **One account per organization.** At most one Stripe customer and one bound subscription per
   organization, independent of users and projects. The customer is created lazily, on the first
   checkout or portal request. The browser never supplies a customer ID, price ID, amount,
   currency, or redirect URL.
3. **Hosted pages only.** Rapida creates authenticated, tenant-scoped Checkout and Customer Portal
   sessions and synchronizes the result from signed webhooks. There is no native plan-change,
   preview, schedule, cancel, or resume API, and no card or tax-ID entry in Rapida.
4. **Launch bootstrap.** A one-time, reversible migration makes Launch the default plan and moves
   every local subscription to it. It never runs again: after billing goes live, synchronization
   keeps each customer's purchased plan, and only new organizations start on Launch.
5. **Safety.** Each hosted-session request is one durable operation with one durable row per
   Stripe call (section E). A confirmed Stripe resource is kept even if a later call fails; an
   RPC reports success only at its completion boundary; a database constraint reserves the
   organization while a customer or checkout session may be in flight.
6. **Audit.** Business events are written in the same transaction as the change they describe.
   Private contact values are never stored in events.
7. **Usage.** Existing project usage is shown; nothing is charged for it and no meter is invented.

## Contracts and Ownership

All protobuf changes go to the `internal-bridge` sources and are then regenerated. Existing field
numbers are kept, and every new field number listed below is free in the generated messages.

### A. Conventions for new RPCs

These rules apply only to the RPCs this RFC adds. `GetOrganizationUsages` and the existing
`ProductUsageService` error model are unchanged.

- **Envelope.** New RPCs use the existing `code`, `success`, `data`, `error`, and `paginated`
  fields. Route-policy failures stay gRPC `Unauthenticated` or `PermissionDenied`. Domain errors
  use the codes in section F. `humanMessage` never contains Stripe text or another tenant's data.
- **Money.** `message Money { int64 amountMinor = 1; string currency = 2; }`. `currency` is
  lowercase ISO 4217. `amountMinor` is in Stripe's smallest currency unit, so zero-decimal
  currencies are not scaled. Totals are returned per currency and never added together.
- **Time.** `Timestamp` in UTC. Ranges are `[start, end)`.
- **Pagination.** `page = 0` means 1. `pageSize = 0` means 10 (proto3 cannot tell an omitted
  value from zero). `pageSize` above 100 returns `INVALID_ARGUMENT`. A page past the end returns
  empty `data` with the correct `totalItem`. The order is deterministic, ending in `id DESC`;
  `ListOrganizations` is the exception and uses ascending ID, the canonical membership order.
  Offset pages are not snapshot-stable while rows are being inserted concurrently.
- **Tenant.** Organization-scoped RPCs use `context: organization` and act on
  `principal.Tenant().OrganizationID`. To act on an organization other than the selected one, the
  UI sends that organization in `x-organization-id` and omits `x-project-id` on that single
  request. The existing resolver decides membership and authority. Controllers never authorize IDs
  from the request body.
- **Idempotency.** Both session-creating billing RPCs require `idempotencyKey` (a UUID), scoped
  to `(organization_id, kind)` and stored with a SHA-256 hash of the request. Replay rules are in
  section E; the same key with a different request returns `IDEMPOTENCY_KEY_REUSED`. This RFC
  defines no deletion of operation rows.

### B. `web_api.OrganizationService`

| RPC | Policy | Contract |
| --- | --- | --- |
| `CreateOrganization` | Unchanged (`authenticated`, `user`) | Works with any selected tenant. Atomic provisioning. |
| `ListOrganizations` (new) | `authenticated`, `user` | The caller's active memberships. |
| `GetOrganization` | Unchanged (`organization.read`) | Adds `contactPerson` and `type`. |
| `UpdateOrganization` | Unchanged (`organization.update`) | Adds type and contact person. The acknowledgement response shape is unchanged. |
| `ListOrganizationAuditEvents` (new) | `permission`, `organization`, `organization.audit.read` | Organization business events. |
| `UpdateBillingInformation` | Unchanged | Deprecated. Returns gRPC `Unimplemented`. No caller exists in `ui/src`. |

```proto
message OrganizationContactPerson {
  string name = 1;            // 1..120 characters, trimmed
  string email = 2;           // 3..200 characters, exactly one '@', trimmed
  optional string phone = 3;  // 0..32 characters: digits, spaces and + - ( )
}
// Organization (common.proto), fields 1-6 unchanged:
//   OrganizationContactPerson contactPerson = 7;  // only in GetOrganization and CreateOrganization data
//   string type = 8;                              // same value as size
// CreateOrganizationRequest, fields 1-4 unchanged:
//   string idempotencyKey = 5;                    // optional for the whole compatibility window
//   OrganizationContactPerson contactPerson = 6;  // optional
// UpdateOrganizationRequest, fields 1-4 unchanged:
//   optional string organizationSize = 5;         // organization type
//   OrganizationContactPerson contactPerson = 6;  // replaces name, email and phone together
message ListOrganizationsRequest { Paginate paginate = 1; string query = 2; }
message OrganizationSummary { uint64 id = 1; string name = 2; string type = 3; string industry = 4; google.protobuf.Timestamp createdDate = 5; }
message ListOrganizationsResponse { int32 code = 1; bool success = 2; repeated OrganizationSummary data = 3; Error error = 4; Paginated paginated = 5; }
message ListOrganizationAuditEventsRequest {
  Paginate paginate = 1;
  repeated Criteria criterias = 2;  // category(=), outcome(=), actorId(=), occurredAt(>=, <); other keys: INVALID_ARGUMENT
}
message OrganizationAuditEvent {
  uint64 id = 1; google.protobuf.Timestamp occurredAt = 2;
  string actorType = 3;   // user | system | service
  uint64 actorId = 4;     // stable identity; 0 for system
  string actorName = 5;   // see the actor display rule
  string actorEmail = 6;  // see the actor display rule
  string action = 7;      // for example organization.updated or billing.subscription.changed
  string category = 8;    // ORGANIZATION | ACCESS | PROJECT | BILLING
  string outcome = 9;     // SUCCEEDED | FAILED; DENIED is reserved and not emitted
  string targetType = 10; string targetId = 11; string targetLabel = 12;
  string summary = 13;    // written by the server; never contains contact values
  repeated AuditFieldChange changes = 14;
}
message AuditFieldChange { string field = 1; string before = 2; string after = 3; bool redacted = 4; }
message ListOrganizationAuditEventsResponse { int32 code = 1; bool success = 2; repeated OrganizationAuditEvent data = 3; Error error = 4; Paginated paginated = 5; }
```

Rules:

- **CreateOrganization.** Validation: name 1 to 200 characters after trimming; type empty or one
  of `agency`, `in-house`, `enterprise`; industry up to 200 characters. With `idempotencyKey`,
  uniqueness is on `(created_actor_id, creation_idempotency_key)` and a replay returns the
  organization already created. Without a key the request is accepted for the whole compatibility
  window, which lasts until a later RFC sets a minimum client version; a retried request may then
  create a second organization. Optional per-user limits (`organization.maxOwned`,
  `organization.creationsPerDay`) come from configuration; unset means not enforced, as today.
  When set, `ORGANIZATION_LIMIT_REACHED` or `RATE_LIMITED` is returned before anything is
  written. Limits never depend on a subscription. The new organization's subscription is the
  default plan (Launch), unlinked. The unrouted REST handler is removed.
- **ListOrganizations** returns the organizations in the caller's canonical Authentication
  membership graph, in ascending ID order (RFC 0092), excluding pending invitations and archived
  memberships. `query` is a case-insensitive substring match on the name. It never returns
  contact, billing, or member data.
- **GetOrganization** returns `contactPerson` built from `contact` (the email) plus the new
  `contact_name` and `contact_phone` columns. `contact` is still returned. Unknown legacy `size`
  values are returned unchanged.
- **UpdateOrganization.** Absent fields stay unchanged. Conflicting `organizationContact` and
  `contactPerson.email` values return `INVALID_ARGUMENT`. The service still requires
  `organizationId` to equal the tenant. The update no longer writes `status`, so it cannot bring
  back an archived organization.
- **Audit privacy.** Changes to `contactPerson.*` or `contact` are recorded with only the field
  name and `redacted = true`. Contact values are never stored in events, and `summary` and
  `targetLabel` never include them, so a reader with audit access but no profile access learns
  nothing private. Non-contact profile fields (name, type, industry) are recorded in full.
- **Actor display.** `actorId` and `actorType` are always returned. `actorName` and `actorEmail`
  are filled only when the caller also holds `organization.members.read` and the actor is
  currently an active member of the audited organization. Otherwise they are empty and the UI
  shows "Former member" or "Member #<id>", even when a removed actor still has a global account.
- **Audit list** is sorted by `occurred_at DESC, id DESC`; the range may span at most 366 days.
- **Audit capture (phase 1)** records organization creation, profile and contact changes; member
  invites, removals, and role changes; project creation and archiving; checkout started and
  portal opened (user actor); subscription linked, plan changed, change or cancellation scheduled
  or cleared, subscription ended, and payment failed (system actor, from synchronization).
  Denied requests are not recorded, so unauthorized callers cannot generate writes.


### C. `billing_api.BillingService`

All billing RPCs use `organization` context and the user actor. Read RPCs require
`organization.billing.read`: `GetAllPlans`, `GetSubscription`, `GetBillingOverview`, and
`ListInvoices`. Session RPCs require `organization.billing.manage`: `CreateCheckoutSession` and
`CreateBillingPortalSession`.

**`UpdateSubscription`** keeps its generated wire shape (`planSlug = 1`) unchanged, and no field is
added. When `BillingService` is registered, it returns gRPC `Unimplemented` with a message naming
the billing portal, and makes no change. Its route entry requires `organization.billing.manage`.
The replacement is `CreateBillingPortalSession`. No SDK method is removed.

```proto
// BillingPlanQuota, fields 1-4 unchanged:
//   string allowanceKind = 5;     // LIMITED | UNLIMITED | CUSTOM | STARTER
// BillingPlan, fields 1-12 unchanged (stripeUrl=11 deprecated, always empty):
//   string purchaseMode = 13;     // SELF_SERVE | SALES | NONE
//   repeated PlanPrice prices = 14;
//   bool isCurrent = 15;
//   string priceKind = 16;        // FREE | FIXED | CUSTOM
message PlanPrice { string billingInterval = 1; Money amount = 2; bool purchasable = 3; } // monthly | yearly
// BillingSubscription, fields 1-10 unchanged:
//   string providerStatus = 11;   // UNLINKED|INCOMPLETE|ACTIVE|TRIALING|PAST_DUE|UNPAID|CANCELED|INCOMPLETE_EXPIRED|PAUSED
//   bool cancelAtPeriodEnd = 12;
//   google.protobuf.Timestamp renewsAt = 13;
//   PendingPlanChange pendingChange = 14;  // read-only projection of Stripe state
message PendingPlanChange { string kind = 1; string planSlug = 2; google.protobuf.Timestamp effectiveAt = 3; } // CANCEL | SCHEDULED_CHANGE | PAYMENT_PENDING

message GetBillingOverviewRequest {}
message GetBillingOverviewResponse { int32 code = 1; bool success = 2; BillingOverview data = 3; Error error = 4; }
message BillingOverview {
  BillingSubscription subscription = 1;
  string paymentState = 2;                 // NONE | OK | REQUIRES_ACTION | PAST_DUE
  string actionUrl = 3;                    // Stripe hosted invoice URL for REQUIRES_ACTION or PAST_DUE
  PaymentMethodSummary defaultPaymentMethod = 4;
  BillingDetails billingDetails = 5;
  UpcomingInvoice upcomingInvoice = 6;
  string upcomingInvoiceState = 7;         // AVAILABLE | NONE | UNAVAILABLE
  repeated Money paidThisYear = 8;
  repeated OutstandingTotal outstanding = 9;
  bool meteredChargesEnabled = 10;         // always false under this RFC
  google.protobuf.Timestamp syncedAt = 11;
  BillingOperationSummary pendingOperation = 12;  // an OPEN or NEEDS_OPERATOR operation
  google.protobuf.Timestamp usagePeriodStart = 13;
  google.protobuf.Timestamp usagePeriodEnd = 14;
  repeated string unmeasuredMeasures = 15; // finite list in section D
}
message PaymentMethodSummary { string brand = 1; string last4 = 2; int32 expMonth = 3; int32 expYear = 4; }
message BillingDetails { string email = 1; string name = 2; PostalAddress address = 3; repeated TaxIdSummary taxIds = 4; }
message PostalAddress { string line1 = 1; string line2 = 2; string city = 3; string state = 4; string postalCode = 5; string country = 6; }
message TaxIdSummary { string type = 1; string value = 2; string verification = 3; }
message UpcomingInvoice {
  Money subtotal = 1; Money tax = 2; bool taxCalculated = 3; Money total = 4;
  google.protobuf.Timestamp expectedAt = 5; repeated InvoiceLine lines = 6;
  string taxStatus = 7;                    // see the tax rule
}
message InvoiceLine { string description = 1; Money amount = 2; google.protobuf.Timestamp periodStart = 3; google.protobuf.Timestamp periodEnd = 4; bool proration = 5; }
message OutstandingTotal { Money amountRemaining = 1; uint32 invoiceCount = 2; uint32 paymentFailedCount = 3; }
message BillingOperationSummary { uint64 id = 1; string kind = 2; string state = 3; }

message ListInvoicesRequest {
  Paginate paginate = 1;
  string query = 2;                         // number prefix, plan-name substring, or status; case-insensitive
  string status = 3;                        // OPEN | PAID | PAYMENT_FAILED | VOID | UNCOLLECTIBLE
  google.protobuf.Timestamp issuedFrom = 4; google.protobuf.Timestamp issuedTo = 5;
}
message Invoice {
  string id = 1; string number = 2; string status = 3; string planName = 4;
  google.protobuf.Timestamp periodStart = 5; google.protobuf.Timestamp periodEnd = 6;
  google.protobuf.Timestamp issuedAt = 7; google.protobuf.Timestamp dueAt = 8; google.protobuf.Timestamp paidAt = 9;
  Money subtotal = 10; Money tax = 11; Money total = 12; Money amountDue = 13; Money amountPaid = 14;
  Money amountRemaining = 15; string hostedInvoiceUrl = 16; string invoicePdfUrl = 17;
  string taxStatus = 18;
}
message ListInvoicesResponse { int32 code = 1; bool success = 2; repeated Invoice data = 3; Error error = 4; Paginated paginated = 5; }

message CreateCheckoutSessionRequest { string planSlug = 1; string billingInterval = 2; string idempotencyKey = 3; }
message CheckoutSession { string url = 1; google.protobuf.Timestamp expiresAt = 2; uint64 operationId = 3; }
message CreateCheckoutSessionResponse { int32 code = 1; bool success = 2; CheckoutSession data = 3; Error error = 4; }
message CreateBillingPortalSessionRequest { string flow = 1; string idempotencyKey = 2; } // DEFAULT | PAYMENT_METHOD_UPDATE | SUBSCRIPTION_UPDATE | SUBSCRIPTION_CANCEL
message CreateBillingPortalSessionResponse { int32 code = 1; bool success = 2; string url = 3; Error error = 4; }
```

Rules:

- **Catalog.** Launch, Scale, and Grow are added as new rows; Enterprise reuses the existing
  `enterprise` row. Launch is the default plan (`priceKind = FREE`, `purchaseMode = NONE`, no Stripe
  product). Scale is `SELF_SERVE` with a monthly price; Grow (published list price, not purchasable)
  and Enterprise (`CUSTOM`) are `SALES`. `free` and `pro` become `NONE` and keep `is_active`, so
  nothing that reads them breaks (F3). `GetAllPlans` returns active plans whose mode is not `NONE`,
  plus the default plan and the organization's current plan, ordered by `sort_order, id`.
- **Stripe mapping.** Each paid plan names one Stripe product (`billing_plans.stripe_product_id`);
  each purchasable interval names one Stripe price (`billing_plan_prices`). Entitlement follows the
  product, so a custom Enterprise price on the Enterprise product maps to Enterprise. No yearly
  price is offered, because none was published; the field exists so that adding one later is a
  catalog change, not a contract change.
- **Allowances.** UI keys map to resource type and unit: `members` to `users`/`count`,
  `assistants` to `assistants`/`count`, `endpoints` to `endpoints`/`count`, `projects` to
  `projects`/`count`, `logRetentionDays` to `log_retention_days`/`day`, `audioMinutes` to
  `connected_minutes`/`minute`, `concurrentSessions` to `concurrent_sessions`/`count`. `LIMITED`
  stores a nonnegative `quotaLimit`; `UNLIMITED` stores `-1`; existing rows read as one of these
  two from their value. `CUSTOM` and `STARTER` store `0`, must be read through `allowanceKind`, and
  exist only on the new rows. An unspecified allowance (Launch, Scale, and Grow `members`) has no
  row. `connected_minutes` and `concurrent_sessions` are informational; nothing measures or
  enforces them under this RFC.
- **Display price.** `FREE` has no `prices`. `FIXED` lists one `PlanPrice` per configured interval;
  a `SELF_SERVE` price is `purchasable` only when its price ID is configured and was verified
  against Stripe at activation, and a `SALES` plan may show its published list price with
  `purchasable = false`. `CUSTOM` has no amount. The displayed amount is the Stripe price's
  amount recorded at verification; Stripe's invoice is what is charged. Fields 8 and 9 keep their
  legacy values.
- **Intervals.** The API and database use `monthly` and `yearly`; `month` and `year` appear only at
  the Stripe boundary.
- **Invoices** come from the `billing_invoices` projection. Drafts are left out. Sorted by
  `issued_at DESC, id DESC`. Every amount is copied from the Stripe invoice field of the same
  name: `subtotal`, `total`, `amount_due`, `amount_paid`, `amount_remaining`, and the pinned API
  version's total tax. `outstanding` is the per-currency sum of `amount_remaining` over `open`
  invoices; `PAYMENT_FAILED` is an `open` invoice whose last attempt failed. `paidThisYear` is the
  gross per-currency sum of `amount_paid` over `paid` invoices paid in the current UTC year, not net
  of credit notes or refunds. PDF and hosted URLs are Stripe links; there is no invoice-detail RPC.
  Client CSV export includes the currency.
- **Overview.** Read from the projection, except `upcomingInvoice`, which comes from Stripe's
  invoice preview for the bound subscription (https://docs.stripe.com/api/invoices/create_preview),
  cached in Redis for a configured time and cleared on every sync. If Stripe is unreachable,
  `upcomingInvoiceState = UNAVAILABLE` and every other field is still returned. `renewsAt` and
  `upcomingInvoice` are absent for `UNLINKED`, `unpaid`, `paused`, canceled, and
  `cancelAtPeriodEnd` subscriptions; `currentPeriodEnd` is absent whenever the column is `NULL`.
  The usage period is the Stripe period when linked, otherwise the current UTC calendar month.
- **Pending change** is read from Stripe, never decided locally: `CANCEL` when
  `cancel_at_period_end` is set; `SCHEDULED_CHANGE` when a subscription schedule (for example one
  the portal created for an end-of-period downgrade) has a future phase on another product, with
  that plan and the phase start; `PAYMENT_PENDING` when the subscription has a `pending_update`.
- **Tax.** `taxStatus` maps Stripe's `automatic_tax` on the invoice or preview: `CALCULATED` when
  enabled with status `complete`; `REQUIRES_LOCATION` for `requires_location_inputs`; `FAILED` for
  `failed`; `NOT_ENABLED` when automatic tax is off on that invoice; `UNAVAILABLE` when the preview
  could not be read. `tax` is present only for `CALCULATED` (and for finalized invoices, copied as
  issued), and `taxCalculated` is true exactly when `taxStatus = CALCULATED`. A zero tax is shown
  only when Stripe computed zero; Rapida never fills in zero.

### D. `billing_api.ProductUsageService`

- `GetOrganizationUsages` and `GetProductUsages` keep their current pagination and errors (F11).
  The expandable project row uses `GetOrganizationUsages` with `projectId` and `occurredAt`.
- New RPC `GetOrganizationUsageSummary`: `organization.billing.read`, `organization` context. The
  utilization screen needs per-project totals for a period; computing them from raw rows would
  require clients to page an unbounded result. It follows this service's gRPC-status error
  convention. Requests longer than 366 days, and requests naming a project from another tenant,
  return `InvalidArgument`.

```proto
message GetOrganizationUsageSummaryRequest { google.protobuf.Timestamp periodStart = 1; google.protobuf.Timestamp periodEnd = 2; repeated uint64 projectIds = 3; }
message UsageTotal { uint64 projectId = 1; string usageType = 2; string unit = 3; int64 total = 4; uint64 eventCount = 5; }
message GetOrganizationUsageSummaryResponse { int32 code = 1; bool success = 2; repeated UsageTotal data = 3; Error error = 4; repeated string unmeasuredMeasures = 5; }
```

- Sums are grouped by project, usage type, and unit over the existing rows. Projects with no rows
  are absent, and the UI shows "No usage recorded" rather than zero. Totals are informational,
  never priced, and are not converted into minutes.
- `unmeasuredMeasures` is exactly this list: `connected_minutes`, `web_minutes`,
  `inbound_minutes`, `outbound_minutes`, `sip_minutes`, `transferred_minutes`, `phone_numbers`,
  `sessions`, `concurrent_sessions`, `input_tokens`, `cached_input_tokens`, `output_tokens`,
  `recorded_minutes`, `recording_storage_gb`, `documents_added`, `stored_documents`,
  `embedding_tokens`, `knowledge_storage_gb`, `analysis_runs`, `tool_calls`. The UI shows each as
  "Not measured".
- No usage identity, meter, or charging schema is added. The later metering RFC owns event
  identity, deduplication, and rates.

### E. Billing state and Stripe contract (normative)

**Stripe configuration ownership.** Each policy below is set in Stripe, per environment, by the
billing owner. Choosing Stripe does not configure any of them; each is an activation prerequisite
(Rollout), checked before live mode is enabled. Rapida passes only the parameters named here and
mirrors whatever Stripe then does.

| Policy | Where it is configured | What Rapida does |
| --- | --- | --- |
| Prices and amounts | Stripe products and prices | Maps plans to products and prices; never sends an amount |
| First paid signup | Checkout Session parameters below | Creates the session; binds the subscription on completion |
| Plan switching, proration, downgrade timing | Portal configuration `features.subscription_update` (enabled, products and prices offered, proration behavior, end-of-period scheduling); sales changes in the Dashboard | Passes the configured `configuration` ID; mirrors the subscription and any schedule |
| Cancellation mode and timing | Portal configuration `features.subscription_cancel` (mode, proration) | Mirrors `cancel_at_period_end` and the final `canceled` status |
| Payment methods | Checkout payment method settings; portal `features.payment_method_update` | Shows the default method's brand, last 4, and expiry |
| Billing details and tax IDs | Checkout address and tax ID collection; portal `features.customer_update` (allowed updates include tax ID) | Shows the customer's details read-only |
| Failed payments and recovery | Billing retry settings, including the subscription status after the last retry | Mirrors the status; shows `actionUrl` |
| Tax calculation | Stripe Tax: activation, origin address, registrations, product tax codes | Enables automatic tax on Checkout; copies tax fields |
| Invoices and PDFs | Stripe Billing | Projects invoice headers and links |

The portal offers only `SELF_SERVE` prices (at most ten products per configuration). Moving from a
paid plan to Launch is a cancellation, because Launch has no Stripe price. Moving to Grow or
Enterprise is a sales-assisted change to the same subscription in Stripe.

**State.** Additive migrations after 000019:

- `billing_accounts`: one row per organization (unique). `stripe_customer_id` (unique, nullable;
  written once, never cleared), `livemode`, a display snapshot of customer, card and tax ID
  details, `synced_at`.
- `billing_subscriptions` gains `stripe_subscription_id` (unique, nullable; **the binding**),
  `stripe_price_id`, `provider_status` (default `UNLINKED`), `cancel_at_period_end`,
  `pending_change_kind`, `pending_billing_plan_id`, `pending_change_effective_at`, and
  `provider_synced_at`. `current_period_start` stays `NOT NULL`.
- `billing_plans` gains `purchase_mode` and `stripe_product_id`; `billing_plan_quotas` gains
  `allowance_kind`.
- `billing_plan_prices`: `billing_plan_id`, `billing_interval`, `currency`, `unit_amount` (as
  verified in Stripe, or the published list price for a sales plan), `stripe_price_id` (unique;
  nullable only for a display-only sales price), `livemode`, `active`.
- `billing_invoices`: an invoice-header projection, unique on Stripe ID.
- `billing_operations`: `id`, `organization_id`, `kind` (`checkout` | `portal`),
  `idempotency_key`, `request_hash`, `request` (jsonb, immutable), `state` (`OPEN`, `COMPLETED`,
  `FAILED`, `NEEDS_OPERATOR`), `reserves` (boolean), `failed_effect`, `result`,
  `result_expires_at`, `error`, `actor`, timestamps. Unique on `(organization_id, kind,
  idempotency_key)`. A partial unique index on `(organization_id)` where `reserves` and `state` is
  `OPEN` or `NEEDS_OPERATOR` is **the reservation**.
- `billing_operation_effects`: `operation_id`, `effect`, `idempotency_key`, `request` (jsonb,
  immutable), `first_attempted_at` (immutable), `attempts`, `outcome` (`ATTEMPTED`, `CONFIRMED`,
  `REJECTED`), `stripe_object_id`, `last_error`. Unique on `(operation_id, effect)`.
- `billing_webhook_events`: `stripe_event_id` (unique), `type`, `object_id`, `created`,
  `received_at`, `processed_at`, `attempts`, `outcome`, `last_error`. No payload is stored.
- `billing_launch_bootstrap`: `subscription_id` (primary key), `organization_id`, `origin`
  (`EXISTING` or `INSERTED`), `previous_billing_plan_id` (required for `EXISTING`, `NULL` for
  `INSERTED`, enforced by a check), `bootstrap_row` (jsonb snapshot of the subscription row as the
  bootstrap left it), `migrated_at`. Written only by the bootstrap migration.
- `organization_audit_events`; `organizations` gains `contact_name`, `contact_phone`, and
  `creation_idempotency_key`.

**Launch bootstrap migration.** One additive migration, in one transaction, before any Stripe
column has a value:

1. Preflight: abort without changes if any subscription references a plan other than the three
   seeded rows, if any provider link (`stripe_subscription_id` or `stripe_customer_id`) is set
   where those columns already exist, or if an organization without a subscription has an ID
   already used as a subscription ID. It never cancels, changes, or migrates a Stripe object.
2. Insert Launch, Scale, and Grow with the F13 allowances; set the Enterprise row's mode; set
   `free` and `pro` to `NONE`. Move `is_default` from `free` to Launch (clear, then set, to respect
   the one-default index).
3. Existing rows: record each subscription as `EXISTING` with its current plan, then point it at
   Launch. Only `billing_plan_id` changes; periods, status, metadata, and actor columns are kept.
4. Missing rows: for every organization without a subscription (current code creates none, and
   000019 covered only organizations present when it ran), insert an unlinked Launch row the way
   000019 did: `id` equal to the organization ID (checked unused by the preflight),
   `billing_interval = monthly`, `current_period_start` the migration time, `current_period_end`
   `NULL`, status `ACTIVE` (or `ARCHIEVE` for an archived organization, as in 000019),
   `created_actor_type = unknown` with `created_actor_id` `NULL` (the only actor pair 000018 allows
   without a real actor), and metadata `source = launch-bootstrap`. Record it as `INSERTED`.
5. Store each recorded row's resulting state in `bootstrap_row`.

The down migration fails closed if any subscription is provider-linked or any operation, invoice, or
webhook event exists, or if any recorded subscription differs from its `bootstrap_row`. Otherwise,
by origin: an `EXISTING` row gets its previous plan back; an `INSERTED` row is deleted; a
subscription with no bootstrap record (provisioned after the bootstrap) moves to `free`. It then
restores `free` as default and removes the new rows. Because `free` is no longer the default,
000019's guarded down migration fails closed while this migration is applied, which is intended. Old
migrations are not edited.

**Hosted-session operations.** `CreateCheckoutSession` and `CreateBillingPortalSession` are the only
RPCs that create anything in Stripe. Each request is one operation; each Stripe call it needs is one
effect, in this order:

| Operation | Effects, in order | Completion boundary (`COMPLETED`) |
| --- | --- | --- |
| `checkout` | `customer` (only if the account has no customer), `checkout_expire` (only if an earlier open session is for another price), `checkout_session` | The session URL is stored. The customer has not paid yet; binding happens later, from the webhook. |
| `portal` | `customer` (only if the account has no customer), `portal_session` | The portal URL is stored. |

1. **Admission.** A request whose key already exists is a replay (step 7). Otherwise one
   transaction inserts the operation as `OPEN` with its immutable `request`.
   `reserves` is true for every checkout, and for a portal request when the account has no
   customer yet. If the reservation index rejects the insert, the RPC returns
   `OPERATION_IN_PROGRESS` (or `BILLING_RECOVERY_REQUIRED` when the holder is `NEEDS_OPERATOR`)
   immediately and stores nothing, so the same key is admitted normally later.
2. **Admission checks** run next, before any effect. A failed check sets the operation `FAILED`
   with that error and no effect: a known failure with no Stripe change. A Stripe read in a check
   that times out or fails transiently leaves the operation `OPEN` with no effect and returns
   `PROVIDER_UNAVAILABLE`; a replay or the worker re-runs the checks. The other admission
   outcomes are reuse of an open Checkout Session (below), which sets `COMPLETED` with that
   session as the result and no effect, and an ownership mismatch, which sets `NEEDS_OPERATOR`.
3. **Starting an effect.** Before calling Stripe, one transaction inserts the effect row with
   `outcome = ATTEMPTED`, the exact Stripe parameters as `request`, `first_attempted_at`, and
   `Idempotency-Key: rapida:<env>:op:<operation_id>:<effect>`. Created objects carry metadata
   `rapida_organization_id`, `rapida_operation_id`, and `rapida_environment`.
4. **Classifying a response.** HTTP 2xx confirms the effect. HTTP 400, 401, 402, 403, and 404 are
   definite rejections (401 and 403 also alert). A timeout, network error, 5xx, 409 (the same key
   may still be executing), or 429 leaves the effect `ATTEMPTED`: an ambiguous outcome, never a
   failure.
5. **Progression rule.** This is the only rule that ends an effect, and, apart from step 2, the
   only rule that ends an operation.
   - Confirming an effect is one transaction that sets `CONFIRMED` and its Stripe ID and writes the
     resource to its owner: a customer to `billing_accounts.stripe_customer_id` (only when empty;
     a different existing ID moves the operation to `NEEDS_OPERATOR`), a session to `result` and
     `result_expires_at`. If it is the last effect, the same transaction sets the operation
     `COMPLETED`; otherwise the operation stays `OPEN` and the next effect starts by step 3.
   - Rejecting an effect is one transaction that sets `REJECTED`, and sets the operation `FAILED`
     with `failed_effect` and the mapped error. A rejected `checkout_expire` is first resolved by
     retrieving the session: already expired confirms the effect; completed is bound by the worker
     and the operation fails with `SUBSCRIPTION_STATE_CONFLICT`.
   - Consequently a confirmed customer belongs to the organization's account from the moment it
     is confirmed and is reused by every later request. A later rejection cannot remove it or make
     it foreign. `FAILED` means the request ended without its result, never that Stripe is
     unchanged. A confirmed customer without a session is an `OPEN` operation, never `COMPLETED`.
6. **Execution.** The RPC runs the effects within 30 seconds, with a 10-second timeout per Stripe
   call. If time runs out or the process stops while the operation is `OPEN`, the RPC returns
   `PROVIDER_UNAVAILABLE`, and the worker resumes any `OPEN` operation not updated for 2 minutes.
   An RPC replay and the worker may run the same operation at once: both send the stored request
   with the same key, effect rows are unique per operation, and every outcome update is
   conditional on `outcome = ATTEMPTED`, so the first writer wins and the second changes nothing.
7. **Same-key replay** (same key and request hash): `COMPLETED` returns the stored result until
   `result_expires_at`, then `RESULT_EXPIRED`. For a checkout that is the Checkout Session's own
   `expires_at`; for a portal URL it is the `portal_session` effect's `first_attempted_at` plus 4
   minutes, inside Stripe's 5-minute unused-session lifetime, and never measured from a delayed
   confirmation or recovery; `FAILED` returns the stored
   error; `OPEN` resumes at the first effect that is not `CONFIRMED`, resending an `ATTEMPTED`
   effect unchanged (an operation with no effect yet re-runs the admission checks), and returns
   the result or `PROVIDER_UNAVAILABLE`; `NEEDS_OPERATOR` returns `BILLING_RECOVERY_REQUIRED`.
8. **After provider idempotency retention.** Stripe keeps keys at least 24 hours
   (https://docs.stripe.com/api/idempotent_requests). An `ATTEMPTED` effect is resent with its key
   only while `now() - first_attempted_at < 23 hours`, and never resent after that with any key.
   - `customer`: moves to `NEEDS_OPERATOR`, because customer search is eventually consistent. A
     `customer.created` event or reconciliation finding a customer with this `rapida_operation_id`
     confirms it by step 5 and the operation continues.
   - `checkout_expire`: the known session is retrieved by ID and resolved as above; a session
     still open is checked again until its own expiry.
   - `checkout_session`: the customer's Checkout Sessions and subscriptions are listed and matched
     on `rapida_operation_id`. A match confirms the effect (and a completed one is bound); no match
     moves the operation to `NEEDS_OPERATOR`. An empty read never authorizes a new session.
   - `portal_session`: creates nothing billable, and an unused session expires after 5 minutes. An
     effect still `ATTEMPTED` 5 minutes after `first_attempted_at` is rejected with
     `RESULT_EXPIRED`, without waiting for the 23-hour window.
   - An operator resolves `NEEDS_OPERATOR` only through an audited procedure that records the
     established outcome by step 5 (for an ownership mismatch found at admission, by failing the
     operation once the subscription's owner and status are established). The reservation holds
     until then.

**Checkout admission checks**, in order:

1. Billing is enabled, and the plan is `SELF_SERVE` with a configured, verified price for the
   interval; otherwise `BILLING_DISABLED` or `PLAN_NOT_PURCHASABLE`.
2. There is no binding in any non-terminal status, including `unpaid` and `paused`; otherwise
   `SUBSCRIPTION_STATE_CONFLICT`, and the UI opens the portal.
3. If the account has a customer, its subscriptions are listed live (`status=all`). Any
   `incomplete`, `active`, `trialing`, `past_due`, `unpaid`, or `paused` subscription returns
   `SUBSCRIPTION_STATE_CONFLICT`; the worker then binds or quarantines it by the binding rules.
4. The latest earlier checkout session of the organization, if any, is retrieved live. Open for
   the same price: the operation completes with that session as its result and no new effect.
   Open for another price: `checkout_expire` precedes `checkout_session`. Each request reuses or
   expires the earlier open session, so at most one is open per organization. Expired: no
   obstacle.
5. A completed session is history, not proof of a live subscription. Its referenced subscription
   is retrieved by ID, and the session customer, the subscription customer, and the account
   customer must be equal, with `rapida_organization_id` naming this organization.
   - Status `canceled` or `incomplete_expired`, confirmed by that retrieval: no obstacle, and
     check 3 has already found no non-terminal subscription, so a new checkout proceeds.
   - Any other status: the worker binds or quarantines it, and the result is
     `SUBSCRIPTION_STATE_CONFLICT`.
   - No subscription reference yet, or Stripe returns 404 for it: `SUBSCRIPTION_STATE_CONFLICT`
     with nothing reserved, so a later request checks again.
   - Mismatched customer or organization: the operation moves to `NEEDS_OPERATOR` and alerts.
   - Unavailable: the transient rule of hosted-session step 2.

   Nothing is ever treated as terminal without that confirmation, and a completed session never
   blocks a new subscription once its purchase is confirmed terminal.

The Checkout Session uses `mode=subscription`, the account's `customer`, one line item with the
mapped price, `automatic_tax[enabled]=true`, `billing_address_collection=required`,
`customer_update[address]=auto` and `customer_update[name]=auto`, `tax_id_collection[enabled]=true`,
`client_reference_id` set to the organization ID, the metadata above on the session and on
`subscription_data`, configured success and cancel URLs, and `expires_at` from configuration within
Stripe's allowed range (https://docs.stripe.com/api/checkout/sessions/create). A new customer gets
the organization name, the contact email when one is set, and the metadata.

**Portal.** The session uses the account's customer, the configured `configuration` ID, and the
configured return URL. `DEFAULT` opens the portal home. `PAYMENT_METHOD_UPDATE`,
`SUBSCRIPTION_UPDATE`, and `SUBSCRIPTION_CANCEL` set the matching `flow_data` type; the last two
name the bound subscription, and without one return `SUBSCRIPTION_STATE_CONFLICT`. The portal is
available in every bound status, including `unpaid`, `paused`, and sales-managed subscriptions.

**Binding and entitlement.** Entitlement is local and follows only the bound subscription.

- With no binding (`UNLINKED`), the local plan is unchanged; creating a customer, opening the
  portal, and reconciliation never change it.
- The worker sets the binding only for a subscription whose completed Checkout Session or own
  metadata names this organization and one of its checkout operations, found through
  `checkout.session.completed`, an admission check, or recovery, while no other non-terminal
  binding exists; or an audited operator procedure links a reviewed sales subscription. A
  subscription already `canceled` or `incomplete_expired` is never bound.
- The worker applies a subscription only when its ID equals the binding. Any other subscription on
  the customer is recorded as `QUARANTINED` and raises an alert; it never changes entitlement.
- Mapping for the bound subscription (binding and entitlement are separate):

| Stripe status | Entitlement | Binding |
| --- | --- | --- |
| `incomplete` | Previous plan | Kept |
| `active`, `trialing`, `past_due` | Plan whose `stripe_product_id` is the product of the price **currently applied** to the single item; a `pending_update` does not count until applied. An unmapped product or more than one item keeps the plan and alerts. | Kept |
| `unpaid`, `paused` | Launch; period columns keep Stripe's values; no renewal shown | **Kept.** Paying the invoice through `actionUrl` or the portal (unpaid), or an operator resume (paused), returns it to `active`, and the row above restores the paid plan with no second subscription. |
| `canceled`, `incomplete_expired` | Launch; `current_period_start` set to the transition time, `current_period_end` `NULL` | Cleared |

- A binding is cleared or replaced only after Stripe confirms `canceled` or `incomplete_expired`,
  or by an audited operator replacement after the earlier subscription is confirmed terminal.

**Webhooks and worker.**

- `POST /v1/billing/stripe/webhook/` is `public` in policy; the body is limited to 1 MiB and read
  raw. The handler verifies `Stripe-Signature` against the endpoint secret within the timestamp
  tolerance, then requires matching `livemode`, no Connect `account`, and a compatible API
  version; any failure returns 400 and stores nothing.
- The event row commits before the 2xx response. A duplicate event ID returns 2xx and does nothing
  more; a database failure returns 5xx so Stripe retries.
- Events: `checkout.session.completed`, `checkout.session.expired`, `customer.created`,
  `customer.updated`, `customer.tax_id.*`, `customer.subscription.*`, `subscription_schedule.*`,
  `invoice.finalized`, `invoice.paid`, `invoice.payment_failed`, `invoice.payment_action_required`,
  `invoice.voided`, `invoice.marked_uncollectible`, `invoice.updated`, `payment_method.updated`.
- **Single writer.** One Web API replica at a time is the worker. It holds a session-level
  PostgreSQL advisory lock on a dedicated connection and makes every projection write (account
  snapshot, subscription, binding, invoices, event outcomes) on that same connection. If the
  connection is lost, the lock is released and that connection can write nothing more, so two
  workers never interleave. For each event it retrieves the current Stripe object by ID and applies
  it, so event order does not matter. RPCs write only operation and effect rows and the
  write-once customer ID.
- Retries back off exponentially from 30 seconds to 1 hour; after 20 attempts an event is marked
  failed and alerts. Reconciliation of every linked organization runs at a configured interval as
  the safety net, using the same rules.

**Secrets.** `billing.stripe.secretKey` (a restricted key) and `billing.stripe.webhookSecret` live
in Web API configuration. They are never logged, never stored in the database, and never returned.
The Stripe API version is pinned in configuration.

### F. Errors (new billing and organization RPCs)

| `code` | `errorCode` | Meaning |
| --- | --- | --- |
| 400 | 12601 `INVALID_ARGUMENT` | A field failed validation. `errorMessage` names it. |
| 404 | 12602 `NOT_FOUND` | No such plan, invoice, or operation in this organization. IDs from other organizations return this too. |
| 409 | 12603 `IDEMPOTENCY_KEY_REUSED` | The same key with a different request hash. |
| 409 | 12604 `OPERATION_IN_PROGRESS` | Another request holds the reservation. Retry later; nothing was stored for this key. |
| 409 | 12610 `ORGANIZATION_LIMIT_REACHED` | A configured ownership limit. |
| 410 | 12616 `RESULT_EXPIRED` | The stored session URL expired, or an ambiguous portal session lapsed; use a new key. |
| 412 | 12606 `PLAN_NOT_PURCHASABLE` | Not a self-serve plan, or no verified price for the interval. |
| 412 | 12607 `SUBSCRIPTION_STATE_CONFLICT` | A subscription exists (use the portal), or a portal flow needs a binding. |
| 412 | 12608 `BILLING_DISABLED` | Stripe is turned off in this environment. |
| 423 | 12615 `BILLING_RECOVERY_REQUIRED` | An operation of this organization is in `NEEDS_OPERATOR`. |
| 429 | 12609 `RATE_LIMITED` | A configured creation rate limit. |
| 502 | 12611 `PROVIDER_ERROR` | Stripe rejected the request. A same-key replay returns the same error. |
| 503 | 12612 `PROVIDER_UNAVAILABLE` | The operation is still `OPEN` (unfinished, ambiguous, or an admission read failed). Retry with the same key. |

Codes 12605, 12613, and 12614 from earlier drafts are unassigned.

### G. Ownership

| Boundary | Owner |
| --- | --- |
| Route admission | `web-api.yaml`, using existing permission keys only |
| Provisioning, profile, listing, audit reads | Web API organization service. The membership graph stays with the User service. |
| Audit writes | The service that owns each change, inside its own transaction |
| Catalog, Stripe mapping, entitlement projection, sessions, worker | Web API billing service |
| Stripe policies (portal, retries, tax, products, prices) | Billing owner, in Stripe, per environment |
| Authentication billing facts | RFC 0075 User service batch read (unchanged) |
| Contracts | `internal-bridge` sources, then regenerated code and a new `@rapidaai/react` release |
| Money, payment methods, invoices, proration, tax, dunning | Stripe |

The intentional behavior changes are that `UpdateBillingInformation` returns `Unimplemented`
instead of `nil`, and that a registered `UpdateSubscription` returns `Unimplemented`. Neither has
a caller in `ui/src`. `CreateOrganization` now accepts a selected tenant, which is a relaxation.

## Alternatives Rejected

| Alternative | Reason rejected |
| --- | --- |
| Native plan changes with Rapida previews, schedules, cancel, and resume | The owner chose Stripe for these. It duplicated Stripe's proration and timing logic and needed multi-step schedule recovery. |
| Preserve `free`, `pro`, and `enterprise` entitlements | The owner confirmed there are no customers to preserve. |
| Native card, billing-address, or tax-ID forms | A second editable copy, PCI scope, and repeated tax ID validation; the portal and Checkout own them. |
| Leave Stripe Tax off and report `taxCalculated = false` | The owner chose Stripe for tax; a forced value would misstate invoices. |
| A per-organization lease around Stripe calls | The database reservation and a single fenced worker give the same guarantees with less state. |
| A general workflow engine | Two short effect sequences fit one progression rule. |
| Trust the current provider object alone for entitlement | A delayed event for an old, later canceled subscription would overwrite its replacement. Entitlement follows the binding. |
| Read invoices live from Stripe | No total count or text search; Search is eventually consistent; the UI must work during an outage. |
| Keep a local payment ledger | Duplicates Stripe. Invoice headers are enough. |
| Fetch each organization card with `GetOrganization` | N calls plus `organization.read` in every organization. |
| Derive connected minutes from processing durations | Different measurements; the result would be invented charges. |
| Create the Stripe customer at organization creation | Organization creation would depend on Stripe and send every Launch organization's data to Stripe. |

## Consequences and Risks

Benefits: Stripe is the single owner of money and plan-change policy, sign-in stays independent of
Stripe, session creation is safe across crashes, and organization history is auditable. Costs: new
tables, a worker, a webhook trust boundary, Stripe configuration that must be kept correct per
environment, and a dependency on the private proto repository and an SDK release. Plan changes
follow Stripe's portal limits: one product per subscription, at most ten products offered, and no
usage-based items, which the metering RFC must revisit.

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | Every protobuf change adds fields; `UpdateSubscription` keeps its wire shape and returns `Unimplemented` if called. Old clients can omit `CreateOrganization.idempotencyKey` for the whole window, losing only replay protection. `organizationContact`, `stripeUrl`, and the legacy quota fields keep their behavior. Legacy `GetOrganizationUsages` pagination and errors are unchanged. Existing organizations move from `free` to Launch, so log retention shows 10 days instead of 30; nothing enforces quotas today (F3). `UpdateBillingInformation` and `UpdateSubscription` returning `Unimplemented` are the only breaks, and neither has a UI caller. |
| Failure and recovery | During a Stripe outage, session RPCs return `PROVIDER_UNAVAILABLE`, the upcoming invoice is `UNAVAILABLE`, and entitlements are unchanged. Effects are resent only with their original key and parameters within 23 hours; then resolved from reads, with anything unmatched held for an operator, blocking only that organization's new sessions. A confirmed customer survives every later failure. Webhooks are committed before 2xx, and the worker resumes stalled operations. |
| Security and privacy | The server chooses the customer, price, configuration, and redirect URLs. Webhooks are verified by signature, mode, and account. No card data, tax ID entry, or webhook payload is handled by Rapida beyond the display snapshot. Contact values never enter audit events. Actor identity is shown only with `organization.members.read` and only for current members. Tenant override goes through the existing resolver. Secrets stay in configuration. |
| Data and migration | All migrations are additive; old migrations are not edited. The bootstrap preflight stops on unexpected plans, any provider link, or an ID collision and never touches Stripe. It also inserts Launch rows for organizations that had none. Its down migration handles existing, inserted, and later-provisioned rows separately and fails closed once anything is linked or a recorded row has changed. 000019's guarded down migration fails closed while Launch is the default. `current_period_start` stays `NOT NULL`. Activation verifies every configured product and price against Stripe. |
| Concurrency and resources | A partial unique index reserves the organization while a customer or checkout session may be in flight, so customers and sessions are not duplicated; Checkout also refuses when Stripe lists a non-terminal subscription. Same-key execution by an RPC and the worker is safe through conditional outcome updates. One fenced worker writes projections. The preview cache and reconciliation interval bound Stripe calls. Usage summaries reuse `(organization_id, occurred_at)` indexes and are limited to 366 days. |
| Operations and observability | Metrics: webhook received, rejected, duplicate, processed, and quarantined counts; `NEEDS_OPERATOR` count and age; open-operation age; Stripe latency and errors per effect; reconciliation drift; tax status other than `CALCULATED` on finalized invoices. Logs carry organization, operation, and Stripe IDs, never secrets or PII. The billing owner keeps Stripe configuration matched to the activation checklist. |

## Rollout and Rollback

Implementation starts only after acceptance. Each step is a separate change.

1. **Contracts.** Change `internal-bridge`. Regenerate with `bin/artifacts-generate.sh`. Pass
   `just ci-contracts`. Release `@rapidaai/react`.
2. **Launch bootstrap and billing state migrations.** Stop if the preflight aborts, if any
   organization has no subscription afterward, or if any subscription is not on Launch.
3. **Organization APIs, audit capture, and policy entries**, with their tests.
4. **Billing reads with `billing.stripe.enabled = false`:** plans, subscription, local overview,
   empty invoices, usage summary, and `UpdateSubscription` returning `Unimplemented`.
5. **Stripe in test mode.** Webhook endpoint, worker, Checkout, portal configuration, and Stripe
   Tax in test mode, using a Stripe test clock for renewals, cancellations, and failed payments.
6. **Activation in live mode**, only after every prerequisite below holds.

Activation prerequisites, each a guard that keeps live mode or the affected option disabled until
it is met (none blocks the API shape):

- Stripe products for Scale, Grow, and Enterprise and a monthly USD price for Scale exist and are
  mapped; activation compares each mapped price's currency, amount, interval, and product with
  Stripe and records the amount. The published list prices (F13) are the intended values.
- A portal configuration exists with plan switching limited to `SELF_SERVE` prices, the chosen
  proration and downgrade timing, the chosen cancellation mode, payment method update, and
  customer updates including tax IDs; its ID is configured. Stripe's defaults are not assumed.
- Billing retry settings and the final status after the last retry are set.
- Stripe Tax is activated with the business origin address, a registration in each jurisdiction
  where the business must collect, and a tax code on each paid product or a default code. These
  are business obligations Rapida cannot satisfy; until Stripe reports tax settings `active`,
  live Checkout stays disabled. Where no registration exists, Stripe collects no tax and Rapida
  shows Stripe's result.
- The webhook endpoint and secret are configured, and the API version is pinned.
- Read-only Stripe preflight: the account has no customer or subscription with
  `rapida_environment` metadata for this environment. Any found stops the rollout; nothing in
  Stripe is canceled or migrated.

Stop conditions: a cross-tenant or under-privileged admission; entitlement granted on `incomplete`
or from an unbound subscription; a second customer or non-terminal subscription for one
organization; `NEEDS_OPERATOR` older than one hour; reconciliation drift; a sign-in failure caused
by billing.

Rollback:

- Set `billing.stripe.enabled = false`. Session RPCs then return `BILLING_DISABLED`, while webhooks
  are still verified and stored and local entitlements stay frozen. Binary rollback ignores the new
  tables.
- Down migrations fail closed when Stripe-linked rows, invoices, events, operations, or audit
  events exist. Take a backup first.
- **Irreversible effects.** Stripe customers, charges, invoices, and subscriptions stay in place and
  keep renewing after a rollback. Rollback must never cancel them. Operators handle them in Stripe
  and record an audit note.

Ownership: Web API on-call owns the flag, `NEEDS_OPERATOR`, and reconciliation. The billing owner
owns Stripe configuration and the audited operator procedures.

## Verification

Commands that exist today:

- `go test ./api/web-api/... ./pkg/authentication/... ./pkg/types/...`
- `go test -race ./api/web-api/internal/service/billing/... ./api/web-api/internal/service/organization/... ./api/web-api/internal/service/productusage/...`
- `go test ./api/web-api/router`
- `just ci-contracts`
- `cd ui && yarn test --watchAll=false src/app/pages/workspace/billing-payments src/app/pages/workspace/organizations`
- `cd ui && yarn checkTs`
- `cd ui && yarn e2e e2e/journeys/organization/settings.spec.js`
- `just ui-browser-test`, the full stable-route gate required for the later UI change
- `just agent-finalize "<changed paths>"`

Missing tooling, named as dependencies:

- There is no Web API migration harness (`tests/integration/migrations/run.sh` covers only
  Endpoint migration 7).
- Stripe test keys, test clocks, and the Stripe CLI are not in the repository.

Required automated cases (Go unless marked otherwise):

1. **Tenant and privacy.** Organization A billing, invoices, operations, audit, and profile are
   unreachable with `x-organization-id: B`, and foreign IDs return `NOT_FOUND`.
   `organization_admin` is denied every billing RPC. A custom role with only
   `organization.audit.read` sees no contact values, actor names, or emails. A removed actor who
   still has a global account shows only `actorId`. A member without `organization.read` gets type
   and industry from `ListOrganizations` and no contact data.
2. **Webhooks.** A bad signature, wrong mode, or Connect account returns 400 and stores nothing. A
   duplicate event is processed once. Subscription A is canceled, B becomes active, then a delayed
   A event arrives: B's entitlement is unchanged. An operator-created duplicate is quarantined. A
   database failure returns 5xx. A worker whose lock connection drops writes nothing more.
3. **Customer and session progression.** The customer is confirmed, then the process stops before
   the session: the operation stays `OPEN`, the RPC never reported success, and a same-key replay
   (or the worker) creates the session with the stored customer and completes. The customer is
   confirmed, then the session returns 400: the operation is `FAILED` at `checkout_session`, the
   account keeps the customer, the replay returns the same error, and a new key reuses that
   customer. The same holds for a portal request. A completed operation returns its URL until
   expiry, then `RESULT_EXPIRED`.
4. **Reservation and ambiguity.** Two keys race: one is admitted, the other gets
   `OPERATION_IN_PROGRESS` with nothing stored and is admitted later with the same key. A customer
   effect times out; a new key is refused until it resolves. 409 and 429 stay `ATTEMPTED`. An RPC
   replay and the worker run one operation at once: one customer and one session. Past 23 hours an
   ambiguous customer reaches `NEEDS_OPERATOR`, a new key returns `BILLING_RECOVERY_REQUIRED`, and
   a `customer.created` event with the operation metadata resolves it. An ambiguous session past
   23 hours is matched by listing or held for an operator; an empty read creates nothing. An
   ambiguous portal session is released after 5 minutes. Every case ends with at most one
   customer and one non-terminal subscription.
5. **Checkout admission.** A bound subscription in any non-terminal status, including `unpaid` and
   `paused`, returns `SUBSCRIPTION_STATE_CONFLICT`; so does a non-terminal subscription found on
   the customer, which is then bound or quarantined. An open session for the same price is
   returned without a new session; another price expires it first; an expiry that finds it
   completed binds it and returns the conflict. Re-subscription: a subscription bought through
   Checkout is canceled, the worker confirms `canceled` and reverts to Launch, and a new checkout
   with a new key creates a new session even though the earlier completed session is the latest.
   The earlier session's subscription still live, `unpaid`, or `paused` returns the conflict; a
   missing reference or 404 returns the conflict with nothing reserved; a customer or organization
   mismatch reaches `NEEDS_OPERATOR`; a read timeout leaves the operation `OPEN` with
   `PROVIDER_UNAVAILABLE`. Grow, Enterprise, Launch, and unconfigured prices
   return `PLAN_NOT_PURCHASABLE`. After `COMPLETED` the plan stays Launch until the webhook binds an
   `active` subscription.
6. **Lifecycle mirrored from Stripe** (test clock). `incomplete` keeps the previous plan. Portal
   plan switch to another mapped product changes the plan when applied; a pending update shows
   `PAYMENT_PENDING` and keeps the old plan. A portal end-of-period downgrade shows
   `SCHEDULED_CHANGE` and applies at the phase start. Portal cancellation at period end shows
   `CANCEL`, keeps the plan, then reverts to Launch with `current_period_start` set, the end
   `NULL`, and the binding cleared. A sales change to the Grow product maps to Grow; an unmapped
   product or a second item keeps the plan and alerts. `past_due` keeps the plan. `unpaid` then
   paid, and `paused` then resumed, keep one binding, show Launch meanwhile, and restore the paid
   plan.
7. **Portal.** Each flow passes the configured configuration ID and return URL;
   `SUBSCRIPTION_UPDATE` and `SUBSCRIPTION_CANCEL` without a binding return
   `SUBSCRIPTION_STATE_CONFLICT`; the portal opens for an `unpaid` subscription.
8. **Bootstrap and compatibility.** After the migration every organization is on Launch,
   including one that had no subscription, whose inserted row passes every 000018 check and is
   recorded `INSERTED`; each existing row is recorded `EXISTING` with its previous plan. The
   preflight aborts on an unknown plan, a provider link, or an ID collision. Rollback covers all
   three origins: `EXISTING` gets its previous plan, `INSERTED` is deleted, and a row provisioned
   after the bootstrap moves to `free`; a recorded row that differs from `bootstrap_row`, or any
   link, operation, invoice, or event, makes it fail closed with nothing changed; a new organization
   gets Launch; a sync after go-live never resets a bound plan. Registered `UpdateSubscription`
   and `UpdateBillingInformation` return `Unimplemented`. An old client calling
   `CreateOrganization` without a key succeeds. Parallel `CreateOrganization` with one key creates
   one organization, role, subscription, and event, and a failed insert leaves none of them.
9. **Invoices and tax.** Two currencies produce separate totals. An open, partially paid invoice
   counts only `amount_remaining` as outstanding. `paidThisYear` is gross `amount_paid` by UTC
   year. Search, page bounds, `pageSize = 0`, and stable order behave as specified. Drafts are left
   out. Zero-decimal amounts are not scaled. A preview with `requires_location_inputs` returns
   `taxStatus = REQUIRES_LOCATION` with no tax amount; a computed zero is returned as zero with
   `CALCULATED`; automatic tax off returns `NOT_ENABLED`; a Stripe outage returns `UNAVAILABLE`.
10. **Usage.** Summary limits are enforced, legacy usage pagination is unchanged, totals are not
    converted to minutes, and `unmeasuredMeasures` matches the list exactly.
11. **Authentication isolation.** With Stripe failing, sign-in, `Authorize`, and Principal
    resolution succeed and make no Stripe call.

## Review and Approval

- Owner direction: on 2026-12-20 the owner resolved the escalation from the final review
  (Orca task `task_84194757c246`, run `run_f831eb0a8ef1`) with these decisions: no existing
  customers to preserve and every organization on Launch; upgrades, downgrades, and cancellation
  handled by Stripe; usage charges later; tax by Stripe. Checkout and the Customer Portal for the
  initial fixed-price subscriptions follow the coordinator's recommendation in the same exchange.
  This records the direction only; it is not acceptance of this RFC, permission to implement, or
  permission to change a live Stripe account.
- Challenger: Independent read-only challenge, task `task_5cf81f5d78e4`, run `run_f831eb0a8ef1`:
  round 1 on `8315c6cf…0772`, recheck on `4d42840a…6501`, final review on `4c71ed95…3e0a` (one
  Major open, escalated); owner-revision review on `22e3df00…95fb6` (R1 and R2 Major, corrected
  here). Closure verification by Codex in task `task_1593650e849c` approved the corrected candidate
  on 2026-12-20 with no unresolved Critical, Major, or Minor findings.
- Outcome: Approved
- Resolved findings:

  | Finding | Disposition in this revision |
  | --- | --- |
  | Owner-revision R1 (completed session blocked re-subscription) | Admission check 5 retrieves the completed session's subscription, verifies ownership, and allows a new checkout only after `canceled` or `incomplete_expired` is confirmed and the live scan is clear; live, unresolved, missing, mismatched, or unavailable state fails closed. |
  | Owner-revision R2 (bootstrap missed organizations without a subscription) | The bootstrap inserts valid unlinked Launch rows for them, records `EXISTING` or `INSERTED` with a row snapshot, and rolls back each origin separately, failing closed on any change. |
  | Final F1 (operation versus step completion) | The progression rule makes `COMPLETED` the last effect's confirmation, keeps each confirmed customer on the account, and makes `FAILED` record the failed effect without erasing earlier ones. Schedule steps no longer exist. |
  | Round 1 and recheck findings on reservation, fencing, binding, `unpaid` and `paused`, transitions, and the portal | Reservation by unique index; one fenced writer; binding kept for `unpaid` and `paused`; native transitions replaced by Stripe; portal flows and URL expiry kept. |
  | Round 1 findings on organization APIs, privacy, allowances, pagination, and invoices | Unchanged: optional creation key, redacted contact audit, gated actor display, allowance kinds, legacy pagination, exact invoice fields. |
  | Round 1 findings on legacy plans and native previews | Superseded by the owner's direction: Launch bootstrap, no previews. |
  | Usage identity | Removed from this phase with metering; usage is informational. |

- Open questions: None
- Approval reference: Independent reviewer approval on 2026-12-20, Orca run `run_f831eb0a8ef1`,
  review task `task_1593650e849c`, dispatch `ctx_33e5492024eb`. Reviewed candidate SHA256:
  `4f2c93c9a053808bc5d94fb14b1b5f3c316f9a2922a7967b4b06bdeb98d540c2`.

The coordinator recorded this approval without changing the reviewed design. Implementation and
activation prerequisites remain under Rollout; acceptance does not claim they have been completed.
