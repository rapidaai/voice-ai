// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package internal_billing_service

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	internal_entity "github.com/rapidaai/api/web-api/internal/entity"
	internal_service "github.com/rapidaai/api/web-api/internal/service"
	"github.com/rapidaai/pkg/connectors"
	pkg_errors "github.com/rapidaai/pkg/errors"
	"github.com/rapidaai/protos"
)

type billingTestPostgres struct {
	database *gorm.DB
}

func (*billingTestPostgres) Connect(context.Context) error { return nil }
func (*billingTestPostgres) Name() string                  { return "billing-test" }
func (*billingTestPostgres) IsConnected(context.Context) bool {
	return true
}
func (*billingTestPostgres) Disconnect(context.Context) error { return nil }
func (connector *billingTestPostgres) Query(ctx context.Context, query string, destination interface{}) error {
	return connector.DB(ctx).Raw(query).Scan(destination).Error
}
func (connector *billingTestPostgres) DB(ctx context.Context) *gorm.DB {
	if transaction, ok := connectors.PostgresTxFromContext(ctx); ok {
		return transaction.WithContext(ctx)
	}
	return connector.database.WithContext(ctx)
}

func newBillingServiceTest(t *testing.T) (internal_service.BillingService, *gorm.DB) {
	t.Helper()
	database, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared&_foreign_keys=on"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	statements := []string{
		`CREATE TABLE billing_plans (
			id integer primary key,
			name text not null,
			slug text not null,
			description text not null,
			is_default boolean not null,
			is_active boolean not null,
			sort_order integer not null,
			price_monthly integer not null,
			price_yearly integer not null,
			currency text not null,
			stripe_url text not null,
			purchase_mode text not null default 'NONE',
			provider_binding_id integer,
			provider_product_id text,
			metadata text not null default '{}',
			created_date datetime not null default current_timestamp,
			updated_date datetime
		)`,
		`CREATE TABLE billing_plan_quotas (
			id integer primary key,
			billing_plan_id integer not null,
			resource_type text not null,
			quota_limit integer not null,
			unit text not null,
			allowance_kind text not null default 'LIMITED',
			created_date datetime not null default current_timestamp,
			updated_date datetime
		)`,
		`CREATE TABLE billing_subscriptions (
			id integer primary key,
			organization_id integer not null,
			billing_plan_id integer not null,
			billing_interval text not null,
			current_period_start datetime not null default current_timestamp,
			current_period_end datetime,
			metadata text not null default '{}',
			created_date datetime not null default current_timestamp,
			updated_date datetime,
			status text not null,
			created_actor_type text,
			created_actor_id integer,
			updated_actor_type text,
			updated_actor_id integer,
			provider_binding_id integer,
			provider_subscription_id text,
			provider_price_id text,
			subscription_state text not null default 'UNLINKED',
			cancel_at_period_end boolean not null default false,
			pending_change_kind text,
			pending_billing_plan_id integer,
			pending_change_effective_at datetime,
			provider_synced_at datetime
		)`,
		`CREATE TABLE organizations (
			id integer primary key, contact text not null, contact_name text not null,
			contact_phone text not null, status text not null
		)`,
		`CREATE TABLE billing_accounts (
			id integer primary key, organization_id integer not null, provider_binding_id integer not null default 1,
			provider_customer_id text, customer_snapshot text not null default '{}',
			payment_method_snapshot text not null default '{}', tax_id_snapshot text not null default '[]', synced_at datetime
		)`,
		`CREATE TABLE billing_invoices (
			id integer primary key, organization_id integer not null, provider_invoice_id text not null,
			provider_subscription_id text, number text, status text not null, plan_name text not null default '',
			currency text not null default 'usd', subtotal integer not null default 0, tax integer,
			tax_status text not null default 'UNAVAILABLE', total integer not null default 0,
			amount_due integer not null default 0, amount_paid integer not null default 0,
			amount_remaining integer not null default 0, last_payment_attempt_failed boolean not null default false,
			payment_action_required boolean not null default false, period_start datetime, period_end datetime,
			issued_at datetime not null, due_at datetime, paid_at datetime, hosted_invoice_url text,
			invoice_pdf_url text, synced_at datetime not null default current_timestamp
		)`,
		`CREATE TABLE billing_operations (
			id integer primary key, organization_id integer not null, kind text not null, state text not null,
			reserves boolean not null, created_date datetime not null default current_timestamp
		)`,
		`CREATE TABLE billing_plan_prices (
			id integer primary key, billing_plan_id integer not null
		)`,
		`CREATE TABLE billing_provider_bindings (
			id integer primary key check (id = 1), provider text not null,
			provider_account_id text not null, environment text not null, livemode boolean not null,
			created_date datetime not null, created_actor_type text not null, created_actor_id integer,
			updated_actor_type text, updated_actor_id integer,
			check (created_actor_type = 'service' and created_actor_id is not null and created_actor_id > 0),
			check (updated_actor_type is null and updated_actor_id is null)
		)`,
		`CREATE TABLE billing_webhook_events (
			id integer primary key, provider_binding_id integer not null references billing_provider_bindings(id),
			provider_event_id text not null unique, type text not null, provider_object_id text not null,
			created datetime not null, received_at datetime not null, processed_at datetime,
			attempts integer not null default 0, outcome text not null default 'PENDING',
			next_attempt_at datetime, last_error text, created_actor_type text not null, created_actor_id integer,
			updated_actor_type text, updated_actor_id integer,
			check (created_actor_type = 'service' and created_actor_id is not null and created_actor_id > 0)
		)`,
		`INSERT INTO organizations(id, contact, contact_name, contact_phone, status) VALUES
			(10, 'current@example.com', 'Current contact', '+1 555 1234', 'ACTIVE'),
			(20, 'other@example.com', 'Other contact', '+1 555 5678', 'ACTIVE')`,
		`INSERT INTO billing_plans
			(id, name, slug, description, is_default, is_active, sort_order, price_monthly, price_yearly, currency, stripe_url)
		VALUES
			(100, 'Free', 'free', 'Free plan', true, true, 1, 0, 0, 'usd', ''),
			(200, 'Inactive', 'inactive', 'Inactive plan', false, false, 2, 100, 1000, 'usd', '')`,
		`INSERT INTO billing_plan_quotas (id, billing_plan_id, resource_type, quota_limit, unit) VALUES
			(102, 100, 'minutes', 1000, 'minute'),
			(101, 100, 'projects', 10, 'count')`,
		`INSERT INTO billing_subscriptions
			(id, organization_id, billing_plan_id, billing_interval, status, created_actor_type)
		VALUES
			(1000, 10, 100, 'monthly', 'ACTIVE', 'unknown'),
			(1001, 20, 100, 'monthly', 'ARCHIEVE', 'unknown')`,
	}
	for _, statement := range statements {
		if err := database.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	return NewBillingService(&billingTestPostgres{database: database}), database
}

