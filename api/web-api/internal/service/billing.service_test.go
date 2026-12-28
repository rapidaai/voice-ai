// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package internal_service_test

import (
	"context"
	"errors"
	"testing"

	internal_service "github.com/rapidaai/api/web-api/internal/service"
	internal_billing_service "github.com/rapidaai/api/web-api/internal/service/billing"
	"github.com/rapidaai/protos"
)

func TestGetAllAddonsReturnsEmptyCatalogAndPreservesCancellation(t *testing.T) {
	var service internal_service.BillingService = internal_billing_service.NewBillingService(nil)
	count, addons, err := service.GetAllAddons(context.Background(), 10, "minutes", "minutes", &protos.Paginate{Page: 1, PageSize: 10})
	if err != nil || count != 0 || addons == nil || len(addons) != 0 {
		t.Fatalf("addons = %+v, count = %d, error = %v", addons, count, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err = service.GetAllAddons(ctx, 10, "", "", &protos.Paginate{Page: 1, PageSize: 10})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled catalog error = %v", err)
	}
}
