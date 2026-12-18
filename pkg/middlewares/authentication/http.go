// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package authentication

import (
	"math"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/rapidaai/pkg/authentication/authorizer"
	"github.com/rapidaai/pkg/authentication/resolver"
	"github.com/rapidaai/pkg/commons"
	pkg_errors "github.com/rapidaai/pkg/errors"
	"github.com/rapidaai/pkg/types"
	"github.com/rapidaai/pkg/utils"
	"github.com/rapidaai/pkg/validator"
)

// NewProjectHTTPMiddleware authenticates one HTTP Project credential.
func NewProjectHTTPMiddleware(projectResolver *resolver.ProjectPrincipalResolver, logger commons.Logger) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if ctx.Request.Context().Err() != nil {
			ctx.Abort()
			return
		}
		if _, exists := Principal(ctx.Request.Context()); exists {
			ctx.Next()
			return
		}

		credential := strings.TrimSpace(ctx.GetHeader(types.PROJECT_SCOPE_KEY))
		if !validator.NotBlank(credential) {
			credential = strings.TrimSpace(ctx.Query(types.PROJECT_SCOPE_KEY))
		}
		if !validator.NotBlank(credential) {
			credential = strings.TrimSpace(ctx.Param(types.PROJECT_SCOPE_KEY))
		}
		if !validator.NotBlank(credential) {
			ctx.Next()
			return
		}
		if !validator.NonNil(projectResolver) {
			logger.Errorf("project authentication middleware is not configured")
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, pkg_errors.ErrorResponse{Error: (pkg_errors.AuthenticationFailureError{}).Error()})
			return
		}

		token := strings.TrimPrefix(credential, types.PROJECT_KEY_PREFIX)
		if !validator.NotBlank(token) {
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, pkg_errors.ErrorResponse{Error: (pkg_errors.AuthenticationFailureError{}).Error()})
			return
		}
		if ctx.Request.Context().Err() != nil {
			ctx.Abort()
			return
		}
		value, err := projectResolver.Resolve(ctx.Request.Context(), resolver.ProjectCredential{Token: token})
		if ctx.Request.Context().Err() != nil {
			ctx.Abort()
			return
		}
		if err != nil {
			logger.Errorf("project authentication rejected")
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, pkg_errors.ErrorResponse{Error: (pkg_errors.AuthenticationFailureError{}).Error()})
			return
		}
		requestContext, err := ContextWithPrincipal(ctx.Request.Context(), value)
		if err != nil {
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, pkg_errors.ErrorResponse{Error: (pkg_errors.AuthenticationFailureError{}).Error()})
			return
		}
		ctx.Request = ctx.Request.WithContext(requestContext)
		ctx.Next()
	}
}

// NewOrganizationHTTPMiddleware authenticates one HTTP Organization credential.
func NewOrganizationHTTPMiddleware(organizationResolver *resolver.OrganizationPrincipalResolver, logger commons.Logger) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if ctx.Request.Context().Err() != nil {
			ctx.Abort()
			return
		}
		if _, exists := Principal(ctx.Request.Context()); exists {
			ctx.Next()
			return
		}

		credential := strings.TrimSpace(ctx.GetHeader(types.ORG_SCOPE_KEY))
		if !validator.NotBlank(credential) {
			credential = strings.TrimSpace(ctx.Query(types.ORG_SCOPE_KEY))
		}
		if !validator.NotBlank(credential) {
			credential = strings.TrimSpace(ctx.Param(types.ORG_SCOPE_KEY))
		}
		if !validator.NotBlank(credential) {
			ctx.Next()
			return
		}
		if !validator.NonNil(organizationResolver) {
			logger.Errorf("organization authentication middleware is not configured")
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, pkg_errors.ErrorResponse{Error: (pkg_errors.AuthenticationFailureError{}).Error()})
			return
		}
		if ctx.Request.Context().Err() != nil {
			ctx.Abort()
			return
		}
		value, err := organizationResolver.Resolve(ctx.Request.Context(), resolver.OrganizationCredential{Token: credential})
		if ctx.Request.Context().Err() != nil {
			ctx.Abort()
			return
		}
		if err != nil {
			logger.Errorf("organization authentication rejected")
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, pkg_errors.ErrorResponse{Error: (pkg_errors.AuthenticationFailureError{}).Error()})
			return
		}
		requestContext, err := ContextWithPrincipal(ctx.Request.Context(), value)
		if err != nil {
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, pkg_errors.ErrorResponse{Error: (pkg_errors.AuthenticationFailureError{}).Error()})
			return
		}
		ctx.Request = ctx.Request.WithContext(requestContext)
		ctx.Next()
	}
}

