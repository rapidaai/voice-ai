package web_api

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	internal_entity "github.com/rapidaai/api/web-api/internal/entity"
	internal_service "github.com/rapidaai/api/web-api/internal/service"
	internal_billing_service "github.com/rapidaai/api/web-api/internal/service/billing"
	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/commons"
	"github.com/rapidaai/pkg/connectors"
	pkg_errors "github.com/rapidaai/pkg/errors"
	middleware_authentication "github.com/rapidaai/pkg/middlewares/authentication"
	"github.com/rapidaai/pkg/utils"
	"github.com/rapidaai/protos"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type webBillingGRPCApi struct {
	logger         commons.Logger
	billingService internal_service.BillingService
}

// NewBillingGRPC constructs the organization billing controller.
func NewBillingGRPC(logger commons.Logger, postgres connectors.PostgresConnector) protos.BillingServiceServer {
	return &webBillingGRPCApi{logger: logger, billingService: internal_billing_service.NewBillingService(postgres)}
}

func (api *webBillingGRPCApi) GetAllPlans(ctx context.Context, request *protos.GetAllPlansRequest) (*protos.GetAllPlansResponse, error) {
	principal, ok := middleware_authentication.Principal(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, pkg_errors.BillingAuthenticationRequiredMessage)
	}
	if err := principal.Require(authentication.RequireDirectUser, authentication.RequireOrganization); err != nil {
		return nil, status.Error(codes.PermissionDenied, err.Error())
	}
	plans, err := api.billingService.GetAllPlans(ctx, principal.Tenant().OrganizationID)
	if err != nil {
		var notFound pkg_errors.BillingNotFoundError
		switch {
		case errors.Is(err, context.Canceled):
			return nil, status.Error(codes.Canceled, pkg_errors.BillingRequestCanceledMessage)
		case errors.Is(err, context.DeadlineExceeded):
			return nil, status.Error(codes.DeadlineExceeded, pkg_errors.BillingRequestDeadlineExceededMessage)
		case errors.As(err, &notFound):
			failure := pkg_errors.BillingNotFound
			return &protos.GetAllPlansResponse{Code: failure.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(failure.Code), ErrorMessage: failure.Error, HumanMessage: failure.ErrorMessage}}, nil
		default:
			api.logger.Errorf("billing catalog read failed organization=%d: %v", principal.Tenant().OrganizationID, err)
			return nil, status.Error(codes.Internal, pkg_errors.BillingOperationFailedMessage)
		}
	}
	out := []*protos.BillingPlan{}
	if err := utils.Cast(plans, &out); err != nil {
		api.logger.Errorf("unable to cast billing plans: %v", err)
		return nil, status.Error(codes.Internal, pkg_errors.BillingOperationFailedMessage)
	}
	return &protos.GetAllPlansResponse{Code: 200, Success: true, Data: out}, nil
}

func (api *webBillingGRPCApi) GetSubscription(ctx context.Context, request *protos.GetSubscriptionRequest) (*protos.GetSubscriptionResponse, error) {
	principal, ok := middleware_authentication.Principal(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, pkg_errors.BillingAuthenticationRequiredMessage)
	}
	if err := principal.Require(authentication.RequireDirectUser, authentication.RequireOrganization); err != nil {
		return nil, status.Error(codes.PermissionDenied, err.Error())
	}
	subscription, err := api.billingService.GetSubscription(ctx, principal.Tenant().OrganizationID)
	if err != nil {
		var notFound pkg_errors.BillingNotFoundError
		switch {
		case errors.Is(err, context.Canceled):
			return nil, status.Error(codes.Canceled, pkg_errors.BillingRequestCanceledMessage)
		case errors.Is(err, context.DeadlineExceeded):
			return nil, status.Error(codes.DeadlineExceeded, pkg_errors.BillingRequestDeadlineExceededMessage)
		case errors.As(err, &notFound):
			failure := pkg_errors.BillingNotFound
			return &protos.GetSubscriptionResponse{Code: failure.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(failure.Code), ErrorMessage: failure.Error, HumanMessage: failure.ErrorMessage}}, nil
		default:
			api.logger.Errorf("billing subscription read failed organization=%d: %v", principal.Tenant().OrganizationID, err)
			return nil, status.Error(codes.Internal, pkg_errors.BillingOperationFailedMessage)
		}
	}
	out := &protos.BillingSubscription{}
	if err := utils.Cast(subscription, out); err != nil {
		api.logger.Errorf("unable to cast billing subscription: %v", err)
		return nil, status.Error(codes.Internal, pkg_errors.BillingOperationFailedMessage)
	}
	if time.Time(subscription.UpdatedDate).IsZero() {
		out.UpdatedDate = nil
	}
	if subscription.PendingChangeKind != nil {
		out.PendingChange = &protos.PendingPlanChange{Kind: *subscription.PendingChangeKind}
		if subscription.PendingPlan != nil {
			out.PendingChange.PlanSlug = subscription.PendingPlan.Slug
		}
		if subscription.PendingChangeEffectiveAt != nil {
			out.PendingChange.EffectiveAt = timestamppb.New(time.Time(*subscription.PendingChangeEffectiveAt).UTC())
		}
	}
	return &protos.GetSubscriptionResponse{Code: 200, Success: true, Data: out}, nil
}

