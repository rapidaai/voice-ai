package web_api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	internal_entity "github.com/rapidaai/api/web-api/internal/entity"
	internal_service "github.com/rapidaai/api/web-api/internal/service"
	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/commons"
	pkg_errors "github.com/rapidaai/pkg/errors"
	middleware_authentication "github.com/rapidaai/pkg/middlewares/authentication"
	gorm_model "github.com/rapidaai/pkg/models/gorm"
	gorm_types "github.com/rapidaai/pkg/models/gorm/types"
	"github.com/rapidaai/protos"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const billingTestRequestKey = "f5e93c71-97b7-42a1-93b2-71c6b4c1f210"

type billingAPIService struct {
	calls          []string
	ctx            context.Context
	organizationID uint64
	query          internal_service.BillingInvoiceQuery
	paginate       *protos.Paginate
	addonName      string
	addonSlug      string
	now            time.Time
	count          int64
	err            error
	plans          []*internal_entity.BillingPlan
	subscription   *internal_entity.BillingSubscription
	overview       *internal_entity.BillingOverview
	invoices       []*internal_entity.BillingInvoice
	addons         []*internal_entity.BillingAddon
}

var _ internal_service.BillingService = (*billingAPIService)(nil)

func (service *billingAPIService) GetSubscriptions(context.Context, []uint64) (map[uint64]internal_entity.BillingSubscription, error) {
	service.calls = append(service.calls, "GetSubscriptions")
	return nil, service.err
}

func (service *billingAPIService) GetAllPlans(ctx context.Context, organizationID uint64) ([]*internal_entity.BillingPlan, error) {
	service.calls = append(service.calls, "GetAllPlans")
	service.ctx, service.organizationID = ctx, organizationID
	return service.plans, service.err
}

func (service *billingAPIService) GetSubscription(ctx context.Context, organizationID uint64) (*internal_entity.BillingSubscription, error) {
	service.calls = append(service.calls, "GetSubscription")
	service.ctx, service.organizationID = ctx, organizationID
	return service.subscription, service.err
}

func (service *billingAPIService) GetBillingOverview(ctx context.Context, organizationID uint64, now time.Time) (*internal_entity.BillingOverview, error) {
	service.calls = append(service.calls, "GetBillingOverview")
	service.ctx, service.organizationID, service.now = ctx, organizationID, now
	return service.overview, service.err
}

func (service *billingAPIService) ListInvoices(ctx context.Context, organizationID uint64, query internal_service.BillingInvoiceQuery, paginate *protos.Paginate) (int64, []*internal_entity.BillingInvoice, error) {
	service.calls = append(service.calls, "ListInvoices")
	service.ctx, service.organizationID, service.query, service.paginate = ctx, organizationID, query, paginate
	return service.count, service.invoices, service.err
}

func (service *billingAPIService) GetAllAddons(ctx context.Context, organizationID uint64, name, slug string, paginate *protos.Paginate) (int64, []*internal_entity.BillingAddon, error) {
	service.calls = append(service.calls, "GetAllAddons")
	service.ctx, service.organizationID, service.addonName, service.addonSlug, service.paginate = ctx, organizationID, name, slug, paginate
	return service.count, service.addons, service.err
}

type billingAPIResponse interface {
	GetCode() int32
	GetSuccess() bool
	GetError() *protos.Error
}

type billingAPICall struct {
	name string
	read bool
	call func(*webBillingGRPCApi, context.Context) (billingAPIResponse, error)
}

func billingAPICalls() []billingAPICall {
	return []billingAPICall{
		{"GetAllPlans", true, func(api *webBillingGRPCApi, ctx context.Context) (billingAPIResponse, error) {
			return api.GetAllPlans(ctx, &protos.GetAllPlansRequest{})
		}},
		{"GetSubscription", true, func(api *webBillingGRPCApi, ctx context.Context) (billingAPIResponse, error) {
			return api.GetSubscription(ctx, &protos.GetSubscriptionRequest{})
		}},
		{"GetBillingOverview", true, func(api *webBillingGRPCApi, ctx context.Context) (billingAPIResponse, error) {
			return api.GetBillingOverview(ctx, &protos.GetBillingOverviewRequest{})
		}},
		{"ListInvoices", true, func(api *webBillingGRPCApi, ctx context.Context) (billingAPIResponse, error) {
			return api.ListInvoices(ctx, &protos.ListInvoicesRequest{})
		}},
		{"GetAllAddons", true, func(api *webBillingGRPCApi, ctx context.Context) (billingAPIResponse, error) {
			return api.GetAllAddons(ctx, &protos.GetAllAddonsRequest{})
		}},
		{"CreateCheckoutSession", false, func(api *webBillingGRPCApi, ctx context.Context) (billingAPIResponse, error) {
			return api.CreateCheckoutSession(ctx, &protos.CreateCheckoutSessionRequest{PlanSlug: "scale", BillingInterval: "monthly", IdempotencyKey: billingTestRequestKey})
		}},
		{"CreateBillingManagementSession", false, func(api *webBillingGRPCApi, ctx context.Context) (billingAPIResponse, error) {
			return api.CreateBillingManagementSession(ctx, &protos.CreateBillingManagementSessionRequest{Action: "MANAGE_BILLING", IdempotencyKey: billingTestRequestKey})
		}},
	}
}

