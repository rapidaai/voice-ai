// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package errors

import "net/http"

// BillingOrganizationSelectionInvalidError reports an invalid Organization billing selection.
type BillingOrganizationSelectionInvalidError struct{}

func (BillingOrganizationSelectionInvalidError) Error() string {
	return "billing organization selection is invalid"
}

// BillingSubscriptionInvalidError reports an inconsistent persisted subscription without exposing its data.
type BillingSubscriptionInvalidError struct{}

func (BillingSubscriptionInvalidError) Error() string {
	return "billing subscription is invalid"
}

// BillingNotFoundError identifies a missing organization billing record.
type BillingNotFoundError struct{}

func (BillingNotFoundError) Error() string { return BillingNotFound.Error }

// BillingProjectionInvalidError reports billing facts that cannot be safely displayed.
type BillingProjectionInvalidError struct{}

func (BillingProjectionInvalidError) Error() string { return BillingProjectionInvalidMessage }

// BillingBindingMismatchError reports a deployment whose configured provider identity has changed.
type BillingBindingMismatchError struct{}

func (BillingBindingMismatchError) Error() string { return BillingBindingMismatch.Error }

// BillingCatalogInvalidError reports a Launch catalog that is not ready for first activation.
type BillingCatalogInvalidError struct{}

func (BillingCatalogInvalidError) Error() string { return BillingCatalogInvalid.Error }

// BillingProviderUnavailableError preserves a failure cause without exposing provider or database details.
type BillingProviderUnavailableError struct{ Cause error }

func (BillingProviderUnavailableError) Error() string         { return BillingProviderUnavailable.Error }
func (failure BillingProviderUnavailableError) Unwrap() error { return failure.Cause }

// BillingWebhookInvalidError reports a provider envelope that failed verification.
type BillingWebhookInvalidError struct{}

func (BillingWebhookInvalidError) Error() string { return BillingInvalidWebhook.Error }

// BillingWebhookRecordingError preserves a receipt failure while returning a safe retryable message.
type BillingWebhookRecordingError struct{ Cause error }

func (BillingWebhookRecordingError) Error() string         { return BillingWebhookRecordingFailed.Error }
func (failure BillingWebhookRecordingError) Unwrap() error { return failure.Cause }

const (
	BillingInvalidRequestCode      ErrorCode = 12601
	BillingUsageSummaryFailedCode  ErrorCode = 12613
	BillingNotFoundCode            ErrorCode = 12602
	BillingDisabledCode            ErrorCode = 12608
	BillingProviderUnavailableCode ErrorCode = 12612
)

