package web_api

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rapidaai/pkg/authentication"
	pkg_errors "github.com/rapidaai/pkg/errors"
	"github.com/rapidaai/pkg/utils"
	"github.com/rapidaai/pkg/validator"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	internal_project_service "github.com/rapidaai/api/web-api/internal/service/project"

	config "github.com/rapidaai/api/web-api/config"
	internal_service "github.com/rapidaai/api/web-api/internal/service"
	internal_organization_service "github.com/rapidaai/api/web-api/internal/service/organization"
	internal_user_service "github.com/rapidaai/api/web-api/internal/service/user"
	internal_vault_service "github.com/rapidaai/api/web-api/internal/service/vault"
	external_clients "github.com/rapidaai/pkg/clients/external"
	external_emailer "github.com/rapidaai/pkg/clients/external/emailer"
	commons "github.com/rapidaai/pkg/commons"
	"github.com/rapidaai/pkg/connectors"
	middleware_authentication "github.com/rapidaai/pkg/middlewares/authentication"
	protos "github.com/rapidaai/protos"
)

type webOrganizationApi struct {
	cfg                 *config.WebAppConfig
	logger              commons.Logger
	postgres            connectors.PostgresConnector
	redis               connectors.RedisConnector
	organizationService internal_service.OrganizationService
	userService         internal_service.UserService
	vaultService        internal_service.VaultService
	projectService      internal_service.ProjectService
	emailerClient       external_clients.Emailer
}

type webOrganizationGRPCApi struct {
	webOrganizationApi
}

func NewOrganizationGRPC(config *config.WebAppConfig, logger commons.Logger,
	postgres connectors.PostgresConnector,
	redis connectors.RedisConnector) protos.OrganizationServiceServer {
	return &webOrganizationGRPCApi{
		webOrganizationApi{
			cfg:                 config,
			logger:              logger,
			postgres:            postgres,
			redis:               redis,
			organizationService: internal_organization_service.NewOrganizationService(logger, postgres),
			userService:         internal_user_service.NewUserService(logger, postgres),
			projectService:      internal_project_service.NewProjectService(logger, postgres),
			vaultService:        internal_vault_service.NewVaultService(logger, postgres),
			emailerClient:       external_emailer.NewEmailer(config.EmailerConfig, logger),
		},
	}
}

