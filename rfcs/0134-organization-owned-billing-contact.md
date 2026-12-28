# RFC 0134: Organization-Owned Billing Contact

- Status: Accepted
- Owner: Web API organization and billing
- Approved by: Owner instruction and independent reviewer Codex (2026-12-25)
- Date: 2026-12-25
- Supersedes: RFCs 0126 and 0132 billing contact ownership and hosted contact editing only

## Context

The owner directed billing to use the existing organization contact and authorized
implementation. Organizations already store ContactName, ContactEmail and ContactPhone.
Billing APIs and provider integration have not been implemented. RFC 0126 previously
treated the provider customer as the source for all billing details.

## Decision

Organization is the source of truth for billing contact. UpdateOrganization remains the
only contact editing API. Do not add contact columns, a second contact model, or a billing
contact mutation. Organization creation and updates remain independent of provider uptime.

BillingDetails is a read projection: email comes from Organization.ContactEmail, name from
Organization.ContactName, and new phone field 5 from Organization.ContactPhone. Empty
contact fields remain empty; do not substitute an actor's identity or stale provider data.
The separate organization name remains the company name used when creating a provider
customer. BillingDetails.address and taxIds remain provider-owned snapshots. A Launch
organization receives its contact projection even without a billing account or customer.

Future provider activation uses organization email and phone for the customer and the
organization name for its company display name. The adapter carries the contact person's
name only through a supported contact field, never by changing the company name. Hosted
customer editing is restricted to invoice address and tax IDs. BILLING_DETAILS_UPDATE
therefore edits those provider-owned fields only; it cannot edit organization contact.
Providers unable to enforce this restriction must omit that action and any general
management flow that would permit contact edits.

Contact propagation belongs to the existing fenced billing reconciliation worker. It
reads current organization fields for an existing customer, compares provider values,
and applies absolute assignments only to the owned fields. It never creates customers
on organization updates. Retry reads the latest organization and provider state; an
ambiguous update is resolved by reading before another write. Immutable session effect
requests are not rewritten after contact edits. New hosted sessions require current
contact synchronization; existing-key replay retains its original outcome. Provider
webhooks cannot overwrite organization contact. Issued invoices remain historical.

## Contracts and Ownership

- Organization service owns contact persistence and existing update authorization.
- Billing reads with organization.billing.read may see that organization's contact.
- BillingDetails.phone is an additive field; email/name now derive from organization.
- Billing accounts retain provider snapshots for payment, address and tax display, not
  an independently editable contact. No database or organization API change is needed.
- This implementation increment covers entities and local read APIs, the disabled
  billing stage in RFC 0126. Hosted operations return BILLING_DISABLED and advertise no
  supported actions until provider activation is implemented. Additional audit capture,
  add-on purchases, usage charging, UI integration and provider activation stay deferred.

## Alternatives Rejected

- Independently editable billing contact: duplicates organization state against the
  owner's instruction.
- Provider calls inside UpdateOrganization: would make a local profile change depend on
  an external service and would create customers for organizations that never subscribe.

## Consequences and Risks

| Area | Impact or reason for N/A |
| --- | --- |
| Compatibility | BillingDetails is unpublished; phone is additive. Existing organization and authentication contracts remain unchanged. |
| Failure and recovery | Local edits succeed during provider outages. Reconciliation retries current values; new hosted flows wait for synchronization, and existing replay remains immutable. |
| Security and privacy | Billing readers can see selected-organization contact. Only organization update authority can edit it. Contact values stay out of logs and audit summaries. |
| Data and migration | No new contact storage or migration. Provider snapshots and issued invoices retain their distinct ownership. |
| Concurrency and resources | Existing fenced worker owns propagation. Concurrent local edits are observed on its next read; retries do not resend obsolete session parameters as current contact. |
| Operations and observability | Provider activation must verify hosted editing restrictions. Synchronization failures identify the organization without logging contact values. |

## Rollout and Rollback

Generate the billing contract, then deploy the existing approved schema before the new
entity/read API code. Keep payment actions disabled in this increment. Provider activation
later implements and verifies contact propagation and hosted restrictions before enabling
actions. Do not rewrite accepted RFCs or historical invoices. Reverting this source change
requires no contact data migration and makes no provider changes.

## Verification

- Cover organization contact with and without an account, changed contact versus stale
  provider snapshot, empty contact, tenant isolation and provider-owned address/tax data.
- Cover invoice criteria, currency-separated totals, subscription/catalog projections,
  authentication's existing subscription reads, and disabled hosted operations.
- Run gofmt, go build ./api/web-api/... ./pkg/errors, and compile-only go test -c for each
  changed package. Do not execute tests while the owner's test pause remains in effect.
- Run python3 bin/validate-rfc-layout and scoped git diff --check. Runtime verification
  and just agent-finalize remain required before release after the pause is lifted.

## Review and Approval

- Challenger: Codex /root/proto_contract_challenge
- Outcome: Approved
- Resolved findings: No blocking findings. Provider contact propagation and hosted editing restrictions remain prerequisites for later activation.
- Open questions: None
- Approval reference: Owner instructions "use org contact details" and "sure start"; independent report /tmp/rapida-rfc-0134-review.md records the reviewed content digest. This edit records approval metadata only.
