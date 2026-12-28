package web_api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	internal_entity "github.com/rapidaai/api/web-api/internal/entity"
	internal_service "github.com/rapidaai/api/web-api/internal/service"
	internal_organization_service "github.com/rapidaai/api/web-api/internal/service/organization"
	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/commons"
	pkg_errors "github.com/rapidaai/pkg/errors"
	middleware_authentication "github.com/rapidaai/pkg/middlewares/authentication"
	gorm_models "github.com/rapidaai/pkg/models/gorm"
	type_enums "github.com/rapidaai/pkg/types/enums"
	"github.com/rapidaai/protos"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
)

type organizationAPIService struct {
	internal_service.OrganizationService
	auth           authentication.Principal
	name           string
	size           string
	industry       string
	fields         map[string]*string
	organizationID uint64
	paginate       *protos.Paginate
	auditQuery     internal_service.OrganizationAuditQuery
	events         []*internal_entity.OrganizationAuditEvent
	calls          int
	err            error
}

func (service *organizationAPIService) Create(_ context.Context, auth authentication.Principal, name, size, industry string, email, contactName, phone *string) (*internal_entity.Organization, error) {
	service.calls++
	service.auth, service.name, service.size, service.industry = auth, name, size, industry
	service.fields = map[string]*string{"contact": email, "contact_name": contactName, "contact_phone": phone}
	if service.err != nil {
		return nil, service.err
	}
	organization := &internal_entity.Organization{Audited: gorm_models.Audited{Id: 21}, Name: name, Size: size, Industry: industry}
	if email != nil {
		organization.ContactEmail = *email
	}
	if contactName != nil {
		organization.ContactName = *contactName
	}
	if phone != nil {
		organization.ContactPhone = *phone
	}
	return organization, nil
}

func (service *organizationAPIService) Get(_ context.Context, organizationID uint64) (*internal_entity.Organization, error) {
	service.calls++
	service.organizationID = organizationID
	return &internal_entity.Organization{
		Audited: gorm_models.Audited{Id: 21}, Name: "Acme", Description: "Company description",
		Size: "agency", Industry: "technology", ContactEmail: "contact@example.com", ContactName: "Alex", ContactPhone: "+1 555 0100",
	}, service.err
}

func (service *organizationAPIService) Update(_ context.Context, auth authentication.Principal, organizationID uint64, name, industry, email, size, contactName, phone *string) (*internal_entity.Organization, error) {
	service.calls++
	service.auth, service.organizationID = auth, organizationID
	service.fields = map[string]*string{"name": name, "size": size, "industry": industry, "contact": email, "contact_name": contactName, "contact_phone": phone}
	return &internal_entity.Organization{}, service.err
}

func (service *organizationAPIService) List(_ context.Context, auth authentication.Principal, name string, paginate *protos.Paginate) (int64, []*internal_entity.Organization, error) {
	service.calls++
	service.auth, service.name, service.paginate = auth, name, paginate
	return 1, []*internal_entity.Organization{{
		Audited: gorm_models.Audited{Id: 21, CreatedDate: gorm_models.TimeWrapper(time.Date(2026, 12, 20, 5, 30, 0, 0, time.FixedZone("IST", 19800)))},
		Name:    "Acme", Size: "agency", Industry: "technology", Description: "Private description",
		ContactEmail: "private@example.com", ContactName: "Private contact", ContactPhone: "+1 555 9999",
	}}, service.err
}

func (service *organizationAPIService) ListAuditEvents(_ context.Context, auth authentication.Principal, query internal_service.OrganizationAuditQuery, paginate *protos.Paginate) (int64, []*internal_entity.OrganizationAuditEvent, error) {
	service.calls++
	service.auth, service.auditQuery, service.paginate = auth, query, paginate
	if service.events != nil {
		return int64(len(service.events)), service.events, service.err
	}
	return 1, []*internal_entity.OrganizationAuditEvent{{
		ID: 31, ActorAudit: gorm_models.ActorAudit{CreatedActorType: "user", CreatedActorID: 11},
		Action: "organization.created", Summary: "Organization created.",
	}}, service.err
}

func onboardingAuthentication(t *testing.T, userID, organizationID uint64) authentication.Principal {
	t.Helper()
	principal, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityUser, ID: userID}, authentication.Tenant{OrganizationID: organizationID},
		authentication.Proof{Method: authentication.AuthenticationUserSession, Reference: authentication.ProofReference{Type: authentication.ProofReferenceUserSession, Value: "test-session"}}, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	return principal
}

func TestCreateOrganizationAcceptsFirstAndAdditionalOrganizations(t *testing.T) {
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatal(err)
	}
	for _, organizationID := range []uint64{0, 12} {
		t.Run(fmt.Sprint(organizationID), func(t *testing.T) {
			service := &organizationAPIService{}
			api := &webOrganizationGRPCApi{webOrganizationApi: webOrganizationApi{organizationService: service, logger: logger}}
			ctx, err := middleware_authentication.ContextWithPrincipal(context.Background(), onboardingAuthentication(t, 11, organizationID))
			if err != nil {
				t.Fatal(err)
			}
			name, email, phone := "Alex", "contact@example.com", "+1 555 0100"
			request := &protos.CreateOrganizationRequest{OrganizationName: "Acme", OrganizationSize: "agency", OrganizationContact: &email, OrganizationContactName: &name, OrganizationContactPhone: &phone}
			response, err := api.CreateOrganization(ctx, request)
			if err != nil || !response.GetSuccess() || response.GetData().GetId() != 21 || response.GetData().GetName() != "Acme" ||
				response.GetData().GetSize() != "agency" || response.GetData().GetContact() != email || response.GetData().GetContactName() != name || response.GetData().GetContactPhone() != phone {
				t.Fatalf("response=%v err=%v", response, err)
			}
			if service.auth.Subject().ID != 11 || service.name != request.GetOrganizationName() {
				t.Fatal("request and principal did not reach the organization owner")
			}
		})
	}
}

func TestOrganizationAPIsRequireAuthentication(t *testing.T) {
	api := &webOrganizationGRPCApi{}
	calls := []func() error{
		func() error { _, err := api.CreateOrganization(context.Background(), nil); return err },
		func() error { _, err := api.GetOrganization(context.Background(), nil); return err },
		func() error { _, err := api.UpdateOrganization(context.Background(), nil); return err },
		func() error { _, err := api.ListOrganizations(context.Background(), nil); return err },
		func() error { _, err := api.ListOrganizationAuditEvents(context.Background(), nil); return err },
	}
	for _, call := range calls {
		if err := call(); status.Code(err) != codes.Unauthenticated {
			t.Fatalf("error=%v", err)
		}
	}
}

func TestOrganizationAPIReadResponsesAndTenantMismatch(t *testing.T) {
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatal(err)
	}
	api := &webOrganizationGRPCApi{webOrganizationApi: webOrganizationApi{organizationService: &organizationAPIService{}, logger: logger}}
	ctx, err := middleware_authentication.ContextWithPrincipal(context.Background(), onboardingAuthentication(t, 11, 21))
	if err != nil {
		t.Fatal(err)
	}
	response, err := api.GetOrganization(ctx, &protos.GetOrganizationRequest{})
	if err != nil || !response.GetSuccess() || response.GetData().GetId() != 21 || response.GetData().GetName() != "Acme" ||
		response.GetData().GetDescription() != "Company description" || response.GetData().GetSize() != "agency" || response.GetData().GetIndustry() != "technology" ||
		response.GetData().GetContact() != "contact@example.com" || response.GetData().GetContactName() != "Alex" || response.GetData().GetContactPhone() != "+1 555 0100" {
		t.Fatalf("get=%v err=%v", response, err)
	}
	updated, err := api.UpdateOrganization(ctx, &protos.UpdateOrganizationRequest{OrganizationId: 21})
	if err != nil || !updated.GetSuccess() {
		t.Fatalf("update=%v err=%v", updated, err)
	}
	_, err = api.UpdateOrganization(ctx, &protos.UpdateOrganizationRequest{OrganizationId: 22})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("tenant mismatch error=%v", err)
	}
	organizations, err := api.ListOrganizations(ctx, nil)
	if err != nil || !organizations.GetSuccess() || organizations.GetPaginated().GetCurrentPage() != 1 || organizations.GetPaginated().GetTotalItem() != 1 || organizations.GetData()[0].GetName() != "Acme" {
		t.Fatalf("list=%v err=%v", organizations, err)
	}
	if organizations.Data[0].Size != "agency" || organizations.Data[0].Industry != "technology" ||
		!organizations.Data[0].CreatedDate.AsTime().Equal(time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("summary fields = %+v", organizations.Data[0])
	}
	encoded, err := json.Marshal(organizations)
	if err != nil || strings.Contains(string(encoded), "contact") || strings.Contains(string(encoded), "Private") || strings.Contains(string(encoded), "private@example.com") {
		t.Fatalf("organization list exposed private fields: %s, error = %v", encoded, err)
	}
	audit, err := api.ListOrganizationAuditEvents(ctx, nil)
	if err != nil || !audit.GetSuccess() || audit.GetPaginated().GetCurrentPage() != 1 || audit.GetData()[0].GetSummary() != "Organization created." {
		t.Fatalf("audit=%v err=%v", audit, err)
	}
	if audit.Data[0].ActorType != "user" || audit.Data[0].ActorId != 11 || audit.Data[0].CreatedDate == nil || !audit.Data[0].CreatedDate.AsTime().IsZero() {
		t.Fatalf("audit identity and zero timestamp = %+v", audit.Data[0])
	}
}

