// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package internal_entity

import (
	"gorm.io/gorm"

	gorm_model "github.com/rapidaai/pkg/models/gorm"
	gorm_generator "github.com/rapidaai/pkg/models/gorm/generators"
	gorm_types "github.com/rapidaai/pkg/models/gorm/types"
)

// BillingPlan is one platform billing tier.
type BillingPlan struct {
	gorm_model.Audited
	gorm_model.ActorAudit

	Name              string              `json:"name" gorm:"column:name;type:varchar(100);not null"`
	Slug              string              `json:"slug" gorm:"column:slug;type:varchar(50);not null"`
	Description       string              `json:"description" gorm:"column:description;type:text;not null;default:''"`
	IsDefault         bool                `json:"isDefault" gorm:"column:is_default;type:boolean;not null;default:false"`
	IsActive          bool                `json:"isActive" gorm:"column:is_active;type:boolean;not null;default:true"`
	SortOrder         int32               `json:"sortOrder" gorm:"column:sort_order;type:integer;not null;default:0"`
	PriceMonthly      int64               `json:"priceMonthly" gorm:"column:price_monthly;type:bigint;not null;default:0"`
	PriceYearly       int64               `json:"priceYearly" gorm:"column:price_yearly;type:bigint;not null;default:0"`
	Currency          string              `json:"currency" gorm:"column:currency;type:varchar(10);not null;default:'usd'"`
	StripeURL         string              `json:"stripeUrl" gorm:"column:stripe_url;type:text;not null;default:''"`
	PurchaseMode      string              `json:"-" gorm:"column:purchase_mode;type:varchar(20);not null;default:'NONE'"`
	ProviderBindingID *uint64             `json:"-" gorm:"column:provider_binding_id;type:bigint"`
	ProviderProductID *string             `json:"-" gorm:"column:provider_product_id;type:varchar(255)"`
	Quotas            []*BillingPlanQuota `json:"quotas,omitempty" gorm:"foreignKey:BillingPlanID;references:Id"`
}

// TableName returns the billing plan persistence table.
func (BillingPlan) TableName() string {
	return "billing_plans"
}

// BillingPlanQuota is one resource allowance owned by a BillingPlan.
type BillingPlanQuota struct {
	gorm_model.Audited
	gorm_model.ActorAudit

	BillingPlanID uint64 `json:"billingPlanId" gorm:"column:billing_plan_id;type:bigint;not null"`
	ResourceType  string `json:"resourceType" gorm:"column:resource_type;type:varchar(100);not null"`
	QuotaLimit    int64  `json:"quotaLimit" gorm:"column:quota_limit;type:bigint;not null"`
	Unit          string `json:"unit" gorm:"column:unit;type:varchar(32);not null"`
	AllowanceKind string `json:"allowanceKind" gorm:"column:allowance_kind;type:varchar(20);not null"`
}

// TableName returns the billing plan quota persistence table.
func (BillingPlanQuota) TableName() string {
	return "billing_plan_quotas"
}