func (api *webOrganizationGRPCApi) CreateOrganization(ctx context.Context, request *protos.CreateOrganizationRequest) (*protos.CreateOrganizationResponse, error) {
	principal, ok := middleware_authentication.Principal(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, pkg_errors.OrganizationAuthenticationRequiredMessage)
	}
	if err := principal.Require(authentication.RequireDirectUser); err != nil {
		return nil, status.Error(codes.PermissionDenied, err.Error())
	}
	if request == nil {
		request = &protos.CreateOrganizationRequest{}
	}
	name, size, industry := request.GetOrganizationName(), request.GetOrganizationSize(), request.GetOrganizationIndustry()
	contactEmail, contactName, contactPhone := request.OrganizationContact, request.OrganizationContactName, request.OrganizationContactPhone
	values := make(map[string]*string)
	for _, field := range []struct {
		column   string
		value    *string
		min, max int
		reason   pkg_errors.PlatformError
	}{
		{"name", &name, 1, 200, pkg_errors.OrganizationInvalidName},
		{"size", &size, 0, 100, pkg_errors.OrganizationInvalidSize},
		{"industry", &industry, 0, 200, pkg_errors.OrganizationInvalidIndustry},
		{"contact", contactEmail, 3, 200, pkg_errors.OrganizationInvalidContactEmail},
		{"contact_name", contactName, 1, 120, pkg_errors.OrganizationInvalidContactName},
		{"contact_phone", contactPhone, 0, 32, pkg_errors.OrganizationInvalidContactPhone},
	} {
		if field.value == nil {
			continue
		}
		value := strings.TrimSpace(*field.value)
		length := utf8.RuneCountInString(value)
		if !utf8.ValidString(value) || strings.ContainsRune(value, 0) || length < field.min || length > field.max {
			return &protos.CreateOrganizationResponse{Code: field.reason.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(field.reason.Code), ErrorMessage: field.reason.Error, HumanMessage: field.reason.ErrorMessage}}, nil
		}
		switch field.column {
		case "size":
			if value != "" && value != "agency" && value != "in-house" && value != "enterprise" {
				return &protos.CreateOrganizationResponse{Code: pkg_errors.OrganizationInvalidSize.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(pkg_errors.OrganizationInvalidSize.Code), ErrorMessage: pkg_errors.OrganizationInvalidSize.Error, HumanMessage: pkg_errors.OrganizationInvalidSize.ErrorMessage}}, nil
			}
		case "contact":
			if !validator.Email(value) {
				return &protos.CreateOrganizationResponse{Code: pkg_errors.OrganizationInvalidContactEmail.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(pkg_errors.OrganizationInvalidContactEmail.Code), ErrorMessage: pkg_errors.OrganizationInvalidContactEmail.Error, HumanMessage: pkg_errors.OrganizationInvalidContactEmail.ErrorMessage}}, nil
			}
		case "contact_phone":
			for _, char := range value {
				if (char < '0' || char > '9') && !strings.ContainsRune(" +()-", char) {
					return &protos.CreateOrganizationResponse{Code: pkg_errors.OrganizationInvalidContactPhone.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(pkg_errors.OrganizationInvalidContactPhone.Code), ErrorMessage: pkg_errors.OrganizationInvalidContactPhone.Error, HumanMessage: pkg_errors.OrganizationInvalidContactPhone.ErrorMessage}}, nil
				}
			}
		}
		values[field.column] = &value
	}
	organization, err := api.organizationService.Create(ctx, principal, *values["name"], *values["size"], *values["industry"], values["contact"], values["contact_name"], values["contact_phone"])
	if err != nil {
		var notFound pkg_errors.OrganizationNotFoundError
		switch {
		case errors.Is(err, context.Canceled):
			return nil, status.Error(codes.Canceled, pkg_errors.OrganizationRequestCanceledMessage)
		case errors.Is(err, context.DeadlineExceeded):
			return nil, status.Error(codes.DeadlineExceeded, pkg_errors.OrganizationRequestDeadlineExceededMessage)
		case errors.As(err, &notFound):
			return &protos.CreateOrganizationResponse{Code: pkg_errors.OrganizationNotFound.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(pkg_errors.OrganizationNotFound.Code), ErrorMessage: pkg_errors.OrganizationNotFound.Error, HumanMessage: pkg_errors.OrganizationNotFound.ErrorMessage}}, nil
		default:
			api.logger.Errorf("organization create failed organization=%d: %v", principal.Tenant().OrganizationID, err)
			return nil, status.Error(codes.Internal, pkg_errors.OrganizationOperationFailedMessage)
		}
	}
	item := &protos.Organization{}
	if err := utils.Cast(organization, item); err != nil {
		api.logger.Errorf("organization create response conversion failed organization=%d: %v", principal.Tenant().OrganizationID, err)
		return nil, status.Error(codes.Internal, pkg_errors.OrganizationOperationFailedMessage)
	}
	return &protos.CreateOrganizationResponse{Code: 200, Success: true, Data: item}, nil
}