func TestOrganizationAPIErrorsUseCatalogAndKeepCausesPrivate(t *testing.T) {
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := middleware_authentication.ContextWithPrincipal(context.Background(), onboardingAuthentication(t, 11, 21))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name             string
		err              error
		expected         pkg_errors.PlatformError
		transport        codes.Code
		transportMessage string
	}{
		{name: "missing", err: pkg_errors.OrganizationNotFoundError{}, expected: pkg_errors.OrganizationNotFound},
		{name: "wrapped missing", err: fmt.Errorf("private context: %w", pkg_errors.OrganizationNotFoundError{}), expected: pkg_errors.OrganizationNotFound},
		{name: "canceled", err: fmt.Errorf("private operation: %w", context.Canceled), transport: codes.Canceled, transportMessage: pkg_errors.OrganizationRequestCanceledMessage},
		{name: "deadline", err: fmt.Errorf("private operation: %w", context.DeadlineExceeded), transport: codes.DeadlineExceeded, transportMessage: pkg_errors.OrganizationRequestDeadlineExceededMessage},
		{name: "database", err: errors.New("private database details"), transport: codes.Internal, transportMessage: pkg_errors.OrganizationOperationFailedMessage},
	} {
		t.Run(test.name, func(t *testing.T) {
			api := &webOrganizationGRPCApi{webOrganizationApi: webOrganizationApi{organizationService: &organizationAPIService{err: test.err}, logger: logger}}
			for _, operation := range []struct {
				name string
				call func() (int32, *protos.Error, error)
			}{
				{"create", func() (int32, *protos.Error, error) {
					response, err := api.CreateOrganization(ctx, &protos.CreateOrganizationRequest{OrganizationName: "Acme"})
					return response.GetCode(), response.GetError(), err
				}},
				{"get", func() (int32, *protos.Error, error) {
					response, err := api.GetOrganization(ctx, nil)
					return response.GetCode(), response.GetError(), err
				}},
				{"update", func() (int32, *protos.Error, error) {
					response, err := api.UpdateOrganization(ctx, &protos.UpdateOrganizationRequest{OrganizationId: 21})
					return response.GetCode(), response.GetError(), err
				}},
				{"list", func() (int32, *protos.Error, error) {
					response, err := api.ListOrganizations(ctx, nil)
					return response.GetCode(), response.GetError(), err
				}},
				{"audit", func() (int32, *protos.Error, error) {
					response, err := api.ListOrganizationAuditEvents(ctx, nil)
					return response.GetCode(), response.GetError(), err
				}},
			} {
				t.Run(operation.name, func(t *testing.T) {
					code, responseError, err := operation.call()
					if status.Code(err) != test.transport || code != test.expected.HTTPStatusCodeInt32() ||
						responseError.GetErrorCode() != uint64(test.expected.Code) || responseError.GetErrorMessage() != test.expected.Error ||
						responseError.GetHumanMessage() != test.expected.ErrorMessage {
						t.Fatalf("code=%d responseError=%v err=%v", code, responseError, err)
					}
					if test.transport != codes.OK && status.Convert(err).Message() != test.transportMessage {
						t.Fatalf("unsafe or incorrect transport error: %v", err)
					}
				})
			}
		})
	}
}

func TestOrganizationAPIRejectsInvalidFieldsBeforeCallingService(t *testing.T) {
	ctx, err := middleware_authentication.ContextWithPrincipal(context.Background(), onboardingAuthentication(t, 11, 21))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name    string
		request *protos.UpdateOrganizationRequest
		reason  pkg_errors.PlatformError
	}{
		{"blank name", &protos.UpdateOrganizationRequest{OrganizationName: proto.String("  ")}, pkg_errors.OrganizationInvalidName},
		{"long name", &protos.UpdateOrganizationRequest{OrganizationName: proto.String(strings.Repeat("a", 201))}, pkg_errors.OrganizationInvalidName},
		{"null name", &protos.UpdateOrganizationRequest{OrganizationName: proto.String("a\x00b")}, pkg_errors.OrganizationInvalidName},
		{"invalid UTF8", &protos.UpdateOrganizationRequest{OrganizationName: proto.String("\xff")}, pkg_errors.OrganizationInvalidName},
		{"size", &protos.UpdateOrganizationRequest{OrganizationSize: proto.String("small")}, pkg_errors.OrganizationInvalidSize},
		{"industry", &protos.UpdateOrganizationRequest{OrganizationIndustry: proto.String(strings.Repeat("a", 201))}, pkg_errors.OrganizationInvalidIndustry},
		{"email", &protos.UpdateOrganizationRequest{OrganizationContact: proto.String("not-an-email")}, pkg_errors.OrganizationInvalidContactEmail},
		{"display email", &protos.UpdateOrganizationRequest{OrganizationContact: proto.String("Alex <alex@example.com>")}, pkg_errors.OrganizationInvalidContactEmail},
		{"contact name", &protos.UpdateOrganizationRequest{OrganizationContactName: proto.String(" ")}, pkg_errors.OrganizationInvalidContactName},
		{"phone characters", &protos.UpdateOrganizationRequest{OrganizationContactPhone: proto.String("123 ext 4")}, pkg_errors.OrganizationInvalidContactPhone},
		{"long phone", &protos.UpdateOrganizationRequest{OrganizationContactPhone: proto.String(strings.Repeat("1", 33))}, pkg_errors.OrganizationInvalidContactPhone},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &organizationAPIService{}
			api := &webOrganizationGRPCApi{webOrganizationApi: webOrganizationApi{organizationService: service}}
			request := test.request
			request.OrganizationId = 21
			updated, err := api.UpdateOrganization(ctx, request)
			if err != nil || updated.GetSuccess() || updated.GetCode() != test.reason.HTTPStatusCodeInt32() ||
				updated.GetError().GetErrorCode() != uint64(test.reason.Code) || updated.GetError().GetErrorMessage() != test.reason.Error || updated.GetError().GetHumanMessage() != test.reason.ErrorMessage {
				t.Fatalf("update=%v err=%v", updated, err)
			}
			name := "Valid organization"
			if request.OrganizationName != nil {
				name = request.GetOrganizationName()
			}
			created, err := api.CreateOrganization(ctx, &protos.CreateOrganizationRequest{
				OrganizationName: name, OrganizationSize: request.GetOrganizationSize(), OrganizationIndustry: request.GetOrganizationIndustry(),
				OrganizationContact: request.OrganizationContact, OrganizationContactName: request.OrganizationContactName, OrganizationContactPhone: request.OrganizationContactPhone,
			})
			if err != nil || created.GetSuccess() || created.GetCode() != test.reason.HTTPStatusCodeInt32() ||
				created.GetError().GetErrorCode() != uint64(test.reason.Code) || created.GetError().GetErrorMessage() != test.reason.Error || created.GetError().GetHumanMessage() != test.reason.ErrorMessage {
				t.Fatalf("create=%v err=%v", created, err)
			}
			if service.calls != 0 {
				t.Fatal("invalid fields reached the service")
			}
		})
	}
}

func TestOrganizationAPITrimsFieldsAndPreservesOptionalValues(t *testing.T) {
	service := &organizationAPIService{}
	api := &webOrganizationGRPCApi{webOrganizationApi: webOrganizationApi{organizationService: service}}
	ctx, err := middleware_authentication.ContextWithPrincipal(context.Background(), onboardingAuthentication(t, 11, 21))
	if err != nil {
		t.Fatal(err)
	}
	request := &protos.CreateOrganizationRequest{OrganizationName: " Acme ", OrganizationSize: " agency ", OrganizationIndustry: " software ",
		OrganizationContact: proto.String(" owner@example.com "), OrganizationContactName: proto.String(" Owner "), OrganizationContactPhone: proto.String(" +1 (555) 0100 ")}
	before := proto.Clone(request)
	created, err := api.CreateOrganization(ctx, request)
	if err != nil || !created.GetSuccess() || service.name != "Acme" || service.size != "agency" || service.industry != "software" ||
		*service.fields["contact"] != "owner@example.com" || *service.fields["contact_name"] != "Owner" || *service.fields["contact_phone"] != "+1 (555) 0100" || !proto.Equal(before, request) {
		t.Fatalf("create=%v service=%+v err=%v", created, service, err)
	}
	created, err = api.CreateOrganization(ctx, &protos.CreateOrganizationRequest{OrganizationName: "Acme"})
	if err != nil || !created.GetSuccess() || service.fields["contact"] != nil || service.fields["contact_name"] != nil || service.fields["contact_phone"] != nil {
		t.Fatalf("optional create=%v service=%+v err=%v", created, service, err)
	}
	update := &protos.UpdateOrganizationRequest{OrganizationId: 21, OrganizationName: proto.String(" New name "), OrganizationContactPhone: proto.String(" ")}
	before = proto.Clone(update)
	updated, err := api.UpdateOrganization(ctx, update)
	if err != nil || !updated.GetSuccess() || service.organizationID != 21 || *service.fields["name"] != "New name" || service.fields["contact_phone"] == nil ||
		*service.fields["contact_phone"] != "" || service.fields["contact"] != nil || service.fields["contact_name"] != nil || service.fields["size"] != nil || service.fields["industry"] != nil || !proto.Equal(before, update) {
		t.Fatalf("update=%v service=%+v err=%v", updated, service, err)
	}
	service.calls = 0
	created, err = api.CreateOrganization(ctx, nil)
	if err != nil || created.GetCode() != 400 || created.GetError().GetHumanMessage() != pkg_errors.OrganizationInvalidName.ErrorMessage || service.calls != 0 {
		t.Fatalf("nil create=%v calls=%d err=%v", created, service.calls, err)
	}
}

