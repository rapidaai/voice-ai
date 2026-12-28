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
	"fmt"
	"math"
	"strings"
	"time"

	internal_entity "github.com/rapidaai/api/web-api/internal/entity"
	internal_service "github.com/rapidaai/api/web-api/internal/service"
	pkg_errors "github.com/rapidaai/pkg/errors"
	gorm_model "github.com/rapidaai/pkg/models/gorm"
	type_enums "github.com/rapidaai/pkg/types/enums"
	"github.com/rapidaai/protos"
	"gorm.io/gorm"
)

func (service *billingService) GetAllPlans(ctx context.Context, organizationID uint64) ([]*internal_entity.BillingPlan, error) {
	db := service.postgres.DB(ctx)
	currentPlan := db.Model(&internal_entity.BillingSubscription{}).Select("billing_plan_id").
		Where("organization_id = ? AND status = ?", organizationID, type_enums.RECORD_ACTIVE)
	plans := make([]*internal_entity.BillingPlan, 0)
	if err := db.Preload("Quotas", func(query *gorm.DB) *gorm.DB {
		return query.Order("billing_plan_quotas.id ASC")
	}).Where("is_active = ? AND (purchase_mode <> ? OR is_default = ? OR id IN (?))", true, "NONE", true, currentPlan).
		Order("sort_order ASC, id ASC").Find(&plans).Error; err != nil {
		return nil, fmt.Errorf("%s: %w", pkg_errors.BillingPlansLoadFailedMessage, err)
	}
	return plans, nil
}

func (service *billingService) GetAllAddons(ctx context.Context, _ uint64, _, _ string, _ *protos.Paginate) (int64, []*internal_entity.BillingAddon, error) {
	if err := ctx.Err(); err != nil {
		return 0, nil, err
	}
	// Add-on persistence and activation require the separate decision in RFC 0127.
	return 0, []*internal_entity.BillingAddon{}, nil
}

func (service *billingService) GetSubscription(ctx context.Context, organizationID uint64) (*internal_entity.BillingSubscription, error) {
	var subscription internal_entity.BillingSubscription
	err := service.postgres.DB(ctx).Preload("Plan").Preload("Plan.Quotas", func(query *gorm.DB) *gorm.DB {
		return query.Order("billing_plan_quotas.id ASC")
	}).Preload("PendingPlan").Where("organization_id = ? AND status = ?", organizationID, type_enums.RECORD_ACTIVE).
		Take(&subscription).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, pkg_errors.BillingNotFoundError{}
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", pkg_errors.BillingSubscriptionLoadFailedMessage, err)
	}
	if subscription.Plan == nil || subscription.Plan.Id != subscription.BillingPlanID || !subscription.Plan.IsActive ||
		(subscription.PendingBillingPlanID != nil && (subscription.PendingPlan == nil || subscription.PendingPlan.Id != *subscription.PendingBillingPlanID)) {
		return nil, pkg_errors.BillingProjectionInvalidError{}
	}
	return &subscription, nil
}