func (api *webOrganizationGRPCApi) GetOrganization(ctx context.Context, _ *protos.GetOrganizationRequest) (*protos.GetOrganizationResponse, error) {
	principal, ok := middleware_authentication.Principal(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, pkg_errors.OrganizationAuthenticationRequiredMessage)
	}
	if err := principal.Require(authentication.RequireDirectUser); err != nil {
		return nil, status.Error(codes.PermissionDenied, err.Error())
	}
	if err := principal.Require(authentication.RequireOrganization); err != nil {
		return nil, status.Error(codes.PermissionDenied, pkg_errors.OrganizationAccessDeniedMessage)
	}
	organization, err := api.organizationService.Get(ctx, principal.Tenant().OrganizationID)
	if err != nil {
		var notFound pkg_errors.OrganizationNotFoundError
		switch {
		case errors.Is(err, context.Canceled):
			return nil, status.Error(codes.Canceled, pkg_errors.OrganizationRequestCanceledMessage)
		case errors.Is(err, context.DeadlineExceeded):
			return nil, status.Error(codes.DeadlineExceeded, pkg_errors.OrganizationRequestDeadlineExceededMessage)
		case errors.As(err, &notFound):
			return &protos.GetOrganizationResponse{Code: pkg_errors.OrganizationNotFound.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(pkg_errors.OrganizationNotFound.Code), ErrorMessage: pkg_errors.OrganizationNotFound.Error, HumanMessage: pkg_errors.OrganizationNotFound.ErrorMessage}}, nil
		default:
			api.logger.Errorf("organization get failed organization=%d: %v", principal.Tenant().OrganizationID, err)
			return nil, status.Error(codes.Internal, pkg_errors.OrganizationOperationFailedMessage)
		}
	}
	item := &protos.Organization{}
	if err := utils.Cast(organization, item); err != nil {
		api.logger.Errorf("organization get response conversion failed organization=%d: %v", principal.Tenant().OrganizationID, err)
		return nil, status.Error(codes.Internal, pkg_errors.OrganizationOperationFailedMessage)
	}
	return &protos.GetOrganizationResponse{Code: 200, Success: true, Data: item}, nil
}

func (api *webOrganizationGRPCApi) UpdateOrganization(ctx context.Context, request *protos.UpdateOrganizationRequest) (*protos.UpdateOrganizationResponse, error) {
	principal, ok := middleware_authentication.Principal(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, pkg_errors.OrganizationAuthenticationRequiredMessage)
	}
	if err := principal.Require(authentication.RequireDirectUser); err != nil {
		return nil, status.Error(codes.PermissionDenied, err.Error())
	}
	if request == nil {
		request = &protos.UpdateOrganizationRequest{}
	}
	if request.GetOrganizationId() == 0 || request.GetOrganizationId() != principal.Tenant().OrganizationID {
		return nil, status.Error(codes.PermissionDenied, pkg_errors.OrganizationAccessDeniedMessage)
	}
	name, industry, contactEmail := request.OrganizationName, request.OrganizationIndustry, request.OrganizationContact
	size, contactName, contactPhone := request.OrganizationSize, request.OrganizationContactName, request.OrganizationContactPhone
	values := make(map[string]*string)
	for _, field := range []struct {
		column   string
		value    *string
		min, max int
		reason   pkg_errors.PlatformError
	}{
		{"name", name, 1, 200, pkg_errors.OrganizationInvalidName},
		{"size", size, 0, 100, pkg_errors.OrganizationInvalidSize},
		{"industry", industry, 0, 200, pkg_errors.OrganizationInvalidIndustry},
		{"contact", contactEmail, 3, 200, pkg_errors.OrganizationInvalidContactEmail},
		{"contact_name", contactName, 1, 120, pkg_errors.OrganizationInvalidContactName},
		{"contact_phone", contactPhone, 0, 32, pkg_errors.OrganizationInvalidContactPhone},
	} {
		if field.value == nil {
			continue
		}
		value := strings.TrimSpace(*field.value)
		length := utf8.RuneCountInString(value)
		if !utf8.ValidString(value) || strings.ContainsRune(value, 0) || length < field.min || length > field.max {
			return &protos.UpdateOrganizationResponse{Code: field.reason.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(field.reason.Code), ErrorMessage: field.reason.Error, HumanMessage: field.reason.ErrorMessage}}, nil
		}
		switch field.column {
		case "size":
			if value != "" && value != "agency" && value != "in-house" && value != "enterprise" {
				return &protos.UpdateOrganizationResponse{Code: pkg_errors.OrganizationInvalidSize.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(pkg_errors.OrganizationInvalidSize.Code), ErrorMessage: pkg_errors.OrganizationInvalidSize.Error, HumanMessage: pkg_errors.OrganizationInvalidSize.ErrorMessage}}, nil
			}
		case "contact":
			if !validator.Email(value) {
				return &protos.UpdateOrganizationResponse{Code: pkg_errors.OrganizationInvalidContactEmail.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(pkg_errors.OrganizationInvalidContactEmail.Code), ErrorMessage: pkg_errors.OrganizationInvalidContactEmail.Error, HumanMessage: pkg_errors.OrganizationInvalidContactEmail.ErrorMessage}}, nil
			}
		case "contact_phone":
			for _, char := range value {
				if (char < '0' || char > '9') && !strings.ContainsRune(" +()-", char) {
					return &protos.UpdateOrganizationResponse{Code: pkg_errors.OrganizationInvalidContactPhone.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(pkg_errors.OrganizationInvalidContactPhone.Code), ErrorMessage: pkg_errors.OrganizationInvalidContactPhone.Error, HumanMessage: pkg_errors.OrganizationInvalidContactPhone.ErrorMessage}}, nil
				}
			}
		}
		values[field.column] = &value
	}
	if _, err := api.organizationService.Update(ctx, principal, principal.Tenant().OrganizationID, values["name"], values["industry"], values["contact"], values["size"], values["contact_name"], values["contact_phone"]); err != nil {
		var notFound pkg_errors.OrganizationNotFoundError
		switch {
		case errors.Is(err, context.Canceled):
			return nil, status.Error(codes.Canceled, pkg_errors.OrganizationRequestCanceledMessage)
		case errors.Is(err, context.DeadlineExceeded):
			return nil, status.Error(codes.DeadlineExceeded, pkg_errors.OrganizationRequestDeadlineExceededMessage)
		case errors.As(err, &notFound):
			return &protos.UpdateOrganizationResponse{Code: pkg_errors.OrganizationNotFound.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(pkg_errors.OrganizationNotFound.Code), ErrorMessage: pkg_errors.OrganizationNotFound.Error, HumanMessage: pkg_errors.OrganizationNotFound.ErrorMessage}}, nil
		default:
			api.logger.Errorf("organization update failed organization=%d: %v", principal.Tenant().OrganizationID, err)
			return nil, status.Error(codes.Internal, pkg_errors.OrganizationOperationFailedMessage)
		}
	}
	return &protos.UpdateOrganizationResponse{Code: 200, Success: true}, nil
}