func TestGetSubscriptionsLoadsActivePlansAndOrderedQuotas(t *testing.T) {
	service, _ := newBillingServiceTest(t)

	subscriptions, err := service.GetSubscriptions(context.Background(), []uint64{30, 10, 10, 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(subscriptions) != 1 {
		t.Fatalf("subscriptions = %+v", subscriptions)
	}
	subscription, ok := subscriptions[10]
	if !ok || subscription.OrganizationID != 10 || subscription.Plan.Id != 100 || subscription.Plan.Slug != "free" {
		t.Fatalf("subscription = %+v", subscription)
	}
	if len(subscription.Plan.Quotas) != 2 || subscription.Plan.Quotas[0].Id != 101 || subscription.Plan.Quotas[1].Id != 102 {
		t.Fatalf("quotas = %+v", subscription.Plan.Quotas)
	}
}

func TestGetSubscriptionsAllowsMissingAndEmptySelections(t *testing.T) {
	service, database := newBillingServiceTest(t)

	subscriptions, err := service.GetSubscriptions(context.Background(), []uint64{30})
	if err != nil || len(subscriptions) != 0 {
		t.Fatalf("missing subscriptions = %+v, error = %v", subscriptions, err)
	}
	if err := database.Exec("DROP TABLE billing_subscriptions").Error; err != nil {
		t.Fatal(err)
	}
	subscriptions, err = service.GetSubscriptions(context.Background(), nil)
	if err != nil || len(subscriptions) != 0 {
		t.Fatalf("empty subscriptions = %+v, error = %v", subscriptions, err)
	}
}

func TestGetSubscriptionsRejectsInvalidOrganizationIDs(t *testing.T) {
	service, database := newBillingServiceTest(t)
	if err := database.Exec("DROP TABLE billing_subscriptions").Error; err != nil {
		t.Fatal(err)
	}

	for _, organizationIDs := range [][]uint64{{0}, {uint64(math.MaxInt64) + 1}} {
		_, err := service.GetSubscriptions(context.Background(), organizationIDs)
		var invalid pkg_errors.BillingOrganizationSelectionInvalidError
		if !errors.As(err, &invalid) {
			t.Fatalf("GetSubscriptions(%v) error = %v", organizationIDs, err)
		}
	}
}

func TestGetSubscriptionsRejectsMissingOrInactivePlans(t *testing.T) {
	tests := []struct {
		name   string
		planID uint64
	}{
		{name: "missing", planID: 999},
		{name: "inactive", planID: 200},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service, database := newBillingServiceTest(t)
			if err := database.Exec("UPDATE billing_subscriptions SET billing_plan_id = ? WHERE organization_id = 10", test.planID).Error; err != nil {
				t.Fatal(err)
			}
			_, err := service.GetSubscriptions(context.Background(), []uint64{10})
			var invalid pkg_errors.BillingSubscriptionInvalidError
			if !errors.As(err, &invalid) {
				t.Fatalf("GetSubscriptions() error = %v", err)
			}
		})
	}
}

func TestGetSubscriptionsPreservesDatabaseFailure(t *testing.T) {
	service, database := newBillingServiceTest(t)
	if err := database.Exec("DROP TABLE billing_subscriptions").Error; err != nil {
		t.Fatal(err)
	}

	_, err := service.GetSubscriptions(context.Background(), []uint64{10})
	if err == nil || errors.As(err, new(pkg_errors.BillingSubscriptionInvalidError)) {
		t.Fatalf("GetSubscriptions() error = %v", err)
	}
}