// BillingSubscription binds one Organization to its current BillingPlan.
type BillingSubscription struct {
	gorm_model.Audited
	gorm_model.Mutable

	OrganizationID           uint64                  `json:"organizationId" gorm:"column:organization_id;type:bigint;not null"`
	BillingPlanID            uint64                  `json:"billingPlanId" gorm:"column:billing_plan_id;type:bigint;not null"`
	BillingInterval          string                  `json:"billingInterval" gorm:"column:billing_interval;type:varchar(20);not null;default:'monthly'"`
	CurrentPeriodStart       gorm_model.TimeWrapper  `json:"currentPeriodStart" gorm:"column:current_period_start;type:timestamp;not null"`
	CurrentPeriodEnd         *gorm_model.TimeWrapper `json:"currentPeriodEnd" gorm:"column:current_period_end;type:timestamp"`
	Metadata                 gorm_types.InterfaceMap `json:"metadata" gorm:"column:metadata;type:jsonb;not null;default:'{}'"`
	ProviderBindingID        *uint64                 `json:"-" gorm:"column:provider_binding_id;type:bigint"`
	ProviderSubscriptionID   *string                 `json:"-" gorm:"column:provider_subscription_id;type:varchar(255)"`
	ProviderPriceID          *string                 `json:"-" gorm:"column:provider_price_id;type:varchar(255)"`
	SubscriptionState        string                  `json:"subscriptionState" gorm:"column:subscription_state;type:varchar(32);not null;default:'UNLINKED'"`
	CancelAtPeriodEnd        bool                    `json:"cancelAtPeriodEnd" gorm:"column:cancel_at_period_end;type:boolean;not null;default:false"`
	PendingChangeKind        *string                 `json:"pendingChangeKind,omitempty" gorm:"column:pending_change_kind;type:varchar(32)"`
	PendingBillingPlanID     *uint64                 `json:"pendingBillingPlanId,omitempty" gorm:"column:pending_billing_plan_id;type:bigint"`
	PendingChangeEffectiveAt *gorm_model.TimeWrapper `json:"pendingChangeEffectiveAt,omitempty" gorm:"column:pending_change_effective_at;type:timestamp"`
	ProviderSyncedAt         *gorm_model.TimeWrapper `json:"-" gorm:"column:provider_synced_at;type:timestamp"`
	PendingPlan              *BillingPlan            `json:"-" gorm:"foreignKey:PendingBillingPlanID;references:Id"`
	Plan                     *BillingPlan            `json:"plan,omitempty" gorm:"foreignKey:BillingPlanID;references:Id"`
}

// TableName returns the Organization billing subscription persistence table.
func (BillingSubscription) TableName() string {
	return "billing_subscriptions"
}

// BillingProviderBinding records the immutable deployment payment provenance.
type BillingProviderBinding struct {
	gorm_model.ActorAudit

	ID                uint64                 `json:"-" gorm:"column:id;type:bigint;primaryKey;autoIncrement:false;default:1;<-:create"`
	Provider          string                 `json:"-" gorm:"column:provider;type:varchar(20);not null;<-:create"`
	ProviderAccountID string                 `json:"-" gorm:"column:provider_account_id;type:varchar(255);not null;<-:create"`
	Environment       string                 `json:"-" gorm:"column:environment;type:varchar(255);not null;<-:create"`
	Livemode          bool                   `json:"-" gorm:"column:livemode;type:boolean;not null;<-:create"`
	CreatedDate       gorm_model.TimeWrapper `json:"-" gorm:"column:created_date;type:timestamp;not null;default:(CURRENT_TIMESTAMP AT TIME ZONE 'UTC');<-:create"`
}

// TableName returns the deployment payment provenance table.
func (BillingProviderBinding) TableName() string { return "billing_provider_bindings" }

// BillingAccount owns one organization's provider customer and display snapshots.
type BillingAccount struct {
	gorm_model.Audited
	gorm_model.ActorAudit

	OrganizationID        uint64                    `json:"organizationId" gorm:"column:organization_id;type:bigint;not null;<-:create"`
	ProviderBindingID     uint64                    `json:"-" gorm:"column:provider_binding_id;type:bigint;not null;default:1;<-:create"`
	ProviderCustomerID    *string                   `json:"-" gorm:"column:provider_customer_id;type:varchar(255)"`
	CustomerSnapshot      gorm_types.InterfaceMap   `json:"-" gorm:"column:customer_snapshot;type:jsonb;not null;default:'{}'"`
	PaymentMethodSnapshot gorm_types.InterfaceMap   `json:"-" gorm:"column:payment_method_snapshot;type:jsonb;not null;default:'{}'"`
	TaxIDSnapshot         []gorm_types.InterfaceMap `json:"-" gorm:"column:tax_id_snapshot;type:jsonb;serializer:json;not null;default:'[]'"`
	SyncedAt              *gorm_model.TimeWrapper   `json:"syncedAt,omitempty" gorm:"column:synced_at;type:timestamp"`
}

// TableName returns the organization billing account table.
func (BillingAccount) TableName() string { return "billing_accounts" }

