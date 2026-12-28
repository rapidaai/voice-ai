package web_api

import (
	"context"
	"errors"
	"strconv"
	"time"

	internal_service "github.com/rapidaai/api/web-api/internal/service"
	internal_productusage_service "github.com/rapidaai/api/web-api/internal/service/productusage"
	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/commons"
	"github.com/rapidaai/pkg/connectors"
	pkg_errors "github.com/rapidaai/pkg/errors"
	middleware_authentication "github.com/rapidaai/pkg/middlewares/authentication"
	"github.com/rapidaai/pkg/types"
	"github.com/rapidaai/pkg/utils"
	"github.com/rapidaai/protos"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"
)

type webProductUsageGRPCApi struct {
	protos.UnimplementedProductUsageServiceServer
	logger              commons.Logger
	productUsageService internal_service.ProductUsageService
}

func NewProductUsageGRPC(logger commons.Logger, postgres connectors.PostgresConnector) protos.ProductUsageServiceServer {
	return &webProductUsageGRPCApi{
		logger:              logger,
		productUsageService: internal_productusage_service.NewProductUsageService(postgres, logger),
	}
}

func (api *webProductUsageGRPCApi) CreateProductUsage(ctx context.Context, request *protos.CreateProductUsageRequest) (*protos.GetProductUsageResponse, error) {
	principal, ok := middleware_authentication.Principal(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "valid authentication is required")
	}
	if err := principal.Require(authentication.RequireProject); err != nil {
		return nil, status.Error(codes.PermissionDenied, err.Error())
	}

	usage, err := api.productUsageService.CreateProductUsage(ctx, principal, request)
	if err != nil {
		return nil, api.productUsageError("create", err)
	}
	var data *protos.ProductUsage
	if err := utils.Cast(usage, &data); err != nil {
		return nil, api.productUsageError("create", err)
	}
	return &protos.GetProductUsageResponse{Code: 200, Success: true, Data: data}, nil
}

func (api *webProductUsageGRPCApi) GetProductUsages(ctx context.Context, request *protos.GetProductUsagesRequest) (*protos.GetUsagesResponse, error) {
	principal, ok := middleware_authentication.Principal(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "valid authentication is required")
	}
	if err := principal.Require(authentication.RequireProject); err != nil {
		return nil, status.Error(codes.PermissionDenied, err.Error())
	}

	count, usages, err := api.productUsageService.GetProductUsages(ctx, principal, request.GetUsageType(), request.GetCriterias(), request.GetPaginate())
	if err != nil {
		return nil, api.productUsageError("get project", err)
	}
	totalItem, err := utils.Int64ToUint32(count)
	if err != nil {
		return nil, status.Error(codes.Internal, "invalid product usage count")
	}
	data := []*protos.ProductUsage{}
	if err := utils.Cast(usages, &data); err != nil {
		return nil, api.productUsageError("get project", err)
	}
	return &protos.GetUsagesResponse{
		Code: 200, Success: true, Data: data,
		Paginated: &protos.Paginated{CurrentPage: request.GetPaginate().GetPage(), TotalItem: totalItem},
	}, nil
}

func (api *webProductUsageGRPCApi) GetOrganizationUsages(ctx context.Context, request *protos.GetOrganizationUsagesRequest) (*protos.GetUsagesResponse, error) {
	principal, ok := middleware_authentication.Principal(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "valid authentication is required")
	}
	if err := principal.Require(authentication.RequireOrganization); err != nil {
		return nil, status.Error(codes.PermissionDenied, err.Error())
	}

	count, usages, err := api.productUsageService.GetOrganizationUsages(ctx, principal, request.GetCriterias(), request.GetPaginate())
	if err != nil {
		return nil, api.productUsageError("get organization", err)
	}
	totalItem, err := utils.Int64ToUint32(count)
	if err != nil {
		return nil, status.Error(codes.Internal, "invalid product usage count")
	}
	data := []*protos.ProductUsage{}
	if err := utils.Cast(usages, &data); err != nil {
		return nil, api.productUsageError("get organization", err)
	}
	return &protos.GetUsagesResponse{
		Code: 200, Success: true, Data: data,
		Paginated: &protos.Paginated{CurrentPage: request.GetPaginate().GetPage(), TotalItem: totalItem},
	}, nil
}