func TestGetAllPlansIncludesActiveOfferedDefaultAndCurrentPlans(t *testing.T) {
	service, database := newBillingServiceTest(t)
	statements := []string{
		`INSERT INTO billing_plans (id,name,slug,description,is_default,is_active,sort_order,price_monthly,price_yearly,currency,stripe_url,purchase_mode) VALUES
			(300,'Scale','scale','Scale plan',false,true,3,50000,0,'usd','','SELF_SERVE'),
			(301,'Legacy','legacy','Current plan',false,true,3,100,0,'usd','','NONE'),
			(302,'Hidden','hidden','Hidden plan',false,true,4,0,0,'usd','','NONE'),
			(303,'Retired','retired','Retired plan',false,false,5,0,0,'usd','','SALES')`,
		`UPDATE billing_subscriptions SET billing_plan_id = 301 WHERE organization_id = 10`,
		`INSERT INTO billing_plan_quotas(id,billing_plan_id,resource_type,quota_limit,unit,allowance_kind) VALUES
			(3001,300,'users',0,'count','CUSTOM'),(3002,300,'projects',-1,'count','UNLIMITED')`,
	}
	for _, statement := range statements {
		if err := database.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	plans, err := service.GetAllPlans(context.Background(), 10)
	if err != nil || len(plans) != 3 || plans[0].Id != 100 || plans[1].Id != 300 || plans[2].Id != 301 {
		t.Fatalf("plans = %+v, error = %v", plans, err)
	}
	if len(plans[1].Quotas) != 2 || plans[1].Quotas[0].AllowanceKind != "CUSTOM" || plans[1].Quotas[1].AllowanceKind != "UNLIMITED" {
		t.Fatalf("quotas = %+v", plans[1].Quotas)
	}
	plans, err = service.GetAllPlans(context.Background(), 20)
	if err != nil || len(plans) != 2 || plans[0].Id != 100 || plans[1].Id != 300 {
		t.Fatalf("other tenant plans = %+v, error = %v", plans, err)
	}
	if err := database.Exec("UPDATE billing_plans SET is_active = false WHERE id IN (100,301)").Error; err != nil {
		t.Fatal(err)
	}
	plans, err = service.GetAllPlans(context.Background(), 10)
	if err != nil || len(plans) != 1 || plans[0].Id != 300 {
		t.Fatalf("inactive default/current plans = %+v, error = %v", plans, err)
	}
}

func TestGetSubscriptionProjectsStatePendingChangeAndNullableDates(t *testing.T) {
	service, database := newBillingServiceTest(t)
	if err := database.Exec(`UPDATE billing_subscriptions SET provider_binding_id = 1, provider_subscription_id = 'sub_10',
		subscription_state = 'ACTIVE', pending_change_kind = 'SCHEDULED_CHANGE', pending_billing_plan_id = 200,
		pending_change_effective_at = '2027-01-01 00:00:00' WHERE organization_id = 10`).Error; err != nil {
		t.Fatal(err)
	}
	subscription, err := service.GetSubscription(context.Background(), 10)
	if err != nil || subscription.OrganizationID != 10 || subscription.SubscriptionState != "ACTIVE" || subscription.Status != "ACTIVE" {
		t.Fatalf("subscription = %+v, error = %v", subscription, err)
	}
	if subscription.CurrentPeriodEnd != nil || !time.Time(subscription.UpdatedDate).IsZero() {
		t.Fatalf("nullable subscription fields = %+v", subscription)
	}
	if subscription.PendingChangeKind == nil || *subscription.PendingChangeKind != "SCHEDULED_CHANGE" || subscription.PendingPlan == nil || subscription.PendingPlan.Slug != "inactive" ||
		subscription.PendingChangeEffectiveAt == nil || !time.Time(*subscription.PendingChangeEffectiveAt).Equal(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("pending change = %+v", subscription.PendingChangeKind)
	}
	_, err = service.GetSubscription(context.Background(), 20)
	if !errors.As(err, new(pkg_errors.BillingNotFoundError)) {
		t.Fatalf("archived subscription error = %v", err)
	}
	if err := database.Exec("UPDATE billing_subscriptions SET pending_billing_plan_id = 999 WHERE organization_id = 10").Error; err != nil {
		t.Fatal(err)
	}
	_, err = service.GetSubscription(context.Background(), 10)
	if !errors.As(err, new(pkg_errors.BillingProjectionInvalidError)) {
		t.Fatalf("missing pending plan error = %v", err)
	}
}

func TestListInvoicesScopesFiltersPaginationAndTaxPresence(t *testing.T) {
	service, database := newBillingServiceTest(t)
	if err := database.Exec(`INSERT INTO billing_invoices
		(id,organization_id,provider_invoice_id,number,status,plan_name,currency,tax,tax_status,last_payment_attempt_failed,issued_at) VALUES
		(501,10,'invoice_plain','INV-1','OPEN','Scale','usd',NULL,'UNAVAILABLE',false,'2026-12-10 00:00:00'),
		(502,10,'invoice_failed','INV_%!2','OPEN','Scale_100%','jpy',0,'CALCULATED',true,'2026-12-10 00:00:00'),
		(503,20,'invoice_other','INV_%!2','OPEN','Scale_100%','usd',NULL,'UNAVAILABLE',true,'2026-12-11 00:00:00'),
		(504,10,'invoice_draft','INV-4','DRAFT','Scale','usd',NULL,'UNAVAILABLE',false,'2026-12-12 00:00:00'),
		(505,10,'invoice_old','INV-5','EXPIRED','Scale','usd',NULL,'UNAVAILABLE',false,'2026-11-30 00:00:00')`).Error; err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	filters := internal_service.BillingInvoiceQuery{IssuedFrom: &from, IssuedTo: &to}
	count, invoices, err := service.ListInvoices(context.Background(), 10, filters, &protos.Paginate{Page: 2, PageSize: 1})
	if err != nil || count != 2 || len(invoices) != 1 || invoices[0].ProviderInvoiceID != "invoice_plain" || invoices[0].Tax != nil {
		t.Fatalf("page = %+v, count = %d, error = %v", invoices, count, err)
	}
	filters.Number, filters.PlanName, filters.Status = "_%!", "_100%", "PAYMENT_FAILED"
	count, invoices, err = service.ListInvoices(context.Background(), 10, filters, &protos.Paginate{Page: 1, PageSize: 10})
	if err != nil || count != 1 || len(invoices) != 1 || invoices[0].ProviderInvoiceID != "invoice_failed" || invoices[0].Status != "OPEN" || !invoices[0].LastPaymentAttemptFailed {
		t.Fatalf("literal filters = %+v, count = %d, error = %v", invoices, count, err)
	}
	if invoices[0].Tax == nil || *invoices[0].Tax != 0 || invoices[0].Currency != "jpy" || invoices[0].PeriodEnd != nil || invoices[0].DueAt != nil {
		t.Fatalf("invoice tax and periods = %+v", invoices[0])
	}
	count, invoices, err = service.ListInvoices(context.Background(), 10, internal_service.BillingInvoiceQuery{Status: "OPEN"}, &protos.Paginate{Page: 1, PageSize: 10})
	if err != nil || count != 1 || len(invoices) != 1 || invoices[0].ProviderInvoiceID != "invoice_plain" {
		t.Fatalf("OPEN filter = %+v, count = %d, error = %v", invoices, count, err)
	}
	count, invoices, err = service.ListInvoices(context.Background(), 10, internal_service.BillingInvoiceQuery{Status: "EXPIRED", IssuedTo: &from}, &protos.Paginate{Page: 1, PageSize: 10})
	if err != nil || count != 1 || len(invoices) != 1 || invoices[0].ProviderInvoiceID != "invoice_old" {
		t.Fatalf("terminal invoice filter = %+v, count = %d, error = %v", invoices, count, err)
	}
}

func TestGetBillingOverviewUsesOrganizationContactWithoutAccount(t *testing.T) {
	service, database := newBillingServiceTest(t)
	at := time.Date(2027, 1, 1, 1, 30, 0, 0, time.FixedZone("IST", 19800))
	overview, err := service.GetBillingOverview(context.Background(), 10, at)
	if err != nil || overview.BillingDetails.Email != "current@example.com" || overview.BillingDetails.Name != "Current contact" || overview.BillingDetails.Phone != "+1 555 1234" {
		t.Fatalf("overview = %+v, error = %v", overview, err)
	}
	if overview.PaymentState != "NONE" || overview.UpcomingInvoiceState != "NONE" ||
		overview.DefaultPaymentMethod != nil || overview.SyncedAt != nil {
		t.Fatalf("unlinked overview = %+v", overview)
	}
	if !time.Time(overview.UsagePeriodStart).Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) ||
		!time.Time(*overview.UsagePeriodEnd).Equal(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("UTC usage period = %v to %v", overview.UsagePeriodStart, overview.UsagePeriodEnd)
	}
	if err := database.Exec("UPDATE organizations SET contact = '', contact_name = '', contact_phone = '' WHERE id = 10").Error; err != nil {
		t.Fatal(err)
	}
	overview, err = service.GetBillingOverview(context.Background(), 10, at)
	if err != nil || overview.BillingDetails.Email != "" || overview.BillingDetails.Name != "" || overview.BillingDetails.Phone != "" {
		t.Fatalf("empty organization contact = %+v, error = %v", overview, err)
	}
}