func (service *billingService) GetBillingOverview(ctx context.Context, organizationID uint64, at time.Time) (*internal_entity.BillingOverview, error) {
	subscription, err := service.GetSubscription(ctx, organizationID)
	if err != nil {
		return nil, err
	}
	db := service.postgres.DB(ctx)
	var organization internal_entity.Organization
	err = db.Select("id, contact, contact_name, contact_phone").
		Where("id = ? AND status = ?", organizationID, type_enums.RECORD_ACTIVE).Take(&organization).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, pkg_errors.BillingNotFoundError{}
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", pkg_errors.BillingOrganizationLoadFailedMessage, err)
	}
	var account internal_entity.BillingAccount
	if err := db.Where("organization_id = ?", organizationID).Take(&account).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("%s: %w", pkg_errors.BillingAccountLoadFailedMessage, err)
	}
	result := &internal_entity.BillingOverview{
		Subscription: subscription, PaymentState: "NONE", UpcomingInvoiceState: "NONE",
		BillingDetails: &internal_entity.BillingDetails{
			Email: organization.ContactEmail, Name: organization.ContactName, Phone: organization.ContactPhone,
			TaxIDs: []*internal_entity.BillingTaxID{},
		},
		PaidThisYear: []*internal_entity.BillingMoney{}, Outstanding: []*internal_entity.BillingOutstandingTotal{},
	}
	at = at.UTC()
	monthStart := time.Date(at.Year(), at.Month(), 1, 0, 0, 0, 0, time.UTC)
	result.UsagePeriodStart = gorm_model.TimeWrapper(monthStart)
	monthEnd := gorm_model.TimeWrapper(monthStart.AddDate(0, 1, 0))
	result.UsagePeriodEnd = &monthEnd
	switch subscription.SubscriptionState {
	case "UNLINKED", "CANCELED", "EXPIRED", "COMPLETED":
	default:
		result.UsagePeriodStart = subscription.CurrentPeriodStart
		result.UsagePeriodEnd = subscription.CurrentPeriodEnd
		result.PaymentState = "OK"
	}
	if account.ProviderCustomerID != nil {
		result.PaymentState = "OK"
	}
	switch subscription.SubscriptionState {
	case "PAST_DUE", "SUSPENDED":
		result.PaymentState = "PAST_DUE"
	}
	if !subscription.CancelAtPeriodEnd {
		switch subscription.SubscriptionState {
		case "PENDING", "ACTIVE", "TRIALING", "PAST_DUE":
			result.UpcomingInvoiceState = "UNAVAILABLE"
		}
	}
	if account.SyncedAt != nil {
		result.SyncedAt = account.SyncedAt
	}
	// Decode only display fields. Provider snapshots never override organization contact.
	if len(account.CustomerSnapshot) != 0 {
		var snapshot struct {
			Address *internal_entity.BillingPostalAddress `json:"address"`
		}
		encoded, err := json.Marshal(account.CustomerSnapshot)
		if err != nil || json.Unmarshal(encoded, &snapshot) != nil {
			return nil, pkg_errors.BillingProjectionInvalidError{}
		}
		result.BillingDetails.Address = snapshot.Address
	}
	if len(account.TaxIDSnapshot) != 0 {
		encoded, err := json.Marshal(account.TaxIDSnapshot)
		if err != nil || json.Unmarshal(encoded, &result.BillingDetails.TaxIDs) != nil {
			return nil, pkg_errors.BillingProjectionInvalidError{}
		}
	}
	if len(account.PaymentMethodSnapshot) != 0 {
		method := &internal_entity.BillingPaymentMethod{}
		encoded, err := json.Marshal(account.PaymentMethodSnapshot)
		if err != nil || json.Unmarshal(encoded, method) != nil {
			return nil, pkg_errors.BillingProjectionInvalidError{}
		}
		switch method.Type {
		case "CARD":
			if len(method.Last4) != 4 || strings.Trim(method.Last4, "0123456789") != "" || method.ExpMonth < 1 || method.ExpMonth > 12 || method.ExpYear < 1 || method.ExpYear > 9999 {
				return nil, pkg_errors.BillingProjectionInvalidError{}
			}
			method.DisplayLabel = ""
		case "UPI", "BANK_ACCOUNT", "OTHER":
			method.Brand, method.Last4, method.ExpMonth, method.ExpYear = "", "", 0, 0
			if method.DisplayLabel != "" {
				digitCount := 0
				for _, character := range method.DisplayLabel {
					if character >= '0' && character <= '9' {
						digitCount++
					}
				}
				if !strings.ContainsAny(method.DisplayLabel, "*•…") || digitCount > 4 {
					return nil, pkg_errors.BillingProjectionInvalidError{}
				}
			}
		default:
			return nil, pkg_errors.BillingProjectionInvalidError{}
		}
		result.DefaultPaymentMethod = method
	}
	var paidTotals []struct {
		Currency string
		Amount   int64
	}
	yearStart := time.Date(at.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
	// PostgreSQL sums bigint as numeric; scanning int64 fails if a total cannot be represented.
	if err := db.Model(&internal_entity.BillingInvoice{}).Select("currency, SUM(amount_paid) AS amount").
		Where("organization_id = ? AND status = ? AND paid_at >= ? AND paid_at < ?", organizationID, "PAID", yearStart, yearStart.AddDate(1, 0, 0)).
		Group("currency").Order("currency ASC").Scan(&paidTotals).Error; err != nil {
		return nil, fmt.Errorf("%s: %w", pkg_errors.BillingOverviewLoadFailedMessage, err)
	}
	for _, total := range paidTotals {
		result.PaidThisYear = append(result.PaidThisYear, &internal_entity.BillingMoney{AmountMinor: total.Amount, Currency: total.Currency})
	}
	var outstandingTotals []struct {
		Currency           string
		AmountRemaining    int64
		InvoiceCount       uint64
		PaymentFailedCount uint64
	}
	if err := db.Model(&internal_entity.BillingInvoice{}).
		Select("currency, SUM(amount_remaining) AS amount_remaining, COUNT(*) AS invoice_count, SUM(CASE WHEN last_payment_attempt_failed THEN 1 ELSE 0 END) AS payment_failed_count").
		Where("organization_id = ? AND status = ?", organizationID, "OPEN").
		Group("currency").Order("currency ASC").Scan(&outstandingTotals).Error; err != nil {
		return nil, fmt.Errorf("%s: %w", pkg_errors.BillingOverviewLoadFailedMessage, err)
	}
	for _, total := range outstandingTotals {
		if total.InvoiceCount > math.MaxUint32 || total.PaymentFailedCount > math.MaxUint32 {
			return nil, pkg_errors.BillingProjectionInvalidError{}
		}
		result.Outstanding = append(result.Outstanding, &internal_entity.BillingOutstandingTotal{
			AmountRemaining: &internal_entity.BillingMoney{AmountMinor: total.AmountRemaining, Currency: total.Currency},
			InvoiceCount:    uint32(total.InvoiceCount), PaymentFailedCount: uint32(total.PaymentFailedCount),
		})
	}
	var attentionInvoice internal_entity.BillingInvoice
	err = db.Select("id, payment_action_required, hosted_invoice_url").
		Where("organization_id = ? AND status = ? AND (payment_action_required = ? OR last_payment_attempt_failed = ? OR due_at < ?)", organizationID, "OPEN", true, true, at).
		Order("payment_action_required DESC, issued_at DESC, id DESC").Take(&attentionInvoice).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("%s: %w", pkg_errors.BillingInvoicesLoadFailedMessage, err)
	}
	if err == nil {
		result.PaymentState = "PAST_DUE"
		if attentionInvoice.PaymentActionRequired {
			result.PaymentState = "REQUIRES_ACTION"
		}
		if attentionInvoice.HostedInvoiceURL != nil {
			result.ActionURL = *attentionInvoice.HostedInvoiceURL
		}
	}
	var operation internal_entity.BillingOperation
	err = db.Select("id, kind, state").Where("organization_id = ? AND state IN ?", organizationID, []string{"OPEN", "NEEDS_OPERATOR"}).
		Order("reserves DESC, created_date DESC, id DESC").Take(&operation).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("%s: %w", pkg_errors.BillingOperationLoadFailedMessage, err)
	}
	if err == nil {
		result.PendingOperation = &operation
	}
	return result, nil
}