func billingAPIContext(t *testing.T, organizationID uint64) context.Context {
	t.Helper()
	ctx, err := middleware_authentication.ContextWithPrincipal(context.Background(), onboardingAuthentication(t, 11, organizationID))
	if err != nil {
		t.Fatal(err)
	}
	return ctx
}

func assertBillingFailure(t *testing.T, response billingAPIResponse, err error, want pkg_errors.PlatformError) {
	t.Helper()
	if err != nil || response.GetSuccess() || response.GetCode() != want.HTTPStatusCodeInt32() {
		t.Fatalf("response=%v error=%v, want failure %+v", response, err, want)
	}
	actual := response.GetError()
	if actual.GetErrorCode() != uint64(want.Code) || actual.GetErrorMessage() != want.Error || actual.GetHumanMessage() != want.ErrorMessage {
		t.Fatalf("error envelope=%v, want %+v", actual, want)
	}
}

func TestBillingControllersRequireDirectUserAndOrganization(t *testing.T) {
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatal(err)
	}
	project, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 77}, authentication.Tenant{OrganizationID: 23, ProjectID: 31},
		authentication.Proof{Method: authentication.AuthenticationProjectCredential, Audience: authentication.AudienceManagement, Reference: authentication.ProofReference{Type: authentication.ProofReferenceCredential, Value: "77"}}, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	organization, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityOrganizationCredential, ID: 78}, authentication.Tenant{OrganizationID: 23},
		authentication.Proof{Method: authentication.AuthenticationOrganizationCredential, Reference: authentication.ProofReference{Type: authentication.ProofReferenceCredential, Value: "78"}}, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	proof := authentication.Proof{Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal, Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "billing-test-key"}}
	servicePrincipal, err := authentication.NewDirectPrincipal(authentication.Identity{Type: authentication.IdentityService, ID: 79, Issuer: "test-service"}, authentication.Tenant{OrganizationID: 23}, proof, nil)
	if err != nil {
		t.Fatal(err)
	}
	delegated, err := authentication.NewDelegatedPrincipal(authentication.Identity{Type: authentication.IdentityUser, ID: 11}, authentication.ServiceActor{ID: 79, Issuer: "test-service"}, authentication.Tenant{OrganizationID: 23}, proof, nil)
	if err != nil {
		t.Fatal(err)
	}
	delegatedWithoutOrganization, err := authentication.NewDelegatedPrincipal(authentication.Identity{Type: authentication.IdentityUser, ID: 11}, authentication.ServiceActor{ID: 79, Issuer: "test-service"}, authentication.Tenant{}, proof, nil)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		ctx     context.Context
		code    codes.Code
		message string
	}{
		{"missing authentication", context.Background(), codes.Unauthenticated, pkg_errors.BillingAuthenticationRequiredMessage},
		{"missing organization", billingAPIContext(t, 0), codes.PermissionDenied, pkg_errors.BillingOrganizationRequiredMessage},
	}
	for _, candidate := range []struct {
		name      string
		principal authentication.Principal
	}{{"project", project}, {"organization credential", organization}, {"service", servicePrincipal}, {"delegated user", delegated}, {"delegated user without organization", delegatedWithoutOrganization}} {
		ctx, err := middleware_authentication.ContextWithPrincipal(context.Background(), candidate.principal)
		if err != nil {
			t.Fatal(err)
		}
		cases = append(cases, struct {
			name    string
			ctx     context.Context
			code    codes.Code
			message string
		}{candidate.name, ctx, codes.PermissionDenied, pkg_errors.BillingUserAuthenticationRequiredMessage})
	}
	for _, method := range billingAPICalls() {
		for _, test := range cases {
			t.Run(method.name+"/"+test.name, func(t *testing.T) {
				service := &billingAPIService{}
				response, err := method.call(&webBillingGRPCApi{logger: logger, billingService: service}, test.ctx)
				if status.Code(err) != test.code || status.Convert(err).Message() != test.message || response.GetCode() != 0 {
					t.Fatalf("response=%v error=%v", response, err)
				}
				if len(service.calls) != 0 {
					t.Fatalf("rejected principal reached service: %v", service.calls)
				}
			})
		}
	}
}

func TestBillingReadControllersDispatchWithinSelectedOrganization(t *testing.T) {
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatal(err)
	}
	ctx := billingAPIContext(t, 23)
	for _, method := range billingAPICalls() {
		if !method.read {
			continue
		}
		t.Run(method.name, func(t *testing.T) {
			service := &billingAPIService{
				plans: []*internal_entity.BillingPlan{{Audited: gorm_model.Audited{Id: 41}, Slug: "launch"}}, subscription: &internal_entity.BillingSubscription{Audited: gorm_model.Audited{Id: 42}},
				overview: &internal_entity.BillingOverview{PaymentState: "NONE"}, invoices: []*internal_entity.BillingInvoice{{ProviderInvoiceID: "invoice-43"}}, count: 1,
				addons: []*internal_entity.BillingAddon{{ID: 44, Slug: "addon"}},
			}
			before := time.Now()
			response, err := method.call(&webBillingGRPCApi{logger: logger, billingService: service}, ctx)
			if err != nil || !response.GetSuccess() || response.GetCode() != 200 || response.GetError() != nil {
				t.Fatalf("response=%v error=%v", response, err)
			}
			if len(service.calls) != 1 || service.calls[0] != method.name || service.organizationID != 23 || service.ctx != ctx {
				t.Fatalf("incorrect scoped dispatch: %+v", service)
			}
			switch actual := response.(type) {
			case *protos.GetAllPlansResponse:
				if len(actual.GetData()) != 1 || actual.GetData()[0].GetId() != service.plans[0].Id || actual.GetData()[0].GetSlug() != service.plans[0].Slug {
					t.Fatal("catalog result changed")
				}
			case *protos.GetSubscriptionResponse:
				if actual.GetData().GetId() != service.subscription.Id {
					t.Fatal("subscription result changed")
				}
			case *protos.GetBillingOverviewResponse:
				if actual.GetData().GetPaymentState() != service.overview.PaymentState || service.now.Before(before) || service.now.After(time.Now()) || service.now.Location() != time.UTC {
					t.Fatal("overview result or UTC calculation time changed")
				}
			case *protos.ListInvoicesResponse:
				if len(actual.GetData()) != 1 || actual.GetData()[0].GetId() != service.invoices[0].ProviderInvoiceID || actual.GetPaginated().GetTotalItem() != 1 {
					t.Fatal("invoice result changed")
				}
			case *protos.GetAllAddonsResponse:
				if len(actual.GetData()) != 1 || actual.GetData()[0].GetId() != service.addons[0].ID || actual.GetData()[0].GetSlug() != service.addons[0].Slug || actual.GetPaginated().GetTotalItem() != 1 {
					t.Fatal("add-on result changed")
				}
			}
		})
	}
}

