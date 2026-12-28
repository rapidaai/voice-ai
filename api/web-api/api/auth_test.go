// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package web_api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	internal_connect "github.com/rapidaai/api/web-api/internal/connect"
	internal_entity "github.com/rapidaai/api/web-api/internal/entity"
	internal_service "github.com/rapidaai/api/web-api/internal/service"
	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/commons"
	pkg_errors "github.com/rapidaai/pkg/errors"
	middleware_authentication "github.com/rapidaai/pkg/middlewares/authentication"
	gorm_models "github.com/rapidaai/pkg/models/gorm"
	type_enums "github.com/rapidaai/pkg/types/enums"
	"github.com/rapidaai/pkg/utils"
	protos "github.com/rapidaai/protos"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestPaginationCountConversion(t *testing.T) {
	if _, err := utils.Int64ToUint32(int64(math.MaxUint32) + 1); err == nil {
		t.Fatal("expected pagination count overflow error")
	}
}

type authenticationResponseUserService struct {
	internal_service.UserService
	result *internal_service.UserAuthentication
	user   *internal_entity.UserAuth
	issued bool
}

func (service *authenticationResponseUserService) AuthenticateUser(context.Context, string, string) (*internal_service.UserAuthentication, error) {
	service.issued = true
	return service.result, nil
}

func (service *authenticationResponseUserService) AuthenticationForPrincipal(context.Context, authentication.Principal) (*internal_service.UserAuthentication, error) {
	return service.result, nil
}

func (service *authenticationResponseUserService) CreateAuthentication(context.Context, uint64) (*internal_service.UserAuthentication, error) {
	service.issued = true
	return service.result, nil
}

func (service *authenticationResponseUserService) Get(context.Context, string) (*internal_entity.UserAuth, error) {
	return service.user, nil
}

func (service *authenticationResponseUserService) UpdatePassword(context.Context, authentication.Principal, uint64, string) (*internal_entity.UserAuth, error) {
	return service.user, nil
}

func (*authenticationResponseUserService) ActivateAllOrganizationRole(context.Context, uint64) error {
	return nil
}

func (*authenticationResponseUserService) ActivateAllProjectRoles(context.Context, uint64) error {
	return nil
}

func (service *authenticationResponseUserService) Activate(context.Context, uint64, string, *string) (*internal_entity.UserAuth, error) {
	return service.user, nil
}

func (*authenticationResponseUserService) GetSocial(context.Context, uint64) (*internal_entity.UserSocial, error) {
	return &internal_entity.UserSocial{}, nil
}

func authenticationResponseUser(status type_enums.RecordState) *internal_entity.UserAuth {
	user := &internal_entity.UserAuth{Name: "Ada", Email: "ada@example.com"}
	user.Id = 7
	user.Status = status
	return user
}

func authenticationResponseResult(t *testing.T) *internal_service.UserAuthentication {
	t.Helper()
	value, err := authentication.NewDirectAuthentication(
		authentication.Identity{Type: authentication.IdentityUser, ID: 7},
		authentication.Tenant{OrganizationID: 20},
		authentication.Proof{Method: authentication.AuthenticationUserSession, Reference: authentication.ProofReference{Type: authentication.ProofReferenceUserSession, Value: "81"}},
		&authentication.User{ID: 7, Name: "Ada", Email: "ada@example.com", Status: "ACTIVE"},
		[]authentication.Organization{{
			ID: 20, Name: "Acme",
			Roles: []authentication.Role{{
				ID: 11, Key: "billing_viewer", Name: "Billing viewer", Scope: authentication.RoleScopeOrganization,
				Subject: authentication.RoleSubjectUser, DefinitionType: authentication.RoleDefinitionBuiltIn,
				Permissions: []authentication.Permission{{ID: 1, Key: "organization.billing.read", Scope: authentication.RoleScopeOrganization, Name: "Read billing"}},
			}},
			BillingPlan: &authentication.BillingPlan{
				ID: 31, Name: "Enterprise", Slug: "enterprise", IsActive: true, Currency: "usd",
				Quotas: []authentication.BillingPlanQuota{{ID: 41, ResourceType: "projects", QuotaLimit: -1, Unit: "count"}},
			},
		}},
	)
	if err != nil {
		t.Fatal(err)
	}
	return &internal_service.UserAuthentication{
		Authentication: value,
		Token: internal_entity.UserAuthToken{
			Audited: gorm_models.Audited{Id: 81}, Token: "raw-token", TokenType: "auth-token", ExpireAt: time.Now().Add(time.Hour),
		},
	}
}