func (api *webOrganizationGRPCApi) ListOrganizations(ctx context.Context, request *protos.ListOrganizationsRequest) (*protos.ListOrganizationsResponse, error) {
	principal, ok := middleware_authentication.Principal(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, pkg_errors.OrganizationAuthenticationRequiredMessage)
	}
	if err := principal.Require(authentication.RequireDirectUser); err != nil {
		return nil, status.Error(codes.PermissionDenied, err.Error())
	}
	page, size := request.GetPaginate().GetPage(), request.GetPaginate().GetPageSize()
	if page == 0 {
		page = 1
	}
	if size == 0 {
		size = 10
	}
	if size > 100 || uint64(page-1)*uint64(size) > math.MaxInt {
		return &protos.ListOrganizationsResponse{Code: pkg_errors.OrganizationInvalidPagination.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(pkg_errors.OrganizationInvalidPagination.Code), ErrorMessage: pkg_errors.OrganizationInvalidPagination.Error, HumanMessage: pkg_errors.OrganizationInvalidPagination.ErrorMessage}}, nil
	}
	criteria := request.GetCriterias()
	if len(criteria) > 1 {
		return &protos.ListOrganizationsResponse{Code: pkg_errors.OrganizationDuplicateNameCriteria.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(pkg_errors.OrganizationDuplicateNameCriteria.Code), ErrorMessage: pkg_errors.OrganizationDuplicateNameCriteria.Error, HumanMessage: pkg_errors.OrganizationDuplicateNameCriteria.ErrorMessage}}, nil
	}
	name := ""
	for _, criterion := range criteria {
		if criterion == nil || criterion.GetKey() != "name" || criterion.GetLogic() != "contains" {
			return &protos.ListOrganizationsResponse{Code: pkg_errors.OrganizationInvalidNameCriteria.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(pkg_errors.OrganizationInvalidNameCriteria.Code), ErrorMessage: pkg_errors.OrganizationInvalidNameCriteria.Error, HumanMessage: pkg_errors.OrganizationInvalidNameCriteria.ErrorMessage}}, nil
		}
		name = strings.TrimSpace(criterion.GetValue())
		if name == "" || !utf8.ValidString(name) || strings.ContainsRune(name, 0) || utf8.RuneCountInString(name) > 200 {
			return &protos.ListOrganizationsResponse{Code: pkg_errors.OrganizationInvalidNameFilter.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(pkg_errors.OrganizationInvalidNameFilter.Code), ErrorMessage: pkg_errors.OrganizationInvalidNameFilter.Error, HumanMessage: pkg_errors.OrganizationInvalidNameFilter.ErrorMessage}}, nil
		}
	}
	count, organizations, err := api.organizationService.List(ctx, principal, name, &protos.Paginate{Page: page, PageSize: size})
	if err != nil {
		var notFound pkg_errors.OrganizationNotFoundError
		switch {
		case errors.Is(err, context.Canceled):
			return nil, status.Error(codes.Canceled, pkg_errors.OrganizationRequestCanceledMessage)
		case errors.Is(err, context.DeadlineExceeded):
			return nil, status.Error(codes.DeadlineExceeded, pkg_errors.OrganizationRequestDeadlineExceededMessage)
		case errors.As(err, &notFound):
			return &protos.ListOrganizationsResponse{Code: pkg_errors.OrganizationNotFound.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(pkg_errors.OrganizationNotFound.Code), ErrorMessage: pkg_errors.OrganizationNotFound.Error, HumanMessage: pkg_errors.OrganizationNotFound.ErrorMessage}}, nil
		default:
			api.logger.Errorf("organization list failed organization=%d: %v", principal.Tenant().OrganizationID, err)
			return nil, status.Error(codes.Internal, pkg_errors.OrganizationOperationFailedMessage)
		}
	}
	if count < 0 || count > math.MaxUint32 {
		return nil, status.Error(codes.Internal, pkg_errors.OrganizationCountOutOfRangeMessage)
	}
	items := make([]*protos.OrganizationSummary, 0, len(organizations))
	if err := utils.Cast(organizations, &items); err != nil {
		api.logger.Errorf("organization list response conversion failed organization=%d: %v", principal.Tenant().OrganizationID, err)
		return nil, status.Error(codes.Internal, pkg_errors.OrganizationOperationFailedMessage)
	}
	return &protos.ListOrganizationsResponse{Code: 200, Success: true, Data: items, Paginated: &protos.Paginated{CurrentPage: page, TotalItem: uint32(count)}}, nil
}

