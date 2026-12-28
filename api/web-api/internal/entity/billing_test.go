// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package internal_entity

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	gorm_model "github.com/rapidaai/pkg/models/gorm"
	gorm_types "github.com/rapidaai/pkg/models/gorm/types"
	"gorm.io/gorm/schema"
)

func TestBillingTableNames(t *testing.T) {
	tests := []struct {
		name string
		got  string
		want string
	}{
		{name: "plan", got: (BillingPlan{}).TableName(), want: "billing_plans"},
		{name: "quota", got: (BillingPlanQuota{}).TableName(), want: "billing_plan_quotas"},
		{name: "subscription", got: (BillingSubscription{}).TableName(), want: "billing_subscriptions"},
		{name: "binding", got: (BillingProviderBinding{}).TableName(), want: "billing_provider_bindings"},
		{name: "account", got: (BillingAccount{}).TableName(), want: "billing_accounts"},
		{name: "price", got: (BillingPlanPrice{}).TableName(), want: "billing_plan_prices"},
		{name: "invoice", got: (BillingInvoice{}).TableName(), want: "billing_invoices"},
		{name: "operation", got: (BillingOperation{}).TableName(), want: "billing_operations"},
		{name: "effect", got: (BillingOperationEffect{}).TableName(), want: "billing_operation_effects"},
		{name: "webhook", got: (BillingWebhookEvent{}).TableName(), want: "billing_webhook_events"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.got != test.want {
				t.Fatalf("TableName() = %q, want %q", test.got, test.want)
			}
		})
	}
}

func TestBillingAuditOwnership(t *testing.T) {
	for _, entity := range []any{BillingPlan{}, BillingPlanQuota{}, BillingSubscription{}, BillingAccount{}, BillingPlanPrice{}, BillingInvoice{}, BillingOperation{}} {
		entityType := reflect.TypeOf(entity)
		audited, ok := entityType.FieldByName("Audited")
		if !ok || !audited.Anonymous || audited.Type != reflect.TypeOf(gorm_model.Audited{}) {
			t.Fatalf("%s must embed gorm_model.Audited", entityType.Name())
		}
		mutable, hasMutable := entityType.FieldByName("Mutable")
		actorAudit, hasActorAudit := entityType.FieldByName("ActorAudit")
		if entityType.Name() == "BillingSubscription" {
			if !hasMutable || !mutable.Anonymous || mutable.Type != reflect.TypeOf(gorm_model.Mutable{}) {
				t.Fatal("BillingSubscription must embed gorm_model.Mutable")
			}
			if hasActorAudit {
				t.Fatal("BillingSubscription must not duplicate Mutable actor fields with ActorAudit")
			}
		} else {
			if hasMutable {
				t.Fatalf("%s must not embed gorm_model.Mutable", entityType.Name())
			}
			if !hasActorAudit || !actorAudit.Anonymous || actorAudit.Type != reflect.TypeOf(gorm_model.ActorAudit{}) {
				t.Fatalf("%s must embed gorm_model.ActorAudit", entityType.Name())
			}
		}
	}
}

func TestBillingCatalogJSONHidesActorAudit(t *testing.T) {
	audit := gorm_model.ActorAudit{
		CreatedActorType: "user",
		CreatedActorID:   41,
		UpdatedActorType: "service",
		UpdatedActorID:   42,
	}
	tests := []struct {
		name   string
		entity any
		key    string
		value  string
	}{
		{name: "plan", entity: BillingPlan{ActorAudit: audit, Name: "Scale"}, key: "name", value: "Scale"},
		{name: "quota", entity: BillingPlanQuota{ActorAudit: audit, ResourceType: "connected_minutes"}, key: "resourceType", value: "connected_minutes"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := json.Marshal(test.entity)
			if err != nil {
				t.Fatal(err)
			}
			var value map[string]any
			if err := json.Unmarshal(encoded, &value); err != nil {
				t.Fatal(err)
			}
			if value[test.key] != test.value {
				t.Fatalf("%s = %v, want %q", test.key, value[test.key], test.value)
			}
			for key := range value {
				if strings.Contains(strings.ToLower(key), "actor") {
					t.Fatalf("catalog JSON exposes actor field %q", key)
				}
			}
			if _, exists := value["status"]; exists {
				t.Fatal("ActorAudit must not add a record status to catalog JSON")
			}
		})
	}
}

