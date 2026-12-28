# Requests for Comments

This directory contains design proposals for changes that affect multiple services,
public contracts, persistent data, security boundaries, or operational behavior.

## Lifecycle

RFCs use the following statuses:

- `Draft`: under discussion; implementation must not begin.
- `Accepted`: the required reviewer or owner approved the design; implementation may begin.
- `Implemented`: the accepted design has shipped.
- `Superseded`: replaced by another RFC.
- `Rejected`: considered but not selected.

An accepted RFC is a stable decision record. After acceptance, change only its status or
reference links. A material decision change requires a new RFC whose `Supersedes` field
points to the previous RFC.

## Naming

RFC files use a four-digit sequence followed by a short descriptive name:

```text
0001-actor-aware-audit-identity.md
```

Choose the next unused path before drafting. A colliding or pre-existing path must be
rejected. The RFC author may edit only that selected file. Update the RFC index after the
RFC is accepted.

Start new RFCs from [`TEMPLATE.md`](TEMPLATE.md). The format records context, decision,
contracts and ownership, rejected alternatives, consequences and risks, rollout and
rollback, verification, and approval. Its risk table requires an impact statement or a
reasoned `N/A` for compatibility, failure recovery, security, data, concurrency, and
operations. Keep file-level scope, task breakdown, and execution evidence in the plan or
pull request.

The layered format is enforced for RFC 0017 and later. Earlier RFCs retain their accepted
structure and are not rewritten solely to match the current template.

## Approval Record

Keep each RFC as one Markdown decision record at `rfcs/NNNN-short-name.md`. Record the
challenger, outcome, approver, and approval reference in that file. Keep implementation,
verification, and code-review evidence in the task or pull request. Do not create RFC
sidecar receipts or approval digests.

A layered RFC cannot become `Accepted` while a risk-table row is blank, an open question
remains, or approval is unrecorded. The independent challenge checks both the decision and
the completeness of those fields.

Before acceptance, revise the draft to resolve challenge findings. After acceptance, do
not rewrite the decision. Create and approve a new RFC for a material change, set its
`Supersedes` field, then mark the old RFC `Superseded` with a link to its replacement.

## Index