func (api *webBillingGRPCApi) GetBillingOverview(ctx context.Context, request *protos.GetBillingOverviewRequest) (*protos.GetBillingOverviewResponse, error) {
	principal, ok := middleware_authentication.Principal(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, pkg_errors.BillingAuthenticationRequiredMessage)
	}
	if err := principal.Require(authentication.RequireDirectUser, authentication.RequireOrganization); err != nil {
		return nil, status.Error(codes.PermissionDenied, err.Error())
	}
	overview, err := api.billingService.GetBillingOverview(ctx, principal.Tenant().OrganizationID, time.Now().UTC())
	if err != nil {
		var notFound pkg_errors.BillingNotFoundError
		switch {
		case errors.Is(err, context.Canceled):
			return nil, status.Error(codes.Canceled, pkg_errors.BillingRequestCanceledMessage)
		case errors.Is(err, context.DeadlineExceeded):
			return nil, status.Error(codes.DeadlineExceeded, pkg_errors.BillingRequestDeadlineExceededMessage)
		case errors.As(err, &notFound):
			failure := pkg_errors.BillingNotFound
			return &protos.GetBillingOverviewResponse{Code: failure.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(failure.Code), ErrorMessage: failure.Error, HumanMessage: failure.ErrorMessage}}, nil
		default:
			api.logger.Errorf("billing overview read failed organization=%d: %v", principal.Tenant().OrganizationID, err)
			return nil, status.Error(codes.Internal, pkg_errors.BillingOperationFailedMessage)
		}
	}
	out := &protos.BillingOverview{}
	if err := utils.Cast(overview, out); err != nil {
		api.logger.Errorf("unable to cast billing overview: %v", err)
		return nil, status.Error(codes.Internal, pkg_errors.BillingOperationFailedMessage)
	}
	if overview.Subscription != nil {
		if time.Time(overview.Subscription.UpdatedDate).IsZero() {
			out.Subscription.UpdatedDate = nil
		}
		if overview.Subscription.PendingChangeKind != nil {
			out.Subscription.PendingChange = &protos.PendingPlanChange{Kind: *overview.Subscription.PendingChangeKind}
			if overview.Subscription.PendingPlan != nil {
				out.Subscription.PendingChange.PlanSlug = overview.Subscription.PendingPlan.Slug
			}
			if overview.Subscription.PendingChangeEffectiveAt != nil {
				out.Subscription.PendingChange.EffectiveAt = timestamppb.New(time.Time(*overview.Subscription.PendingChangeEffectiveAt).UTC())
			}
		}
	}
	return &protos.GetBillingOverviewResponse{Code: 200, Success: true, Data: out}, nil
}