func TestGetBillingOverviewSeparatesContactAndProviderDisplaySnapshots(t *testing.T) {
	service, database := newBillingServiceTest(t)
	if err := database.Exec(`INSERT INTO billing_accounts(id,organization_id,provider_customer_id,customer_snapshot,payment_method_snapshot,tax_id_snapshot,synced_at) VALUES
		(1,10,'customer_10',
		'{"name":"stale contact","email":"stale@example.com","phone":"stale phone","address":{"line1":"1 Billing St","postalCode":"12345","country":"US","secret":"hidden-address-secret"}}',
		'{"type":"CARD","brand":"visa","last4":"1234","expMonth":12,"expYear":2028,"number":"hidden-full-card","displayLabel":"hidden-label"}',
		'[{"type":"eu_vat","value":"DE123456789","verification":"verified","secret":"hidden-tax-secret"}]', '2026-12-10 00:00:00'),
		(2,20,'customer_20','{"address":{"line1":"Other tenant address"}}','{}','[]',NULL)`).Error; err != nil {
		t.Fatal(err)
	}
	for _, contact := range []string{"current@example.com", ""} {
		if err := database.Exec("UPDATE organizations SET contact = ? WHERE id = 10", contact).Error; err != nil {
			t.Fatal(err)
		}
		overview, err := service.GetBillingOverview(context.Background(), 10, time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC))
		if err != nil || overview.BillingDetails.Email != contact || overview.BillingDetails.Name != "Current contact" || overview.BillingDetails.Phone != "+1 555 1234" {
			t.Fatalf("current contact = %+v, error = %v", overview, err)
		}
		if overview.BillingDetails.Address.Line1 != "1 Billing St" || overview.BillingDetails.Address.PostalCode != "12345" ||
			len(overview.BillingDetails.TaxIDs) != 1 || overview.BillingDetails.TaxIDs[0].Value != "DE123456789" || overview.SyncedAt == nil {
			t.Fatalf("provider details = %+v", overview.BillingDetails)
		}
		if overview.DefaultPaymentMethod.Type != "CARD" || overview.DefaultPaymentMethod.Last4 != "1234" || overview.DefaultPaymentMethod.DisplayLabel != "" {
			t.Fatalf("payment summary = %+v", overview.DefaultPaymentMethod)
		}
		encoded, err := json.Marshal(overview)
		if err != nil || strings.Contains(string(encoded), "hidden-") || strings.Contains(string(encoded), "stale") || strings.Contains(string(encoded), "Other tenant") {
			t.Fatalf("unexpected snapshot field in overview: %s, error = %v", encoded, err)
		}
	}
	if err := database.Exec(`UPDATE billing_accounts SET payment_method_snapshot =
		'{"type":"BANK_ACCOUNT","displayLabel":"•••• 4321","brand":"hidden-brand","last4":"9999","expMonth":10,"expYear":2030}' WHERE organization_id = 10`).Error; err != nil {
		t.Fatal(err)
	}
	overview, err := service.GetBillingOverview(context.Background(), 10, time.Now())
	if err != nil || overview.DefaultPaymentMethod.DisplayLabel != "•••• 4321" || overview.DefaultPaymentMethod.Brand != "" || overview.DefaultPaymentMethod.Last4 != "" || overview.DefaultPaymentMethod.ExpYear != 0 {
		t.Fatalf("non-card summary = %+v, error = %v", overview, err)
	}
	if err := database.Exec(`UPDATE billing_accounts SET payment_method_snapshot =
		'{"type":"BANK_ACCOUNT","displayLabel":"12345678901234"}' WHERE organization_id = 10`).Error; err != nil {
		t.Fatal(err)
	}
	_, err = service.GetBillingOverview(context.Background(), 10, time.Now())
	if !errors.As(err, new(pkg_errors.BillingProjectionInvalidError)) {
		t.Fatalf("unmasked payment snapshot error = %v", err)
	}
}