func (api *webProductUsageGRPCApi) GetOrganizationUsageSummary(ctx context.Context, request *protos.GetOrganizationUsageSummaryRequest) (*protos.GetOrganizationUsageSummaryResponse, error) {
	principal, ok := middleware_authentication.Principal(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, pkg_errors.AuthenticationPrincipalInvalidError{}.Error())
	}
	if err := principal.Require(authentication.RequireDirectUser, authentication.RequireOrganization); err != nil {
		return nil, status.Error(codes.PermissionDenied, err.Error())
	}
	criteria := request.GetCriterias()
	if len(criteria) < 2 || len(criteria) > 5 {
		return nil, status.Error(codes.InvalidArgument, pkg_errors.BillingInvalidUsageCriteria.ErrorMessage)
	}
	var from, to time.Time
	var projectID uint64
	var usageType, unit string
	seen := make(map[string]bool, len(criteria))
	for _, criterion := range criteria {
		key, logic, value := criterion.GetKey(), criterion.GetLogic(), criterion.GetValue()
		identity := key
		if key == "occurredAt" {
			identity += logic
		}
		if value == "" || seen[identity] {
			return nil, status.Error(codes.InvalidArgument, pkg_errors.BillingInvalidUsageCriteria.ErrorMessage)
		}
		seen[identity] = true
		switch key {
		case "projectId":
			parsed, err := strconv.ParseUint(value, 10, 63)
			if logic != "=" || err != nil || parsed == 0 {
				return nil, status.Error(codes.InvalidArgument, pkg_errors.BillingInvalidUsageCriteria.ErrorMessage)
			}
			projectID = parsed
		case "usageType":
			if _, supported := types.ProductUsageUnitFor(value); logic != "=" || !supported {
				return nil, status.Error(codes.InvalidArgument, pkg_errors.BillingInvalidUsageCriteria.ErrorMessage)
			}
			usageType = value
		case "unit":
			if logic != "=" || value != string(types.ProductUsageUnitNanosecond) {
				return nil, status.Error(codes.InvalidArgument, pkg_errors.BillingInvalidUsageCriteria.ErrorMessage)
			}
			unit = value
		case "occurredAt":
			parsed, err := time.Parse(time.RFC3339Nano, value)
			if err != nil || (logic != ">=" && logic != "<") {
				return nil, status.Error(codes.InvalidArgument, pkg_errors.BillingInvalidUsageCriteria.ErrorMessage)
			}
			if logic == ">=" {
				from = parsed.UTC()
			} else {
				to = parsed.UTC()
			}
		default:
			return nil, status.Error(codes.InvalidArgument, pkg_errors.BillingInvalidUsageCriteria.ErrorMessage)
		}
	}
	if !seen["occurredAt>="] || !seen["occurredAt<"] || !from.Before(to) || to.Sub(from) > 366*24*time.Hour {
		return nil, status.Error(codes.InvalidArgument, pkg_errors.BillingInvalidUsageCriteria.ErrorMessage)
	}
	// Stored timestamps have microsecond precision; round upward to preserve >= and < comparisons.
	if from.Nanosecond()%1000 != 0 {
		from = from.Truncate(time.Microsecond).Add(time.Microsecond)
	}
	if to.Nanosecond()%1000 != 0 {
		to = to.Truncate(time.Microsecond).Add(time.Microsecond)
	}
	totals, err := api.productUsageService.GetOrganizationUsageSummary(ctx, principal.Tenant().OrganizationID, projectID, usageType, unit, from, to)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, status.Error(codes.InvalidArgument, pkg_errors.BillingInvalidUsageCriteria.ErrorMessage)
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return nil, status.FromContextError(err).Err()
	}
	if err != nil {
		api.logger.Errorf("unable to load organization usage summary: %v", err)
		return nil, status.Error(codes.Internal, pkg_errors.BillingUsageSummaryFailed.ErrorMessage)
	}
	data := []*protos.UsageTotal{}
	if err := utils.Cast(totals, &data); err != nil {
		api.logger.Errorf("unable to convert organization usage summary: %v", err)
		return nil, status.Error(codes.Internal, pkg_errors.BillingUsageSummaryFailed.ErrorMessage)
	}
	return &protos.GetOrganizationUsageSummaryResponse{
		Code: 200, Success: true, Data: data,
		UnmeasuredMeasures: []string{
			"connected_minutes", "web_minutes", "inbound_minutes", "outbound_minutes", "sip_minutes", "transferred_minutes", "phone_numbers",
			"sessions", "concurrent_sessions", "input_tokens", "cached_input_tokens", "output_tokens", "recorded_minutes", "recording_storage_gb",
			"documents_added", "stored_documents", "embedding_tokens", "knowledge_storage_gb", "analysis_runs", "tool_calls",
		},
	}, nil
}

func (api *webProductUsageGRPCApi) productUsageError(operation string, err error) error {
	switch {
	case errors.Is(err, internal_productusage_service.ErrInvalidRequest):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, internal_productusage_service.ErrProjectMismatch):
		return status.Error(codes.PermissionDenied, err.Error())
	default:
		api.logger.Errorf("unable to %s product usage: %v", operation, err)
		return status.Errorf(codes.Internal, "unable to %s product usage", operation)
	}
}