func TestBillingPersistedColumnsAndAssociations(t *testing.T) {
	tests := []struct {
		entity any
		fields map[string]string
	}{
		{
			entity: BillingPlan{},
			fields: map[string]string{
				"Name": "name", "Slug": "slug", "Description": "description", "IsDefault": "is_default",
				"IsActive": "is_active", "SortOrder": "sort_order", "PriceMonthly": "price_monthly",
				"PriceYearly": "price_yearly", "Currency": "currency", "StripeURL": "stripe_url",
				"PurchaseMode": "purchase_mode", "ProviderBindingID": "provider_binding_id", "ProviderProductID": "provider_product_id",
			},
		},
		{
			entity: BillingPlanQuota{},
			fields: map[string]string{
				"BillingPlanID": "billing_plan_id", "ResourceType": "resource_type", "QuotaLimit": "quota_limit", "Unit": "unit",
				"AllowanceKind": "allowance_kind",
			},
		},
		{
			entity: BillingSubscription{},
			fields: map[string]string{
				"OrganizationID": "organization_id", "BillingPlanID": "billing_plan_id", "BillingInterval": "billing_interval",
				"CurrentPeriodStart": "current_period_start", "CurrentPeriodEnd": "current_period_end", "Metadata": "metadata",
				"ProviderBindingID": "provider_binding_id", "ProviderSubscriptionID": "provider_subscription_id",
				"ProviderPriceID": "provider_price_id", "SubscriptionState": "subscription_state", "CancelAtPeriodEnd": "cancel_at_period_end",
				"PendingChangeKind": "pending_change_kind", "PendingBillingPlanID": "pending_billing_plan_id",
				"PendingChangeEffectiveAt": "pending_change_effective_at", "ProviderSyncedAt": "provider_synced_at",
			},
		},
	}

	for _, test := range tests {
		entityType := reflect.TypeOf(test.entity)
		for fieldName, column := range test.fields {
			field, ok := entityType.FieldByName(fieldName)
			if !ok || !strings.Contains(field.Tag.Get("gorm"), "column:"+column) {
				t.Fatalf("%s.%s gorm tag = %q, want column:%s", entityType.Name(), fieldName, field.Tag.Get("gorm"), column)
			}
		}
	}

	quotas, ok := reflect.TypeOf(BillingPlan{}).FieldByName("Quotas")
	if !ok || quotas.Type != reflect.TypeOf([]*BillingPlanQuota(nil)) || !strings.Contains(quotas.Tag.Get("gorm"), "foreignKey:BillingPlanID") {
		t.Fatalf("BillingPlan.Quotas = %v %q", quotas.Type, quotas.Tag.Get("gorm"))
	}
	plan, ok := reflect.TypeOf(BillingSubscription{}).FieldByName("Plan")
	if !ok || plan.Type != reflect.TypeOf((*BillingPlan)(nil)) || !strings.Contains(plan.Tag.Get("gorm"), "foreignKey:BillingPlanID") {
		t.Fatalf("BillingSubscription.Plan = %v %q", plan.Type, plan.Tag.Get("gorm"))
	}
	pendingPlan, ok := reflect.TypeOf(BillingSubscription{}).FieldByName("PendingPlan")
	if !ok || pendingPlan.Type != reflect.TypeOf((*BillingPlan)(nil)) || !strings.Contains(pendingPlan.Tag.Get("gorm"), "foreignKey:PendingBillingPlanID") {
		t.Fatalf("BillingSubscription.PendingPlan = %v %q", pendingPlan.Type, pendingPlan.Tag.Get("gorm"))
	}
}