| RFC | Title | Status |
| --- | --- | --- |
| [0001](0001-actor-aware-audit-identity.md) | Actor-Aware Audit Identity | Accepted |
| [0002](0002-jwt-only-service-auth.md) | JWT-Only Service Authentication | Accepted |
| [0002](0002-linux-ci-system-coverage.md) | Linux CI System Coverage | Accepted |
| [0003](0003-native-sip-assistant-phone-resolution.md) | Native SIP Party Identity Resolution | Accepted |
| [0003](0003-simplify-audit-backfill.md) | Simplify Audit Actor Backfill Migrations | Accepted |
| [0004](0004-consolidate-authentication-middleware.md) | Separate Authentication Middleware by Credential Class | Accepted |
| [0005](0005-refine-authentication-middleware-contracts.md) | Refine Authentication Middleware Contracts | Accepted |
| [0006](0006-remove-audit-backfill-id-validation.md) | Simplify Audit Actor Migrations | Accepted |
| [0022](0022-role-permission-persistence-migration.md) | Role Catalog Persistence | Accepted |
| [0026](0026-access-policy-v1.md) | Access Policy Version 1 | Superseded |
| [0027](0027-recovery-approver-separation.md) | Recovery Approver Separation | Superseded |
| [0028](0028-token-strict-subset-reduction.md) | Token Reduction and Recovery Separation | Superseded |
| [0029](0029-access-management-role-api.md) | Access Management Role API | Superseded |
| [0030](0030-access-management-response-envelope.md) | Access Management Response Envelope | Superseded |
| [0031](0031-remove-role-reduction-evidence.md) | Remove Role Reduction Evidence | Superseded |
| [0032](0032-remove-token-permission-eligibility.md) | Remove Token Permission Eligibility | Superseded |
| [0033](0033-remove-role-permission-subject-copy.md) | Remove Role-Permission Subject Copy | Superseded |
| [0034](0034-paginate-permission-catalog.md) | Paginate Permission Catalog | Superseded |
| [0035](0035-react-sdk-access-management.md) | React SDK Access Management | Superseded |
| [0036](0036-use-react-sdk-generator.md) | Use the React SDK Generator | Accepted |
| [0037](0037-role-management-ui.md) | Role Management UI | Accepted |
| [0041](0041-project-api-key-inventory.md) | Project API Key Inventory and Revocation | Accepted |
| [0046](0046-access-management-controller-errors.md) | Access Management Controller Validation and Errors | Accepted |
| [0047](0047-user-role-assignment-migration.md) | User Role Assignment Migration | Accepted |
| [0048](0048-remove-user-role-migration-tests.md) | Remove User Role Migration Tests | Accepted |
| [0049](0049-user-invitation-role-assignments.md) | User Invitation Role Assignments | Accepted |
| [0054](0054-unified-authentication-principal.md) | Unified Authentication Principal | Accepted |
| [0074](0074-unified-authentication-aggregate.md) | Unified Authentication Aggregate | Accepted |
| [0075](0075-billing-backed-authentication.md) | Billing-Backed Authentication | Accepted |
| [0110](0110-runtime-authentication-continuity.md) | Project SDK Authentication Context | Superseded |
| [0111](0111-first-complete-credential-authentication.md) | First Complete Credential Authentication | Superseded |
| [0112](0112-direct-credential-extraction.md) | Direct Credential Extraction | Accepted |
| [0113](0113-direct-endpoint-invocation.md) | Direct Endpoint Invocation | Accepted |
| [0114](0114-complete-endpoint-log-audit-identity.md) | Complete Endpoint Log Audit Identity | Superseded |
| [0115](0115-endpoint-log-audit-schema-only.md) | Endpoint Log Audit Schema Only | Accepted |
| [0116](0116-enable-provider-credential-creation.md) | Enable Provider Credential Creation | Accepted |
| [0117](0117-remove-unreachable-provider-request-nil-check.md) | Remove Unreachable Provider Request Nil Check | Accepted |
| [0120](0120-assistant-deployment-tenant-ownership.md) | Assistant Deployment Tenant Ownership | Accepted |
| [0122](0122-trusted-internal-vault-credential-use.md) | Trusted Internal Vault Credential Use | Superseded |
| [0123](0123-internal-runtime-provider-execution.md) | Internal Runtime Provider Execution | Accepted |
| [0125](0125-vault-internal-and-privileged-access.md) | Vault Internal and Privileged Access | Accepted |
| [0126](0126-organization-stripe-billing-apis.md) | Organization and Stripe Billing APIs | Accepted |
| [0127](0127-billing-proto-contract-alignment.md) | Billing Proto Contract Alignment | Accepted |
| [0128](0128-remove-unused-billing-contracts.md) | Remove Unused Billing Contracts | Accepted |
| [0129](0129-remove-organization-creation-idempotency.md) | Remove Organization Creation Idempotency | Accepted |
| [0130](0130-simplify-organization-audit-events.md) | Simplify Organization Audit Events | Accepted |
| [0131](0131-deployment-payment-provider-selection.md) | Deployment Payment Provider Selection | Accepted |
| [0132](0132-payment-provider-contracts.md) | Payment Provider Contracts | Accepted |
| [0133](0133-billing-actor-audit-alignment.md) | Billing Actor Audit Alignment | Accepted |
| [0134](0134-organization-owned-billing-contact.md) | Organization-Owned Billing Contact | Accepted |
| [0135](0135-billing-controller-validation.md) | Billing Controller Validation | Accepted |
| [0136](0136-billing-request-lifecycle.md) | Billing Request Lifecycle | Accepted |
| [0137](0137-principal-requirements.md) | Principal Requirements | Accepted |
| [0138](0138-api-principal-requirements.md) | API Principal Requirements | Accepted |
| [0139](0139-flat-organization-audit-migration.md) | Flat Organization Audit Migration | Accepted |
| [0140](0140-flat-billing-migrations.md) | Flat Billing Migrations | Accepted |
| [0141](0141-launch-catalog-seeding-only.md) | Launch Catalog Seeding Only | Accepted |
| [0142](0142-disabled-organization-usage-summary-policy.md) | Disabled Organization Usage Summary Policy | Accepted |
| [0143](0143-organization-usage-summary-activation.md) | Organization Usage Summary Activation | Accepted |