func TestGetBillingOverviewSeparatesCurrencyTotalsAndPendingOperations(t *testing.T) {
	service, database := newBillingServiceTest(t)
	statements := []string{
		`INSERT INTO billing_invoices
			(id,organization_id,provider_invoice_id,status,currency,amount_paid,amount_remaining,last_payment_attempt_failed,payment_action_required,issued_at,paid_at,hosted_invoice_url) VALUES
			(601,10,'paid_usd','PAID','usd',300,0,false,false,'2026-01-01 00:00:00+00:00','2026-01-01 00:00:00+00:00',NULL),
			(602,10,'paid_eur','PAID','eur',700,0,false,false,'2026-06-01 00:00:00+00:00','2026-06-01 00:00:00+00:00',NULL),
			(603,10,'paid_old','PAID','usd',900,0,false,false,'2025-12-31 23:59:59+00:00','2025-12-31 23:59:59+00:00',NULL),
			(604,10,'paid_next','PAID','usd',900,0,false,false,'2027-01-01 00:00:00+00:00','2027-01-01 00:00:00+00:00',NULL),
			(605,20,'paid_other','PAID','usd',900,0,false,false,'2026-06-01 00:00:00+00:00','2026-06-01 00:00:00+00:00',NULL),
			(606,10,'partial','OPEN','usd',200,500,false,false,'2026-12-10 00:00:00',NULL,NULL),
			(607,10,'failed','OPEN','usd',0,300,true,false,'2026-12-11 00:00:00',NULL,'https://pay.example/failed'),
			(608,10,'action','OPEN','eur',0,400,false,true,'2026-12-09 00:00:00',NULL,'https://pay.example/action'),
			(609,20,'other_open','OPEN','eur',0,900,true,true,'2026-12-12 00:00:00',NULL,'https://pay.example/other')`,
		`INSERT INTO billing_operations(id,organization_id,kind,state,reserves,created_date) VALUES
			(1,10,'checkout','NEEDS_OPERATOR',true,'2026-12-10 00:00:00'),
			(2,10,'management','OPEN',false,'2026-12-11 00:00:00'),
			(3,20,'checkout','OPEN',true,'2026-12-12 00:00:00')`,
	}
	for _, statement := range statements {
		if err := database.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	overview, err := service.GetBillingOverview(context.Background(), 10, time.Date(2027, 1, 1, 1, 30, 0, 0, time.FixedZone("IST", 19800)))
	if err != nil {
		t.Fatal(err)
	}
	if len(overview.PaidThisYear) != 2 || overview.PaidThisYear[0].Currency != "eur" || overview.PaidThisYear[0].AmountMinor != 700 ||
		overview.PaidThisYear[1].Currency != "usd" || overview.PaidThisYear[1].AmountMinor != 300 {
		t.Fatalf("paid totals = %+v", overview.PaidThisYear)
	}
	if len(overview.Outstanding) != 2 || overview.Outstanding[0].AmountRemaining.Currency != "eur" || overview.Outstanding[0].AmountRemaining.AmountMinor != 400 ||
		overview.Outstanding[1].AmountRemaining.Currency != "usd" || overview.Outstanding[1].AmountRemaining.AmountMinor != 800 ||
		overview.Outstanding[1].InvoiceCount != 2 || overview.Outstanding[1].PaymentFailedCount != 1 {
		t.Fatalf("outstanding = %+v", overview.Outstanding)
	}
	if overview.PaymentState != "REQUIRES_ACTION" || overview.ActionURL != "https://pay.example/action" ||
		overview.PendingOperation.Id != 1 || overview.PendingOperation.State != "NEEDS_OPERATOR" {
		t.Fatalf("attention state = %+v", overview)
	}
}

func TestGetBillingOverviewPreservesLinkedPeriodAndPreviewEligibility(t *testing.T) {
	for _, test := range []struct {
		state  string
		cancel bool
		want   string
	}{
		{state: "ACTIVE", want: "UNAVAILABLE"},
		{state: "PAST_DUE", want: "UNAVAILABLE"},
		{state: "ACTIVE", cancel: true, want: "NONE"},
		{state: "SUSPENDED", want: "NONE"},
		{state: "PAUSED", want: "NONE"},
		{state: "UNKNOWN", want: "NONE"},
	} {
		t.Run(test.state+test.want, func(t *testing.T) {
			service, database := newBillingServiceTest(t)
			if err := database.Exec(`UPDATE billing_subscriptions SET provider_binding_id = 1, provider_subscription_id = 'sub_10',
				subscription_state = ?, cancel_at_period_end = ?, current_period_start = '2026-12-15 00:00:00',
				current_period_end = '2027-01-15 00:00:00' WHERE organization_id = 10`, test.state, test.cancel).Error; err != nil {
				t.Fatal(err)
			}
			overview, err := service.GetBillingOverview(context.Background(), 10, time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC))
			if err != nil || overview.UpcomingInvoiceState != test.want {
				t.Fatalf("preview state = %+v, error = %v", overview, err)
			}
			if !time.Time(overview.UsagePeriodStart).Equal(time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)) ||
				!time.Time(*overview.UsagePeriodEnd).Equal(time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)) {
				t.Fatalf("linked usage period = %v to %v", overview.UsagePeriodStart, overview.UsagePeriodEnd)
			}
		})
	}
}