func TestBillingStatePersistedColumns(t *testing.T) {
	tests := []struct {
		entity  any
		columns string
	}{
		{&BillingProviderBinding{}, "id provider provider_account_id environment livemode created_date"},
		{&BillingAccount{}, "id organization_id provider_binding_id provider_customer_id customer_snapshot payment_method_snapshot tax_id_snapshot synced_at created_date updated_date"},
		{&BillingPlanPrice{}, "id billing_plan_id billing_interval currency unit_amount provider_binding_id provider_price_id active created_date updated_date"},
		{&BillingInvoice{}, "id organization_id provider_invoice_id provider_subscription_id number status plan_name currency subtotal tax tax_status total amount_due amount_paid amount_remaining last_payment_attempt_failed payment_action_required period_start period_end issued_at due_at paid_at hosted_invoice_url invoice_pdf_url synced_at created_date updated_date"},
		{&BillingOperation{}, "id organization_id provider_binding_id kind idempotency_key request_hash request state reserves failed_effect result result_expires_at error created_date updated_date"},
		{&BillingOperationEffect{}, "operation_id effect idempotency_key request first_attempted_at attempts outcome provider_object_id last_error"},
		{&BillingWebhookEvent{}, "id provider_binding_id provider_event_id type provider_object_id created received_at processed_at attempts outcome next_attempt_at last_error"},
	}
	for _, test := range tests {
		t.Run(reflect.TypeOf(test.entity).Elem().Name(), func(t *testing.T) {
			model, err := schema.Parse(test.entity, &sync.Map{}, schema.NamingStrategy{})
			if err != nil {
				t.Fatal(err)
			}
			columns := strings.Fields(test.columns + " created_actor_type created_actor_id updated_actor_type updated_actor_id")
			if len(model.DBNames) != len(columns) {
				t.Fatalf("persisted columns = %v, want %v", model.DBNames, columns)
			}
			for _, column := range columns {
				if model.FieldsByDBName[column] == nil {
					t.Fatalf("missing migration column %q", column)
				}
			}
			for _, column := range []string{"created_actor_type", "created_actor_id"} {
				if model.FieldsByDBName[column].Updatable {
					t.Fatalf("creation attribution %q must not be updatable", column)
				}
			}
		})
	}
}

func TestBillingSpecialKeysAndImmutableFields(t *testing.T) {
	tests := []struct {
		entity       any
		keys         []string
		createOnly   string
		beforeCreate bool
	}{
		{&BillingProviderBinding{}, []string{"id"}, "id provider provider_account_id environment livemode created_date", false},
		{&BillingOperationEffect{}, []string{"operation_id", "effect"}, "operation_id effect idempotency_key request first_attempted_at", false},
		{&BillingWebhookEvent{}, []string{"id"}, "id provider_binding_id provider_event_id type provider_object_id created received_at", true},
	}
	for _, test := range tests {
		t.Run(reflect.TypeOf(test.entity).Elem().Name(), func(t *testing.T) {
			model, err := schema.Parse(test.entity, &sync.Map{}, schema.NamingStrategy{})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(model.PrimaryFieldDBNames, test.keys) {
				t.Fatalf("primary key = %v, want %v", model.PrimaryFieldDBNames, test.keys)
			}
			for _, key := range test.keys {
				if model.FieldsByDBName[key].AutoIncrement {
					t.Fatalf("%q must not allocate a database sequence", key)
				}
			}
			if model.BeforeCreate != test.beforeCreate || model.BeforeUpdate {
				t.Fatal("unexpected inherited identity or timestamp hooks")
			}
			for _, column := range strings.Fields(test.createOnly) {
				field := model.FieldsByDBName[column]
				if field == nil || !field.Creatable || field.Updatable {
					t.Fatalf("%q must be create-only", column)
				}
			}
		})
	}
	model, err := schema.Parse(&BillingOperation{}, &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		t.Fatal(err)
	}
	for _, column := range []string{"organization_id", "provider_binding_id", "kind", "idempotency_key", "request_hash", "request", "reserves"} {
		if model.FieldsByDBName[column].Updatable {
			t.Fatalf("operation replay identity %q must be create-only", column)
		}
	}
}

func TestBillingNullableProviderFields(t *testing.T) {
	tests := []struct {
		entity  any
		columns string
	}{
		{&BillingPlan{}, "provider_binding_id provider_product_id"},
		{&BillingSubscription{}, "provider_binding_id provider_subscription_id provider_price_id current_period_end pending_change_kind pending_billing_plan_id pending_change_effective_at provider_synced_at"},
		{&BillingAccount{}, "provider_customer_id synced_at"},
		{&BillingPlanPrice{}, "provider_binding_id provider_price_id"},
		{&BillingInvoice{}, "provider_subscription_id number tax period_start period_end due_at paid_at hosted_invoice_url invoice_pdf_url"},
		{&BillingOperation{}, "failed_effect result result_expires_at error"},
		{&BillingOperationEffect{}, "provider_object_id last_error"},
		{&BillingWebhookEvent{}, "processed_at next_attempt_at last_error"},
	}
	for _, test := range tests {
		model, err := schema.Parse(test.entity, &sync.Map{}, schema.NamingStrategy{})
		if err != nil {
			t.Fatal(err)
		}
		for _, column := range strings.Fields(test.columns) {
			field := model.FieldsByDBName[column]
			if field == nil || field.FieldType.Kind() != reflect.Pointer || field.NotNull {
				t.Fatalf("%s.%s must preserve SQL NULL", model.Table, column)
			}
		}
	}
}