var (
	BillingInvalidUsageCriteria = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: BillingInvalidRequestCode,
		Error:        "invalid billing request: usage summary criteria are invalid",
		ErrorMessage: "Choose a project, usage type, or unit and a date range of up to 366 days.",
	}
	BillingUsageSummaryFailed = PlatformError{
		HTTPStatusCode: http.StatusInternalServerError, Code: BillingUsageSummaryFailedCode,
		Error:        "organization usage summary could not be loaded",
		ErrorMessage: "Unable to load usage. Please try again.",
	}
	BillingInvalidPagination = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: BillingInvalidRequestCode,
		Error:        "invalid billing request: pagination exceeds the supported range",
		ErrorMessage: "Choose a valid page and a page size of 100 or fewer.",
	}
	BillingInvalidInvoiceCriteria = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: BillingInvalidRequestCode,
		Error:        "invalid billing request: invoice criteria must be unique number/planName contains, status =, or issuedAt >=/< filters",
		ErrorMessage: "Use an invoice number, plan name, status, or issue date filter with a valid value.",
	}
	BillingInvalidAddonCriteria = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: BillingInvalidRequestCode,
		Error:        "invalid billing request: add-on criteria must be unique name contains or slug = filters",
		ErrorMessage: "Filter add-ons by name or slug with a valid value.",
	}
	BillingInvalidDateRange = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: BillingInvalidRequestCode,
		Error:        "invalid billing request: issuedAt start must be before its end",
		ErrorMessage: "Choose an issue date range whose start is before its end.",
	}
	BillingInvalidCheckoutPlan = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: BillingInvalidRequestCode,
		Error:        "invalid billing request: planSlug must contain 1..50 lowercase letters, digits, or hyphens",
		ErrorMessage: "Select a billing plan.",
	}
	BillingInvalidInterval = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: BillingInvalidRequestCode,
		Error:        "invalid billing request: billingInterval must be monthly or yearly",
		ErrorMessage: "Select monthly or yearly billing.",
	}
	BillingInvalidIdempotencyKey = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: BillingInvalidRequestCode,
		Error:        "invalid billing request: idempotencyKey must be a nonzero UUID",
		ErrorMessage: "Provide a valid billing request key.",
	}
	BillingInvalidManagementAction = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: BillingInvalidRequestCode,
		Error:        "invalid billing request: action is not a supported billing management action",
		ErrorMessage: "Choose a supported billing management action.",
	}
	BillingNotFound = PlatformError{
		HTTPStatusCode: http.StatusNotFound, Code: BillingNotFoundCode,
		Error:        "organization billing record not found",
		ErrorMessage: "The billing information for this organization is unavailable.",
	}
	BillingDisabled = PlatformError{
		HTTPStatusCode: http.StatusPreconditionFailed, Code: BillingDisabledCode,
		Error:        "billing payment operations are disabled",
		ErrorMessage: "Payment operations are not enabled for this deployment.",
	}
	BillingBindingMismatch = PlatformError{
		HTTPStatusCode: http.StatusPreconditionFailed, Code: BillingDisabledCode,
		Error:        "billing provider identity does not match the stored deployment binding",
		ErrorMessage: "Restore the matching payment provider configuration before accepting billing events.",
	}
	BillingCatalogInvalid = PlatformError{
		HTTPStatusCode: http.StatusPreconditionFailed, Code: BillingDisabledCode,
		Error:        "billing Launch catalog is not ready",
		ErrorMessage: "Verify the Launch catalog migration before enabling the billing provider.",
	}
	BillingProviderUnavailable = PlatformError{
		HTTPStatusCode: http.StatusServiceUnavailable, Code: BillingProviderUnavailableCode,
		Error:        "billing provider is unavailable",
		ErrorMessage: "Billing provider verification is unavailable. Retry later.",
	}
	BillingInvalidWebhook = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: BillingInvalidRequestCode,
		Error:        "invalid billing request: webhook verification failed",
		ErrorMessage: "Send a valid signed event for the configured billing provider.",
	}
	BillingInvalidWebhookBody = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: BillingInvalidRequestCode,
		Error:        "invalid billing request: webhook body is unreadable or exceeds the supported size",
		ErrorMessage: "Send a supported billing webhook request body.",
	}
	BillingWebhookRecordingFailed = PlatformError{
		HTTPStatusCode: http.StatusServiceUnavailable, Code: BillingProviderUnavailableCode,
		Error:        "billing webhook could not be recorded",
		ErrorMessage: "The billing event was not acknowledged. Retry delivery.",
	}
)

const (
	BillingAuthenticationRequiredMessage     = "valid authentication is required"
	BillingUserAuthenticationRequiredMessage = "user authentication is required"
	BillingOrganizationRequiredMessage       = "organization context is required"
	BillingRequestCanceledMessage            = "billing request canceled"
	BillingRequestDeadlineExceededMessage    = "billing request deadline exceeded"
	BillingOperationFailedMessage            = "unable to load billing information"
	BillingCountOutOfRangeMessage            = "billing item count is outside the supported range"
	BillingProjectionInvalidMessage          = "billing projection is invalid"
	BillingPlansLoadFailedMessage            = "load billing plans"
	BillingSubscriptionLoadFailedMessage     = "load billing subscription"
	BillingAccountLoadFailedMessage          = "load billing account"
	BillingOrganizationLoadFailedMessage     = "load billing organization"
	BillingInvoicesLoadFailedMessage         = "load billing invoices"
	BillingInvoicesCountFailedMessage        = "count billing invoices"
	BillingOperationLoadFailedMessage        = "load pending billing operation"
	BillingOverviewLoadFailedMessage         = "load billing overview"
	BillingBindingLoadFailedMessage          = "load billing provider binding"
	BillingBindingCreateFailedMessage        = "bind billing provider"
	BillingCatalogLoadFailedMessage          = "check Launch billing catalog"
	BillingWebhookRecordFailedMessage        = "record billing webhook"
)