func TestBillingReadControllersMapErrorsWithoutPrivateDetails(t *testing.T) {
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatal(err)
	}
	ctx := billingAPIContext(t, 23)
	cases := []struct {
		name     string
		err      error
		code     codes.Code
		message  string
		notFound bool
	}{
		{"canceled", fmt.Errorf("private query: %w", context.Canceled), codes.Canceled, pkg_errors.BillingRequestCanceledMessage, false},
		{"deadline", fmt.Errorf("private query: %w", context.DeadlineExceeded), codes.DeadlineExceeded, pkg_errors.BillingRequestDeadlineExceededMessage, false},
		{"not found", fmt.Errorf("private row: %w", pkg_errors.BillingNotFoundError{}), codes.OK, "", true},
		{"invalid projection", pkg_errors.BillingProjectionInvalidError{}, codes.Internal, pkg_errors.BillingOperationFailedMessage, false},
		{"database failure", errors.New("private password=example customer=internal-id"), codes.Internal, pkg_errors.BillingOperationFailedMessage, false},
	}
	for _, method := range billingAPICalls() {
		if !method.read {
			continue
		}
		for _, test := range cases {
			t.Run(method.name+"/"+test.name, func(t *testing.T) {
				service := &billingAPIService{err: test.err}
				response, err := method.call(&webBillingGRPCApi{logger: logger, billingService: service}, ctx)
				if test.notFound {
					assertBillingFailure(t, response, err, pkg_errors.BillingNotFound)
				} else if status.Code(err) != test.code || status.Convert(err).Message() != test.message || response.GetCode() != 0 {
					t.Fatalf("response=%v error=%v", response, err)
				}
				if len(service.calls) != 1 || service.ctx != ctx {
					t.Fatal("error path did not preserve request context")
				}
			})
		}
	}
}

func TestBillingListPaginationAndCountBounds(t *testing.T) {
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatal(err)
	}
	ctx := billingAPIContext(t, 23)
	for _, endpoint := range []string{"invoices", "addons"} {
		for _, test := range []struct {
			name               string
			page               *protos.Paginate
			wantPage, wantSize uint32
			invalid            bool
		}{
			{"default", nil, 1, 10, false}, {"zero", &protos.Paginate{}, 1, 10, false},
			{"maximum size", &protos.Paginate{Page: 2, PageSize: 100}, 2, 100, false},
			{"largest page", &protos.Paginate{Page: math.MaxUint32, PageSize: 100}, math.MaxUint32, 100, uint64(math.MaxUint32-1)*100 > uint64(math.MaxInt)},
			{"oversize", &protos.Paginate{Page: 1, PageSize: 101}, 0, 0, true},
		} {
			t.Run(endpoint+"/"+test.name, func(t *testing.T) {
				service := &billingAPIService{}
				api := &webBillingGRPCApi{logger: logger, billingService: service}
				var response billingAPIResponse
				var err error
				if endpoint == "invoices" {
					response, err = api.ListInvoices(ctx, &protos.ListInvoicesRequest{Paginate: test.page})
				} else {
					response, err = api.GetAllAddons(ctx, &protos.GetAllAddonsRequest{Paginate: test.page})
				}
				if test.invalid {
					assertBillingFailure(t, response, err, pkg_errors.BillingInvalidPagination)
					if len(service.calls) != 0 {
						t.Fatal("invalid pagination reached service")
					}
				} else if err != nil || !response.GetSuccess() || service.paginate.GetPage() != test.wantPage || service.paginate.GetPageSize() != test.wantSize {
					t.Fatalf("response=%v page=%v error=%v", response, service.paginate, err)
				}
			})
		}
		for _, count := range []int64{-1, math.MaxUint32, int64(math.MaxUint32) + 1} {
			t.Run(fmt.Sprintf("%s/count-%d", endpoint, count), func(t *testing.T) {
				service := &billingAPIService{count: count}
				api := &webBillingGRPCApi{logger: logger, billingService: service}
				var response billingAPIResponse
				var err error
				var total uint32
				if endpoint == "invoices" {
					actual, callErr := api.ListInvoices(ctx, nil)
					response, err, total = actual, callErr, actual.GetPaginated().GetTotalItem()
				} else {
					actual, callErr := api.GetAllAddons(ctx, nil)
					response, err, total = actual, callErr, actual.GetPaginated().GetTotalItem()
				}
				if count == math.MaxUint32 {
					if err != nil || !response.GetSuccess() || total != math.MaxUint32 {
						t.Fatalf("valid count response=%v error=%v", response, err)
					}
				} else if status.Code(err) != codes.Internal || status.Convert(err).Message() != pkg_errors.BillingCountOutOfRangeMessage {
					t.Fatalf("overflow response=%v error=%v", response, err)
				}
			})
		}
	}
}