func TestBillingJSONHidesProviderState(t *testing.T) {
	reference := "internal-provider-reference"
	bindingID := uint64(1)
	snapshot := gorm_types.InterfaceMap{"name": reference}
	audit := gorm_model.ActorAudit{CreatedActorType: "service", CreatedActorID: 41, UpdatedActorType: "system", UpdatedActorID: 42}
	entities := []any{
		BillingPlan{ActorAudit: audit, PurchaseMode: "SELF_SERVE", ProviderBindingID: &bindingID, ProviderProductID: &reference},
		BillingSubscription{ProviderBindingID: &bindingID, ProviderSubscriptionID: &reference, ProviderPriceID: &reference},
		BillingProviderBinding{ActorAudit: audit, Provider: reference, ProviderAccountID: reference, Environment: reference},
		BillingAccount{ActorAudit: audit, ProviderBindingID: bindingID, ProviderCustomerID: &reference, CustomerSnapshot: snapshot, PaymentMethodSnapshot: snapshot, TaxIDSnapshot: []gorm_types.InterfaceMap{snapshot}},
		BillingPlanPrice{ActorAudit: audit, ProviderBindingID: &bindingID, ProviderPriceID: &reference},
		BillingInvoice{ActorAudit: audit, ProviderInvoiceID: reference, ProviderSubscriptionID: &reference},
		BillingOperation{ActorAudit: audit, ProviderBindingID: bindingID, IdempotencyKey: reference, RequestHash: reference, Request: snapshot, Result: &snapshot, Error: &snapshot},
		BillingOperationEffect{ActorAudit: audit, IdempotencyKey: reference, Request: snapshot, ProviderObjectID: &reference, LastError: &reference},
		BillingWebhookEvent{ActorAudit: audit, ProviderBindingID: bindingID, ProviderEventID: reference, ProviderObjectID: reference, LastError: &reference},
	}
	for _, entity := range entities {
		t.Run(reflect.TypeOf(entity).Name(), func(t *testing.T) {
			encoded, err := json.Marshal(entity)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(encoded), reference) {
				t.Fatalf("JSON exposes provider state: %s", encoded)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(encoded, &fields); err != nil {
				t.Fatal(err)
			}
			for key := range fields {
				if strings.Contains(strings.ToLower(key), "actor") || strings.HasPrefix(key, "provider") || key == "purchaseMode" {
					t.Fatalf("JSON exposes internal field %q", key)
				}
			}
		})
	}
	encoded, err := json.Marshal(BillingPlan{StripeURL: "https://billing.example.com/legacy"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"stripeUrl":"https://billing.example.com/legacy"`) {
		t.Fatal("legacy authentication Stripe URL must remain available")
	}
}

func TestBillingInvoiceTaxAndMoneyJSON(t *testing.T) {
	zero := int64(0)
	for _, test := range []struct {
		name string
		tax  *int64
		want string
	}{
		{"unknown", nil, ""}, {"calculated zero", &zero, "0"},
	} {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := json.Marshal(BillingInvoice{Tax: test.tax, Total: 9007199254740993, Subtotal: -500})
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(encoded, &fields); err != nil {
				t.Fatal(err)
			}
			if string(fields["tax"]) != test.want {
				t.Fatalf("tax = %s, want %q", fields["tax"], test.want)
			}
			if string(fields["total"]) != "9007199254740993" || string(fields["subtotal"]) != "-500" {
				t.Fatal("invoice amounts must retain signed integer minor units")
			}
		})
	}
}

func TestBillingSnapshotAndResultPersistence(t *testing.T) {
	model, err := schema.Parse(&BillingAccount{}, &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		t.Fatal(err)
	}
	field := model.FieldsByDBName["tax_id_snapshot"]
	if field.Serializer == nil {
		t.Fatal("tax ID arrays need JSON serialization")
	}
	account := BillingAccount{TaxIDSnapshot: []gorm_types.InterfaceMap{}}
	destination := reflect.ValueOf(&account).Elem()
	value, err := field.Serializer.Value(context.Background(), field, destination, account.TaxIDSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	if value != "[]" {
		t.Fatalf("empty tax IDs persisted as %v, want []", value)
	}
	if err := field.Serializer.Scan(context.Background(), field, destination, []byte(`[{"type":"eu_vat","value":"masked","verification":"verified"}]`)); err != nil {
		t.Fatal(err)
	}
	if len(account.TaxIDSnapshot) != 1 || account.TaxIDSnapshot[0]["verification"] != "verified" {
		t.Fatalf("tax ID projection = %v", account.TaxIDSnapshot)
	}
	if err := field.Serializer.Scan(context.Background(), field, destination, []byte(`[`)); err == nil {
		t.Fatal("invalid persisted JSON must return an error")
	}
	operation := BillingOperation{}
	value, err = driver.DefaultParameterConverter.ConvertValue(operation.Result)
	if err != nil || value != nil {
		t.Fatalf("absent operation result = %v, %v; want SQL NULL", value, err)
	}
	result := gorm_types.InterfaceMap{}
	operation.Result = &result
	value, err = driver.DefaultParameterConverter.ConvertValue(operation.Result)
	if err != nil || value != "{}" {
		t.Fatalf("present operation result = %v, %v; want {}", value, err)
	}
}

func TestBillingWebhookIdentityDoesNotChangeProviderTime(t *testing.T) {
	created := gorm_model.TimeWrapper(time.Date(2026, time.December, 25, 0, 0, 0, 0, time.UTC))
	event := &BillingWebhookEvent{Created: created}
	if err := event.BeforeCreate(nil); err != nil {
		t.Fatal(err)
	}
	if event.ID == 0 || event.Created != created || !time.Time(event.ReceivedAt).IsZero() {
		t.Fatal("event creation must allocate only local identity and preserve provider/default timestamp ownership")
	}
	event.ID = 117
	if err := event.BeforeCreate(nil); err != nil {
		t.Fatal(err)
	}
	if event.ID != 117 || event.Created != created {
		t.Fatal("event creation replaced supplied identity or provider time")
	}
}

func TestBillingOverviewJSONPreservesDisplayAmountsAndHidesProviderState(t *testing.T) {
	at := gorm_model.TimeWrapper(time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC))
	providerID := "private-provider-reference"
	overview := BillingOverview{
		Subscription: &BillingSubscription{ProviderSubscriptionID: &providerID, ProviderPriceID: &providerID},
		BillingDetails: &BillingDetails{
			Email: "billing@example.com", Address: &BillingPostalAddress{PostalCode: "00123"},
			TaxIDs: []*BillingTaxID{{Type: "eu_vat", Value: "DE123456789", Verification: "verified"}},
		},
		DefaultPaymentMethod: &BillingPaymentMethod{Type: "BANK_ACCOUNT", DisplayLabel: "•••• 4321"},
		PaidThisYear:         []*BillingMoney{{AmountMinor: 123, Currency: "usd"}},
		Outstanding:          []*BillingOutstandingTotal{{AmountRemaining: &BillingMoney{AmountMinor: 456, Currency: "jpy"}, InvoiceCount: 1}},
		UsagePeriodStart:     at, UsagePeriodEnd: &at,
		PendingOperation: &BillingOperation{Audited: gorm_model.Audited{Id: 2}, Kind: "checkout", State: "OPEN", RequestHash: providerID},
	}
	encoded, err := json.Marshal(overview)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "private-") || strings.Contains(string(encoded), "requestHash") || strings.Contains(string(encoded), "providerSubscriptionId") {
		t.Fatalf("overview exposed private state: %s", encoded)
	}
	var restored BillingOverview
	if err := json.Unmarshal(encoded, &restored); err != nil {
		t.Fatal(err)
	}
	if restored.BillingDetails.Address.PostalCode != "00123" || restored.BillingDetails.TaxIDs[0].Value != "DE123456789" || restored.DefaultPaymentMethod.DisplayLabel != "•••• 4321" || restored.PaidThisYear[0].AmountMinor != 123 || restored.PaidThisYear[0].Currency != "usd" || restored.Outstanding[0].AmountRemaining.AmountMinor != 456 || restored.Outstanding[0].AmountRemaining.Currency != "jpy" || !time.Time(restored.UsagePeriodStart).Equal(time.Time(at)) || !time.Time(*restored.UsagePeriodEnd).Equal(time.Time(at)) {
		t.Fatalf("billing display values changed: %+v", restored)
	}
}