func TestOrganizationAPIRejectsNonUserAndDelegatedPrincipals(t *testing.T) {
	serviceProof := authentication.Proof{Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal,
		Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "test-key"}}
	for _, identityType := range []authentication.IdentityType{authentication.IdentityService, authentication.IdentityProjectCredential, authentication.IdentityOrganizationCredential, authentication.IdentityUser} {
		t.Run(string(identityType), func(t *testing.T) {
			subject := authentication.Identity{Type: identityType, ID: 11}
			tenant := authentication.Tenant{OrganizationID: 21}
			proof := serviceProof
			switch identityType {
			case authentication.IdentityService:
				subject.Issuer = "test"
			case authentication.IdentityProjectCredential:
				tenant.ProjectID = 31
				proof = authentication.Proof{Method: authentication.AuthenticationProjectCredential, Audience: authentication.AudienceManagement, Reference: authentication.ProofReference{Type: authentication.ProofReferenceCredential, Value: "11"}}
			case authentication.IdentityOrganizationCredential:
				proof = authentication.Proof{Method: authentication.AuthenticationOrganizationCredential, Reference: authentication.ProofReference{Type: authentication.ProofReferenceCredential, Value: "11"}}
			}
			var principal authentication.Principal
			var err error
			if identityType == authentication.IdentityUser {
				principal, err = authentication.NewDelegatedPrincipal(subject, authentication.ServiceActor{ID: 501, Issuer: "test"}, tenant, proof, nil)
			} else {
				principal, err = authentication.NewDirectPrincipal(subject, tenant, proof, nil)
			}
			if err != nil {
				t.Fatal(err)
			}
			ctx, err := middleware_authentication.ContextWithPrincipal(context.Background(), principal)
			if err != nil {
				t.Fatal(err)
			}
			service := &organizationAPIService{}
			api := &webOrganizationGRPCApi{webOrganizationApi: webOrganizationApi{organizationService: service}}
			for _, call := range []func() error{
				func() error {
					_, err := api.CreateOrganization(ctx, &protos.CreateOrganizationRequest{OrganizationName: "Acme"})
					return err
				},
				func() error { _, err := api.GetOrganization(ctx, nil); return err },
				func() error {
					_, err := api.UpdateOrganization(ctx, &protos.UpdateOrganizationRequest{OrganizationId: 21})
					return err
				},
				func() error { _, err := api.ListOrganizations(ctx, nil); return err },
				func() error { _, err := api.ListOrganizationAuditEvents(ctx, nil); return err },
			} {
				if err := call(); status.Code(err) != codes.PermissionDenied || status.Convert(err).Message() != pkg_errors.OrganizationUserAuthenticationRequiredMessage || service.calls != 0 {
					t.Fatalf("calls=%d err=%v", service.calls, err)
				}
			}
		})
	}
}

func TestOrganizationAPIRejectsMissingOrMismatchedTenantBeforeService(t *testing.T) {
	for _, organizationID := range []uint64{0, 21} {
		service := &organizationAPIService{}
		api := &webOrganizationGRPCApi{webOrganizationApi: webOrganizationApi{organizationService: service}}
		ctx, err := middleware_authentication.ContextWithPrincipal(context.Background(), onboardingAuthentication(t, 11, organizationID))
		if err != nil {
			t.Fatal(err)
		}
		for _, request := range []*protos.UpdateOrganizationRequest{nil, {}, {OrganizationId: 22}} {
			if _, err := api.UpdateOrganization(ctx, request); status.Code(err) != codes.PermissionDenied || status.Convert(err).Message() != pkg_errors.OrganizationAccessDeniedMessage || service.calls != 0 {
				t.Fatalf("tenant=%d update=%v calls=%d err=%v", organizationID, request, service.calls, err)
			}
		}
		if organizationID == 0 {
			if _, err := api.GetOrganization(ctx, nil); status.Code(err) != codes.PermissionDenied || status.Convert(err).Message() != pkg_errors.OrganizationAccessDeniedMessage || service.calls != 0 {
				t.Fatalf("get calls=%d err=%v", service.calls, err)
			}
			if _, err := api.ListOrganizationAuditEvents(ctx, nil); status.Code(err) != codes.PermissionDenied || status.Convert(err).Message() != pkg_errors.OrganizationAccessDeniedMessage || service.calls != 0 {
				t.Fatalf("audit calls=%d err=%v", service.calls, err)
			}
			response, err := api.ListOrganizations(ctx, nil)
			if err != nil || !response.GetSuccess() || service.calls != 1 {
				t.Fatalf("tenantless list=%v calls=%d err=%v", response, service.calls, err)
			}
		}
	}
}

func TestOrganizationAPIRejectsUnsafeCriteriaAndPaginationBeforeService(t *testing.T) {
	ctx, err := middleware_authentication.ContextWithPrincipal(context.Background(), onboardingAuthentication(t, 11, 21))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name     string
		audit    bool
		criteria []*protos.Criteria
		paginate *protos.Paginate
		reason   pkg_errors.PlatformError
	}{
		{name: "nil name", criteria: []*protos.Criteria{nil}, reason: pkg_errors.OrganizationInvalidNameCriteria},
		{name: "blank name", criteria: []*protos.Criteria{{Key: "name", Logic: "contains", Value: " "}}, reason: pkg_errors.OrganizationInvalidNameFilter},
		{name: "scope key", criteria: []*protos.Criteria{{Key: "organizationId", Value: "23"}}, reason: pkg_errors.OrganizationInvalidNameCriteria},
		{name: "name equality", criteria: []*protos.Criteria{{Key: "name", Logic: "=", Value: "Acme"}}, reason: pkg_errors.OrganizationInvalidNameCriteria},
		{name: "duplicate name", criteria: []*protos.Criteria{{Key: "name", Logic: "contains", Value: "a"}, {Key: "name", Logic: "contains", Value: "b"}}, reason: pkg_errors.OrganizationDuplicateNameCriteria},
		{name: "page size", paginate: &protos.Paginate{PageSize: 101}, reason: pkg_errors.OrganizationInvalidPagination},
		{name: "audit page size", audit: true, paginate: &protos.Paginate{PageSize: 101}, reason: pkg_errors.OrganizationInvalidPagination},
		{name: "nil audit criterion", audit: true, criteria: []*protos.Criteria{nil}, reason: pkg_errors.OrganizationAuditMissingCriteriaValue},
		{name: "audit scope key", audit: true, criteria: []*protos.Criteria{{Key: "organizationId", Value: "23"}}, reason: pkg_errors.OrganizationAuditInvalidCriteria},
		{name: "outcome", audit: true, criteria: []*protos.Criteria{{Key: "outcome", Value: "DENIED"}}, reason: pkg_errors.OrganizationAuditInvalidOutcomeCriteria},
		{name: "category logic", audit: true, criteria: []*protos.Criteria{{Key: "category", Logic: "!=", Value: "ACCESS"}}, reason: pkg_errors.OrganizationAuditInvalidCategoryCriteria},
		{name: "negative actor", audit: true, criteria: []*protos.Criteria{{Key: "actorId", Value: "-1"}}, reason: pkg_errors.OrganizationAuditInvalidActorCriteria},
		{name: "actor overflow", audit: true, criteria: []*protos.Criteria{{Key: "actorId", Value: "9223372036854775808"}}, reason: pkg_errors.OrganizationAuditInvalidActorCriteria},
		{name: "duplicate category", audit: true, criteria: []*protos.Criteria{{Key: "category", Value: "ACCESS"}, {Key: "category", Logic: "=", Value: "ACCESS"}}, reason: pkg_errors.OrganizationAuditDuplicateCriteria},
		{name: "invalid date", audit: true, criteria: []*protos.Criteria{{Key: "createdDate", Logic: ">=", Value: "yesterday"}}, reason: pkg_errors.OrganizationAuditInvalidDateCriteria},
		{name: "date logic", audit: true, criteria: []*protos.Criteria{{Key: "createdDate", Logic: "=", Value: "2026-12-20T00:00:00Z"}}, reason: pkg_errors.OrganizationAuditInvalidDateCriteria},
		{name: "long range", audit: true, criteria: []*protos.Criteria{{Key: "createdDate", Logic: ">=", Value: "2025-01-01T00:00:00Z"}, {Key: "createdDate", Logic: "<", Value: "2026-12-20T00:00:00Z"}}, reason: pkg_errors.OrganizationAuditInvalidDateRange},
		{name: "empty range", audit: true, criteria: []*protos.Criteria{{Key: "createdDate", Logic: ">=", Value: "2026-12-20T00:00:00Z"}, {Key: "createdDate", Logic: "<", Value: "2026-12-20T00:00:00Z"}}, reason: pkg_errors.OrganizationAuditInvalidDateRange},
		{name: "too many", audit: true, criteria: make([]*protos.Criteria, 6), reason: pkg_errors.OrganizationAuditTooManyCriteria},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &organizationAPIService{}
			api := &webOrganizationGRPCApi{webOrganizationApi: webOrganizationApi{organizationService: service}}
			var code int32
			var responseError *protos.Error
			var err error
			if test.audit {
				response, callErr := api.ListOrganizationAuditEvents(ctx, &protos.ListOrganizationAuditEventsRequest{Criterias: test.criteria, Paginate: test.paginate})
				code, responseError, err = response.GetCode(), response.GetError(), callErr
			} else {
				response, callErr := api.ListOrganizations(ctx, &protos.ListOrganizationsRequest{Criterias: test.criteria, Paginate: test.paginate})
				code, responseError, err = response.GetCode(), response.GetError(), callErr
			}
			if err != nil || code != test.reason.HTTPStatusCodeInt32() || responseError.GetErrorCode() != uint64(test.reason.Code) || responseError.GetErrorMessage() != test.reason.Error || responseError.GetHumanMessage() != test.reason.ErrorMessage || service.calls != 0 {
				t.Fatalf("code=%d responseError=%v calls=%d err=%v", code, responseError, service.calls, err)
			}
		})
	}
}