func (api *webOrganizationGRPCApi) ListOrganizationAuditEvents(ctx context.Context, request *protos.ListOrganizationAuditEventsRequest) (*protos.ListOrganizationAuditEventsResponse, error) {
	principal, ok := middleware_authentication.Principal(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, pkg_errors.OrganizationAuthenticationRequiredMessage)
	}
	if err := principal.Require(authentication.RequireDirectUser); err != nil {
		return nil, status.Error(codes.PermissionDenied, err.Error())
	}
	if err := principal.Require(authentication.RequireOrganization); err != nil {
		return nil, status.Error(codes.PermissionDenied, pkg_errors.OrganizationAccessDeniedMessage)
	}
	page, size := request.GetPaginate().GetPage(), request.GetPaginate().GetPageSize()
	if page == 0 {
		page = 1
	}
	if size == 0 {
		size = 10
	}
	if size > 100 || uint64(page-1)*uint64(size) > math.MaxInt {
		return &protos.ListOrganizationAuditEventsResponse{Code: pkg_errors.OrganizationInvalidPagination.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(pkg_errors.OrganizationInvalidPagination.Code), ErrorMessage: pkg_errors.OrganizationInvalidPagination.Error, HumanMessage: pkg_errors.OrganizationInvalidPagination.ErrorMessage}}, nil
	}
	criteria := request.GetCriterias()
	if len(criteria) > 5 {
		return &protos.ListOrganizationAuditEventsResponse{Code: pkg_errors.OrganizationAuditTooManyCriteria.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(pkg_errors.OrganizationAuditTooManyCriteria.Code), ErrorMessage: pkg_errors.OrganizationAuditTooManyCriteria.Error, HumanMessage: pkg_errors.OrganizationAuditTooManyCriteria.ErrorMessage}}, nil
	}
	query := internal_service.OrganizationAuditQuery{}
	seen := make(map[string]bool, len(criteria))
	var start, end time.Time
	for _, criterion := range criteria {
		if criterion == nil || strings.TrimSpace(criterion.GetValue()) == "" {
			return &protos.ListOrganizationAuditEventsResponse{Code: pkg_errors.OrganizationAuditMissingCriteriaValue.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(pkg_errors.OrganizationAuditMissingCriteriaValue.Code), ErrorMessage: pkg_errors.OrganizationAuditMissingCriteriaValue.Error, HumanMessage: pkg_errors.OrganizationAuditMissingCriteriaValue.ErrorMessage}}, nil
		}
		key, logic, value := criterion.GetKey(), strings.TrimSpace(criterion.GetLogic()), strings.TrimSpace(criterion.GetValue())
		if logic == "" {
			logic = "="
		}
		pair := key + ":" + logic
		if seen[pair] {
			return &protos.ListOrganizationAuditEventsResponse{Code: pkg_errors.OrganizationAuditDuplicateCriteria.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(pkg_errors.OrganizationAuditDuplicateCriteria.Code), ErrorMessage: pkg_errors.OrganizationAuditDuplicateCriteria.Error, HumanMessage: pkg_errors.OrganizationAuditDuplicateCriteria.ErrorMessage}}, nil
		}
		seen[pair] = true
		switch key {
		case "category":
			if logic != "=" || (value != "ORGANIZATION" && value != "ACCESS" && value != "PROJECT" && value != "BILLING") {
				return &protos.ListOrganizationAuditEventsResponse{Code: pkg_errors.OrganizationAuditInvalidCategoryCriteria.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(pkg_errors.OrganizationAuditInvalidCategoryCriteria.Code), ErrorMessage: pkg_errors.OrganizationAuditInvalidCategoryCriteria.Error, HumanMessage: pkg_errors.OrganizationAuditInvalidCategoryCriteria.ErrorMessage}}, nil
			}
			query.Category = value
		case "outcome":
			if logic != "=" || (value != "SUCCEEDED" && value != "FAILED") {
				return &protos.ListOrganizationAuditEventsResponse{Code: pkg_errors.OrganizationAuditInvalidOutcomeCriteria.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(pkg_errors.OrganizationAuditInvalidOutcomeCriteria.Code), ErrorMessage: pkg_errors.OrganizationAuditInvalidOutcomeCriteria.Error, HumanMessage: pkg_errors.OrganizationAuditInvalidOutcomeCriteria.ErrorMessage}}, nil
			}
			query.Outcome = value
		case "actorId":
			actorID, parseErr := strconv.ParseUint(value, 10, 63)
			if logic != "=" || parseErr != nil || strings.Trim(value, "0123456789") != "" {
				return &protos.ListOrganizationAuditEventsResponse{Code: pkg_errors.OrganizationAuditInvalidActorCriteria.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(pkg_errors.OrganizationAuditInvalidActorCriteria.Code), ErrorMessage: pkg_errors.OrganizationAuditInvalidActorCriteria.Error, HumanMessage: pkg_errors.OrganizationAuditInvalidActorCriteria.ErrorMessage}}, nil
			}
			query.ActorID = &actorID
		case "createdDate":
			date, parseErr := time.Parse(time.RFC3339Nano, value)
			if parseErr != nil || (logic != ">=" && logic != "<") {
				return &protos.ListOrganizationAuditEventsResponse{Code: pkg_errors.OrganizationAuditInvalidDateCriteria.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(pkg_errors.OrganizationAuditInvalidDateCriteria.Code), ErrorMessage: pkg_errors.OrganizationAuditInvalidDateCriteria.Error, HumanMessage: pkg_errors.OrganizationAuditInvalidDateCriteria.ErrorMessage}}, nil
			}
			if logic == ">=" {
				start = date.UTC()
			} else {
				end = date.UTC()
			}
		default:
			return &protos.ListOrganizationAuditEventsResponse{Code: pkg_errors.OrganizationAuditInvalidCriteria.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(pkg_errors.OrganizationAuditInvalidCriteria.Code), ErrorMessage: pkg_errors.OrganizationAuditInvalidCriteria.Error, HumanMessage: pkg_errors.OrganizationAuditInvalidCriteria.ErrorMessage}}, nil
		}
	}
	if !seen["createdDate:<"] {
		end = time.Now().UTC()
	}
	if !seen["createdDate:>="] {
		start = end.Add(-366 * 24 * time.Hour)
	}
	if !start.Before(end) || end.Sub(start) > 366*24*time.Hour {
		return &protos.ListOrganizationAuditEventsResponse{Code: pkg_errors.OrganizationAuditInvalidDateRange.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(pkg_errors.OrganizationAuditInvalidDateRange.Code), ErrorMessage: pkg_errors.OrganizationAuditInvalidDateRange.Error, HumanMessage: pkg_errors.OrganizationAuditInvalidDateRange.ErrorMessage}}, nil
	}
	query.FromDate, query.ToDate = start, end
	for _, authority := range principal.Authorities() {
		if authority == "organization.members.read" {
			query.ShowActorDetails = true
			break
		}
	}
	count, events, err := api.organizationService.ListAuditEvents(ctx, principal, query, &protos.Paginate{Page: page, PageSize: size})
	if err != nil {
		var notFound pkg_errors.OrganizationNotFoundError
		switch {
		case errors.Is(err, context.Canceled):
			return nil, status.Error(codes.Canceled, pkg_errors.OrganizationRequestCanceledMessage)
		case errors.Is(err, context.DeadlineExceeded):
			return nil, status.Error(codes.DeadlineExceeded, pkg_errors.OrganizationRequestDeadlineExceededMessage)
		case errors.As(err, &notFound):
			return &protos.ListOrganizationAuditEventsResponse{Code: pkg_errors.OrganizationNotFound.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(pkg_errors.OrganizationNotFound.Code), ErrorMessage: pkg_errors.OrganizationNotFound.Error, HumanMessage: pkg_errors.OrganizationNotFound.ErrorMessage}}, nil
		default:
			api.logger.Errorf("organization list audit events failed organization=%d: %v", principal.Tenant().OrganizationID, err)
			return nil, status.Error(codes.Internal, pkg_errors.OrganizationOperationFailedMessage)
		}
	}
	if count < 0 || count > math.MaxUint32 {
		return nil, status.Error(codes.Internal, pkg_errors.OrganizationAuditCountOutOfRangeMessage)
	}
	items := make([]*protos.OrganizationAuditEvent, 0, len(events))
	if err := utils.Cast(events, &items); err != nil {
		api.logger.Errorf("organization audit response conversion failed organization=%d: %v", principal.Tenant().OrganizationID, err)
		return nil, status.Error(codes.Internal, pkg_errors.OrganizationOperationFailedMessage)
	}
	for index, event := range events {
		items[index].ActorType, items[index].ActorId = event.CreatedActorType, event.CreatedActorID
		if event.CreatedActorType == "system" {
			items[index].ActorId = 0
		} else if event.CreatedActorType == "user" && query.ShowActorDetails {
			items[index].ActorName, items[index].ActorEmail = event.ActorName, event.ActorEmail
		}
	}
	return &protos.ListOrganizationAuditEventsResponse{Code: 200, Success: true, Data: items, Paginated: &protos.Paginated{CurrentPage: page, TotalItem: uint32(count)}}, nil
}