func assertUnifiedAuthenticationResponse(t *testing.T, response *protos.AuthenticateResponse) {
	t.Helper()

	if response.GetAuthentication() == nil || response.GetToken() == nil {
		t.Fatalf("response = %+v", response)
	}
	organization := response.GetAuthentication().GetOrganizations()[0]
	if organization.GetBillingPlan().GetSlug() != "enterprise" || organization.GetBillingPlan().GetQuotas()[0].GetQuotaLimit() != -1 {
		t.Fatalf("organization = %+v", organization)
	}
	if response.GetToken().GetId() != 81 || response.GetAuthentication().GetPrincipal().GetProof().GetReference().GetValue() != "81" {
		t.Fatalf("authentication response = %+v", response)
	}
}

func TestUserAuthenticationResponseIncludesAuthenticationAndToken(t *testing.T) {
	assertUnifiedAuthenticationResponse(t, userAuthenticationResponse(authenticationResponseResult(t)))
}

func TestRPCAuthenticationReturnsFlatAuthenticationResult(t *testing.T) {
	gin.SetMode(gin.TestMode)
	result := authenticationResponseResult(t)
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatal(err)
	}
	service := &authenticationResponseUserService{result: result}
	api := &webAuthRPCApi{webAuthApi: webAuthApi{logger: logger, userService: service}}
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/authenticate", bytes.NewBufferString(`{"email":"ada@example.com","password":"secret"}`))
	ctx.Request.Header.Set("Content-Type", "application/json")

	api.Authenticate(ctx)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var response map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response["authentication"] == nil || response["token"] == nil || response["session"] != nil || response["data"] != nil {
		t.Fatalf("response = %v", response)
	}
}

func TestAuthenticationHandlersReturnFlatAuthenticationResult(t *testing.T) {
	result := authenticationResponseResult(t)
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatal(err)
	}

	t.Run("password", func(t *testing.T) {
		service := &authenticationResponseUserService{result: result}
		api := &webAuthGRPCApi{webAuthApi: webAuthApi{logger: logger, userService: service}}
		response, err := api.Authenticate(context.Background(), &protos.AuthenticateRequest{Email: "ada@example.com", Password: "secret"})
		if err != nil {
			t.Fatal(err)
		}
		assertUnifiedAuthenticationResponse(t, response)
	})

	t.Run("registration", func(t *testing.T) {
		service := &authenticationResponseUserService{
			result: result,
			user:   authenticationResponseUser(type_enums.RECORD_INVITED),
		}
		api := &webAuthGRPCApi{webAuthApi: webAuthApi{logger: logger, userService: service}}
		response, err := api.RegisterUser(context.Background(), &protos.RegisterUserRequest{Email: "ada@example.com", Password: "secret", Name: "Ada"})
		if err != nil {
			t.Fatal(err)
		}
		assertUnifiedAuthenticationResponse(t, response)
	})

	t.Run("authorize", func(t *testing.T) {
		service := &authenticationResponseUserService{result: result}
		api := &webAuthGRPCApi{webAuthApi: webAuthApi{logger: logger, userService: service}}
		ctx, err := middleware_authentication.ContextWithPrincipal(context.Background(), result.Authentication.Principal())
		if err != nil {
			t.Fatal(err)
		}
		response, err := api.Authorize(ctx, &protos.AuthorizeRequest{})
		if err != nil {
			t.Fatal(err)
		}
		assertUnifiedAuthenticationResponse(t, response)
	})

	t.Run("social", func(t *testing.T) {
		service := &authenticationResponseUserService{
			result: result,
			user:   authenticationResponseUser(type_enums.RECORD_ACTIVE),
		}
		api := &webAuthApi{logger: logger, userService: service}
		response, err := api.RegisterSocialUser(context.Background(), &internal_connect.OpenID{Email: "ada@example.com", Source: "google"})
		if err != nil {
			t.Fatal(err)
		}
		assertUnifiedAuthenticationResponse(t, response)
		if !service.issued {
			t.Fatal("social authentication did not issue a fresh session")
		}
	})
}

type verifyTokenService struct {
	value                  authentication.Authentication
	err                    error
	userToken              string
	userID                 uint64
	selectedOrganizationID uint64
	selectedProjectID      uint64
	projectToken           string
	organizationToken      string
}

func (service *verifyTokenService) ResolveUserCredential(_ context.Context, token string, userID uint64, selectedOrganizationID uint64, selectedProjectID uint64) (authentication.Authentication, error) {
	service.userToken, service.userID = token, userID
	service.selectedOrganizationID, service.selectedProjectID = selectedOrganizationID, selectedProjectID
	return service.value, service.err
}