func (api *webBillingGRPCApi) ListInvoices(ctx context.Context, request *protos.ListInvoicesRequest) (*protos.ListInvoicesResponse, error) {
	principal, ok := middleware_authentication.Principal(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, pkg_errors.BillingAuthenticationRequiredMessage)
	}
	if err := principal.Require(authentication.RequireDirectUser, authentication.RequireOrganization); err != nil {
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
		failure := pkg_errors.BillingInvalidPagination
		return &protos.ListInvoicesResponse{Code: failure.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(failure.Code), ErrorMessage: failure.Error, HumanMessage: failure.ErrorMessage}}, nil
	}
	query := internal_service.BillingInvoiceQuery{}
	seen := make(map[string]bool)
	var invalid *pkg_errors.PlatformError
	if len(request.GetCriterias()) > 5 {
		invalid = &pkg_errors.BillingInvalidInvoiceCriteria
	}
	for _, criterion := range request.GetCriterias() {
		if invalid != nil {
			break
		}
		key, logic, value := criterion.GetKey(), criterion.GetLogic(), strings.TrimSpace(criterion.GetValue())
		if logic == "" {
			logic = "="
		}
		identity := key + ":" + logic
		if value == "" || !utf8.ValidString(value) || strings.ContainsRune(value, 0) || utf8.RuneCountInString(value) > 200 || seen[identity] {
			invalid = &pkg_errors.BillingInvalidInvoiceCriteria
			break
		}
		seen[identity] = true
		switch key {
		case "number", "planName":
			if logic != "contains" {
				invalid = &pkg_errors.BillingInvalidInvoiceCriteria
				break
			}
			if key == "number" {
				query.Number = value
			} else {
				query.PlanName = value
			}
		case "status":
			if logic != "=" {
				invalid = &pkg_errors.BillingInvalidInvoiceCriteria
				break
			}
			switch value {
			case "OPEN", "PAID", "PAYMENT_FAILED", "VOID", "UNCOLLECTIBLE", "EXPIRED":
				query.Status = value
			default:
				invalid = &pkg_errors.BillingInvalidInvoiceCriteria
			}
		case "issuedAt":
			date, err := time.Parse(time.RFC3339Nano, value)
			if err != nil || !timestamppb.New(date).IsValid() || (logic != ">=" && logic != "<") {
				invalid = &pkg_errors.BillingInvalidInvoiceCriteria
				break
			}
			date = date.UTC()
			if logic == ">=" {
				query.IssuedFrom = &date
			} else {
				query.IssuedTo = &date
			}
		default:
			invalid = &pkg_errors.BillingInvalidInvoiceCriteria
		}
	}
	if invalid == nil && query.IssuedFrom != nil && query.IssuedTo != nil && !query.IssuedFrom.Before(*query.IssuedTo) {
		invalid = &pkg_errors.BillingInvalidDateRange
	}
	if invalid != nil {
		return &protos.ListInvoicesResponse{Code: invalid.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(invalid.Code), ErrorMessage: invalid.Error, HumanMessage: invalid.ErrorMessage}}, nil
	}
	count, invoices, err := api.billingService.ListInvoices(ctx, principal.Tenant().OrganizationID, query, &protos.Paginate{Page: page, PageSize: size})
	if err != nil {
		var notFound pkg_errors.BillingNotFoundError
		switch {
		case errors.Is(err, context.Canceled):
			return nil, status.Error(codes.Canceled, pkg_errors.BillingRequestCanceledMessage)
		case errors.Is(err, context.DeadlineExceeded):
			return nil, status.Error(codes.DeadlineExceeded, pkg_errors.BillingRequestDeadlineExceededMessage)
		case errors.As(err, &notFound):
			failure := pkg_errors.BillingNotFound
			return &protos.ListInvoicesResponse{Code: failure.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(failure.Code), ErrorMessage: failure.Error, HumanMessage: failure.ErrorMessage}}, nil
		default:
			api.logger.Errorf("billing invoice read failed organization=%d: %v", principal.Tenant().OrganizationID, err)
			return nil, status.Error(codes.Internal, pkg_errors.BillingOperationFailedMessage)
		}
	}
	if count < 0 || count > math.MaxUint32 {
		return nil, status.Error(codes.Internal, pkg_errors.BillingCountOutOfRangeMessage)
	}
	out := make([]*protos.Invoice, 0, len(invoices))
	for _, invoice := range invoices {
		// The API uses provider invoice IDs and currency-qualified amounts.
		item := struct {
			*internal_entity.BillingInvoice
			ID              string                        `json:"id"`
			Subtotal        *internal_entity.BillingMoney `json:"subtotal"`
			Tax             *internal_entity.BillingMoney `json:"tax,omitempty"`
			Total           *internal_entity.BillingMoney `json:"total"`
			AmountDue       *internal_entity.BillingMoney `json:"amountDue"`
			AmountPaid      *internal_entity.BillingMoney `json:"amountPaid"`
			AmountRemaining *internal_entity.BillingMoney `json:"amountRemaining"`
		}{
			BillingInvoice: invoice, ID: invoice.ProviderInvoiceID,
			Subtotal:        &internal_entity.BillingMoney{AmountMinor: invoice.Subtotal, Currency: invoice.Currency},
			Total:           &internal_entity.BillingMoney{AmountMinor: invoice.Total, Currency: invoice.Currency},
			AmountDue:       &internal_entity.BillingMoney{AmountMinor: invoice.AmountDue, Currency: invoice.Currency},
			AmountPaid:      &internal_entity.BillingMoney{AmountMinor: invoice.AmountPaid, Currency: invoice.Currency},
			AmountRemaining: &internal_entity.BillingMoney{AmountMinor: invoice.AmountRemaining, Currency: invoice.Currency},
		}
		if invoice.Tax != nil {
			item.Tax = &internal_entity.BillingMoney{AmountMinor: *invoice.Tax, Currency: invoice.Currency}
		}
		converted := &protos.Invoice{}
		if err := utils.Cast(item, converted); err != nil {
			api.logger.Errorf("unable to cast billing invoice: %v", err)
			return nil, status.Error(codes.Internal, pkg_errors.BillingOperationFailedMessage)
		}
		if invoice.Status == "OPEN" && invoice.LastPaymentAttemptFailed {
			converted.Status = "PAYMENT_FAILED"
		}
		out = append(out, converted)
	}
	return &protos.ListInvoicesResponse{Code: 200, Success: true, Data: out, Paginated: &protos.Paginated{CurrentPage: page, TotalItem: uint32(count)}}, nil
}