func TestOrganizationAPIParsesFiltersAndControlsActorVisibility(t *testing.T) {
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatal(err)
	}
	created := time.Date(2026, 12, 19, 5, 30, 0, 123, time.FixedZone("IST", 19800))
	for _, mayReadMembers := range []bool{false, true} {
		permissions := []authentication.PermissionKey{"organization.audit.read"}
		if mayReadMembers {
			permissions = append(permissions, "organization.members.read")
		}
		principal, err := authentication.NewDirectPrincipal(authentication.Identity{Type: authentication.IdentityUser, ID: 11}, authentication.Tenant{OrganizationID: 21},
			authentication.Proof{Method: authentication.AuthenticationUserSession, Reference: authentication.ProofReference{Type: authentication.ProofReferenceUserSession, Value: "test-session"}}, permissions)
		if err != nil {
			t.Fatal(err)
		}
		ctx, err := middleware_authentication.ContextWithPrincipal(context.Background(), principal)
		if err != nil {
			t.Fatal(err)
		}
		service := &organizationAPIService{events: []*internal_entity.OrganizationAuditEvent{
			{ID: 34, OrganizationID: 21, CreatedDate: gorm_models.TimeWrapper(created),
				ActorAudit: gorm_models.ActorAudit{CreatedActorType: "user", CreatedActorID: 11},
				Action:     "organization.updated", Category: "ACCESS", Outcome: "SUCCEEDED", Summary: "Organization updated.",
				ActorName: "Alex", ActorEmail: "alex@example.com"},
			{ID: 33, ActorAudit: gorm_models.ActorAudit{CreatedActorType: "user", CreatedActorID: 12}},
			{ID: 32, ActorAudit: gorm_models.ActorAudit{CreatedActorType: "system", CreatedActorID: 99},
				ActorName: "Private system", ActorEmail: "system@example.com"},
			{ID: 31, ActorAudit: gorm_models.ActorAudit{CreatedActorType: "service", CreatedActorID: 77},
				ActorName: "Private service", ActorEmail: "service@example.com"},
		}}
		api := &webOrganizationGRPCApi{webOrganizationApi: webOrganizationApi{organizationService: service, logger: logger}}
		list, err := api.ListOrganizations(ctx, &protos.ListOrganizationsRequest{Criterias: []*protos.Criteria{{Key: "name", Logic: "contains", Value: " ACME_100% "}}})
		if err != nil || !list.GetSuccess() || service.name != "ACME_100%" || service.paginate.GetPage() != 1 || service.paginate.GetPageSize() != 10 {
			t.Fatalf("list=%v service=%+v err=%v", list, service, err)
		}
		request := &protos.ListOrganizationAuditEventsRequest{Criterias: []*protos.Criteria{
			{Key: "category", Value: " ACCESS "}, {Key: "outcome", Logic: " = ", Value: " SUCCEEDED "},
			{Key: "createdDate", Logic: ">=", Value: "2026-12-01T05:30:00+05:30"}, {Key: "createdDate", Logic: "<", Value: "2026-12-20T00:00:00Z"},
		}, Paginate: &protos.Paginate{Page: 2, PageSize: 25}}
		audit, err := api.ListOrganizationAuditEvents(ctx, request)
		query := service.auditQuery
		if err != nil || !audit.GetSuccess() || query.Category != "ACCESS" || query.Outcome != "SUCCEEDED" || query.ActorID != nil || query.ShowActorDetails != mayReadMembers ||
			!query.FromDate.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) || query.ToDate.Format(time.RFC3339) != "2026-12-20T00:00:00Z" || service.paginate.GetPage() != 2 || service.paginate.GetPageSize() != 25 {
			t.Fatalf("audit=%v query=%+v err=%v", audit, query, err)
		}
		if len(audit.Data) != 4 || audit.Paginated.TotalItem != 4 {
			t.Fatalf("audit count = %+v", audit)
		}
		first := audit.Data[0]
		if first.Id != 34 || first.Action != "organization.updated" || first.Category != "ACCESS" ||
			first.Outcome != "SUCCEEDED" || first.Summary != "Organization updated." || !first.CreatedDate.AsTime().Equal(created) || first.CreatedDate.AsTime().Location() != time.UTC {
			t.Fatalf("audit response fields = %+v", first)
		}
		for index, actorType := range []string{"user", "user", "system", "service"} {
			event := audit.Data[index]
			if event.ActorType != actorType || event.ActorId != []uint64{11, 12, 0, 77}[index] {
				t.Fatalf("audit actor representation = %+v", event)
			}
			if index == 0 && mayReadMembers {
				if event.ActorName != "Alex" || event.ActorEmail != "alex@example.com" {
					t.Fatalf("current member details = %+v", event)
				}
			} else if event.ActorName != "" || event.ActorEmail != "" {
				t.Fatalf("audit actor details escaped visibility scope: %+v", event)
			}
		}
		if service.events[2].CreatedActorID != 99 || service.events[0].ActorName != "Alex" {
			t.Fatalf("response conversion modified native audit records: %+v", service.events)
		}
		request.Criterias = append(request.Criterias, &protos.Criteria{Key: "actorId", Value: "0"})
		audit, err = api.ListOrganizationAuditEvents(ctx, request)
		if err != nil || !audit.GetSuccess() || service.auditQuery.ActorID == nil || *service.auditQuery.ActorID != 0 {
			t.Fatalf("system actor=%+v response=%v err=%v", service.auditQuery, audit, err)
		}
		before := time.Now().UTC()
		audit, err = api.ListOrganizationAuditEvents(ctx, nil)
		query = service.auditQuery
		if err != nil || !audit.GetSuccess() || query.ActorID != nil || query.ShowActorDetails != mayReadMembers || query.ToDate.Sub(query.FromDate) != 366*24*time.Hour ||
			query.ToDate.Before(before) || query.ToDate.After(time.Now().UTC()) || service.paginate.GetPage() != 1 || service.paginate.GetPageSize() != 10 {
			t.Fatalf("default query=%+v response=%v err=%v", query, audit, err)
		}
	}
}

func newOrganizationAPITest(t *testing.T) (*webOrganizationGRPCApi, *gorm.DB, *testEmailer) {
	t.Helper()
	projectApi, db, emailer := newProjectAPITest(t)
	return &webOrganizationGRPCApi{
		webOrganizationApi: webOrganizationApi{
			cfg:                 projectApi.cfg,
			logger:              projectApi.logger,
			postgres:            projectApi.postgres,
			organizationService: internal_organization_service.NewOrganizationService(projectApi.logger, projectApi.postgres),
			projectService:      projectApi.projectService,
			userService:         projectApi.userService,
			emailerClient:       emailer,
		},
	}, db, emailer
}