func (service *billingService) ListInvoices(ctx context.Context, organizationID uint64, filters internal_service.BillingInvoiceQuery, paginate *protos.Paginate) (int64, []*internal_entity.BillingInvoice, error) {
	query := service.postgres.DB(ctx).Model(&internal_entity.BillingInvoice{}).
		Where("organization_id = ? AND status IN ?", organizationID, []string{"OPEN", "PAID", "VOID", "UNCOLLECTIBLE", "EXPIRED"})
	for _, filter := range []struct{ column, value string }{{"number", filters.Number}, {"plan_name", filters.PlanName}} {
		if filter.value != "" {
			pattern := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(filter.value) + "%"
			query = query.Where("LOWER("+filter.column+") LIKE LOWER(?) ESCAPE '!'", pattern)
		}
	}
	switch filters.Status {
	case "PAYMENT_FAILED":
		query = query.Where("status = ? AND last_payment_attempt_failed = ?", "OPEN", true)
	case "OPEN":
		query = query.Where("status = ? AND last_payment_attempt_failed = ?", "OPEN", false)
	case "":
	default:
		query = query.Where("status = ?", filters.Status)
	}
	if filters.IssuedFrom != nil {
		query = query.Where("issued_at >= ?", filters.IssuedFrom.UTC())
	}
	if filters.IssuedTo != nil {
		query = query.Where("issued_at < ?", filters.IssuedTo.UTC())
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return 0, nil, fmt.Errorf("%s: %w", pkg_errors.BillingInvoicesCountFailedMessage, err)
	}
	invoices := make([]*internal_entity.BillingInvoice, 0)
	if err := query.Scopes(gorm_model.Paginate(gorm_model.NewPaginated(paginate.GetPage(), paginate.GetPageSize(), nil, query))).
		Order("issued_at DESC, id DESC").Find(&invoices).Error; err != nil {
		return 0, nil, fmt.Errorf("%s: %w", pkg_errors.BillingInvoicesLoadFailedMessage, err)
	}
	return count, invoices, nil
}