func TestBillingInvoiceCriteriaDispatchAndEqualityDefault(t *testing.T) {
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatal(err)
	}
	ctx := billingAPIContext(t, 23)
	service := &billingAPIService{}
	api := &webBillingGRPCApi{logger: logger, billingService: service}
	response, err := api.ListInvoices(ctx, &protos.ListInvoicesRequest{Criterias: []*protos.Criteria{
		{Key: "number", Logic: "contains", Value: " INV-%_ "}, {Key: "planName", Logic: "contains", Value: " Scale "},
		{Key: "status", Logic: "=", Value: " PAYMENT_FAILED "}, {Key: "issuedAt", Logic: ">=", Value: "2026-12-01T05:30:00+05:30"}, {Key: "issuedAt", Logic: "<", Value: "2027-01-01T00:00:00Z"},
	}, Paginate: &protos.Paginate{Page: 3, PageSize: 25}})
	if err != nil || !response.GetSuccess() {
		t.Fatalf("response=%v error=%v", response, err)
	}
	if service.query.Number != "INV-%_" || service.query.PlanName != "Scale" || service.query.Status != "PAYMENT_FAILED" || service.query.IssuedFrom == nil || service.query.IssuedTo == nil {
		t.Fatalf("filters=%+v", service.query)
	}
	if service.query.IssuedFrom.Format(time.RFC3339) != "2026-12-01T00:00:00Z" || service.query.IssuedTo.Format(time.RFC3339) != "2027-01-01T00:00:00Z" || service.query.IssuedFrom.Location() != time.UTC {
		t.Fatal("date bounds must reach the owner as UTC instants")
	}
	if service.paginate.GetPage() != 3 || service.paginate.GetPageSize() != 25 {
		t.Fatalf("paginate=%v", service.paginate)
	}
	for _, invoiceStatus := range []string{"OPEN", "PAID", "PAYMENT_FAILED", "VOID", "UNCOLLECTIBLE", "EXPIRED"} {
		for _, logic := range []string{"=", ""} {
			t.Run(invoiceStatus+"/"+logic, func(t *testing.T) {
				service := &billingAPIService{}
				response, err := (&webBillingGRPCApi{logger: logger, billingService: service}).ListInvoices(ctx, &protos.ListInvoicesRequest{Criterias: []*protos.Criteria{{Key: "status", Logic: logic, Value: invoiceStatus}}})
				if err != nil || !response.GetSuccess() || service.query.Status != invoiceStatus {
					t.Fatalf("response=%v query=%+v error=%v", response, service.query, err)
				}
			})
		}
	}
}