func (api *webBillingGRPCApi) GetAllAddons(ctx context.Context, request *protos.GetAllAddonsRequest) (*protos.GetAllAddonsResponse, error) {
	principal, ok := middleware_authentication.Principal(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, pkg_errors.BillingAuthenticationRequiredMessage)
	}
	if err := principal.Require(authentication.RequireDirectUser, authentication.RequireOrganization); err != nil {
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
		failure := pkg_errors.BillingInvalidPagination
		return &protos.GetAllAddonsResponse{Code: failure.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(failure.Code), ErrorMessage: failure.Error, HumanMessage: failure.ErrorMessage}}, nil
	}
	name, slug := "", ""
	seen := make(map[string]bool)
	invalid := len(request.GetCriterias()) > 2
	for _, criterion := range request.GetCriterias() {
		if invalid {
			break
		}
		key, logic, value := criterion.GetKey(), criterion.GetLogic(), strings.TrimSpace(criterion.GetValue())
		if logic == "" {
			logic = "="
		}
		if value == "" || !utf8.ValidString(value) || strings.ContainsRune(value, 0) || utf8.RuneCountInString(value) > 200 || seen[key] {
			invalid = true
			break
		}
		seen[key] = true
		switch {
		case key == "name" && logic == "contains":
			name = value
		case key == "slug" && logic == "=":
			slug = value
		default:
			invalid = true
		}
	}
	if invalid {
		failure := pkg_errors.BillingInvalidAddonCriteria
		return &protos.GetAllAddonsResponse{Code: failure.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(failure.Code), ErrorMessage: failure.Error, HumanMessage: failure.ErrorMessage}}, nil
	}
	count, addons, err := api.billingService.GetAllAddons(ctx, principal.Tenant().OrganizationID, name, slug, &protos.Paginate{Page: page, PageSize: size})
	if err != nil {
		var notFound pkg_errors.BillingNotFoundError
		switch {
		case errors.Is(err, context.Canceled):
			return nil, status.Error(codes.Canceled, pkg_errors.BillingRequestCanceledMessage)
		case errors.Is(err, context.DeadlineExceeded):
			return nil, status.Error(codes.DeadlineExceeded, pkg_errors.BillingRequestDeadlineExceededMessage)
		case errors.As(err, &notFound):
			failure := pkg_errors.BillingNotFound
			return &protos.GetAllAddonsResponse{Code: failure.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(failure.Code), ErrorMessage: failure.Error, HumanMessage: failure.ErrorMessage}}, nil
		default:
			api.logger.Errorf("billing add-on read failed organization=%d: %v", principal.Tenant().OrganizationID, err)
			return nil, status.Error(codes.Internal, pkg_errors.BillingOperationFailedMessage)
		}
	}
	if count < 0 || count > math.MaxUint32 {
		return nil, status.Error(codes.Internal, pkg_errors.BillingCountOutOfRangeMessage)
	}
	out := []*protos.BillingAddon{}
	if err := utils.Cast(addons, &out); err != nil {
		api.logger.Errorf("unable to cast billing addons: %v", err)
		return nil, status.Error(codes.Internal, pkg_errors.BillingOperationFailedMessage)
	}
	return &protos.GetAllAddonsResponse{Code: 200, Success: true, Data: out, Paginated: &protos.Paginated{CurrentPage: page, TotalItem: uint32(count)}}, nil
}

