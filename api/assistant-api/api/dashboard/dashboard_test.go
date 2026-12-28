package dashboard_api

import (
	"context"
	"errors"
	"strconv"
	"testing"

	internal_dashboard_service "github.com/rapidaai/api/assistant-api/internal/services/dashboard"
	"github.com/rapidaai/pkg/authentication"
	middleware_authentication "github.com/rapidaai/pkg/middlewares/authentication"
	"github.com/rapidaai/protos"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type projectDashboardAnalyticsServiceStub struct {
	data    *protos.ProjectDashboardAnalytics
	err     error
	calls   int
	ctx     context.Context
	tenant  authentication.Tenant
	request *protos.GetProjectDashboardAnalyticsRequest
}

func (stub *projectDashboardAnalyticsServiceStub) GetProjectDashboardAnalytics(ctx context.Context, tenant authentication.Tenant, request *protos.GetProjectDashboardAnalyticsRequest) (*protos.ProjectDashboardAnalytics, error) {
	stub.calls++
	stub.ctx, stub.tenant, stub.request = ctx, tenant, request
	return stub.data, stub.err
}

func projectDashboardAnalyticsContext() context.Context {
	principal, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 11},
		authentication.Tenant{OrganizationID: 7, ProjectID: 11},
		authentication.Proof{Method: authentication.AuthenticationProjectCredential, Audience: authentication.AudienceManagement, Reference: authentication.ProofReference{Type: authentication.ProofReferenceCredential, Value: "11"}},
		nil,
	)
	if err != nil {
		panic(err)
	}
	ctx, err := middleware_authentication.ContextWithPrincipal(context.Background(), principal)
	if err != nil {
		panic(err)
	}
	return ctx
}

func TestProjectDashboardAnalyticsAPIRejectsNilRequest(t *testing.T) {
	for _, ctx := range []context.Context{context.Background(), projectDashboardAnalyticsContext()} {
		service := &projectDashboardAnalyticsServiceStub{}
		dashboardAPI := &projectDashboardAnalyticsGRPCApi{projectDashboardAnalytics: service}
		response, err := dashboardAPI.GetProjectDashboardAnalytics(ctx, nil)
		if response != nil || status.Code(err) != codes.InvalidArgument || status.Convert(err).Message() != "request is required" || service.calls != 0 {
			t.Fatalf("response=%v error=%v calls=%d", response, err, service.calls)
		}
	}
}

func TestProjectDashboardAnalyticsAPIRequiresAuthentication(t *testing.T) {
	service := &projectDashboardAnalyticsServiceStub{}
	dashboardAPI := &projectDashboardAnalyticsGRPCApi{projectDashboardAnalytics: service}
	response, err := dashboardAPI.GetProjectDashboardAnalytics(context.Background(), &protos.GetProjectDashboardAnalyticsRequest{})
	if response != nil || status.Code(err) != codes.Unauthenticated || status.Convert(err).Message() != "valid authentication is required" || service.calls != 0 {
		t.Fatalf("response=%v error=%v calls=%d", response, err, service.calls)
	}
}

func TestProjectDashboardAnalyticsAPIRequiresProjectContext(t *testing.T) {
	tests := []struct {
		name      string
		principal authentication.Principal
	}{
		{
			name: "organization",
			principal: mustDashboardPrincipal(authentication.NewDirectPrincipal(
				authentication.Identity{Type: authentication.IdentityOrganizationCredential, ID: 7},
				authentication.Tenant{OrganizationID: 7},
				authentication.Proof{Method: authentication.AuthenticationOrganizationCredential, Reference: authentication.ProofReference{Type: authentication.ProofReferenceCredential, Value: "7"}}, nil,
			)),
		},
		{
			name: "user",
			principal: mustDashboardPrincipal(authentication.NewDirectPrincipal(
				authentication.Identity{Type: authentication.IdentityUser, ID: 3},
				authentication.Tenant{OrganizationID: 7},
				authentication.Proof{Method: authentication.AuthenticationUserSession, Reference: authentication.ProofReference{Type: authentication.ProofReferenceUserSession, Value: strconv.FormatUint(3, 10)}}, nil,
			)),
		},
		{
			name: "tenantless user",
			principal: mustDashboardPrincipal(authentication.NewDirectPrincipal(
				authentication.Identity{Type: authentication.IdentityUser, ID: 3}, authentication.Tenant{},
				authentication.Proof{Method: authentication.AuthenticationUserSession, Reference: authentication.ProofReference{Type: authentication.ProofReferenceUserSession, Value: "session-3"}}, nil,
			)),
		},
		{
			name: "delegated user",
			principal: mustDashboardPrincipal(authentication.NewDelegatedPrincipal(
				authentication.Identity{Type: authentication.IdentityUser, ID: 3}, authentication.ServiceActor{ID: 9, Issuer: "workflow-api"}, authentication.Tenant{OrganizationID: 7},
				authentication.Proof{Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal, Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "test-key"}}, nil,
			)),
		},
	}
	for _, test := range tests {
		ctx, err := middleware_authentication.ContextWithPrincipal(context.Background(), test.principal)
		if err != nil {
			t.Fatal(err)
		}
		service := &projectDashboardAnalyticsServiceStub{}
		dashboardAPI := &projectDashboardAnalyticsGRPCApi{projectDashboardAnalytics: service}
		response, err := dashboardAPI.GetProjectDashboardAnalytics(ctx, &protos.GetProjectDashboardAnalyticsRequest{})
		if response != nil || status.Code(err) != codes.PermissionDenied || status.Convert(err).Message() != "project authentication is required" || service.calls != 0 {
			t.Fatalf("%s principal response=%v error=%v calls=%d", test.name, response, err, service.calls)
		}
	}
}