func TestBillingInvoiceCriteriaRejectInvalidRequests(t *testing.T) {
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatal(err)
	}
	ctx := billingAPIContext(t, 23)
	from := &protos.Criteria{Key: "issuedAt", Logic: ">=", Value: "2026-12-25T00:00:00Z"}
	cases := []struct {
		name     string
		criteria []*protos.Criteria
		want     pkg_errors.PlatformError
	}{
		{"nil filter", []*protos.Criteria{nil}, pkg_errors.BillingInvalidInvoiceCriteria},
		{"blank", []*protos.Criteria{{Key: "number", Logic: "contains", Value: " "}}, pkg_errors.BillingInvalidInvoiceCriteria},
		{"duplicate text", []*protos.Criteria{{Key: "number", Logic: "contains", Value: "A"}, {Key: "number", Logic: "contains", Value: "B"}}, pkg_errors.BillingInvalidInvoiceCriteria},
		{"duplicate default equality", []*protos.Criteria{{Key: "status", Value: "OPEN"}, {Key: "status", Logic: "=", Value: "PAID"}}, pkg_errors.BillingInvalidInvoiceCriteria},
		{"unsupported key", []*protos.Criteria{{Key: "organizationId", Logic: "=", Value: "24"}}, pkg_errors.BillingInvalidInvoiceCriteria},
		{"unsupported operator", []*protos.Criteria{{Key: "planName", Logic: "=", Value: "Scale"}}, pkg_errors.BillingInvalidInvoiceCriteria},
		{"unknown status", []*protos.Criteria{{Key: "status", Logic: "=", Value: "DRAFT"}}, pkg_errors.BillingInvalidInvoiceCriteria},
		{"lowercase status", []*protos.Criteria{{Key: "status", Logic: "=", Value: "paid"}}, pkg_errors.BillingInvalidInvoiceCriteria},
		{"status contains", []*protos.Criteria{{Key: "status", Logic: "contains", Value: "OPEN"}}, pkg_errors.BillingInvalidInvoiceCriteria},
		{"invalid timestamp", []*protos.Criteria{{Key: "issuedAt", Logic: ">=", Value: "yesterday"}}, pkg_errors.BillingInvalidInvoiceCriteria},
		{"timestamp without zone", []*protos.Criteria{{Key: "issuedAt", Logic: ">=", Value: "2026-12-25T00:00:00"}}, pkg_errors.BillingInvalidInvoiceCriteria},
		{"timestamp outside protobuf range", []*protos.Criteria{{Key: "issuedAt", Logic: ">=", Value: "0000-01-01T00:00:00Z"}}, pkg_errors.BillingInvalidInvoiceCriteria},
		{"unsupported date operator", []*protos.Criteria{{Key: "issuedAt", Logic: "<=", Value: "2026-12-25T00:00:00Z"}}, pkg_errors.BillingInvalidInvoiceCriteria},
		{"duplicate lower bound", []*protos.Criteria{from, from}, pkg_errors.BillingInvalidInvoiceCriteria},
		{"equal range", []*protos.Criteria{from, {Key: "issuedAt", Logic: "<", Value: "2026-12-25T00:00:00Z"}}, pkg_errors.BillingInvalidDateRange},
		{"reversed range", []*protos.Criteria{from, {Key: "issuedAt", Logic: "<", Value: "2026-12-24T00:00:00Z"}}, pkg_errors.BillingInvalidDateRange},
		{"invalid utf8", []*protos.Criteria{{Key: "number", Logic: "contains", Value: string([]byte{0xff})}}, pkg_errors.BillingInvalidInvoiceCriteria},
		{"NUL text", []*protos.Criteria{{Key: "number", Logic: "contains", Value: "INV\x00A"}}, pkg_errors.BillingInvalidInvoiceCriteria},
		{"long text", []*protos.Criteria{{Key: "number", Logic: "contains", Value: strings.Repeat("a", 201)}}, pkg_errors.BillingInvalidInvoiceCriteria},
		{"too many", []*protos.Criteria{from, from, from, from, from, from}, pkg_errors.BillingInvalidInvoiceCriteria},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			service := &billingAPIService{}
			response, err := (&webBillingGRPCApi{logger: logger, billingService: service}).ListInvoices(ctx, &protos.ListInvoicesRequest{Criterias: test.criteria})
			assertBillingFailure(t, response, err, test.want)
			if len(service.calls) != 0 {
				t.Fatalf("invalid filters reached service: %+v", service.query)
			}
		})
	}
}

func TestBillingAddonCriteriaAndEmptyCatalog(t *testing.T) {
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatal(err)
	}
	ctx := billingAPIContext(t, 23)
	for _, logic := range []string{"=", ""} {
		service := &billingAPIService{addons: []*internal_entity.BillingAddon{}}
		response, err := (&webBillingGRPCApi{logger: logger, billingService: service}).GetAllAddons(ctx, &protos.GetAllAddonsRequest{Criterias: []*protos.Criteria{{Key: "name", Logic: "contains", Value: " Extra "}, {Key: "slug", Logic: logic, Value: " extra-storage "}}})
		if err != nil || !response.GetSuccess() || len(response.GetData()) != 0 || response.GetPaginated().GetTotalItem() != 0 || response.GetPaginated().GetCurrentPage() != 1 {
			t.Fatalf("empty catalog response=%v error=%v", response, err)
		}
		if service.addonName != "Extra" || service.addonSlug != "extra-storage" || service.organizationID != 23 {
			t.Fatalf("filters not scoped: %+v", service)
		}
	}
	for _, test := range []struct {
		name     string
		criteria []*protos.Criteria
	}{
		{"nil", []*protos.Criteria{nil}},
		{"empty", []*protos.Criteria{{Key: "name", Logic: "contains", Value: " "}}},
		{"unsupported key", []*protos.Criteria{{Key: "organizationId", Logic: "=", Value: "24"}}},
		{"unsupported name logic", []*protos.Criteria{{Key: "name", Logic: "=", Value: "Extra"}}},
		{"unsupported slug logic", []*protos.Criteria{{Key: "slug", Logic: "contains", Value: "extra"}}},
		{"duplicate slug", []*protos.Criteria{{Key: "slug", Value: "extra"}, {Key: "slug", Logic: "=", Value: "other"}}},
		{"duplicate name", []*protos.Criteria{{Key: "name", Logic: "contains", Value: "Extra"}, {Key: "name", Logic: "contains", Value: "Other"}}},
		{"invalid utf8", []*protos.Criteria{{Key: "name", Logic: "contains", Value: string([]byte{0xff})}}},
		{"NUL text", []*protos.Criteria{{Key: "name", Logic: "contains", Value: "a\x00b"}}},
		{"long text", []*protos.Criteria{{Key: "name", Logic: "contains", Value: strings.Repeat("a", 201)}}},
		{"too many", []*protos.Criteria{{Key: "name", Logic: "contains", Value: "Extra"}, {Key: "slug", Logic: "=", Value: "extra"}, {Key: "name", Logic: "contains", Value: "Other"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &billingAPIService{}
			response, err := (&webBillingGRPCApi{logger: logger, billingService: service}).GetAllAddons(ctx, &protos.GetAllAddonsRequest{Criterias: test.criteria})
			assertBillingFailure(t, response, err, pkg_errors.BillingInvalidAddonCriteria)
			if len(service.calls) != 0 {
				t.Fatal("invalid add-on criteria reached service")
			}
		})
	}
}