func TestGetBillingOverviewRejectsOverflowingMoneyTotals(t *testing.T) {
	for _, status := range []string{"PAID", "OPEN"} {
		t.Run(status, func(t *testing.T) {
			service, database := newBillingServiceTest(t)
			if err := database.Exec(`INSERT INTO billing_invoices
				(id,organization_id,provider_invoice_id,status,amount_paid,amount_remaining,issued_at,paid_at) VALUES
				(1,10,'huge_one',?,?,?,'2026-12-10 00:00:00','2026-12-10 00:00:00'),
				(2,10,'huge_two',?,?,?,'2026-12-10 00:00:00','2026-12-10 00:00:00')`,
				status, int64(math.MaxInt64), int64(math.MaxInt64), status, int64(1), int64(1)).Error; err != nil {
				t.Fatal(err)
			}
			overview, err := service.GetBillingOverview(context.Background(), 10, time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC))
			if err == nil || overview != nil {
				t.Fatalf("overflow returned overview = %+v, error = %v", overview, err)
			}
		})
	}
}

func TestBillingReadsPreserveDatabaseFailuresAndCancellation(t *testing.T) {
	for _, table := range []string{"organizations", "billing_accounts", "billing_invoices", "billing_operations"} {
		t.Run(table, func(t *testing.T) {
			service, database := newBillingServiceTest(t)
			if err := database.Exec("DROP TABLE " + table).Error; err != nil {
				t.Fatal(err)
			}
			_, err := service.GetBillingOverview(context.Background(), 10, time.Now())
			if err == nil || errors.As(err, new(pkg_errors.BillingNotFoundError)) {
				t.Fatalf("missing %s table error = %v", table, err)
			}
		})
	}
	service, _ := newBillingServiceTest(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := service.GetSubscription(ctx, 10); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled subscription error = %v", err)
	}
}

func TestProviderPersistenceHonorsCallerTransaction(t *testing.T) {
	_, database := newBillingServiceTest(t)
	service := NewBillingProviderService(&billingTestPostgres{database: database})
	tx := database.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	ctx := connectors.WithPostgresTx(context.Background(), tx)
	if _, err := service.CreateProviderBinding(ctx, "stripe", "acct_one", "test", false, 81); err != nil {
		t.Fatal(err)
	}
	binding, err := service.GetProviderBinding(ctx)
	if err != nil || binding.ProviderAccountID != "acct_one" {
		t.Fatalf("transaction binding=%v error=%v", binding, err)
	}
	if err := tx.Rollback().Error; err != nil {
		t.Fatal(err)
	}
	if _, err := service.GetProviderBinding(context.Background()); !errors.As(err, new(pkg_errors.BillingNotFoundError)) {
		t.Fatalf("rolled-back binding error = %v", err)
	}
}