func mustDashboardPrincipal(principal authentication.Principal, err error) authentication.Principal {
	if err != nil {
		panic(err)
	}
	return principal
}

func TestProjectDashboardAnalyticsAPIReturnsSuccess(t *testing.T) {
	want := &protos.ProjectDashboardAnalytics{ProjectState: &protos.DashboardProjectState{HasActivity: true}}
	dashboardAPI := &projectDashboardAnalyticsGRPCApi{projectDashboardAnalytics: &projectDashboardAnalyticsServiceStub{data: want}}
	response, err := dashboardAPI.GetProjectDashboardAnalytics(projectDashboardAnalyticsContext(), &protos.GetProjectDashboardAnalyticsRequest{})
	if err != nil || !response.GetSuccess() || response.GetData() != want {
		t.Fatalf("response = %+v, error = %v", response, err)
	}
}

func TestProjectDashboardAnalyticsAPIRetainsDelegatedProjectContext(t *testing.T) {
	for _, subjectType := range []authentication.IdentityType{authentication.IdentityUser, authentication.IdentityProjectCredential} {
		t.Run(string(subjectType), func(t *testing.T) {
			tenant := authentication.Tenant{OrganizationID: 7, ProjectID: 11}
			principal := mustDashboardPrincipal(authentication.NewDelegatedPrincipal(
				authentication.Identity{Type: subjectType, ID: 3}, authentication.ServiceActor{ID: 9, Issuer: "workflow-api"}, tenant,
				authentication.Proof{Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal, Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "test-key"}}, nil,
			))
			ctx, err := middleware_authentication.ContextWithPrincipal(context.Background(), principal)
			if err != nil {
				t.Fatal(err)
			}
			service := &projectDashboardAnalyticsServiceStub{data: &protos.ProjectDashboardAnalytics{}}
			dashboardAPI := &projectDashboardAnalyticsGRPCApi{projectDashboardAnalytics: service}
			request := &protos.GetProjectDashboardAnalyticsRequest{}
			response, err := dashboardAPI.GetProjectDashboardAnalytics(ctx, request)
			if err != nil || !response.GetSuccess() || service.calls != 1 || service.ctx != ctx || service.tenant != tenant || service.request != request {
				t.Fatalf("delegated project response=%v error=%v calls=%d tenant=%+v", response, err, service.calls, service.tenant)
			}
		})
	}
}

func TestProjectDashboardAnalyticsAPIMapsErrors(t *testing.T) {
	tests := []struct {
		err  error
		code codes.Code
	}{
		{err: internal_dashboard_service.ErrInvalidProjectDashboardAnalyticsRequest, code: codes.InvalidArgument},
		{err: context.Canceled, code: codes.Canceled},
		{err: errors.New("database unavailable"), code: codes.Internal},
	}
	for _, test := range tests {
		dashboardAPI := &projectDashboardAnalyticsGRPCApi{projectDashboardAnalytics: &projectDashboardAnalyticsServiceStub{err: test.err}}
		_, err := dashboardAPI.GetProjectDashboardAnalytics(projectDashboardAnalyticsContext(), &protos.GetProjectDashboardAnalyticsRequest{})
		if status.Code(err) != test.code {
			t.Fatalf("error = %v, want %v", err, test.code)
		}
	}
}