func TestBillingCheckoutValidationAndDisabledStage(t *testing.T) {
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatal(err)
	}
	ctx := billingAPIContext(t, 23)
	for _, test := range []struct {
		name    string
		request *protos.CreateCheckoutSessionRequest
		want    pkg_errors.PlatformError
	}{
		{"nil", nil, pkg_errors.BillingInvalidCheckoutPlan},
		{"blank slug", &protos.CreateCheckoutSessionRequest{}, pkg_errors.BillingInvalidCheckoutPlan},
		{"uppercase slug", &protos.CreateCheckoutSessionRequest{PlanSlug: "Scale"}, pkg_errors.BillingInvalidCheckoutPlan},
		{"padded slug", &protos.CreateCheckoutSessionRequest{PlanSlug: " scale"}, pkg_errors.BillingInvalidCheckoutPlan},
		{"slug punctuation", &protos.CreateCheckoutSessionRequest{PlanSlug: "scale_plus"}, pkg_errors.BillingInvalidCheckoutPlan},
		{"long slug", &protos.CreateCheckoutSessionRequest{PlanSlug: strings.Repeat("a", 51)}, pkg_errors.BillingInvalidCheckoutPlan},
		{"missing interval", &protos.CreateCheckoutSessionRequest{PlanSlug: "scale"}, pkg_errors.BillingInvalidInterval},
		{"unknown interval", &protos.CreateCheckoutSessionRequest{PlanSlug: "scale", BillingInterval: "month"}, pkg_errors.BillingInvalidInterval},
		{"missing key", &protos.CreateCheckoutSessionRequest{PlanSlug: "scale", BillingInterval: "monthly"}, pkg_errors.BillingInvalidIdempotencyKey},
		{"invalid key", &protos.CreateCheckoutSessionRequest{PlanSlug: "scale", BillingInterval: "monthly", IdempotencyKey: "invalid"}, pkg_errors.BillingInvalidIdempotencyKey},
		{"nil UUID", &protos.CreateCheckoutSessionRequest{PlanSlug: "scale", BillingInterval: "monthly", IdempotencyKey: "00000000-0000-0000-0000-000000000000"}, pkg_errors.BillingInvalidIdempotencyKey},
		{"compact UUID", &protos.CreateCheckoutSessionRequest{PlanSlug: "scale", BillingInterval: "monthly", IdempotencyKey: strings.ReplaceAll(billingTestRequestKey, "-", "")}, pkg_errors.BillingInvalidIdempotencyKey},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &billingAPIService{}
			response, err := (&webBillingGRPCApi{logger: logger, billingService: service}).CreateCheckoutSession(ctx, test.request)
			assertBillingFailure(t, response, err, test.want)
			if len(service.calls) != 0 || response.GetData().GetUrl() != "" {
				t.Fatal("invalid checkout created a session or reached service")
			}
		})
	}
	for _, interval := range []string{"monthly", "yearly"} {
		service := &billingAPIService{}
		response, err := (&webBillingGRPCApi{logger: logger, billingService: service}).CreateCheckoutSession(ctx, &protos.CreateCheckoutSessionRequest{PlanSlug: "scale", BillingInterval: interval, IdempotencyKey: billingTestRequestKey})
		assertBillingFailure(t, response, err, pkg_errors.BillingDisabled)
		if response.GetCode() != 412 || response.GetError().GetErrorCode() != 12608 || response.GetData() != nil || len(service.calls) != 0 {
			t.Fatal("disabled checkout must produce no hosted result or service side effect")
		}
	}
}

func TestBillingManagementValidationAndDisabledStage(t *testing.T) {
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatal(err)
	}
	ctx := billingAPIContext(t, 23)
	for _, action := range []string{"MANAGE_BILLING", "PAYMENT_METHOD_UPDATE", "SUBSCRIPTION_UPDATE", "SUBSCRIPTION_CANCEL", "BILLING_DETAILS_UPDATE"} {
		t.Run(action, func(t *testing.T) {
			service := &billingAPIService{}
			response, err := (&webBillingGRPCApi{logger: logger, billingService: service}).CreateBillingManagementSession(ctx, &protos.CreateBillingManagementSessionRequest{Action: action, IdempotencyKey: billingTestRequestKey})
			assertBillingFailure(t, response, err, pkg_errors.BillingDisabled)
			if response.GetCode() != 412 || response.GetError().GetErrorCode() != 12608 || response.GetUrl() != "" || len(service.calls) != 0 {
				t.Fatal("disabled management must produce no URL or service side effect")
			}
		})
	}
	for _, test := range []struct {
		name    string
		request *protos.CreateBillingManagementSessionRequest
		want    pkg_errors.PlatformError
	}{
		{"nil", nil, pkg_errors.BillingInvalidManagementAction},
		{"unknown action", &protos.CreateBillingManagementSessionRequest{Action: "DEFAULT", IdempotencyKey: billingTestRequestKey}, pkg_errors.BillingInvalidManagementAction},
		{"lowercase action", &protos.CreateBillingManagementSessionRequest{Action: "manage_billing", IdempotencyKey: billingTestRequestKey}, pkg_errors.BillingInvalidManagementAction},
		{"missing key", &protos.CreateBillingManagementSessionRequest{Action: "MANAGE_BILLING"}, pkg_errors.BillingInvalidIdempotencyKey},
		{"invalid key", &protos.CreateBillingManagementSessionRequest{Action: "MANAGE_BILLING", IdempotencyKey: "invalid"}, pkg_errors.BillingInvalidIdempotencyKey},
		{"nil UUID", &protos.CreateBillingManagementSessionRequest{Action: "MANAGE_BILLING", IdempotencyKey: "00000000-0000-0000-0000-000000000000"}, pkg_errors.BillingInvalidIdempotencyKey},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &billingAPIService{}
			response, err := (&webBillingGRPCApi{logger: logger, billingService: service}).CreateBillingManagementSession(ctx, test.request)
			assertBillingFailure(t, response, err, test.want)
			if response.GetUrl() != "" || len(service.calls) != 0 {
				t.Fatal("invalid management request produced a URL or reached service")
			}
		})
	}
}