func TestInviteUserToOrganizationRejectsAuthAndValidationFailures(t *testing.T) {
	api, db, _ := newOrganizationAPITest(t)

	res, err := api.InviteUserToOrganization(context.Background(), &protos.InviteUserToOrganizationRequest{
		Email:                         "new@example.com",
		OrganizationRoleDefinitionIds: []uint64{108},
		ProjectRoles: []*protos.ProjectRoleAssignment{
			{ProjectId: 100, RoleDefinitionIds: []uint64{112}},
		},
	})
	require.Equal(t, codes.Unauthenticated, status.Code(err))
	require.Nil(t, res)

	tests := []struct {
		name          string
		ctx           context.Context
		req           *protos.InviteUserToOrganizationRequest
		platformError pkg_errors.PlatformError
		expectError   bool
	}{
		{
			name:          "invalid raw email",
			ctx:           ownerContext(uint64(101)),
			platformError: pkg_errors.InviteUserToOrganizationInvalidEmail,
			req: &protos.InviteUserToOrganizationRequest{
				Email:                         " new@example.com",
				OrganizationRoleDefinitionIds: []uint64{108},
				ProjectRoles: []*protos.ProjectRoleAssignment{
					{ProjectId: 100, RoleDefinitionIds: []uint64{112}},
				},
			},
		},
		{
			name:          "invalid organization role",
			ctx:           ownerContext(uint64(101)),
			platformError: pkg_errors.InviteUserToOrganizationInvalidOrganizationRole,
			req: &protos.InviteUserToOrganizationRequest{
				Email:                         "new@example.com",
				OrganizationRoleDefinitionIds: []uint64{0},
				ProjectRoles: []*protos.ProjectRoleAssignment{
					{ProjectId: 100, RoleDefinitionIds: []uint64{112}},
				},
			},
		},
		{
			name:          "empty organization roles",
			ctx:           ownerContext(uint64(101)),
			platformError: pkg_errors.InviteUserToOrganizationInvalidOrganizationRole,
			req: &protos.InviteUserToOrganizationRequest{
				Email: "new@example.com",
			},
		},
		{
			name:          "duplicate organization role",
			ctx:           ownerContext(uint64(101)),
			platformError: pkg_errors.InviteUserToOrganizationInvalidOrganizationRole,
			req: &protos.InviteUserToOrganizationRequest{
				Email:                         "new@example.com",
				OrganizationRoleDefinitionIds: []uint64{108, 108},
			},
		},
		{
			name:          "owner invite role",
			ctx:           ownerContext(uint64(101)),
			platformError: pkg_errors.InviteUserToOrganizationInvalidOrganizationRole,
			req: &protos.InviteUserToOrganizationRequest{
				Email:                         "new-owner@example.com",
				OrganizationRoleDefinitionIds: []uint64{101},
				ProjectRoles: []*protos.ProjectRoleAssignment{
					{ProjectId: 100, RoleDefinitionIds: []uint64{112}},
				},
			},
		},
		{
			name:          "invalid project role",
			ctx:           ownerContext(uint64(101)),
			platformError: pkg_errors.InviteUserToOrganizationInvalidProjectRole,
			req: &protos.InviteUserToOrganizationRequest{
				Email:                         "new@example.com",
				OrganizationRoleDefinitionIds: []uint64{108},
				ProjectRoles: []*protos.ProjectRoleAssignment{
					{ProjectId: 100, RoleDefinitionIds: []uint64{0}},
				},
			},
		},
		{
			name:          "empty project roles",
			ctx:           ownerContext(uint64(101)),
			platformError: pkg_errors.InviteUserToOrganizationInvalidProjectRole,
			req: &protos.InviteUserToOrganizationRequest{
				Email:                         "new@example.com",
				OrganizationRoleDefinitionIds: []uint64{108},
				ProjectRoles: []*protos.ProjectRoleAssignment{
					{ProjectId: 100},
				},
			},
		},
		{
			name:          "duplicate project role",
			ctx:           ownerContext(uint64(101)),
			platformError: pkg_errors.InviteUserToOrganizationInvalidProjectRole,
			req: &protos.InviteUserToOrganizationRequest{
				Email:                         "new@example.com",
				OrganizationRoleDefinitionIds: []uint64{108},
				ProjectRoles: []*protos.ProjectRoleAssignment{
					{ProjectId: 100, RoleDefinitionIds: []uint64{112, 112}},
				},
			},
		},
		{
			name:          "nil project assignment",
			ctx:           ownerContext(uint64(101)),
			platformError: pkg_errors.InviteUserToOrganizationInvalidProjects,
			req: &protos.InviteUserToOrganizationRequest{
				Email:                         "new@example.com",
				OrganizationRoleDefinitionIds: []uint64{108},
				ProjectRoles:                  []*protos.ProjectRoleAssignment{nil},
			},
		},
		{
			name:          "empty project id",
			ctx:           ownerContext(uint64(101)),
			platformError: pkg_errors.InviteUserToOrganizationInvalidProjects,
			req: &protos.InviteUserToOrganizationRequest{
				Email:                         "new@example.com",
				OrganizationRoleDefinitionIds: []uint64{108},
				ProjectRoles: []*protos.ProjectRoleAssignment{
					{ProjectId: 0, RoleDefinitionIds: []uint64{112}},
				},
			},
		},
		{
			name:          "duplicate project",
			ctx:           ownerContext(uint64(101)),
			platformError: pkg_errors.InviteUserToOrganizationDuplicateProject,
			req: &protos.InviteUserToOrganizationRequest{
				Email:                         "new@example.com",
				OrganizationRoleDefinitionIds: []uint64{108},
				ProjectRoles: []*protos.ProjectRoleAssignment{
					{ProjectId: 100, RoleDefinitionIds: []uint64{112}},
					{ProjectId: 100, RoleDefinitionIds: []uint64{110}},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := api.InviteUserToOrganization(tt.ctx, tt.req)
			if tt.expectError {
				require.Error(t, err)
				require.Equal(t, tt.platformError.ErrorMessage, err.Error())
			} else {
				require.NoError(t, err)
			}
			require.False(t, res.GetSuccess())
			require.Equal(t, tt.platformError.HTTPStatusCodeInt32(), res.GetCode())
			require.EqualValues(t, tt.platformError.Code, res.GetError().GetErrorCode())
			require.Equal(t, tt.platformError.Error, res.GetError().GetErrorMessage())
			require.Equal(t, tt.platformError.ErrorMessage, res.GetError().GetHumanMessage())
			var count int64
			require.NoError(t, db.Model(&internal_entity.UserProjectRole{}).Count(&count).Error)
			require.Zero(t, count)
		})
	}
}

func TestInviteUserToOrganizationRejectsInvalidProjectsBeforeWrites(t *testing.T) {
	api, db, _ := newOrganizationAPITest(t)

	for _, ids := range [][]uint64{{200}, {300}, {999}, {100, 200}} {
		projectRoles := []*protos.ProjectRoleAssignment{}
		for _, id := range ids {
			projectRoles = append(projectRoles, &protos.ProjectRoleAssignment{
				ProjectId:         id,
				RoleDefinitionIds: []uint64{110},
			})
		}
		res, err := api.InviteUserToOrganization(ownerContext(uint64(102)), &protos.InviteUserToOrganizationRequest{
			Email:                         "new@example.com",
			OrganizationRoleDefinitionIds: []uint64{108},
			ProjectRoles:                  projectRoles,
		})
		require.NoError(t, err)
		require.False(t, res.GetSuccess())
		require.Equal(t, pkg_errors.InviteUserToOrganizationInvalidProjects.HTTPStatusCodeInt32(), res.GetCode())
		require.EqualValues(t, pkg_errors.InviteUserToOrganizationInvalidProjects.Code, res.GetError().GetErrorCode())
		require.Equal(t, pkg_errors.InviteUserToOrganizationInvalidProjects.Error, res.GetError().GetErrorMessage())
		require.Equal(t, pkg_errors.InviteUserToOrganizationInvalidProjects.ErrorMessage, res.GetError().GetHumanMessage())
		var count int64
		require.NoError(t, db.Model(&internal_entity.UserProjectRole{}).Count(&count).Error)
		require.Zero(t, count)
	}
}

func TestInviteUserToOrganizationInvitesNewUserWithOrganizationAndProjectRoles(t *testing.T) {
	api, db, emailer := newOrganizationAPITest(t)

	res, err := api.InviteUserToOrganization(ownerContext(uint64(101)), &protos.InviteUserToOrganizationRequest{
		Email:                         "new@example.com",
		OrganizationRoleDefinitionIds: []uint64{102},
		ProjectRoles: []*protos.ProjectRoleAssignment{
			{ProjectId: 100, RoleDefinitionIds: []uint64{110}},
			{ProjectId: 101, RoleDefinitionIds: []uint64{112}},
		},
	})
	require.NoError(t, err)
	require.True(t, res.GetSuccess())
	require.Equal(t, "new@example.com", res.GetData().GetEmail())
	require.Equal(t, uint64(102), res.GetData().GetOrganizationRoles()[0].GetRoleDefinitionId())
	require.Equal(t, 1, emailer.calls)
	require.Equal(t, "new@example.com", emailer.to.Email)
	require.Equal(t, "Alpha,Beta", emailer.args["project_name"])

	var user internal_entity.UserAuth
	require.NoError(t, db.First(&user, "email = ?", "new@example.com").Error)
	var orgRole internal_entity.UserOrganizationRole
	require.NoError(t, db.First(&orgRole, "user_auth_id = ?", user.Id).Error)
	require.Equal(t, uint64(102), orgRole.RoleDefinitionID)
	require.Equal(t, type_enums.RECORD_INVITED, orgRole.Status)
	var projectRoles []internal_entity.UserProjectRole
	require.NoError(t, db.Find(&projectRoles, "user_auth_id = ?", user.Id).Error)
	require.Len(t, projectRoles, 2)
	roles := map[uint64]uint64{}
	for _, projectRole := range projectRoles {
		roles[projectRole.ProjectId] = projectRole.RoleDefinitionID
		require.Equal(t, type_enums.RECORD_INVITED, projectRole.Status)
	}
	require.Equal(t, map[uint64]uint64{
		100: uint64(110),
		101: uint64(112),
	}, roles)
}

func TestInviteUserToOrganizationRejectsExistingSameOrgUser(t *testing.T) {
	api, db, _ := newOrganizationAPITest(t)
	require.NoError(t, db.Create(&internal_entity.UserAuth{
		Audited: gorm_models.Audited{Id: 50},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_ACTIVE,
		},
		Name:     "Existing",
		Email:    "existing@example.com",
		Password: "hash",
		Source:   "direct",
	}).Error)
	require.NoError(t, db.Create(&internal_entity.UserOrganizationRole{
		Audited: gorm_models.Audited{Id: 51},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_ACTIVE,
		},
		UserAuthId:       50,
		OrganizationId:   10,
		RoleDefinitionID: 108,
	}).Error)
	require.NoError(t, db.Create(&internal_entity.UserProjectRole{
		Audited: gorm_models.Audited{Id: 52},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_ACTIVE,
		},
		UserAuthId:       50,
		ProjectId:        100,
		RoleDefinitionID: 112,
	}).Error)

	res, err := api.InviteUserToOrganization(ownerContext(uint64(102)), &protos.InviteUserToOrganizationRequest{
		Email:                         "existing@example.com",
		OrganizationRoleDefinitionIds: []uint64{102},
		ProjectRoles: []*protos.ProjectRoleAssignment{
			{ProjectId: 100, RoleDefinitionIds: []uint64{109}},
		},
	})
	require.NoError(t, err)
	require.False(t, res.GetSuccess())
	require.Equal(t, pkg_errors.InviteUserToOrganizationUserAlreadyInOrganization.HTTPStatusCodeInt32(), res.GetCode())
	require.EqualValues(t, pkg_errors.InviteUserToOrganizationUserAlreadyInOrganization.Code, res.GetError().GetErrorCode())
	require.Equal(t, pkg_errors.InviteUserToOrganizationUserAlreadyInOrganization.Error, res.GetError().GetErrorMessage())
	require.Equal(t, pkg_errors.InviteUserToOrganizationUserAlreadyInOrganization.ErrorMessage, res.GetError().GetHumanMessage())

	var orgRoles []internal_entity.UserOrganizationRole
	require.NoError(t, db.Find(&orgRoles, "user_auth_id = ? AND organization_id = ?", 50, 10).Error)
	require.Len(t, orgRoles, 1)
	require.Equal(t, uint64(108), orgRoles[0].RoleDefinitionID)

	var projectRoles []internal_entity.UserProjectRole
	require.NoError(t, db.Find(&projectRoles, "user_auth_id = ? AND project_id = ?", 50, 100).Error)
	require.Len(t, projectRoles, 1)
	require.Equal(t, uint64(112), projectRoles[0].RoleDefinitionID)
	require.Equal(t, type_enums.RECORD_ACTIVE, projectRoles[0].Status)
}