// BillingPlanPrice maps one catalog interval to a verified provider price or sales display price.
type BillingPlanPrice struct {
	gorm_model.Audited
	gorm_model.ActorAudit

	BillingPlanID     uint64  `json:"billingPlanId" gorm:"column:billing_plan_id;type:bigint;not null"`
	BillingInterval   string  `json:"billingInterval" gorm:"column:billing_interval;type:varchar(20);not null"`
	Currency          string  `json:"currency" gorm:"column:currency;type:varchar(10);not null"`
	UnitAmount        int64   `json:"unitAmount" gorm:"column:unit_amount;type:bigint;not null"`
	ProviderBindingID *uint64 `json:"-" gorm:"column:provider_binding_id;type:bigint"`
	ProviderPriceID   *string `json:"-" gorm:"column:provider_price_id;type:varchar(255)"`
	Active            bool    `json:"active" gorm:"column:active;type:boolean;not null;default:true"`
}

// TableName returns the internal billing price mapping table.
func (BillingPlanPrice) TableName() string { return "billing_plan_prices" }

// BillingInvoice is the organization's issued invoice-header projection.
type BillingInvoice struct {
	gorm_model.Audited
	gorm_model.ActorAudit

	OrganizationID           uint64                  `json:"organizationId" gorm:"column:organization_id;type:bigint;not null"`
	ProviderInvoiceID        string                  `json:"-" gorm:"column:provider_invoice_id;type:varchar(255);not null"`
	ProviderSubscriptionID   *string                 `json:"-" gorm:"column:provider_subscription_id;type:varchar(255)"`
	Number                   *string                 `json:"number,omitempty" gorm:"column:number;type:varchar(255)"`
	Status                   string                  `json:"status" gorm:"column:status;type:varchar(32);not null"`
	PlanName                 string                  `json:"planName" gorm:"column:plan_name;type:varchar(100);not null;default:''"`
	Currency                 string                  `json:"currency" gorm:"column:currency;type:varchar(10);not null"`
	Subtotal                 int64                   `json:"subtotal" gorm:"column:subtotal;type:bigint;not null"`
	Tax                      *int64                  `json:"tax,omitempty" gorm:"column:tax;type:bigint"`
	TaxStatus                string                  `json:"taxStatus" gorm:"column:tax_status;type:varchar(32);not null"`
	Total                    int64                   `json:"total" gorm:"column:total;type:bigint;not null"`
	AmountDue                int64                   `json:"amountDue" gorm:"column:amount_due;type:bigint;not null"`
	AmountPaid               int64                   `json:"amountPaid" gorm:"column:amount_paid;type:bigint;not null"`
	AmountRemaining          int64                   `json:"amountRemaining" gorm:"column:amount_remaining;type:bigint;not null"`
	LastPaymentAttemptFailed bool                    `json:"-" gorm:"column:last_payment_attempt_failed;type:boolean;not null;default:false"`
	PaymentActionRequired    bool                    `json:"-" gorm:"column:payment_action_required;type:boolean;not null;default:false"`
	PeriodStart              *gorm_model.TimeWrapper `json:"periodStart,omitempty" gorm:"column:period_start;type:timestamp"`
	PeriodEnd                *gorm_model.TimeWrapper `json:"periodEnd,omitempty" gorm:"column:period_end;type:timestamp"`
	IssuedAt                 gorm_model.TimeWrapper  `json:"issuedAt" gorm:"column:issued_at;type:timestamp;not null"`
	DueAt                    *gorm_model.TimeWrapper `json:"dueAt,omitempty" gorm:"column:due_at;type:timestamp"`
	PaidAt                   *gorm_model.TimeWrapper `json:"paidAt,omitempty" gorm:"column:paid_at;type:timestamp"`
	HostedInvoiceURL         *string                 `json:"hostedInvoiceUrl,omitempty" gorm:"column:hosted_invoice_url;type:text"`
	InvoicePDFURL            *string                 `json:"invoicePdfUrl,omitempty" gorm:"column:invoice_pdf_url;type:text"`
	SyncedAt                 gorm_model.TimeWrapper  `json:"syncedAt" gorm:"column:synced_at;type:timestamp;not null"`
}

// TableName returns the issued invoice projection table.
func (BillingInvoice) TableName() string { return "billing_invoices" }