func TestCreateProviderBindingReturnsWinningProvenanceAndPreservesPlans(t *testing.T) {
	_, database := newBillingServiceTest(t)
	for _, statement := range []string{
		"UPDATE billing_plans SET name = 'Launch', slug = 'launch' WHERE id = 100",
		"UPDATE billing_subscriptions SET billing_plan_id = 200 WHERE organization_id = 10",
	} {
		if err := database.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	service := NewBillingProviderService(&billingTestPostgres{database: database})
	if _, err := service.GetProviderBinding(context.Background()); !errors.As(err, new(pkg_errors.BillingNotFoundError)) {
		t.Fatalf("absent binding error = %v", err)
	}
	binding, err := service.CreateProviderBinding(context.Background(), "stripe", "acct_original", "test", false, 81)
	if err != nil || binding.ID != 1 || binding.CreatedActorType != "service" || binding.CreatedActorID != 81 ||
		binding.ProviderAccountID != "acct_original" || binding.Environment != "test" || binding.Livemode || time.Time(binding.CreatedDate).IsZero() {
		t.Fatalf("binding = %+v, error = %v", binding, err)
	}
	// Catalog validation belongs to the controller; persistence retains the winning binding.
	if err := database.Exec("UPDATE billing_plans SET is_default = false").Error; err != nil {
		t.Fatal(err)
	}
	again, err := service.CreateProviderBinding(context.Background(), "stripe", "acct_original", "test", false, 82)
	if err != nil || !reflect.DeepEqual(binding, again) {
		t.Fatalf("binding replay = %+v, original = %+v, error = %v", again, binding, err)
	}
	for _, test := range []struct {
		provider, account, environment string
		live                           bool
	}{
		{provider: "razorpay", account: "acct_original", environment: "test"},
		{provider: "stripe", account: "acct_changed", environment: "test"},
		{provider: "stripe", account: "acct_original", environment: "production"},
		{provider: "stripe", account: "acct_original", environment: "test", live: true},
	} {
		winner, err := service.CreateProviderBinding(context.Background(), test.provider, test.account, test.environment, test.live, 83)
		if err != nil || !reflect.DeepEqual(binding, winner) {
			t.Fatalf("conflict winner = %+v, original = %+v, error = %v", winner, binding, err)
		}
	}
	persisted, err := service.GetProviderBinding(context.Background())
	if err != nil || !reflect.DeepEqual(binding, persisted) {
		t.Fatalf("persisted binding = %+v, error = %v", persisted, err)
	}
	var subscription internal_entity.BillingSubscription
	if err := database.Where("organization_id = ?", 10).Take(&subscription).Error; err != nil {
		t.Fatal(err)
	}
	if subscription.BillingPlanID != 200 {
		t.Fatalf("binding reset existing plan: %+v", subscription)
	}
}

func TestConcurrentCreateProviderBindingReturnsOneWinningIdentity(t *testing.T) {
	for _, sameAccount := range []bool{true, false} {
		name := "different accounts"
		if sameAccount {
			name = "same account"
		}
		t.Run(name, func(t *testing.T) {
			_, database := newBillingServiceTest(t)
			if err := database.Exec("UPDATE billing_plans SET name = 'Launch', slug = 'launch' WHERE id = 100").Error; err != nil {
				t.Fatal(err)
			}
			connection, err := database.DB()
			if err != nil {
				t.Fatal(err)
			}
			connection.SetMaxOpenConns(1)
			service := NewBillingProviderService(&billingTestPostgres{database: database})
			accounts := []string{"acct_one", "acct_two"}
			if sameAccount {
				accounts[1] = accounts[0]
			}
			start := make(chan struct{})
			results := make(chan struct {
				binding *internal_entity.BillingProviderBinding
				err     error
			}, 2)
			var workers sync.WaitGroup
			for index, account := range accounts {
				workers.Add(1)
				go func(account string, actor uint64) {
					defer workers.Done()
					<-start
					binding, err := service.CreateProviderBinding(context.Background(), "stripe", account, "test", false, actor)
					results <- struct {
						binding *internal_entity.BillingProviderBinding
						err     error
					}{binding: binding, err: err}
				}(account, uint64(81+index))
			}
			close(start)
			workers.Wait()
			close(results)
			var winner *internal_entity.BillingProviderBinding
			for result := range results {
				if result.err != nil {
					t.Fatal(result.err)
				}
				if winner == nil {
					winner = result.binding
				} else if !reflect.DeepEqual(winner, result.binding) {
					t.Fatalf("conflicting winners: %+v and %+v", winner, result.binding)
				}
			}
			if winner == nil || (winner.ProviderAccountID != accounts[0] && winner.ProviderAccountID != accounts[1]) {
				t.Fatalf("winner = %+v", winner)
			}
			var count int64
			if err := database.Model(&internal_entity.BillingProviderBinding{}).Count(&count).Error; err != nil || count != 1 {
				t.Fatalf("binding count = %d, error = %v", count, err)
			}
		})
	}
}

func TestCreateProviderBindingPreservesDatabaseActorConstraint(t *testing.T) {
	_, database := newBillingServiceTest(t)
	service := NewBillingProviderService(&billingTestPostgres{database: database})
	if _, err := service.CreateProviderBinding(context.Background(), "stripe", "acct_one", "test", false, 0); !errors.As(err, new(pkg_errors.BillingProviderUnavailableError)) {
		t.Fatalf("database actor constraint error = %v", err)
	}
	var count int64
	if err := database.Model(&internal_entity.BillingProviderBinding{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("failed activation retained binding count = %d, error = %v", count, err)
	}
}

func TestRecordWebhookPreservesOriginalReceiptAcrossWorkerStates(t *testing.T) {
	for _, outcome := range []string{"PENDING", "RETRYING", "PROCESSED", "FAILED", "QUARANTINED"} {
		t.Run(outcome, func(t *testing.T) {
			_, database := newBillingServiceTest(t)
			if err := database.Exec("UPDATE billing_plans SET name = 'Launch', slug = 'launch' WHERE id = 100").Error; err != nil {
				t.Fatal(err)
			}
			service := NewBillingProviderService(&billingTestPostgres{database: database})
			if _, err := service.CreateProviderBinding(context.Background(), "stripe", "acct_one", "test", false, 81); err != nil {
				t.Fatal(err)
			}
			created := time.Date(2026, 12, 26, 9, 30, 0, 0, time.FixedZone("IST", 19800))
			inserted, err := service.RecordWebhook(context.Background(), 1, "evt_one", "invoice.paid", "in_one", created, 82)
			if err != nil || !inserted {
				t.Fatalf("first receipt inserted = %v, error = %v", inserted, err)
			}
			var event internal_entity.BillingWebhookEvent
			if err := database.Where("provider_event_id = ?", "evt_one").Take(&event).Error; err != nil {
				t.Fatal(err)
			}
			if event.ID == 0 || event.ProviderBindingID != 1 || event.Outcome != "PENDING" || event.Attempts != 0 ||
				event.CreatedActorType != "service" || event.CreatedActorID != 82 || event.ProcessedAt != nil ||
				!time.Time(event.Created).Equal(created.UTC()) || time.Time(event.ReceivedAt).IsZero() ||
				event.NextAttemptAt == nil || !time.Time(*event.NextAttemptAt).Equal(time.Time(event.ReceivedAt)) {
				t.Fatalf("initial receipt = %+v", event)
			}
			if outcome != "PENDING" {
				if err := database.Exec(`UPDATE billing_webhook_events SET outcome = ?, attempts = 3, last_error = 'retained retry context',
					updated_actor_type = 'service', updated_actor_id = 83 WHERE provider_event_id = 'evt_one'`, outcome).Error; err != nil {
					t.Fatal(err)
				}
				if outcome != "RETRYING" {
					if err := database.Exec(`UPDATE billing_webhook_events SET processed_at = '2026-12-26 05:00:00',
						next_attempt_at = NULL WHERE provider_event_id = 'evt_one'`).Error; err != nil {
						t.Fatal(err)
					}
				}
			}
			var before internal_entity.BillingWebhookEvent
			if err := database.Where("provider_event_id = ?", "evt_one").Take(&before).Error; err != nil {
				t.Fatal(err)
			}
			inserted, err = service.RecordWebhook(context.Background(), 1, "evt_one", "invoice.updated", "in_changed", created.Add(time.Hour), 99)
			if err != nil || inserted {
				t.Fatalf("duplicate inserted = %v, error = %v", inserted, err)
			}
			var after internal_entity.BillingWebhookEvent
			if err := database.Where("provider_event_id = ?", "evt_one").Take(&after).Error; err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(before, after) {
				t.Fatalf("duplicate changed receipt: before = %+v, after = %+v", before, after)
			}
		})
	}
}

func TestConcurrentRecordWebhookKeepsOneReceipt(t *testing.T) {
	_, database := newBillingServiceTest(t)
	if err := database.Exec("UPDATE billing_plans SET name = 'Launch', slug = 'launch' WHERE id = 100").Error; err != nil {
		t.Fatal(err)
	}
	connection, err := database.DB()
	if err != nil {
		t.Fatal(err)
	}
	connection.SetMaxOpenConns(1)
	service := NewBillingProviderService(&billingTestPostgres{database: database})
	if _, err := service.CreateProviderBinding(context.Background(), "stripe", "acct_one", "test", false, 81); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan struct {
		inserted bool
		err      error
	}, 2)
	var workers sync.WaitGroup
	for actor := uint64(82); actor <= 83; actor++ {
		workers.Add(1)
		go func(actor uint64) {
			defer workers.Done()
			<-start
			inserted, err := service.RecordWebhook(context.Background(), 1, "evt_same", "invoice.paid", "in_same", time.Date(2026, 12, 26, 5, 0, 0, 0, time.UTC), actor)
			results <- struct {
				inserted bool
				err      error
			}{inserted: inserted, err: err}
		}(actor)
	}
	close(start)
	workers.Wait()
	close(results)
	insertedCount := 0
	for result := range results {
		if result.err != nil {
			t.Fatal(result.err)
		}
		if result.inserted {
			insertedCount++
		}
	}
	var count int64
	if err := database.Model(&internal_entity.BillingWebhookEvent{}).Count(&count).Error; err != nil || count != 1 || insertedCount != 1 {
		t.Fatalf("receipt count = %d, inserted count = %d, error = %v", count, insertedCount, err)
	}
}

func TestProviderPersistencePreservesDatabaseFailuresAndCancellation(t *testing.T) {
	_, database := newBillingServiceTest(t)
	service := NewBillingProviderService(&billingTestPostgres{database: database})
	if inserted, err := service.RecordWebhook(context.Background(), 99, "evt_missing_binding", "invoice.paid", "in_one", time.Now(), 81); inserted || !errors.As(err, new(pkg_errors.BillingWebhookRecordingError)) {
		t.Fatalf("missing binding receipt inserted = %v, error = %v", inserted, err)
	}
	if err := database.Exec("DROP TABLE billing_webhook_events").Error; err != nil {
		t.Fatal(err)
	}
	if inserted, err := service.RecordWebhook(context.Background(), 1, "evt_failed", "invoice.paid", "in_one", time.Now(), 81); inserted || !errors.As(err, new(pkg_errors.BillingWebhookRecordingError)) {
		t.Fatalf("database failure inserted = %v, error = %v", inserted, err)
	}
	if err := database.Exec("DROP TABLE billing_provider_bindings").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := service.GetProviderBinding(context.Background()); !errors.As(err, new(pkg_errors.BillingProviderUnavailableError)) {
		t.Fatalf("binding query error = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := service.GetProviderBinding(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled binding query error = %v", err)
	}
	if _, err := service.CreateProviderBinding(ctx, "stripe", "acct_one", "test", false, 81); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled binding error = %v", err)
	}
	if _, err := service.RecordWebhook(ctx, 1, "evt_canceled", "invoice.paid", "in_one", time.Now(), 81); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled receipt error = %v", err)
	}
}