func (api *webBillingGRPCApi) CreateCheckoutSession(ctx context.Context, request *protos.CreateCheckoutSessionRequest) (*protos.CreateCheckoutSessionResponse, error) {
	principal, ok := middleware_authentication.Principal(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, pkg_errors.BillingAuthenticationRequiredMessage)
	}
	if err := principal.Require(authentication.RequireDirectUser, authentication.RequireOrganization); err != nil {
		return nil, status.Error(codes.PermissionDenied, err.Error())
	}
	var invalid *pkg_errors.PlatformError
	slug := request.GetPlanSlug()
	if len(slug) == 0 || len(slug) > 50 {
		invalid = &pkg_errors.BillingInvalidCheckoutPlan
	}
	for _, character := range slug {
		if (character < 'a' || character > 'z') && (character < '0' || character > '9') && character != '-' {
			invalid = &pkg_errors.BillingInvalidCheckoutPlan
			break
		}
	}
	if invalid == nil && request.GetBillingInterval() != "monthly" && request.GetBillingInterval() != "yearly" {
		invalid = &pkg_errors.BillingInvalidInterval
	}
	key, keyErr := uuid.Parse(request.GetIdempotencyKey())
	if invalid == nil && (len(request.GetIdempotencyKey()) != 36 || keyErr != nil || key == uuid.Nil) {
		invalid = &pkg_errors.BillingInvalidIdempotencyKey
	}
	if invalid != nil {
		return &protos.CreateCheckoutSessionResponse{Code: invalid.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(invalid.Code), ErrorMessage: invalid.Error, HumanMessage: invalid.ErrorMessage}}, nil
	}
	// The local-read rollout does not create provider operations or session URLs.
	failure := pkg_errors.BillingDisabled
	return &protos.CreateCheckoutSessionResponse{Code: failure.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(failure.Code), ErrorMessage: failure.Error, HumanMessage: failure.ErrorMessage}}, nil
}

func (api *webBillingGRPCApi) CreateBillingManagementSession(ctx context.Context, request *protos.CreateBillingManagementSessionRequest) (*protos.CreateBillingManagementSessionResponse, error) {
	principal, ok := middleware_authentication.Principal(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, pkg_errors.BillingAuthenticationRequiredMessage)
	}
	if err := principal.Require(authentication.RequireDirectUser, authentication.RequireOrganization); err != nil {
		return nil, status.Error(codes.PermissionDenied, err.Error())
	}
	var invalid *pkg_errors.PlatformError
	switch request.GetAction() {
	case "MANAGE_BILLING", "PAYMENT_METHOD_UPDATE", "SUBSCRIPTION_UPDATE", "SUBSCRIPTION_CANCEL", "BILLING_DETAILS_UPDATE":
	default:
		invalid = &pkg_errors.BillingInvalidManagementAction
	}
	key, keyErr := uuid.Parse(request.GetIdempotencyKey())
	if invalid == nil && (len(request.GetIdempotencyKey()) != 36 || keyErr != nil || key == uuid.Nil) {
		invalid = &pkg_errors.BillingInvalidIdempotencyKey
	}
	if invalid != nil {
		return &protos.CreateBillingManagementSessionResponse{Code: invalid.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(invalid.Code), ErrorMessage: invalid.Error, HumanMessage: invalid.ErrorMessage}}, nil
	}
	failure := pkg_errors.BillingDisabled
	return &protos.CreateBillingManagementSessionResponse{Code: failure.HTTPStatusCodeInt32(), Error: &protos.Error{ErrorCode: uint64(failure.Code), ErrorMessage: failure.Error, HumanMessage: failure.ErrorMessage}}, nil
}
