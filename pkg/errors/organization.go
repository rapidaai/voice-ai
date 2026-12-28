// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package errors

import "net/http"

// OrganizationNotFoundError identifies an organization that is no longer active or available.
type OrganizationNotFoundError struct{}

func (OrganizationNotFoundError) Error() string {
	return OrganizationNotFound.Error
}

const (
	OrganizationInvalidRequestCode ErrorCode = 12601
	OrganizationNotFoundCode       ErrorCode = 12602
)

var (
	OrganizationInvalidName = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: OrganizationInvalidRequestCode,
		Error:        "invalid organization request: organizationName must contain 1..200 characters",
		ErrorMessage: "Enter an organization name with 1 to 200 characters.",
	}
	OrganizationInvalidSize = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: OrganizationInvalidRequestCode,
		Error:        "invalid organization request: organizationSize must be empty, agency, in-house or enterprise",
		ErrorMessage: "Select Agency, In-House, or Enterprise, or leave the organization type empty.",
	}
	OrganizationInvalidIndustry = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: OrganizationInvalidRequestCode,
		Error:        "invalid organization request: organizationIndustry must contain 0..200 characters",
		ErrorMessage: "Enter an industry with 200 characters or fewer.",
	}
	OrganizationInvalidContactEmail = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: OrganizationInvalidRequestCode,
		Error:        "invalid organization request: organizationContact must be an email address with 3..200 characters",
		ErrorMessage: "Enter a valid contact email address with 200 characters or fewer.",
	}
	OrganizationInvalidContactName = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: OrganizationInvalidRequestCode,
		Error:        "invalid organization request: organizationContactName must contain 1..120 characters",
		ErrorMessage: "Enter a contact name with 1 to 120 characters.",
	}
	OrganizationInvalidContactPhone = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: OrganizationInvalidRequestCode,
		Error:        "invalid organization request: organizationContactPhone must contain at most 32 characters using digits, spaces, +, (, ), or -",
		ErrorMessage: "Enter a phone number with at most 32 characters using digits, spaces, +, (, ), or -.",
	}
	OrganizationInvalidPagination = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: OrganizationInvalidRequestCode,
		Error:        "invalid organization request: pagination exceeds the supported range",
		ErrorMessage: "Choose a valid page and a page size of 100 or fewer.",
	}
	OrganizationDuplicateNameCriteria = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: OrganizationInvalidRequestCode,
		Error:        "invalid organization request: only one name criterion is allowed",
		ErrorMessage: "Use one organization name filter.",
	}
	OrganizationInvalidNameCriteria = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: OrganizationInvalidRequestCode,
		Error:        "invalid organization request: name only supports contains",
		ErrorMessage: "Filter organizations by name using contains.",
	}
	OrganizationInvalidNameFilter = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: OrganizationInvalidRequestCode,
		Error:        "invalid organization request: name must contain 1..200 characters",
		ErrorMessage: "Enter a name filter with 1 to 200 characters.",
	}
	OrganizationAuditTooManyCriteria = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: OrganizationInvalidRequestCode,
		Error:        "invalid organization request: too many audit criteria",
		ErrorMessage: "Use at most five audit filters.",
	}
	OrganizationAuditMissingCriteriaValue = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: OrganizationInvalidRequestCode,
		Error:        "invalid organization request: audit criteria require a value",
		ErrorMessage: "Enter a value for each audit filter.",
	}
	OrganizationAuditDuplicateCriteria = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: OrganizationInvalidRequestCode,
		Error:        "invalid organization request: duplicate audit criterion",
		ErrorMessage: "Remove the duplicate audit filter.",
	}
	OrganizationAuditInvalidCategoryCriteria = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: OrganizationInvalidRequestCode,
		Error:        "invalid organization request: unsupported category criterion",
		ErrorMessage: "Filter category using equality and ORGANIZATION, ACCESS, PROJECT, or BILLING.",
	}
	OrganizationAuditInvalidOutcomeCriteria = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: OrganizationInvalidRequestCode,
		Error:        "invalid organization request: unsupported outcome criterion",
		ErrorMessage: "Filter outcome using equality and SUCCEEDED or FAILED.",
	}
	OrganizationAuditInvalidActorCriteria = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: OrganizationInvalidRequestCode,
		Error:        "invalid organization request: actorId requires a decimal ID",
		ErrorMessage: "Filter actorId using equality and a valid non-negative decimal ID.",
	}
	OrganizationAuditInvalidDateCriteria = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: OrganizationInvalidRequestCode,
		Error:        "invalid organization request: createdDate requires RFC3339 with >= or <",
		ErrorMessage: "Filter createdDate with RFC3339 timestamps using >= for the start or < for the end.",
	}
	OrganizationAuditInvalidCriteria = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: OrganizationInvalidRequestCode,
		Error:        "invalid organization request: unsupported audit criterion",
		ErrorMessage: "Filter audit events by category, outcome, actorId, or createdDate.",
	}
	OrganizationAuditInvalidDateRange = PlatformError{
		HTTPStatusCode: http.StatusBadRequest, Code: OrganizationInvalidRequestCode,
		Error:        "invalid organization request: createdDate range must be increasing and at most 366 days",
		ErrorMessage: "Choose an end after the start, covering no more than 366 days.",
	}
	OrganizationNotFound = PlatformError{
		HTTPStatusCode: http.StatusNotFound, Code: OrganizationNotFoundCode,
		Error: "NOT_FOUND", ErrorMessage: "Organization not found.",
	}
)

const (
	OrganizationAuthenticationRequiredMessage     = "valid authentication is required"
	OrganizationUserAuthenticationRequiredMessage = "user authentication is required"
	OrganizationAccessDeniedMessage               = "organization access denied"
	OrganizationRequestCanceledMessage            = "request canceled"
	OrganizationRequestDeadlineExceededMessage    = "request deadline exceeded"
	OrganizationOperationFailedMessage            = "organization operation failed"
	OrganizationCountOutOfRangeMessage            = "organization count exceeds the supported range"
	OrganizationAuditCountOutOfRangeMessage       = "audit event count exceeds the supported range"

	OrganizationOwnerRoleLoadFailedMessage      = "load organization owner role"
	OrganizationLaunchPlanLoadFailedMessage     = "load default Launch plan"
	OrganizationCreateFailedMessage             = "create organization"
	OrganizationOwnerAssignmentFailedMessage    = "assign organization owner"
	OrganizationSubscriptionCreateFailedMessage = "create Launch subscription"
	OrganizationAuditCreateFailedMessage        = "record organization audit event"
	OrganizationUpdateFailedMessage             = "update organization"
	OrganizationAuditBatchCreateFailedMessage   = "record organization audit events"
	OrganizationCountFailedMessage              = "count organizations"
	OrganizationListFailedMessage               = "list organizations"
	OrganizationAuditCountFailedMessage         = "count organization audit events"
	OrganizationAuditListFailedMessage          = "list organization audit events"
	OrganizationAuditActorsLoadFailedMessage    = "load current audit actors"
)
