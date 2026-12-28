// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package internal_service

import (
	"context"
	"time"

	internal_entity "github.com/rapidaai/api/web-api/internal/entity"
	"github.com/rapidaai/protos"
)

// BillingInvoiceQuery contains validated filters for an organization's issued invoices.
type BillingInvoiceQuery struct {
	Number     string
	PlanName   string
	Status     string
	IssuedFrom *time.Time
	IssuedTo   *time.Time
}

// BillingService owns local billing reads and Organization authentication projections.
type BillingService interface {
	GetSubscriptions(context.Context, []uint64) (map[uint64]internal_entity.BillingSubscription, error)
	GetAllPlans(context.Context, uint64) ([]*internal_entity.BillingPlan, error)
	GetAllAddons(context.Context, uint64, string, string, *protos.Paginate) (int64, []*internal_entity.BillingAddon, error)
	GetSubscription(context.Context, uint64) (*internal_entity.BillingSubscription, error)
	GetBillingOverview(context.Context, uint64, time.Time) (*internal_entity.BillingOverview, error)
	ListInvoices(context.Context, uint64, BillingInvoiceQuery, *protos.Paginate) (int64, []*internal_entity.BillingInvoice, error)
}

// BillingProvider reads remote deployment identity and payment mode.
type BillingProvider interface {
	Identity(context.Context) (string, bool, error)
}

// BillingProviderService owns immutable deployment provenance and verified webhook receipts.
type BillingProviderService interface {
	GetProviderBinding(context.Context) (*internal_entity.BillingProviderBinding, error)
	CreateProviderBinding(context.Context, string, string, string, bool, uint64) (*internal_entity.BillingProviderBinding, error)
	RecordWebhook(context.Context, uint64, string, string, string, time.Time, uint64) (bool, error)
}