func TestInviteUserToOrganizationRejectsExistingInvitedSameOrgUser(t *testing.T) {
	api, db, _ := newOrganizationAPITest(t)
	require.NoError(t, db.Create(&internal_entity.UserAuth{
		Audited: gorm_models.Audited{Id: 60},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_INVITED,
		},
		Name:     "Invited",
		Email:    "invited@example.com",
		Password: "hash",
		Source:   "invited-by-other",
	}).Error)
	require.NoError(t, db.Create(&internal_entity.UserOrganizationRole{
		Audited: gorm_models.Audited{Id: 61},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_INVITED,
		},
		UserAuthId:       60,
		OrganizationId:   10,
		RoleDefinitionID: 108,
	}).Error)

	res, err := api.InviteUserToOrganization(ownerContext(uint64(101)), &protos.InviteUserToOrganizationRequest{
		Email:                         "invited@example.com",
		OrganizationRoleDefinitionIds: []uint64{108},
		ProjectRoles: []*protos.ProjectRoleAssignment{
			{ProjectId: 100, RoleDefinitionIds: []uint64{112}},
		},
	})
	require.NoError(t, err)
	require.False(t, res.GetSuccess())
	require.Equal(t, pkg_errors.InviteUserToOrganizationUserAlreadyInOrganization.HTTPStatusCodeInt32(), res.GetCode())
	require.EqualValues(t, pkg_errors.InviteUserToOrganizationUserAlreadyInOrganization.Code, res.GetError().GetErrorCode())
	require.Equal(t, pkg_errors.InviteUserToOrganizationUserAlreadyInOrganization.Error, res.GetError().GetErrorMessage())
	require.Equal(t, pkg_errors.InviteUserToOrganizationUserAlreadyInOrganization.ErrorMessage, res.GetError().GetHumanMessage())

	var orgRoleCount int64
	require.NoError(t, db.Model(&internal_entity.UserOrganizationRole{}).Where("user_auth_id = ?", 60).Count(&orgRoleCount).Error)
	require.EqualValues(t, 1, orgRoleCount)

	var projectRoleCount int64
	require.NoError(t, db.Model(&internal_entity.UserProjectRole{}).Where("user_auth_id = ?", 60).Count(&projectRoleCount).Error)
	require.Zero(t, projectRoleCount)
}

func TestInviteUserToOrganizationRejectsExistingInvitedUserInAnotherOrganization(t *testing.T) {
	api, db, emailer := newOrganizationAPITest(t)
	require.NoError(t, db.Create(&internal_entity.UserAuth{
		Audited: gorm_models.Audited{Id: 70},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_INVITED,
		},
		Name:     "Invited",
		Email:    "cross-invited@example.com",
		Password: "hash",
		Source:   "invited-by-other",
	}).Error)
	require.NoError(t, db.Create(&internal_entity.UserOrganizationRole{
		Audited: gorm_models.Audited{Id: 71},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_INVITED,
		},
		UserAuthId:       70,
		OrganizationId:   20,
		RoleDefinitionID: 108,
	}).Error)

	res, err := api.InviteUserToOrganization(ownerContext(uint64(101)), &protos.InviteUserToOrganizationRequest{
		Email:                         "cross-invited@example.com",
		OrganizationRoleDefinitionIds: []uint64{108},
		ProjectRoles: []*protos.ProjectRoleAssignment{
			{ProjectId: 100, RoleDefinitionIds: []uint64{112}},
		},
	})
	require.NoError(t, err)
	require.False(t, res.GetSuccess())
	require.Equal(t, pkg_errors.InviteUserToOrganizationUserInAnotherOrganization.HTTPStatusCodeInt32(), res.GetCode())
	require.EqualValues(t, pkg_errors.InviteUserToOrganizationUserInAnotherOrganization.Code, res.GetError().GetErrorCode())
	require.Equal(t, pkg_errors.InviteUserToOrganizationUserInAnotherOrganization.Error, res.GetError().GetErrorMessage())
	require.Equal(t, pkg_errors.InviteUserToOrganizationUserInAnotherOrganization.ErrorMessage, res.GetError().GetHumanMessage())
	require.Zero(t, emailer.calls)

	var projectRoleCount int64
	require.NoError(t, db.Model(&internal_entity.UserProjectRole{}).Where("user_auth_id = ?", 70).Count(&projectRoleCount).Error)
	require.Zero(t, projectRoleCount)
}

func TestInviteUserToOrganizationRestoresArchivedUserAsActive(t *testing.T) {
	api, db, emailer := newOrganizationAPITest(t)
	require.NoError(t, db.Create(&internal_entity.UserAuth{
		Audited: gorm_models.Audited{Id: 80},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_ARCHIEVE,
		},
		Name:     "Archived",
		Email:    "archived@example.com",
		Password: "hash",
		Source:   "direct",
	}).Error)
	require.NoError(t, db.Create(&internal_entity.UserOrganizationRole{
		Audited: gorm_models.Audited{Id: 81},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_ARCHIEVE,
		},
		UserAuthId:       80,
		OrganizationId:   10,
		RoleDefinitionID: 108,
	}).Error)
	require.NoError(t, db.Create(&internal_entity.UserProjectRole{
		Audited: gorm_models.Audited{Id: 82},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_ARCHIEVE,
		},
		UserAuthId:       80,
		ProjectId:        100,
		RoleDefinitionID: 112,
	}).Error)

	res, err := api.InviteUserToOrganization(ownerContext(uint64(101)), &protos.InviteUserToOrganizationRequest{
		Email:                         "archived@example.com",
		OrganizationRoleDefinitionIds: []uint64{102},
		ProjectRoles: []*protos.ProjectRoleAssignment{
			{ProjectId: 100, RoleDefinitionIds: []uint64{110}},
			{ProjectId: 101, RoleDefinitionIds: []uint64{112}},
		},
	})
	require.NoError(t, err)
	require.True(t, res.GetSuccess())
	require.Equal(t, type_enums.RECORD_ACTIVE.String(), res.GetData().GetStatus())
	require.Equal(t, 1, emailer.calls)
	require.Contains(t, emailer.args["invite_url"], "/auth/signin")

	var user internal_entity.UserAuth
	require.NoError(t, db.First(&user, "id = ?", 80).Error)
	require.Equal(t, type_enums.RECORD_ACTIVE, user.Status)

	var orgRoles []internal_entity.UserOrganizationRole
	require.NoError(t, db.Order("id ASC").Find(&orgRoles, "user_auth_id = ? AND organization_id = ?", 80, 10).Error)
	require.Len(t, orgRoles, 2)
	require.Equal(t, type_enums.RECORD_ARCHIEVE, orgRoles[0].Status)
	require.Equal(t, type_enums.RECORD_ACTIVE, orgRoles[1].Status)
	require.Equal(t, uint64(102), orgRoles[1].RoleDefinitionID)

	var projectRoles []internal_entity.UserProjectRole
	require.NoError(t, db.Find(&projectRoles, "user_auth_id = ? AND status = ?", 80, type_enums.RECORD_ACTIVE.String()).Error)
	require.Len(t, projectRoles, 2)
	activeRoles := map[uint64]uint64{}
	for _, projectRole := range projectRoles {
		activeRoles[projectRole.ProjectId] = projectRole.RoleDefinitionID
	}
	require.Equal(t, map[uint64]uint64{
		100: uint64(110),
		101: uint64(112),
	}, activeRoles)
}