// BillingOperation retains an organization-scoped hosted billing request and replay outcome.
type BillingOperation struct {
	gorm_model.Audited
	gorm_model.ActorAudit

	OrganizationID    uint64                   `json:"-" gorm:"column:organization_id;type:bigint;not null;<-:create"`
	ProviderBindingID uint64                   `json:"-" gorm:"column:provider_binding_id;type:bigint;not null;default:1;<-:create"`
	Kind              string                   `json:"kind" gorm:"column:kind;type:varchar(20);not null;<-:create"`
	IdempotencyKey    string                   `json:"-" gorm:"column:idempotency_key;type:uuid;not null;<-:create"`
	RequestHash       string                   `json:"-" gorm:"column:request_hash;type:varchar(64);not null;<-:create"`
	Request           gorm_types.InterfaceMap  `json:"-" gorm:"column:request;type:jsonb;not null;<-:create"`
	State             string                   `json:"state" gorm:"column:state;type:varchar(32);not null;default:'OPEN'"`
	Reserves          bool                     `json:"-" gorm:"column:reserves;type:boolean;not null;<-:create"`
	FailedEffect      *string                  `json:"-" gorm:"column:failed_effect;type:varchar(32)"`
	Result            *gorm_types.InterfaceMap `json:"-" gorm:"column:result;type:jsonb"`
	ResultExpiresAt   *gorm_model.TimeWrapper  `json:"-" gorm:"column:result_expires_at;type:timestamp"`
	Error             *gorm_types.InterfaceMap `json:"-" gorm:"column:error;type:jsonb"`
}

// TableName returns the durable hosted billing operation table.
func (BillingOperation) TableName() string { return "billing_operations" }

// BillingOperationEffect retains one provider call's immutable request and first-attempt time.
type BillingOperationEffect struct {
	gorm_model.ActorAudit

	OperationID      uint64                  `json:"-" gorm:"column:operation_id;type:bigint;primaryKey;autoIncrement:false;not null;<-:create"`
	Effect           string                  `json:"-" gorm:"column:effect;type:varchar(32);primaryKey;not null;<-:create"`
	IdempotencyKey   string                  `json:"-" gorm:"column:idempotency_key;type:varchar(255);not null;<-:create"`
	Request          gorm_types.InterfaceMap `json:"-" gorm:"column:request;type:jsonb;not null;<-:create"`
	FirstAttemptedAt gorm_model.TimeWrapper  `json:"-" gorm:"column:first_attempted_at;type:timestamp;not null;default:(CURRENT_TIMESTAMP AT TIME ZONE 'UTC');<-:create"`
	Attempts         int32                   `json:"-" gorm:"column:attempts;type:integer;not null;default:1"`
	Outcome          string                  `json:"-" gorm:"column:outcome;type:varchar(20);not null;default:'ATTEMPTED'"`
	ProviderObjectID *string                 `json:"-" gorm:"column:provider_object_id;type:varchar(255)"`
	LastError        *string                 `json:"-" gorm:"column:last_error;type:text"`
}

// TableName returns the provider effect replay-history table.
func (BillingOperationEffect) TableName() string { return "billing_operation_effects" }

// BillingWebhookEvent retains verified event identity and retry state without a payload.
type BillingWebhookEvent struct {
	gorm_model.ActorAudit

	ID                uint64                  `json:"-" gorm:"column:id;type:bigint;primaryKey;autoIncrement:false;<-:create"`
	ProviderBindingID uint64                  `json:"-" gorm:"column:provider_binding_id;type:bigint;not null;default:1;<-:create"`
	ProviderEventID   string                  `json:"-" gorm:"column:provider_event_id;type:varchar(255);not null;<-:create"`
	Type              string                  `json:"-" gorm:"column:type;type:varchar(255);not null;<-:create"`
	ProviderObjectID  string                  `json:"-" gorm:"column:provider_object_id;type:varchar(255);not null;<-:create"`
	Created           gorm_model.TimeWrapper  `json:"-" gorm:"column:created;type:timestamp;not null;<-:create"`
	ReceivedAt        gorm_model.TimeWrapper  `json:"-" gorm:"column:received_at;type:timestamp;not null;default:(CURRENT_TIMESTAMP AT TIME ZONE 'UTC');<-:create"`
	ProcessedAt       *gorm_model.TimeWrapper `json:"-" gorm:"column:processed_at;type:timestamp"`
	Attempts          int32                   `json:"-" gorm:"column:attempts;type:integer;not null;default:0"`
	Outcome           string                  `json:"-" gorm:"column:outcome;type:varchar(20);not null;default:'PENDING'"`
	NextAttemptAt     *gorm_model.TimeWrapper `json:"-" gorm:"column:next_attempt_at;type:timestamp;default:(CURRENT_TIMESTAMP AT TIME ZONE 'UTC')"`
	LastError         *string                 `json:"-" gorm:"column:last_error;type:text"`
}

