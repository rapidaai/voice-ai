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

func TestOrganizationValidationCatalogPreservesResponseContract(t *testing.T) {
	for _, reason := range []PlatformError{
		OrganizationInvalidName, OrganizationInvalidSize, OrganizationInvalidIndustry,
		OrganizationInvalidContactEmail, OrganizationInvalidContactName, OrganizationInvalidContactPhone,
		OrganizationInvalidPagination, OrganizationDuplicateNameCriteria, OrganizationInvalidNameCriteria,
		OrganizationInvalidNameFilter, OrganizationAuditTooManyCriteria, OrganizationAuditMissingCriteriaValue,
		OrganizationAuditDuplicateCriteria, OrganizationAuditInvalidCategoryCriteria, OrganizationAuditInvalidOutcomeCriteria,
		OrganizationAuditInvalidActorCriteria, OrganizationAuditInvalidDateCriteria, OrganizationAuditInvalidCriteria,
		OrganizationAuditInvalidDateRange,
	} {
		t.Run(reason.Error, func(t *testing.T) {
			if reason.HTTPStatusCodeInt32() != http.StatusBadRequest || reason.CodeString() != "12601" {
				t.Fatalf("validation response contract changed: %+v", reason)
			}
			if !strings.HasPrefix(reason.Error, "invalid organization request: ") || reason.ErrorMessage == "" {
				t.Fatalf("missing catalog messages: %+v", reason)
			}
		})
	}
}

func TestOrganizationNotFoundCatalogAndTypedError(t *testing.T) {
	if OrganizationNotFound.HTTPStatusCodeInt32() != http.StatusNotFound || OrganizationNotFound.CodeString() != "12602" ||
		OrganizationNotFound.Error != "NOT_FOUND" || OrganizationNotFound.ErrorMessage != "Organization not found." {
		t.Fatalf("not-found response contract changed: %+v", OrganizationNotFound)
	}
	wrapped := fmt.Errorf("private lookup context: %w", OrganizationNotFoundError{})
	var notFound OrganizationNotFoundError
	if !errors.As(wrapped, &notFound) || notFound.Error() != OrganizationNotFound.Error {
		t.Fatalf("not-found classification was lost: %v", wrapped)
	}
}