func TestInviteUserToOrganizationProjectRoleFailureReturnsError(t *testing.T) {
	api, db, _ := newOrganizationAPITest(t)
	require.NoError(t, db.Exec(`DROP TABLE user_project_roles`).Error)

	res, err := api.InviteUserToOrganization(ownerContext(uint64(101)), &protos.InviteUserToOrganizationRequest{
		Email:                         "new@example.com",
		OrganizationRoleDefinitionIds: []uint64{108},
		ProjectRoles: []*protos.ProjectRoleAssignment{
			{ProjectId: 100, RoleDefinitionIds: []uint64{112}},
		},
	})
	require.NoError(t, err)
	require.False(t, res.GetSuccess())
	require.Equal(t, pkg_errors.InviteUserToOrganizationCreateProjectRoles.HTTPStatusCodeInt32(), res.GetCode())
	require.EqualValues(t, pkg_errors.InviteUserToOrganizationCreateProjectRoles.Code, res.GetError().GetErrorCode())
	require.Equal(t, pkg_errors.InviteUserToOrganizationCreateProjectRoles.Error, res.GetError().GetErrorMessage())
	require.Equal(t, pkg_errors.InviteUserToOrganizationCreateProjectRoles.ErrorMessage, res.GetError().GetHumanMessage())

	var count int64
	require.NoError(t, db.Model(&internal_entity.UserAuth{}).Count(&count).Error)
	require.EqualValues(t, 2, count)
}

func TestInviteUserToOrganizationEmailFailureDoesNotRollback(t *testing.T) {
	api, db, emailer := newOrganizationAPITest(t)
	emailer.err = errors.New("email failed")

	res, err := api.InviteUserToOrganization(ownerContext(uint64(101)), &protos.InviteUserToOrganizationRequest{
		Email:                         "new@example.com",
		OrganizationRoleDefinitionIds: []uint64{108},
		ProjectRoles: []*protos.ProjectRoleAssignment{
			{ProjectId: 100, RoleDefinitionIds: []uint64{112}},
		},
	})
	require.NoError(t, err)
	require.True(t, res.GetSuccess())
	require.Equal(t, 1, emailer.calls)

	var count int64
	require.NoError(t, db.Model(&internal_entity.UserProjectRole{}).Count(&count).Error)
	require.EqualValues(t, 1, count)
}

func TestUpdateUserOrganizationRoleUpdatesActiveOrganizationMember(t *testing.T) {
	api, db, _ := newOrganizationAPITest(t)
	require.NoError(t, db.Create(&internal_entity.UserAuth{
		Audited: gorm_models.Audited{Id: 100},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_ACTIVE,
		},
		Name:     "Role Update",
		Email:    "role-update@example.com",
		Password: "hash",
		Source:   "direct",
	}).Error)
	require.NoError(t, db.Create(&internal_entity.UserOrganizationRole{
		Audited: gorm_models.Audited{Id: 101},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_ACTIVE,
		},
		UserAuthId:       100,
		OrganizationId:   10,
		RoleDefinitionID: 108,
	}).Error)

	res, err := api.UpdateUserOrganizationRole(ownerContext(uint64(102)), &protos.UpdateUserOrganizationRoleRequest{
		UserId:            100,
		RoleDefinitionIds: []uint64{102},
	})
	require.NoError(t, err)
	require.True(t, res.GetSuccess())
	require.EqualValues(t, 200, res.GetCode())

	var orgRole internal_entity.UserOrganizationRole
	require.NoError(t, db.First(&orgRole, "user_auth_id = ? AND organization_id = ? AND status = ?", 100, 10, type_enums.RECORD_ACTIVE).Error)
	require.Equal(t, uint64(102), orgRole.RoleDefinitionID)
	require.Equal(t, type_enums.RECORD_ACTIVE, orgRole.Status)
}

func TestUpdateUserOrganizationRoleRejectsAuthAndValidationFailures(t *testing.T) {
	api, db, _ := newOrganizationAPITest(t)
	require.NoError(t, db.Create(&internal_entity.UserAuth{
		Audited: gorm_models.Audited{Id: 102},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_ACTIVE,
		},
		Name:     "Outside Org",
		Email:    "outside-org@example.com",
		Password: "hash",
		Source:   "direct",
	}).Error)
	require.NoError(t, db.Create(&internal_entity.UserOrganizationRole{
		Audited: gorm_models.Audited{Id: 103},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_ACTIVE,
		},
		UserAuthId:       102,
		OrganizationId:   20,
		RoleDefinitionID: 108,
	}).Error)
	require.NoError(t, db.Create(&internal_entity.UserAuth{
		Audited: gorm_models.Audited{Id: 104},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_ACTIVE,
		},
		Name:     "Owner Target",
		Email:    "update-owner@example.com",
		Password: "hash",
		Source:   "direct",
	}).Error)
	require.NoError(t, db.Create(&internal_entity.UserOrganizationRole{
		Audited: gorm_models.Audited{Id: 105},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_ACTIVE,
		},
		UserAuthId:       104,
		OrganizationId:   10,
		RoleDefinitionID: 101,
	}).Error)

	res, err := api.UpdateUserOrganizationRole(context.Background(), &protos.UpdateUserOrganizationRoleRequest{
		UserId:            102,
		RoleDefinitionIds: []uint64{102},
	})
	require.Equal(t, codes.Unauthenticated, status.Code(err))
	require.Nil(t, res)

	tests := []struct {
		name          string
		ctx           context.Context
		req           *protos.UpdateUserOrganizationRoleRequest
		platformError pkg_errors.PlatformError
		expectError   bool
	}{
		{
			name:          "zero user id",
			ctx:           ownerContext(uint64(101)),
			req:           &protos.UpdateUserOrganizationRoleRequest{RoleDefinitionIds: []uint64{102}},
			platformError: pkg_errors.UpdateUserOrganizationRoleInvalidUser,
		},
		{
			name:          "invalid organization role",
			ctx:           ownerContext(uint64(101)),
			req:           &protos.UpdateUserOrganizationRoleRequest{UserId: 102, RoleDefinitionIds: []uint64{0}},
			platformError: pkg_errors.UpdateUserOrganizationRoleInvalidRole,
		},
		{
			name:          "empty organization roles",
			ctx:           ownerContext(uint64(101)),
			req:           &protos.UpdateUserOrganizationRoleRequest{UserId: 102},
			platformError: pkg_errors.UpdateUserOrganizationRoleInvalidRole,
		},
		{
			name:          "duplicate organization role",
			ctx:           ownerContext(uint64(101)),
			req:           &protos.UpdateUserOrganizationRoleRequest{UserId: 102, RoleDefinitionIds: []uint64{108, 108}},
			platformError: pkg_errors.UpdateUserOrganizationRoleInvalidRole,
		},
		{
			name:          "owner role request",
			ctx:           ownerContext(uint64(101)),
			req:           &protos.UpdateUserOrganizationRoleRequest{UserId: 102, RoleDefinitionIds: []uint64{101}},
			platformError: pkg_errors.UpdateUserOrganizationRoleInvalidRole,
		},
		{
			name:          "user outside organization",
			ctx:           ownerContext(uint64(101)),
			req:           &protos.UpdateUserOrganizationRoleRequest{UserId: 102, RoleDefinitionIds: []uint64{102}},
			platformError: pkg_errors.UpdateUserOrganizationRoleUserNotInOrg,
		},
		{
			name:          "organization owner",
			ctx:           ownerContext(uint64(102)),
			req:           &protos.UpdateUserOrganizationRoleRequest{UserId: 104, RoleDefinitionIds: []uint64{108}},
			platformError: pkg_errors.UpdateUserOrganizationRoleOwner,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := api.UpdateUserOrganizationRole(tt.ctx, tt.req)
			if tt.expectError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			require.False(t, res.GetSuccess())
			require.Equal(t, tt.platformError.HTTPStatusCodeInt32(), res.GetCode())
			require.EqualValues(t, tt.platformError.Code, res.GetError().GetErrorCode())
			require.Equal(t, tt.platformError.Error, res.GetError().GetErrorMessage())
			require.Equal(t, tt.platformError.ErrorMessage, res.GetError().GetHumanMessage())
		})
	}
}