// NewServiceHTTPMiddleware authenticates one HTTP Service assertion.
func NewServiceHTTPMiddleware(serviceResolver *resolver.ServicePrincipalResolver, logger commons.Logger) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if ctx.Request.Context().Err() != nil {
			ctx.Abort()
			return
		}
		if _, exists := Principal(ctx.Request.Context()); exists {
			ctx.Next()
			return
		}

		assertion := strings.TrimSpace(ctx.GetHeader(types.SERVICE_SCOPE_KEY))
		if !validator.NotBlank(assertion) {
			assertion = strings.TrimSpace(ctx.Query(types.SERVICE_SCOPE_KEY))
		}
		if !validator.NotBlank(assertion) {
			assertion = strings.TrimSpace(ctx.Param(types.SERVICE_SCOPE_KEY))
		}
		if !validator.NotBlank(assertion) {
			ctx.Next()
			return
		}
		if !validator.NonNil(serviceResolver) {
			logger.Errorf("service authentication middleware is not configured")
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, pkg_errors.ErrorResponse{Error: (pkg_errors.AuthenticationFailureError{}).Error()})
			return
		}
		if ctx.Request.Context().Err() != nil {
			ctx.Abort()
			return
		}
		value, err := serviceResolver.Resolve(ctx.Request.Context(), resolver.ServiceAssertionCredential{Assertion: assertion})
		if ctx.Request.Context().Err() != nil {
			ctx.Abort()
			return
		}
		if err != nil {
			logger.Errorf("service authentication rejected")
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, pkg_errors.ErrorResponse{Error: (pkg_errors.AuthenticationFailureError{}).Error()})
			return
		}
		requestContext, err := ContextWithPrincipal(ctx.Request.Context(), value)
		if err != nil {
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, pkg_errors.ErrorResponse{Error: (pkg_errors.AuthenticationFailureError{}).Error()})
			return
		}
		ctx.Request = ctx.Request.WithContext(requestContext)
		ctx.Next()
	}
}