// TableName returns the verified billing event inbox table.
func (BillingWebhookEvent) TableName() string { return "billing_webhook_events" }

// BeforeCreate allocates a local event ID without changing provider event time.
func (event *BillingWebhookEvent) BeforeCreate(_ *gorm.DB) error {
	if event.ID == 0 {
		event.ID = gorm_generator.ID()
	}
	return nil
}

// BillingOverview combines the organization's local billing records and display summaries.
type BillingOverview struct {
	Subscription         *BillingSubscription       `json:"subscription"`
	PaymentState         string                     `json:"paymentState"`
	ActionURL            string                     `json:"actionUrl"`
	DefaultPaymentMethod *BillingPaymentMethod      `json:"defaultPaymentMethod,omitempty"`
	BillingDetails       *BillingDetails            `json:"billingDetails"`
	UpcomingInvoiceState string                     `json:"upcomingInvoiceState"`
	PaidThisYear         []*BillingMoney            `json:"paidThisYear"`
	Outstanding          []*BillingOutstandingTotal `json:"outstanding"`
	SyncedAt             *gorm_model.TimeWrapper    `json:"syncedAt,omitempty"`
	PendingOperation     *BillingOperation          `json:"pendingOperation,omitempty"`
	UsagePeriodStart     gorm_model.TimeWrapper     `json:"usagePeriodStart"`
	UsagePeriodEnd       *gorm_model.TimeWrapper    `json:"usagePeriodEnd,omitempty"`
}

// BillingMoney retains integer minor units and their currency.
type BillingMoney struct {
	AmountMinor int64  `json:"amountMinor"`
	Currency    string `json:"currency"`
}

// BillingOutstandingTotal groups open invoice balances by currency.
type BillingOutstandingTotal struct {
	AmountRemaining    *BillingMoney `json:"amountRemaining"`
	InvoiceCount       uint32        `json:"invoiceCount"`
	PaymentFailedCount uint32        `json:"paymentFailedCount"`
}

// BillingDetails uses organization contact fields alongside provider address and tax records.
type BillingDetails struct {
	Email   string                `json:"email"`
	Name    string                `json:"name"`
	Phone   string                `json:"phone"`
	Address *BillingPostalAddress `json:"address,omitempty"`
	TaxIDs  []*BillingTaxID       `json:"taxIds"`
}

// BillingPostalAddress contains the address displayed on invoices.
type BillingPostalAddress struct {
	Line1      string `json:"line1"`
	Line2      string `json:"line2"`
	City       string `json:"city"`
	State      string `json:"state"`
	PostalCode string `json:"postalCode"`
	Country    string `json:"country"`
}

// BillingTaxID contains a customer tax registration and its verification state.
type BillingTaxID struct {
	Type         string `json:"type"`
	Value        string `json:"value"`
	Verification string `json:"verification"`
}

// BillingPaymentMethod contains only masked payment details suitable for display.
type BillingPaymentMethod struct {
	Type         string `json:"type"`
	Brand        string `json:"brand"`
	Last4        string `json:"last4"`
	ExpMonth     int32  `json:"expMonth"`
	ExpYear      int32  `json:"expYear"`
	DisplayLabel string `json:"displayLabel"`
}

// BillingAddon describes a catalog add-on without provider identifiers.
type BillingAddon struct {
	ID           uint64              `json:"id"`
	Name         string              `json:"name"`
	Slug         string              `json:"slug"`
	Description  string              `json:"description"`
	IsActive     bool                `json:"isActive"`
	SortOrder    int32               `json:"sortOrder"`
	PriceMonthly int64               `json:"priceMonthly"`
	PriceYearly  int64               `json:"priceYearly"`
	Currency     string              `json:"currency"`
	Quotas       []*BillingPlanQuota `json:"quotas"`
}