func TestDeleteUserFromOrganizationArchivesUserOrganizationAndProjectRoles(t *testing.T) {
	api, db, _ := newOrganizationAPITest(t)
	require.NoError(t, db.Create(&internal_entity.UserAuth{
		Audited: gorm_models.Audited{Id: 110},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_ACTIVE,
		},
		Name:     "Delete Org",
		Email:    "delete-org@example.com",
		Password: "hash",
		Source:   "direct",
	}).Error)
	require.NoError(t, db.Create(&internal_entity.UserOrganizationRole{
		Audited: gorm_models.Audited{Id: 111},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_ACTIVE,
		},
		UserAuthId:       110,
		OrganizationId:   10,
		RoleDefinitionID: 108,
	}).Error)
	require.NoError(t, db.Create(&internal_entity.UserProjectRole{
		Audited: gorm_models.Audited{Id: 112},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_ACTIVE,
		},
		UserAuthId:       110,
		ProjectId:        100,
		RoleDefinitionID: 112,
	}).Error)
	require.NoError(t, db.Create(&internal_entity.UserProjectRole{
		Audited: gorm_models.Audited{Id: 113},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_INVITED,
		},
		UserAuthId:       110,
		ProjectId:        101,
		RoleDefinitionID: 110,
	}).Error)

	res, err := api.DeleteUserFromOrganization(ownerContext(uint64(102)), &protos.DeleteUserFromOrganizationRequest{
		UserId: 110,
	})
	require.NoError(t, err)
	require.True(t, res.GetSuccess())
	require.EqualValues(t, 110, res.GetId())

	var user internal_entity.UserAuth
	require.NoError(t, db.First(&user, "id = ?", 110).Error)
	require.Equal(t, type_enums.RECORD_ARCHIEVE, user.Status)

	var orgRole internal_entity.UserOrganizationRole
	require.NoError(t, db.First(&orgRole, "user_auth_id = ? AND organization_id = ?", 110, 10).Error)
	require.Equal(t, type_enums.RECORD_ARCHIEVE, orgRole.Status)

	var projectRoles []internal_entity.UserProjectRole
	require.NoError(t, db.Find(&projectRoles, "user_auth_id = ?", 110).Error)
	require.Len(t, projectRoles, 2)
	for _, projectRole := range projectRoles {
		require.Equal(t, type_enums.RECORD_ARCHIEVE, projectRole.Status)
	}
}

func TestDeleteUserFromOrganizationRejectsAuthAndValidationFailures(t *testing.T) {
	api, db, _ := newOrganizationAPITest(t)
	require.NoError(t, db.Create(&internal_entity.UserAuth{
		Audited: gorm_models.Audited{Id: 120},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_ACTIVE,
		},
		Name:     "Outside",
		Email:    "delete-outside@example.com",
		Password: "hash",
		Source:   "direct",
	}).Error)
	require.NoError(t, db.Create(&internal_entity.UserOrganizationRole{
		Audited: gorm_models.Audited{Id: 121},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_ACTIVE,
		},
		UserAuthId:       120,
		OrganizationId:   20,
		RoleDefinitionID: 108,
	}).Error)
	require.NoError(t, db.Create(&internal_entity.UserAuth{
		Audited: gorm_models.Audited{Id: 122},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_ACTIVE,
		},
		Name:     "Owner Target",
		Email:    "delete-owner@example.com",
		Password: "hash",
		Source:   "direct",
	}).Error)
	require.NoError(t, db.Create(&internal_entity.UserOrganizationRole{
		Audited: gorm_models.Audited{Id: 123},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_ACTIVE,
		},
		UserAuthId:       122,
		OrganizationId:   10,
		RoleDefinitionID: 101,
	}).Error)

	res, err := api.DeleteUserFromOrganization(context.Background(), &protos.DeleteUserFromOrganizationRequest{UserId: 120})
	require.Equal(t, codes.Unauthenticated, status.Code(err))
	require.Nil(t, res)

	tests := []struct {
		name          string
		ctx           context.Context
		req           *protos.DeleteUserFromOrganizationRequest
		platformError pkg_errors.PlatformError
		expectError   bool
	}{
		{
			name:          "zero user id",
			ctx:           ownerContext(uint64(101)),
			req:           &protos.DeleteUserFromOrganizationRequest{},
			platformError: pkg_errors.DeleteUserFromOrganizationInvalidUser,
		},
		{
			name:          "user outside organization",
			ctx:           ownerContext(uint64(101)),
			req:           &protos.DeleteUserFromOrganizationRequest{UserId: 120},
			platformError: pkg_errors.DeleteUserFromOrganizationUserNotInOrg,
		},
		{
			name:          "organization owner",
			ctx:           ownerContext(uint64(102)),
			req:           &protos.DeleteUserFromOrganizationRequest{UserId: 122},
			platformError: pkg_errors.DeleteUserFromOrganizationOwner,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := api.DeleteUserFromOrganization(tt.ctx, tt.req)
			if tt.expectError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			require.False(t, res.GetSuccess())
			require.Equal(t, tt.platformError.HTTPStatusCodeInt32(), res.GetCode())
			require.EqualValues(t, tt.platformError.Code, res.GetError().GetErrorCode())
			require.Equal(t, tt.platformError.Error, res.GetError().GetErrorMessage())
			require.Equal(t, tt.platformError.ErrorMessage, res.GetError().GetHumanMessage())
		})
	}
}

func TestOrganizationMembershipControllersValidateRoleSelectionsInline(t *testing.T) {
	ctx, err := middleware_authentication.ContextWithPrincipal(context.Background(), onboardingAuthentication(t, 1, 10))
	if err != nil {
		t.Fatal(err)
	}

	inviteTests := []struct {
		name string
		req  *protos.InviteUserToOrganizationRequest
		want pkg_errors.PlatformError
	}{
		{name: "empty organization roles", req: &protos.InviteUserToOrganizationRequest{Email: "new@example.com"}, want: pkg_errors.InviteUserToOrganizationInvalidOrganizationRole},
		{name: "duplicate organization role", req: &protos.InviteUserToOrganizationRequest{Email: "new@example.com", OrganizationRoleDefinitionIds: []uint64{108, 108}}, want: pkg_errors.InviteUserToOrganizationInvalidOrganizationRole},
		{name: "nil project assignment", req: &protos.InviteUserToOrganizationRequest{Email: "new@example.com", OrganizationRoleDefinitionIds: []uint64{108}, ProjectRoles: []*protos.ProjectRoleAssignment{nil}}, want: pkg_errors.InviteUserToOrganizationInvalidProjects},
		{name: "empty project roles", req: &protos.InviteUserToOrganizationRequest{Email: "new@example.com", OrganizationRoleDefinitionIds: []uint64{108}, ProjectRoles: []*protos.ProjectRoleAssignment{{ProjectId: 100}}}, want: pkg_errors.InviteUserToOrganizationInvalidProjectRole},
		{name: "duplicate project role", req: &protos.InviteUserToOrganizationRequest{Email: "new@example.com", OrganizationRoleDefinitionIds: []uint64{108}, ProjectRoles: []*protos.ProjectRoleAssignment{{ProjectId: 100, RoleDefinitionIds: []uint64{112, 112}}}}, want: pkg_errors.InviteUserToOrganizationInvalidProjectRole},
	}
	for _, test := range inviteTests {
		t.Run("invite "+test.name, func(t *testing.T) {
			response, err := (&webOrganizationGRPCApi{}).InviteUserToOrganization(ctx, test.req)
			if err != nil {
				t.Fatal(err)
			}
			if response.GetCode() != test.want.HTTPStatusCodeInt32() || response.GetError().GetErrorCode() != uint64(test.want.Code) {
				t.Fatalf("response = %+v, want error %+v", response, test.want)
			}
		})
	}

	updateTests := []struct {
		name string
		ids  []uint64
	}{
		{name: "empty roles"},
		{name: "zero role", ids: []uint64{0}},
		{name: "duplicate role", ids: []uint64{108, 108}},
		{name: "owner role", ids: []uint64{internal_service.OrganizationOwnerRoleDefinitionID}},
	}
	for _, test := range updateTests {
		t.Run("update "+test.name, func(t *testing.T) {
			response, err := (&webOrganizationGRPCApi{}).UpdateUserOrganizationRole(ctx, &protos.UpdateUserOrganizationRoleRequest{UserId: 2, RoleDefinitionIds: test.ids})
			if err != nil {
				t.Fatal(err)
			}
			if response.GetCode() != pkg_errors.UpdateUserOrganizationRoleInvalidRole.HTTPStatusCodeInt32() || response.GetError().GetErrorCode() != uint64(pkg_errors.UpdateUserOrganizationRoleInvalidRole.Code) {
				t.Fatalf("response = %+v", response)
			}
		})
	}
}
