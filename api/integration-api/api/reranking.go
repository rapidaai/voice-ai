// Rapida – Open Source Voice AI Orchestration Platform
// Copyright (C) 2023-2025 Prashant Srivastav <prashant@rapida.ai>
// Licensed under a modified GPL-2.0. See the LICENSE file for details.
package integration_api

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	internal_callers "github.com/rapidaai/api/integration-api/internal/type"
	"github.com/rapidaai/pkg/authentication"
	pkg_errors "github.com/rapidaai/pkg/errors"
	middleware_authentication "github.com/rapidaai/pkg/middlewares/authentication"
	"github.com/rapidaai/pkg/utils"
	"github.com/rapidaai/pkg/validator"
	integration_api "github.com/rapidaai/protos"
)

// Reranking implements protos.CohereServiceServer.
func (iApi *integrationApi) Reranking(
	c context.Context,
	irRequest *integration_api.RerankingRequest,
	tag string,
	rerankerCaller internal_callers.RerankingCaller,
) (*integration_api.RerankingResponse, error) {
	iAuth, ok := middleware_authentication.Principal(c)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, (pkg_errors.AuthenticationFailureError{}).Error())
	}
	if !validator.OneOf(iAuth.Subject().Type, authentication.IdentityUser, authentication.IdentityProjectCredential, authentication.IdentityService) {
		return nil, status.Error(codes.PermissionDenied, (pkg_errors.AuthorizationFailureError{}).Error())
	}
	projectContext := iAuth.Tenant()
	if projectContext.OrganizationID == 0 || projectContext.ProjectID == 0 {
		return nil, status.Error(codes.PermissionDenied, (pkg_errors.AuthorizationFailureError{}).Error())
	}
	uuID := iApi.RequestId()
	if irRequest.AdditionalData == nil {
		irRequest.AdditionalData = map[string]string{}
	}

	irRequest.AdditionalData["provider_name"] = tag
	model, ok := irRequest.ModelParameters["model.name"]
	if ok {
		mdl, err := utils.AnyToString(model)
		if err == nil {
			irRequest.AdditionalData["model_name"] = mdl
		}
	}

	modelID, ok := irRequest.ModelParameters["model.id"]
	if ok {
		mdlID, err := utils.AnyToString(modelID)
		if err == nil {
			irRequest.AdditionalData["model_id"] = mdlID
		}
	}

	source, ok := utils.GetClientSource(c)
	if ok {
		irRequest.AdditionalData["source"] = source.Get()
	}

	clientEnv, ok := utils.GetClientEnvironment(c)
	if ok {
		irRequest.AdditionalData["env"] = clientEnv.Get()
	}
	//
	complitions, metrics, err := rerankerCaller.GetReranking(
		c,
		irRequest.GetQuery(),
		irRequest.GetContent(),
		internal_callers.NewRerankerOptions(
			uuID,
			irRequest,
			iApi.PreHook(c, projectContext, irRequest, uuID, tag),
			iApi.PostHook(c, projectContext, irRequest, uuID, tag),
		),
	)
	if err != nil {
		switch {
		case errors.Is(err, context.Canceled):
			return nil, status.Error(codes.Canceled, "reranking request canceled")
		case errors.Is(err, context.DeadlineExceeded):
			return nil, status.Error(codes.DeadlineExceeded, "reranking request deadline exceeded")
		default:
			return nil, status.Error(codes.Unavailable, "reranking provider request failed")
		}
	}

	return &integration_api.RerankingResponse{
		Code:    200,
		Success: true,
		Data:    complitions,
		Metrics: metrics,
	}, nil
}