func TestBillingControllersConvertSubscriptionEntities(t *testing.T) {
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatal(err)
	}
	at := gorm_model.TimeWrapper(time.Date(2026, 12, 1, 0, 0, 0, 123, time.FixedZone("IST", 19800)))
	end := gorm_model.TimeWrapper(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
	kind, privateID := "SCHEDULED_CHANGE", "private-provider-reference"
	for _, pending := range []bool{false, true} {
		subscription := &internal_entity.BillingSubscription{
			Audited:        gorm_model.Audited{Id: 42, CreatedDate: at},
			Mutable:        gorm_model.Mutable{Status: "ACTIVE"},
			OrganizationID: 23, BillingPlanID: 41, BillingInterval: "monthly", CurrentPeriodStart: at,
			SubscriptionState: "ACTIVE", ProviderSubscriptionID: &privateID, ProviderPriceID: &privateID,
			Metadata: gorm_types.InterfaceMap{"secret": "private-metadata"},
			Plan: &internal_entity.BillingPlan{
				Audited: gorm_model.Audited{Id: 41}, Slug: "scale", Currency: "usd", PriceMonthly: 50000,
				StripeURL: "private-stripe-url", ProviderProductID: &privateID,
				Quotas: []*internal_entity.BillingPlanQuota{{ResourceType: "connected_minutes", QuotaLimit: 100000, Unit: "minute", AllowanceKind: "LIMITED"}},
			},
		}
		if pending {
			subscription.PendingChangeKind, subscription.PendingChangeEffectiveAt = &kind, &end
			subscription.PendingPlan = &internal_entity.BillingPlan{Slug: "grow"}
			subscription.CurrentPeriodEnd, subscription.UpdatedDate = &end, at
		}
		service := &billingAPIService{subscription: subscription, overview: &internal_entity.BillingOverview{
			Subscription: subscription, PaymentState: "OK", UpcomingInvoiceState: "UNAVAILABLE",
			UsagePeriodStart: at, UsagePeriodEnd: &end,
			BillingDetails:       &internal_entity.BillingDetails{Email: "contact@example.com", Address: &internal_entity.BillingPostalAddress{PostalCode: "12345"}, TaxIDs: []*internal_entity.BillingTaxID{{Type: "eu_vat", Value: "DE123456789"}}},
			DefaultPaymentMethod: &internal_entity.BillingPaymentMethod{Type: "CARD", Brand: "visa", Last4: "4242", ExpMonth: 8, ExpYear: 2028},
			PaidThisYear:         []*internal_entity.BillingMoney{{AmountMinor: 50000, Currency: "usd"}},
			Outstanding:          []*internal_entity.BillingOutstandingTotal{{AmountRemaining: &internal_entity.BillingMoney{AmountMinor: 100, Currency: "eur"}, InvoiceCount: 1, PaymentFailedCount: 1}},
			PendingOperation:     &internal_entity.BillingOperation{Audited: gorm_model.Audited{Id: 8}, Kind: "checkout", State: "OPEN", IdempotencyKey: privateID},
		}}
		api := &webBillingGRPCApi{logger: logger, billingService: service}
		response, err := api.GetSubscription(billingAPIContext(t, 23), nil)
		if err != nil || !response.GetSuccess() {
			t.Fatalf("subscription response=%v error=%v", response, err)
		}
		overview, err := api.GetBillingOverview(billingAPIContext(t, 23), nil)
		if err != nil || !overview.GetSuccess() {
			t.Fatalf("overview response=%v error=%v", overview, err)
		}
		for _, converted := range []*protos.BillingSubscription{response.Data, overview.Data.Subscription} {
			if converted.Id != 42 || converted.OrganizationId != 23 || converted.BillingPlanId != 41 || converted.Status != "ACTIVE" || converted.SubscriptionState != "ACTIVE" || converted.Plan.GetSlug() != "scale" || converted.Plan.PriceMonthly != 50000 || len(converted.Plan.Quotas) != 1 || converted.Plan.Quotas[0].QuotaLimit != 100000 || !converted.CurrentPeriodStart.AsTime().Equal(time.Time(at)) || !converted.CreatedDate.AsTime().Equal(time.Time(at)) {
				t.Fatalf("subscription entity conversion=%v", converted)
			}
			if pending {
				if converted.PendingChange.GetKind() != kind || converted.PendingChange.PlanSlug != "grow" || !converted.PendingChange.EffectiveAt.AsTime().Equal(time.Time(end)) || !converted.CurrentPeriodEnd.AsTime().Equal(time.Time(end)) || !converted.UpdatedDate.AsTime().Equal(time.Time(at)) {
					t.Fatalf("pending subscription conversion=%v", converted)
				}
			} else if converted.PendingChange != nil || converted.CurrentPeriodEnd != nil || converted.UpdatedDate != nil {
				t.Fatalf("absent fields gained values: %v", converted)
			}
			if len(converted.Addons) != 0 {
				t.Fatal("conversion enabled add-ons")
			}
		}
		actual := overview.Data
		if actual.BillingDetails.GetEmail() != "contact@example.com" || actual.BillingDetails.GetAddress().GetPostalCode() != "12345" || len(actual.BillingDetails.TaxIds) != 1 || actual.BillingDetails.TaxIds[0].Value != "DE123456789" || actual.DefaultPaymentMethod.GetLast4() != "4242" || len(actual.PaidThisYear) != 1 || actual.PaidThisYear[0].AmountMinor != 50000 || len(actual.Outstanding) != 1 || actual.Outstanding[0].AmountRemaining.Currency != "eur" || actual.Outstanding[0].PaymentFailedCount != 1 || actual.PendingOperation.GetId() != 8 || !actual.UsagePeriodStart.AsTime().Equal(time.Time(at)) || !actual.UsagePeriodEnd.AsTime().Equal(time.Time(end)) {
			t.Fatalf("overview entity conversion=%v", actual)
		}
		if actual.UpcomingInvoice != nil || actual.MeteredChargesEnabled || len(actual.SupportedActions) != 0 {
			t.Fatal("conversion enabled hosted billing or usage charging")
		}
		encoded, err := json.Marshal(overview)
		if err != nil || strings.Contains(string(encoded), "private-") {
			t.Fatalf("overview exposed provider internals: %s error=%v", encoded, err)
		}
	}
}