func (service *verifyTokenService) ResolveProjectCredential(_ context.Context, token string) (authentication.Authentication, error) {
	service.projectToken = token
	return service.value, service.err
}

func (service *verifyTokenService) ResolveOrganizationCredential(_ context.Context, token string) (authentication.Authentication, error) {
	service.organizationToken = token
	return service.value, service.err
}

func verifyTokenContext(t *testing.T) context.Context {
	t.Helper()
	principal, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityService, ID: 9007, Issuer: "workflow-api"},
		authentication.Tenant{},
		authentication.Proof{Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal, Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "workflow-key-1"}},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := middleware_authentication.ContextWithPrincipal(context.Background(), principal)
	if err != nil {
		t.Fatal(err)
	}
	return ctx
}

func verifyTokenValue(t *testing.T) authentication.Authentication {
	t.Helper()
	value, err := authentication.NewDirectAuthentication(
		authentication.Identity{Type: authentication.IdentityOrganizationCredential, ID: 8},
		authentication.Tenant{OrganizationID: 20},
		authentication.Proof{Method: authentication.AuthenticationOrganizationCredential, Reference: authentication.ProofReference{Type: authentication.ProofReferenceCredential, Value: "8"}},
		nil,
		[]authentication.Organization{{ID: 20, Name: "Acme"}},
	)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func verifyTokenAPI(t *testing.T, service *verifyTokenService) *webAuthGRPCApi {
	t.Helper()
	logger, err := commons.NewApplicationLogger(commons.EnableConsole(true), commons.EnableFile(false))
	if err != nil {
		t.Fatal(err)
	}
	return &webAuthGRPCApi{
		webAuthApi:                        webAuthApi{logger: logger},
		userAuthenticationService:         service,
		projectAuthenticationService:      service,
		organizationAuthenticationService: service,
	}
}

func TestVerifyTokenResolvesEveryCredentialType(t *testing.T) {
	service := &verifyTokenService{value: verifyTokenValue(t)}
	api := verifyTokenAPI(t, service)
	ctx := verifyTokenContext(t)

	user, err := api.VerifyToken(ctx, &protos.VerifyTokenRequest{Credential: &protos.VerifyTokenRequest_User{User: &protos.VerifyTokenRequest_UserCredential{
		Token: "session", UserId: 3, SelectedOrganizationId: 20, SelectedProjectId: 4,
	}}})
	if err != nil || user.GetAuthentication().GetPrincipal().GetSubject().GetId() != 8 ||
		service.userToken != "session" || service.userID != 3 || service.selectedOrganizationID != 20 || service.selectedProjectID != 4 {
		t.Fatalf("VerifyToken(user) = %+v, %v, source = (%q,%d,%d,%d)", user, err, service.userToken, service.userID, service.selectedOrganizationID, service.selectedProjectID)
	}

	project, err := api.VerifyToken(ctx, &protos.VerifyTokenRequest{Credential: &protos.VerifyTokenRequest_Project{Project: &protos.VerifyTokenRequest_ProjectCredential{Token: "project-key"}}})
	if err != nil || project.GetAuthentication() == nil || service.projectToken != "project-key" {
		t.Fatalf("VerifyToken(project) = %+v, %v, source = %q", project, err, service.projectToken)
	}

	organization, err := api.VerifyToken(ctx, &protos.VerifyTokenRequest{Credential: &protos.VerifyTokenRequest_Organization{Organization: &protos.VerifyTokenRequest_OrganizationCredential{Token: "organization-key"}}})
	if err != nil || organization.GetAuthentication() == nil || service.organizationToken != "organization-key" {
		t.Fatalf("VerifyToken(organization) = %+v, %v, source = %q", organization, err, service.organizationToken)
	}
}

func TestVerifyTokenRequiresServicePrincipalAndExactCredential(t *testing.T) {
	service := &verifyTokenService{value: verifyTokenValue(t)}
	api := verifyTokenAPI(t, service)
	project := func(token string) *protos.VerifyTokenRequest {
		return &protos.VerifyTokenRequest{Credential: &protos.VerifyTokenRequest_Project{Project: &protos.VerifyTokenRequest_ProjectCredential{Token: token}}}
	}

	for name, test := range map[string]struct {
		ctx     context.Context
		request *protos.VerifyTokenRequest
	}{
		"missing service principal": {ctx: context.Background(), request: project("project-key")},
		"missing credential":        {ctx: verifyTokenContext(t), request: &protos.VerifyTokenRequest{}},
		"malformed credential":      {ctx: verifyTokenContext(t), request: project(" project-key")},
		"nil credential message": {ctx: verifyTokenContext(t), request: &protos.VerifyTokenRequest{
			Credential: &protos.VerifyTokenRequest_Project{},
		}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := api.VerifyToken(test.ctx, test.request); status.Code(err) != codes.Unauthenticated {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestVerifyTokenMapsResolutionFailures(t *testing.T) {
	tests := []struct {
		name string
		err  error
		code codes.Code
	}{
		{name: "invalid credential", err: pkg_errors.AuthenticationCredentialInvalidError{}, code: codes.Unauthenticated},
		{name: "canceled", err: context.Canceled, code: codes.Canceled},
		{name: "deadline", err: context.DeadlineExceeded, code: codes.DeadlineExceeded},
		{name: "internal", err: errors.New("database unavailable"), code: codes.Internal},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			api := verifyTokenAPI(t, &verifyTokenService{err: test.err})
			request := &protos.VerifyTokenRequest{Credential: &protos.VerifyTokenRequest_Project{Project: &protos.VerifyTokenRequest_ProjectCredential{Token: "project-key"}}}
			if _, err := api.VerifyToken(verifyTokenContext(t), request); status.Code(err) != test.code {
				t.Fatalf("code = %v, error = %v", status.Code(err), err)
			}
		})
	}
}

func TestGetAllUserReturnsActiveAndInvitedOrganizationMembers(t *testing.T) {
	projectApi, db, _ := newProjectAPITest(t)
	api := &webAuthGRPCApi{
		webAuthApi: webAuthApi{
			logger:      projectApi.logger,
			postgres:    projectApi.postgres,
			userService: projectApi.userService,
		},
	}
	require.NoError(t, db.Create(&internal_entity.UserAuth{
		Audited: gorm_models.Audited{Id: 80},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_ACTIVE,
		},
		Name:     "Active",
		Email:    "active@example.com",
		Password: "hash",
		Source:   "direct",
	}).Error)
	require.NoError(t, db.Create(&internal_entity.UserAuth{
		Audited: gorm_models.Audited{Id: 81},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_INVITED,
		},
		Name:     "Invited",
		Email:    "invited@example.com",
		Password: "hash",
		Source:   "invited-by-other",
	}).Error)
	require.NoError(t, db.Create(&internal_entity.UserAuth{
		Audited: gorm_models.Audited{Id: 82},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_ACTIVE,
		},
		Name:     "Other",
		Email:    "other@example.com",
		Password: "hash",
		Source:   "direct",
	}).Error)
	require.NoError(t, db.Create(&internal_entity.UserOrganizationRole{
		Audited: gorm_models.Audited{Id: 83},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_ACTIVE,
		},
		UserAuthId:       80,
		OrganizationId:   10,
		RoleDefinitionID: 108,
	}).Error)
	require.NoError(t, db.Create(&internal_entity.UserOrganizationRole{
		Audited: gorm_models.Audited{Id: 84},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_INVITED,
		},
		UserAuthId:       81,
		OrganizationId:   10,
		RoleDefinitionID: 108,
	}).Error)
	require.NoError(t, db.Create(&internal_entity.UserOrganizationRole{
		Audited: gorm_models.Audited{Id: 85},
		Mutable: gorm_models.Mutable{
			Status: type_enums.RECORD_ACTIVE,
		},
		UserAuthId:       82,
		OrganizationId:   20,
		RoleDefinitionID: 108,
	}).Error)

	res, err := api.GetAllUser(ownerContext(uint64(102)), &protos.GetAllUserRequest{
		Paginate: &protos.Paginate{Page: 1, PageSize: 10},
	})
	require.NoError(t, err)
	require.True(t, res.GetSuccess())
	require.EqualValues(t, 4, res.GetPaginated().GetTotalItem())

	members := map[string]string{}
	for _, member := range res.GetData() {
		members[member.GetEmail()] = member.GetStatus()
		if member.GetEmail() == "active@example.com" || member.GetEmail() == "invited@example.com" {
			require.Len(t, member.GetOrganizationRoles(), 1)
			require.EqualValues(t, 108, member.GetOrganizationRoles()[0].GetRoleDefinitionId())
		}
	}
	require.Equal(t, type_enums.RECORD_ACTIVE.String(), members["active@example.com"])
	require.Equal(t, type_enums.RECORD_INVITED.String(), members["invited@example.com"])
}