// NewUserHTTPMiddleware authenticates one HTTP User session and tenant selection.
func NewUserHTTPMiddleware(userResolver *resolver.UserPrincipalResolver, logger commons.Logger) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if ctx.Request.Context().Err() != nil {
			ctx.Abort()
			return
		}
		if _, exists := Principal(ctx.Request.Context()); exists {
			ctx.Next()
			return
		}

		token := strings.TrimSpace(ctx.Param(types.AUTHORIZATION_KEY))
		if !validator.NotBlank(token) {
			token = strings.TrimSpace(ctx.GetHeader(types.AUTHORIZATION_KEY))
		}
		if !validator.NotBlank(token) {
			token = strings.TrimSpace(ctx.Query(types.AUTHORIZATION_KEY))
		}
		userIDValue := strings.TrimSpace(ctx.GetHeader(types.AUTH_KEY))
		if !validator.NotBlank(userIDValue) {
			userIDValue = strings.TrimSpace(ctx.Param(types.AUTH_KEY))
		}
		if !validator.NotBlank(userIDValue) {
			userIDValue = strings.TrimSpace(ctx.Query(types.AUTH_KEY))
		}
		if !validator.NotBlank(token) || !validator.NotBlank(userIDValue) {
			ctx.Next()
			return
		}
		if !validator.NonNil(userResolver) {
			logger.Errorf("user authentication middleware is not configured")
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, pkg_errors.ErrorResponse{Error: (pkg_errors.AuthenticationFailureError{}).Error()})
			return
		}

		organizationIDValue := strings.TrimSpace(ctx.GetHeader(types.ORGANIZATION_KEY))
		projectIDValue := strings.TrimSpace(ctx.GetHeader(types.PROJECT_KEY))
		if !validator.NotBlank(projectIDValue) {
			projectIDValue = strings.TrimSpace(ctx.Param(types.PROJECT_KEY))
		}
		if !validator.NotBlank(projectIDValue) {
			projectIDValue = strings.TrimSpace(ctx.Query(types.PROJECT_KEY))
		}
		userID, err := utils.StringToUint64(userIDValue)
		if err != nil || !validator.Between(userID, uint64(1), uint64(math.MaxInt64)) {
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, pkg_errors.ErrorResponse{Error: (pkg_errors.AuthenticationFailureError{}).Error()})
			return
		}
		organizationID := uint64(0)
		if organizationIDValue != "" {
			organizationID, err = utils.StringToUint64(organizationIDValue)
			if err != nil || !validator.Between(organizationID, uint64(1), uint64(math.MaxInt64)) {
				ctx.AbortWithStatusJSON(http.StatusUnauthorized, pkg_errors.ErrorResponse{Error: (pkg_errors.AuthenticationFailureError{}).Error()})
				return
			}
		}
		projectID := uint64(0)
		if projectIDValue != "" {
			projectID, err = utils.StringToUint64(projectIDValue)
			if err != nil || !validator.Between(projectID, uint64(1), uint64(math.MaxInt64)) {
				ctx.AbortWithStatusJSON(http.StatusUnauthorized, pkg_errors.ErrorResponse{Error: (pkg_errors.AuthenticationFailureError{}).Error()})
				return
			}
		}
		if ctx.Request.Context().Err() != nil {
			ctx.Abort()
			return
		}
		value, err := userResolver.Resolve(ctx.Request.Context(), resolver.UserCredential{Token: token, UserID: userID, OrganizationID: organizationID, ProjectID: projectID})
		if ctx.Request.Context().Err() != nil {
			ctx.Abort()
			return
		}
		if err != nil {
			logger.Errorf("user authentication rejected")
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, pkg_errors.ErrorResponse{Error: (pkg_errors.AuthenticationFailureError{}).Error()})
			return
		}
		requestContext, err := ContextWithPrincipal(ctx.Request.Context(), value)
		if err != nil {
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, pkg_errors.ErrorResponse{Error: (pkg_errors.AuthenticationFailureError{}).Error()})
			return
		}
		ctx.Request = ctx.Request.WithContext(requestContext)
		ctx.Next()
	}
}

// NewPolicyHTTPMiddleware authorizes the current HTTP route against its attached principal.
func NewPolicyHTTPMiddleware(policy ServicePolicy, logger commons.Logger) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if !validator.NonNil(policy) {
			logger.Errorf("route authorization middleware is not configured")
			ctx.AbortWithStatusJSON(http.StatusForbidden, pkg_errors.ErrorResponse{Error: (pkg_errors.AuthorizationFailureError{}).Error()})
			return
		}
		if ctx.Request.Context().Err() != nil {
			ctx.Abort()
			return
		}

		route := ctx.Request.Method + " " + ctx.FullPath()
		routePolicy, exists := policy.HTTPPolicy(route)
		if !exists || routePolicy.Validate() != nil {
			logger.Errorf("principal authorization denied for route %s", route)
			ctx.AbortWithStatusJSON(http.StatusForbidden, pkg_errors.ErrorResponse{Error: (pkg_errors.AuthorizationFailureError{}).Error()})
			return
		}
		if routePolicy.Authorization == authorizer.AuthorizationPublic {
			ctx.Request = ctx.Request.WithContext(contextWithoutPrincipal(ctx.Request.Context()))
			ctx.Next()
			return
		}
		if routePolicy.Authorization == authorizer.AuthorizationDisabled {
			logger.Errorf("principal authorization denied for route %s", route)
			ctx.AbortWithStatusJSON(http.StatusServiceUnavailable, pkg_errors.ErrorResponse{Error: (pkg_errors.AuthorizationFailureError{}).Error()})
			return
		}
		value, exists := Principal(ctx.Request.Context())
		if !exists {
			logger.Errorf("principal authentication missing for route %s", route)
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, pkg_errors.ErrorResponse{Error: (pkg_errors.AuthenticationFailureError{}).Error()})
			return
		}
		if (authorizer.RouteAuthorizer{}).Authorize(&value, routePolicy) != nil {
			logger.Errorf("principal authorization denied for route %s", route)
			ctx.AbortWithStatusJSON(http.StatusForbidden, pkg_errors.ErrorResponse{Error: (pkg_errors.AuthorizationFailureError{}).Error()})
			return
		}
		ctx.Next()
	}
}