func TestBillingControllerConvertsInvoiceIdentityMoneyAndNullableTax(t *testing.T) {
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatal(err)
	}
	at := gorm_model.TimeWrapper(time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC))
	tax, number, privateID := int64(0), "INV-42", "private-subscription"
	invoice := &internal_entity.BillingInvoice{
		Audited: gorm_model.Audited{Id: 9001}, OrganizationID: 23, ProviderInvoiceID: "invoice-42", ProviderSubscriptionID: &privateID,
		Number: &number, Status: "OPEN", LastPaymentAttemptFailed: true, PlanName: "Scale", Currency: "jpy",
		Subtotal: math.MaxInt64, Total: math.MaxInt64, AmountDue: 100, AmountPaid: 25, AmountRemaining: 75,
		TaxStatus: "UNAVAILABLE", IssuedAt: at,
	}
	service := &billingAPIService{count: 1, invoices: []*internal_entity.BillingInvoice{invoice}}
	api := &webBillingGRPCApi{logger: logger, billingService: service}
	for _, hasTax := range []bool{false, true} {
		if hasTax {
			invoice.Tax, invoice.TaxStatus, invoice.PeriodEnd = &tax, "CALCULATED", &at
		}
		response, err := api.ListInvoices(billingAPIContext(t, 23), nil)
		if err != nil || !response.GetSuccess() || len(response.Data) != 1 {
			t.Fatalf("invoice response=%v error=%v", response, err)
		}
		actual := response.Data[0]
		if actual.Id != "invoice-42" || actual.Number != number || actual.Status != "PAYMENT_FAILED" || actual.Subtotal.GetAmountMinor() != math.MaxInt64 || actual.Total.GetAmountMinor() != math.MaxInt64 || actual.Total.GetCurrency() != "jpy" || actual.AmountDue.GetAmountMinor() != 100 || actual.AmountPaid.GetAmountMinor() != 25 || actual.AmountRemaining.GetAmountMinor() != 75 || !actual.IssuedAt.AsTime().Equal(time.Time(at)) {
			t.Fatalf("invoice conversion=%v", actual)
		}
		if hasTax {
			if actual.Tax == nil || actual.Tax.AmountMinor != 0 || actual.Tax.Currency != "jpy" || !actual.PeriodEnd.AsTime().Equal(time.Time(at)) || actual.TaxStatus != "CALCULATED" {
				t.Fatalf("zero tax or period lost: %v", actual)
			}
		} else if actual.Tax != nil || actual.PeriodEnd != nil || actual.TaxStatus != "UNAVAILABLE" {
			t.Fatalf("unknown tax gained a value: %v", actual)
		}
		if invoice.Status != "OPEN" || invoice.Id != 9001 {
			t.Fatal("controller mutated the stored invoice")
		}
		encoded, err := json.Marshal(response)
		if err != nil || strings.Contains(string(encoded), "private-") || strings.Contains(string(encoded), "9001") {
			t.Fatalf("invoice exposed internal identifiers: %s error=%v", encoded, err)
		}
	}
}

func TestBillingControllerRejectsEntityConversionFailure(t *testing.T) {
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatal(err)
	}
	subscription := &internal_entity.BillingSubscription{Metadata: gorm_types.InterfaceMap{"invalid": math.Inf(1)}}
	service := &billingAPIService{subscription: subscription, overview: &internal_entity.BillingOverview{Subscription: subscription}}
	api := &webBillingGRPCApi{logger: logger, billingService: service}
	for _, call := range billingAPICalls() {
		if call.name != "GetSubscription" && call.name != "GetBillingOverview" {
			continue
		}
		response, err := call.call(api, billingAPIContext(t, 23))
		if status.Code(err) != codes.Internal || status.Convert(err).Message() != pkg_errors.BillingOperationFailedMessage || response.GetCode() != 0 {
			t.Fatalf("conversion failure response=%v error=%v", response, err)
		}
	}
}
