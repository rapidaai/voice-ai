// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package errors

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestBillingErrorsExposeSafeMessages(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "organization selection", err: BillingOrganizationSelectionInvalidError{}, want: "billing organization selection is invalid"},
		{name: "subscription", err: BillingSubscriptionInvalidError{}, want: "billing subscription is invalid"},
		{name: "not found", err: BillingNotFoundError{}, want: BillingNotFound.Error},
		{name: "invalid projection", err: BillingProjectionInvalidError{}, want: BillingProjectionInvalidMessage},
		{name: "binding mismatch", err: BillingBindingMismatchError{}, want: BillingBindingMismatch.Error},
		{name: "catalog invalid", err: BillingCatalogInvalidError{}, want: BillingCatalogInvalid.Error},
		{name: "provider unavailable", err: BillingProviderUnavailableError{Cause: errors.New("private provider details")}, want: BillingProviderUnavailable.Error},
		{name: "invalid webhook", err: BillingWebhookInvalidError{}, want: BillingInvalidWebhook.Error},
		{name: "receipt failure", err: BillingWebhookRecordingError{Cause: errors.New("private database details")}, want: BillingWebhookRecordingFailed.Error},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.err.Error(); got != test.want {
				t.Fatalf("Error() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestBillingValidationCatalogResponseContract(t *testing.T) {
	for _, failure := range []PlatformError{
		BillingInvalidUsageCriteria, BillingInvalidPagination, BillingInvalidInvoiceCriteria, BillingInvalidAddonCriteria, BillingInvalidDateRange,
		BillingInvalidCheckoutPlan, BillingInvalidInterval, BillingInvalidIdempotencyKey, BillingInvalidManagementAction,
		BillingInvalidWebhook, BillingInvalidWebhookBody,
	} {
		t.Run(failure.Error, func(t *testing.T) {
			if failure.HTTPStatusCodeInt32() != http.StatusBadRequest || failure.Code != BillingInvalidRequestCode || failure.CodeString() != "12601" {
				t.Fatalf("validation contract changed: %+v", failure)
			}
			if !strings.HasPrefix(failure.Error, "invalid billing request: ") || failure.ErrorMessage == "" {
				t.Fatalf("incomplete validation messages: %+v", failure)
			}
		})
	}
}

func TestBillingNotFoundAndDisabledCatalog(t *testing.T) {
	if BillingNotFound.HTTPStatusCodeInt32() != http.StatusNotFound || BillingNotFound.Code != BillingNotFoundCode || BillingNotFound.CodeString() != "12602" || BillingNotFound.ErrorMessage == "" {
		t.Fatalf("not-found contract changed: %+v", BillingNotFound)
	}
	if BillingDisabled.HTTPStatusCodeInt32() != http.StatusPreconditionFailed || BillingDisabled.Code != BillingDisabledCode || BillingDisabled.CodeString() != "12608" || BillingDisabled.ErrorMessage == "" {
		t.Fatalf("disabled contract changed: %+v", BillingDisabled)
	}
	var notFound BillingNotFoundError
	if !errors.As(fmt.Errorf("private query details: %w", BillingNotFoundError{}), &notFound) || notFound.Error() != BillingNotFound.Error {
		t.Fatal("wrapped not-found errors must retain domain classification")
	}
	var invalid BillingProjectionInvalidError
	if !errors.As(fmt.Errorf("private projection: %w", BillingProjectionInvalidError{}), &invalid) || invalid.Error() != BillingProjectionInvalidMessage {
		t.Fatal("wrapped projection errors must retain domain classification")
	}
}

func TestBillingTransportMessagesRemainSafe(t *testing.T) {
	for name, pair := range map[string][2]string{
		"authentication": {BillingAuthenticationRequiredMessage, "valid authentication is required"},
		"user":           {BillingUserAuthenticationRequiredMessage, "user authentication is required"},
		"organization":   {BillingOrganizationRequiredMessage, "organization context is required"},
		"canceled":       {BillingRequestCanceledMessage, "billing request canceled"},
		"deadline":       {BillingRequestDeadlineExceededMessage, "billing request deadline exceeded"},
		"internal":       {BillingOperationFailedMessage, "unable to load billing information"},
		"count":          {BillingCountOutOfRangeMessage, "billing item count is outside the supported range"},
		"projection":     {BillingProjectionInvalidMessage, "billing projection is invalid"},
	} {
		t.Run(name, func(t *testing.T) {
			if pair[0] != pair[1] {
				t.Fatalf("message=%q, want %q", pair[0], pair[1])
			}
		})
	}
}

func TestBillingProviderFailureResponseContracts(t *testing.T) {
	for _, test := range []struct {
		failure PlatformError
		status  int32
		code    string
	}{
		{failure: BillingBindingMismatch, status: http.StatusPreconditionFailed, code: "12608"},
		{failure: BillingCatalogInvalid, status: http.StatusPreconditionFailed, code: "12608"},
		{failure: BillingProviderUnavailable, status: http.StatusServiceUnavailable, code: "12612"},
		{failure: BillingWebhookRecordingFailed, status: http.StatusServiceUnavailable, code: "12612"},
	} {
		if test.failure.HTTPStatusCodeInt32() != test.status || test.failure.CodeString() != test.code || test.failure.ErrorMessage == "" {
			t.Fatalf("provider response contract changed: %+v", test.failure)
		}
	}
	cause := errors.New("private SQL and provider response")
	for _, failure := range []error{
		BillingProviderUnavailableError{Cause: cause}, BillingWebhookRecordingError{Cause: cause},
	} {
		if !errors.Is(failure, cause) || strings.Contains(failure.Error(), cause.Error()) {
			t.Fatalf("cause handling is unsafe: %v", failure)
		}
	}
	var mismatch BillingBindingMismatchError
	if !errors.As(fmt.Errorf("activation: %w", BillingBindingMismatchError{}), &mismatch) {
		t.Fatal("binding mismatch classification was lost")
	}
}

func TestBillingUsageSummaryFailureCatalog(t *testing.T) {
	if BillingUsageSummaryFailed.HTTPStatusCodeInt32() != http.StatusInternalServerError || BillingUsageSummaryFailed.Code != BillingUsageSummaryFailedCode || BillingUsageSummaryFailed.ErrorMessage == "" {
		t.Fatalf("invalid usage summary failure: %+v", BillingUsageSummaryFailed)
	}
}
