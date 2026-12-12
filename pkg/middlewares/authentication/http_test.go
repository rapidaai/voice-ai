// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package authentication

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	principal "github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/authentication/authorizer"
	authentication_jwt "github.com/rapidaai/pkg/authentication/jwt"
	"github.com/rapidaai/pkg/authentication/resolver"
	"github.com/rapidaai/pkg/types"
)

type httpTestProjectSource struct {
	calls int
	token string
	err   error
}

func (source *httpTestProjectSource) ResolveProjectCredential(_ context.Context, token string) (principal.Authentication, error) {
	source.calls++
	source.token = token
	if source.err != nil {
		return principal.Authentication{}, source.err
	}
	return principal.NewDirectAuthentication(
		principal.Identity{Type: principal.IdentityProjectCredential, ID: 31},
		principal.Tenant{OrganizationID: 8, ProjectID: 9},
		principal.Proof{Method: principal.AuthenticationProjectCredential, Audience: principal.AudienceManagement, Reference: principal.ProofReference{Type: principal.ProofReferenceCredential, Value: "31"}},
		nil,
		[]principal.Organization{{ID: 8, Name: "Organization", Projects: []principal.Project{{ID: 9, Name: "Project", Roles: []principal.Role{{ID: 21, Key: "project_reader", Name: "Project Reader", Scope: principal.RoleScopeProject, Subject: principal.RoleSubjectProjectToken, DefinitionType: principal.RoleDefinitionBuiltIn, Permissions: []principal.Permission{{ID: 22, Key: "project.assistant.read", Scope: principal.RoleScopeProject, Name: "Read assistants"}}}}}}}},
	)
}

type httpTestOrganizationSource struct {
	calls int
	token string
	err   error
}

func (source *httpTestOrganizationSource) ResolveOrganizationCredential(_ context.Context, token string) (principal.Authentication, error) {
	source.calls++
	source.token = token
	if source.err != nil {
		return principal.Authentication{}, source.err
	}
	return principal.NewDirectAuthentication(
		principal.Identity{Type: principal.IdentityOrganizationCredential, ID: 41},
		principal.Tenant{OrganizationID: 8},
		principal.Proof{Method: principal.AuthenticationOrganizationCredential, Reference: principal.ProofReference{Type: principal.ProofReferenceCredential, Value: "41"}},
		nil, []principal.Organization{{ID: 8, Name: "Organization"}},
	)
}

type httpTestUserSource struct {
	calls          int
	token          string
	userID         uint64
	organizationID uint64
	projectID      uint64
	err            error
}

func (source *httpTestUserSource) ResolveUserCredential(_ context.Context, token string, userID uint64, organizationID uint64, projectID uint64) (principal.Authentication, error) {
	source.calls++
	source.token = token
	source.userID = userID
	source.organizationID = organizationID
	source.projectID = projectID
	if source.err != nil {
		return principal.Authentication{}, source.err
	}
	if organizationID == 0 {
		organizationID = 8
	}
	organization := principal.Organization{ID: organizationID, Name: "Organization", Roles: []principal.Role{{ID: 31, Key: "organization_reader", Name: "Organization Reader", Scope: principal.RoleScopeOrganization, Subject: principal.RoleSubjectUser, DefinitionType: principal.RoleDefinitionBuiltIn, Permissions: []principal.Permission{{ID: 32, Key: "organization.user.read", Scope: principal.RoleScopeOrganization, Name: "Read users"}}}}}
	if projectID != 0 {
		organization.Projects = []principal.Project{{ID: projectID, Name: "Project", Roles: []principal.Role{{ID: 33, Key: "project_reader", Name: "Project Reader", Scope: principal.RoleScopeProject, Subject: principal.RoleSubjectUser, DefinitionType: principal.RoleDefinitionBuiltIn, Permissions: []principal.Permission{{ID: 34, Key: "project.assistant.read", Scope: principal.RoleScopeProject, Name: "Read assistants"}}}}}}
	}
	return principal.NewDirectAuthentication(
		principal.Identity{Type: principal.IdentityUser, ID: userID},
		principal.Tenant{OrganizationID: organizationID, ProjectID: projectID},
		principal.Proof{Method: principal.AuthenticationUserSession, Reference: principal.ProofReference{Type: principal.ProofReferenceUserSession, Value: "51"}},
		&principal.User{ID: userID, Name: "User", Email: "user@example.com", Status: "ACTIVE"},
		[]principal.Organization{organization},
	)
}

type httpTestPolicy struct {
	http map[string]authorizer.RoutePolicy
}

func (policy httpTestPolicy) HTTPPolicy(route string) (authorizer.RoutePolicy, bool) {
	value, exists := policy.http[route]
	return value, exists
}

func (httpTestPolicy) GRPCPolicy(string) (authorizer.RoutePolicy, bool) {
	return authorizer.RoutePolicy{}, false
}

func httpTestPrincipal(t *testing.T, subject principal.Identity, tenant principal.Tenant, authorities []principal.PermissionKey) principal.Principal {
	t.Helper()
	proof := principal.Proof{Method: principal.AuthenticationUserSession, Reference: principal.ProofReference{Type: principal.ProofReferenceUserSession, Value: "51"}}
	if subject.Type == principal.IdentityProjectCredential {
		proof = principal.Proof{
			Method: principal.AuthenticationProjectCredential, Audience: principal.AudienceManagement,
			Reference: principal.ProofReference{Type: principal.ProofReferenceCredential, Value: "31"},
		}
	}
	value, err := principal.NewDirectPrincipal(subject, tenant, proof, authorities)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

type httpTestFamily struct {
	name         string
	handler      gin.HandlerFunc
	valid        func(*http.Request)
	malformed    func(*http.Request)
	repeated     func(*http.Request)
	blankFirst   func(*http.Request)
	calls        func() int
	selected     func() string
	wantSelected string
}

func httpTestFamilies(t *testing.T, rejected bool) []httpTestFamily {
	t.Helper()
	rejection := error(nil)
	if rejected {
		rejection = errors.New("credential rejected")
	}

	projectSource := &httpTestProjectSource{err: rejection}
	projectResolver := resolver.NewProjectPrincipalResolver(projectSource)
	organizationSource := &httpTestOrganizationSource{err: rejection}
	organizationResolver := resolver.NewOrganizationPrincipalResolver(organizationSource)
	userSource := &httpTestUserSource{err: rejection}
	userResolver := resolver.NewUserPrincipalResolver(userSource)

	key := bytes.Repeat([]byte{1}, sha256.Size)
	issuer, err := authentication_jwt.NewIssuer("web-api", key)
	if err != nil {
		t.Fatal(err)
	}
	serviceResolver := resolver.NewServicePrincipalResolver("web-api", key)
	assertion, err := issuer.Issue(
		principal.Identity{Type: principal.IdentityService, ID: 7, Issuer: "workflow-api"}, principal.Tenant{}, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if rejected {
		assertion = "legacy-token"
	}

	return []httpTestFamily{
		{
			name: "project", handler: NewProjectHTTPMiddleware(projectResolver, authenticationMiddlewareTestLogger),
			valid:     func(request *http.Request) { request.Header.Set(types.PROJECT_SCOPE_KEY, "rpd-prj-project") },
			malformed: func(request *http.Request) { request.Header.Set(types.PROJECT_SCOPE_KEY, " ") },
			repeated: func(request *http.Request) {
				request.Header[http.CanonicalHeaderKey(types.PROJECT_SCOPE_KEY)] = []string{"rpd-prj-project", "rpd-prj-rejected"}
			},
			blankFirst: func(request *http.Request) {
				request.Header[http.CanonicalHeaderKey(types.PROJECT_SCOPE_KEY)] = []string{" ", "rpd-prj-project"}
			},
			calls:        func() int { return projectSource.calls },
			selected:     func() string { return projectSource.token },
			wantSelected: "project",
		},
		{
			name: "organization", handler: NewOrganizationHTTPMiddleware(organizationResolver, authenticationMiddlewareTestLogger),
			valid:     func(request *http.Request) { request.Header.Set(types.ORG_SCOPE_KEY, "organization-secret") },
			malformed: func(request *http.Request) { request.Header.Set(types.ORG_SCOPE_KEY, " ") },
			repeated: func(request *http.Request) {
				request.Header[http.CanonicalHeaderKey(types.ORG_SCOPE_KEY)] = []string{"organization-secret", "rejected"}
			},
			blankFirst: func(request *http.Request) {
				request.Header[http.CanonicalHeaderKey(types.ORG_SCOPE_KEY)] = []string{" ", "organization-secret"}
			},
			calls:        func() int { return organizationSource.calls },
			selected:     func() string { return organizationSource.token },
			wantSelected: "organization-secret",
		},
		{
			name: "service", handler: NewServiceHTTPMiddleware(serviceResolver, authenticationMiddlewareTestLogger),
			valid:     func(request *http.Request) { request.Header.Set(types.SERVICE_SCOPE_KEY, assertion) },
			malformed: func(request *http.Request) { request.Header.Set(types.SERVICE_SCOPE_KEY, " ") },
			repeated: func(request *http.Request) {
				request.Header[http.CanonicalHeaderKey(types.SERVICE_SCOPE_KEY)] = []string{assertion, "legacy-token"}
			},
			blankFirst: func(request *http.Request) {
				request.Header[http.CanonicalHeaderKey(types.SERVICE_SCOPE_KEY)] = []string{" ", assertion}
			},
			calls: func() int { return -1 },
		},
		{
			name: "user", handler: NewUserHTTPMiddleware(userResolver, authenticationMiddlewareTestLogger),
			valid: func(request *http.Request) {
				request.Header.Set(types.AUTHORIZATION_KEY, "session-token")
				request.Header.Set(types.AUTH_KEY, "11")
				request.Header.Set(types.ORGANIZATION_KEY, "8")
			},
			malformed: func(request *http.Request) {
				request.Header.Set(types.AUTHORIZATION_KEY, " ")
				request.Header.Set(types.AUTH_KEY, "11")
			},
			repeated: func(request *http.Request) {
				request.Header[http.CanonicalHeaderKey(types.AUTHORIZATION_KEY)] = []string{"session-token", "rejected"}
				request.Header.Set(types.AUTH_KEY, "11")
			},
			blankFirst: func(request *http.Request) {
				request.Header[http.CanonicalHeaderKey(types.AUTHORIZATION_KEY)] = []string{" ", "session-token"}
				request.Header.Set(types.AUTH_KEY, "11")
			},
			calls:        func() int { return userSource.calls },
			selected:     func() string { return userSource.token },
			wantSelected: "session-token",
		},
	}
}

func TestProjectHTTPPreservesSourcePrecedenceAndUsesSelectedValue(t *testing.T) {
	gin.SetMode(gin.TestMode)
	source := &httpTestProjectSource{}
	projectResolver := resolver.NewProjectPrincipalResolver(source)
	called := 0
	engine := gin.New()
	engine.Use(NewProjectHTTPMiddleware(projectResolver, authenticationMiddlewareTestLogger))
	engine.GET("/project", func(ctx *gin.Context) {
		called++
		ctx.Status(http.StatusNoContent)
	})

	request := httptest.NewRequest(http.MethodGet, "/project?x-api-key=rpd-prj-query", nil)
	request.Header[http.CanonicalHeaderKey(types.PROJECT_SCOPE_KEY)] = []string{"rpd-prj-header"}
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent || source.token != "header" || source.calls != 1 || called != 1 {
		t.Fatalf("header precedence = status %d token %q calls %d handler %d", response.Code, source.token, source.calls, called)
	}

	request = httptest.NewRequest(http.MethodGet, "/project?x-api-key=rpd-prj-one&x-api-key=rpd-prj-two", nil)
	response = httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent || source.token != "one" || source.calls != 2 || called != 2 {
		t.Fatalf("duplicate query = status %d calls %d handler %d", response.Code, source.calls, called)
	}

	request = httptest.NewRequest(http.MethodGet, "/project", nil)
	request.Header[http.CanonicalHeaderKey(types.PROJECT_SCOPE_KEY)] = []string{"rpd-prj-one", "rpd-prj-two"}
	response = httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent || source.token != "one" || source.calls != 3 || called != 3 {
		t.Fatalf("duplicate header = status %d calls %d handler %d", response.Code, source.calls, called)
	}
}

func TestHTTPAuthenticationUsesFirstHeaderValue(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, family := range httpTestFamilies(t, false) {
		family := family
		t.Run(family.name, func(t *testing.T) {
			// Case: authentication resolves the first nonblank header value.
			before := family.calls()
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			family.repeated(request)
			response := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(response)
			ctx.Request = request
			family.handler(ctx)
			if response.Code != http.StatusOK || ctx.IsAborted() {
				t.Fatalf("repeated values = status %d aborted %v", response.Code, ctx.IsAborted())
			}
			if _, exists := Principal(ctx.Request.Context()); !exists {
				t.Fatal("repeated values did not create a principal")
			}
			if before >= 0 && family.calls() != before+1 {
				t.Fatalf("resolver calls = %d, want %d", family.calls(), before+1)
			}
			if family.selected != nil && family.selected() != family.wantSelected {
				t.Fatalf("selected value = %q, want %q", family.selected(), family.wantSelected)
			}

			// Case: a blank first header value is incomplete even when a later value is nonblank.
			before = family.calls()
			request = httptest.NewRequest(http.MethodGet, "/", nil)
			family.blankFirst(request)
			response = httptest.NewRecorder()
			ctx, _ = gin.CreateTestContext(response)
			ctx.Request = request
			family.handler(ctx)
			if response.Code != http.StatusOK || ctx.IsAborted() {
				t.Fatalf("blank first value = status %d aborted %v", response.Code, ctx.IsAborted())
			}
			if _, exists := Principal(ctx.Request.Context()); exists {
				t.Fatal("blank first value created a principal")
			}
			if before >= 0 && family.calls() != before {
				t.Fatalf("resolver calls = %d, want %d", family.calls(), before)
			}
		})
	}
}

func TestHTTPFamilyMiddlewareAuthenticatesOrganizationUserAndService(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("organization", func(t *testing.T) {
		source := &httpTestOrganizationSource{}
		organizationResolver := resolver.NewOrganizationPrincipalResolver(source)
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Request = httptest.NewRequest(http.MethodGet, "/", nil)
		ctx.Request.Header.Set(types.ORG_SCOPE_KEY, "organization-secret")
		NewOrganizationHTTPMiddleware(organizationResolver, authenticationMiddlewareTestLogger)(ctx)
		value, exists := Principal(ctx.Request.Context())
		if !exists || value.Subject() != (principal.Identity{Type: principal.IdentityOrganizationCredential, ID: 41}) ||
			source.token != "organization-secret" {
			t.Fatalf("organization principal = %+v, %v token %q", value.Subject(), exists, source.token)
		}
	})

	t.Run("user source order", func(t *testing.T) {
		userSource := &httpTestUserSource{}
		userResolver := resolver.NewUserPrincipalResolver(userSource)
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Request = httptest.NewRequest(http.MethodGet, "/?authorization=query-token&x-auth-id=99&x-project-id=99", nil)
		ctx.Request.Header.Set(types.AUTHORIZATION_KEY, "header-token")
		ctx.Request.Header.Set(types.AUTH_KEY, "11")
		ctx.Request.Header.Set(types.ORGANIZATION_KEY, "8")
		ctx.Request.Header.Set(types.PROJECT_KEY, "9")
		ctx.Params = gin.Params{
			{Key: types.AUTHORIZATION_KEY, Value: "path-token"},
			{Key: types.AUTH_KEY, Value: "12"},
			{Key: types.PROJECT_KEY, Value: "10"},
		}
		NewUserHTTPMiddleware(userResolver, authenticationMiddlewareTestLogger)(ctx)
		value, exists := Principal(ctx.Request.Context())
		if !exists || value.Subject() != (principal.Identity{Type: principal.IdentityUser, ID: 11}) ||
			userSource.token != "path-token" || userSource.userID != 11 || userSource.organizationID != 8 || userSource.projectID != 9 {
			t.Fatalf("user principal = %+v, %v token %q user %d tenant %+v", value.Subject(), exists, userSource.token, userSource.userID, value.Tenant())
		}
		if !reflect.DeepEqual(value.Authorities(), []principal.PermissionKey{"organization.user.read", "project.assistant.read"}) {
			t.Fatalf("Authorities() = %v", value.Authorities())
		}
	})

	t.Run("service", func(t *testing.T) {
		key := bytes.Repeat([]byte{1}, sha256.Size)
		issuer, err := authentication_jwt.NewIssuer("web-api", key)
		if err != nil {
			t.Fatal(err)
		}
		serviceResolver := resolver.NewServicePrincipalResolver("web-api", key)
		assertion, err := issuer.Issue(
			principal.Identity{Type: principal.IdentityUser, ID: 11},
			principal.Tenant{OrganizationID: 8, ProjectID: 9},
			[]principal.PermissionKey{"project.assistant.read"},
		)
		if err != nil {
			t.Fatal(err)
		}
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Request = httptest.NewRequest(http.MethodGet, "/", nil)
		ctx.Request.Header.Set(types.SERVICE_SCOPE_KEY, assertion)
		NewServiceHTTPMiddleware(serviceResolver, authenticationMiddlewareTestLogger)(ctx)
		value, exists := Principal(ctx.Request.Context())
		actor, hasActor := value.Actor()
		if !exists || value.Subject() != (principal.Identity{Type: principal.IdentityUser, ID: 11}) || !hasActor ||
			actor != (principal.ServiceActor{ID: 1, Issuer: "internal"}) || value.Proof().Reference.Value == "" {
			t.Fatalf("service principal = subject %+v actor %+v/%v proof %+v", value.Subject(), actor, hasActor, value.Proof())
		}

		invalidContext, _ := gin.CreateTestContext(httptest.NewRecorder())
		invalidContext.Request = httptest.NewRequest(http.MethodGet, "/", nil)
		invalidContext.Request.Header.Set(types.SERVICE_SCOPE_KEY, "legacy-token")
		NewServiceHTTPMiddleware(serviceResolver, authenticationMiddlewareTestLogger)(invalidContext)
		if !invalidContext.IsAborted() {
			t.Fatal("legacy service token reached the handler")
		}
	})
}

func TestHTTPAuthenticationPreservesPrincipalAndHandlesCancellationAndNilResolver(t *testing.T) {
	gin.SetMode(gin.TestMode)
	source := &httpTestProjectSource{}
	projectResolver := resolver.NewProjectPrincipalResolver(source)

	user := httpTestPrincipal(t, principal.Identity{Type: principal.IdentityUser, ID: 11}, principal.Tenant{OrganizationID: 8}, nil)
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set(types.PROJECT_SCOPE_KEY, "rpd-prj-project")
	requestContext, err := ContextWithPrincipal(request.Context(), user)
	if err != nil {
		t.Fatal(err)
	}
	request = request.WithContext(requestContext)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = request
	NewProjectHTTPMiddleware(projectResolver, authenticationMiddlewareTestLogger)(ctx)
	if ctx.IsAborted() || source.calls != 0 {
		t.Fatalf("existing principal = aborted %v calls %d", ctx.IsAborted(), source.calls)
	}

	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	request = httptest.NewRequest(http.MethodGet, "/", nil).WithContext(canceled)
	request.Header.Set(types.PROJECT_SCOPE_KEY, "rpd-prj-project")
	response := httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(response)
	ctx.Request = request
	NewProjectHTTPMiddleware(projectResolver, authenticationMiddlewareTestLogger)(ctx)
	if !ctx.IsAborted() || source.calls != 0 || response.Body.Len() != 0 {
		t.Fatalf("cancellation = aborted %v calls %d body %q", ctx.IsAborted(), source.calls, response.Body.String())
	}

	response = httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(response)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	NewProjectHTTPMiddleware(nil, authenticationMiddlewareTestLogger)(ctx)
	if response.Code != http.StatusOK || ctx.IsAborted() {
		t.Fatalf("nil resolver without credential = status %d aborted %v", response.Code, ctx.IsAborted())
	}

	response = httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(response)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	ctx.Request.Header.Set(types.PROJECT_SCOPE_KEY, "rpd-prj-project")
	NewProjectHTTPMiddleware(nil, authenticationMiddlewareTestLogger)(ctx)
	if response.Code != http.StatusUnauthorized || !ctx.IsAborted() {
		t.Fatalf("nil resolver with credential = status %d aborted %v", response.Code, ctx.IsAborted())
	}
}

func TestPolicyHTTPHandlesRouteStatesAndShadowsPublicPrincipal(t *testing.T) {
	gin.SetMode(gin.TestMode)
	policy := httpTestPolicy{http: map[string]authorizer.RoutePolicy{
		"GET /public":    {Authorization: authorizer.AuthorizationPublic},
		"GET /disabled":  {Authorization: authorizer.AuthorizationDisabled},
		"GET /protected": {Authorization: authorizer.AuthorizationPermission, Actors: []principal.IdentityType{principal.IdentityUser}, Context: authorizer.ContextOrganization, Permissions: []principal.PermissionKey{"organization.user.read"}},
	}}
	user := httpTestPrincipal(
		t, principal.Identity{Type: principal.IdentityUser, ID: 11}, principal.Tenant{OrganizationID: 8},
		[]principal.PermissionKey{"organization.user.read"},
	)
	engine := gin.New()
	engine.Use(NewPolicyHTTPMiddleware(policy, authenticationMiddlewareTestLogger))
	publicHasPrincipal := true
	protectedHasPrincipal := false
	engine.GET("/public", func(ctx *gin.Context) {
		_, publicHasPrincipal = Principal(ctx.Request.Context())
		ctx.Status(http.StatusNoContent)
	})
	engine.GET("/protected", func(ctx *gin.Context) {
		_, protectedHasPrincipal = Principal(ctx.Request.Context())
		ctx.Status(http.StatusNoContent)
	})
	engine.GET("/disabled", func(ctx *gin.Context) { t.Fatal("disabled route reached controller") })
	engine.GET("/unknown", func(ctx *gin.Context) { t.Fatal("unknown route reached controller") })

	request := httptest.NewRequest(http.MethodGet, "/public", nil)
	requestContext, err := ContextWithPrincipal(request.Context(), user)
	if err != nil {
		t.Fatal(err)
	}
	request = request.WithContext(requestContext)
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent || publicHasPrincipal {
		t.Fatalf("public = status %d principal %v", response.Code, publicHasPrincipal)
	}

	request = httptest.NewRequest(http.MethodGet, "/protected", nil)
	requestContext, err = ContextWithPrincipal(request.Context(), user)
	if err != nil {
		t.Fatal(err)
	}
	request = request.WithContext(requestContext)
	response = httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent || !protectedHasPrincipal {
		t.Fatalf("protected = status %d principal %v", response.Code, protectedHasPrincipal)
	}

	for path, want := range map[string]int{"/protected": http.StatusUnauthorized, "/disabled": http.StatusServiceUnavailable, "/unknown": http.StatusForbidden} {
		response = httptest.NewRecorder()
		engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != want {
			t.Fatalf("%s status = %d, want %d", path, response.Code, want)
		}
	}

	response = httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(response)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	NewPolicyHTTPMiddleware(nil, authenticationMiddlewareTestLogger)(ctx)
	if response.Code != http.StatusForbidden || !ctx.IsAborted() {
		t.Fatalf("nil policy = status %d aborted %v", response.Code, ctx.IsAborted())
	}
}

func TestHTTPAuthenticationMapsResolverFailureToUnauthorized(t *testing.T) {
	source := &httpTestProjectSource{err: errors.New("backend unavailable")}
	projectResolver := resolver.NewProjectPrincipalResolver(source)
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set(types.PROJECT_SCOPE_KEY, "rpd-prj-project")
	response := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(response)
	ctx.Request = request
	NewProjectHTTPMiddleware(projectResolver, authenticationMiddlewareTestLogger)(ctx)
	if response.Code != http.StatusUnauthorized || !ctx.IsAborted() {
		t.Fatalf("status = %d aborted %v", response.Code, ctx.IsAborted())
	}
}

func TestHTTPFamilyFailureContracts(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, family := range httpTestFamilies(t, false) {
		family := family
		t.Run(family.name, func(t *testing.T) {
			t.Run("absent", func(t *testing.T) {
				before := family.calls()
				controllerCalls := 0
				engine := gin.New()
				engine.Use(family.handler)
				engine.GET("/", func(ctx *gin.Context) {
					controllerCalls++
					ctx.Status(http.StatusNoContent)
				})
				response := httptest.NewRecorder()
				engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
				if response.Code != http.StatusNoContent || controllerCalls != 1 || (before >= 0 && family.calls() != before) {
					t.Fatalf("absent = status %d controller calls %d resolver calls %d to %d", response.Code, controllerCalls, before, family.calls())
				}
			})

			for name, addCredential := range map[string]func(*http.Request){"malformed": family.malformed} {
				name, addCredential := name, addCredential
				t.Run(name, func(t *testing.T) {
					before := family.calls()
					response := httptest.NewRecorder()
					ctx, _ := gin.CreateTestContext(response)
					ctx.Request = httptest.NewRequest(http.MethodGet, "/", nil)
					addCredential(ctx.Request)
					family.handler(ctx)
					if response.Code != http.StatusOK || ctx.IsAborted() || (before >= 0 && family.calls() != before) {
						t.Fatalf("%s = status %d aborted %v calls %d to %d", name, response.Code, ctx.IsAborted(), before, family.calls())
					}
				})
			}

			for name, requestContext := range map[string]context.Context{
				"canceled": func() context.Context {
					ctx, cancel := context.WithCancel(context.Background())
					cancel()
					return ctx
				}(),
				"deadline": func() context.Context {
					ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
					defer cancel()
					return ctx
				}(),
			} {
				name, requestContext := name, requestContext
				t.Run(name, func(t *testing.T) {
					before := family.calls()
					response := httptest.NewRecorder()
					ctx, _ := gin.CreateTestContext(response)
					ctx.Request = httptest.NewRequest(http.MethodGet, "/", nil).WithContext(requestContext)
					family.handler(ctx)
					if !ctx.IsAborted() || response.Body.Len() != 0 || (before >= 0 && family.calls() != before) {
						t.Fatalf("%s = aborted %v body %q calls %d to %d", name, ctx.IsAborted(), response.Body.String(), before, family.calls())
					}
				})
			}
		})
	}

	for _, family := range httpTestFamilies(t, true) {
		family := family
		t.Run(family.name+" rejected", func(t *testing.T) {
			response := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(response)
			ctx.Request = httptest.NewRequest(http.MethodGet, "/", nil)
			family.valid(ctx.Request)
			family.handler(ctx)
			if response.Code != http.StatusUnauthorized || !ctx.IsAborted() {
				t.Fatalf("rejected = status %d aborted %v", response.Code, ctx.IsAborted())
			}
		})
	}
}

func TestHTTPCancellationPrecedesCredentialInspection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	user := httpTestPrincipal(t, principal.Identity{Type: principal.IdentityUser, ID: 11}, principal.Tenant{OrganizationID: 8}, nil)
	for _, contextName := range []string{"canceled", "deadline"} {
		contextName := contextName
		for _, shape := range []string{"valid", "malformed", "duplicate", "conflicting", "absent"} {
			shape := shape
			t.Run(contextName+" "+shape, func(t *testing.T) {
				source := &httpTestProjectSource{}
				projectResolver := resolver.NewProjectPrincipalResolver(source)
				request := httptest.NewRequest(http.MethodGet, "/", nil)
				switch shape {
				case "valid":
					request.Header.Set(types.PROJECT_SCOPE_KEY, "rpd-prj-project")
				case "malformed":
					request.Header.Set(types.PROJECT_SCOPE_KEY, " ")
				case "duplicate":
					request.Header[http.CanonicalHeaderKey(types.PROJECT_SCOPE_KEY)] = []string{"one", "two"}
				case "conflicting":
					request.Header.Set(types.PROJECT_SCOPE_KEY, "rpd-prj-project")
					attachedContext, err := ContextWithPrincipal(request.Context(), user)
					if err != nil {
						t.Fatal(err)
					}
					request = request.WithContext(attachedContext)
				}
				if contextName == "canceled" {
					requestContext, cancel := context.WithCancel(request.Context())
					cancel()
					request = request.WithContext(requestContext)
				} else {
					requestContext, cancel := context.WithDeadline(request.Context(), time.Now().Add(-time.Second))
					defer cancel()
					request = request.WithContext(requestContext)
				}
				response := httptest.NewRecorder()
				ctx, _ := gin.CreateTestContext(response)
				ctx.Request = request
				NewProjectHTTPMiddleware(projectResolver, authenticationMiddlewareTestLogger)(ctx)
				if !ctx.IsAborted() || response.Body.Len() != 0 || source.calls != 0 {
					t.Fatalf("aborted %v body %q calls %d", ctx.IsAborted(), response.Body.String(), source.calls)
				}
			})
		}
	}
}

func TestUserHTTPIgnoresBlankProjectSelectionAndAllowsFallback(t *testing.T) {
	gin.SetMode(gin.TestMode)
	userSource := &httpTestUserSource{}
	userResolver := resolver.NewUserPrincipalResolver(userSource)

	// Case: a blank optional Project selector is ignored.
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set(types.AUTHORIZATION_KEY, "session-token")
	request.Header.Set(types.AUTH_KEY, "11")
	request.Header.Set(types.PROJECT_KEY, " ")
	response := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(response)
	ctx.Request = request
	NewUserHTTPMiddleware(userResolver, authenticationMiddlewareTestLogger)(ctx)
	value, exists := Principal(ctx.Request.Context())
	if response.Code != http.StatusOK || ctx.IsAborted() || !exists || value.Tenant().ProjectID != 0 || userSource.calls != 1 {
		t.Fatalf("blank project = status %d aborted %v calls %d", response.Code, ctx.IsAborted(), userSource.calls)
	}

	// Case: a blank higher-precedence header allows the query selector fallback.
	request = httptest.NewRequest(http.MethodGet, "/?x-project-id=9", nil)
	request.Header.Set(types.AUTHORIZATION_KEY, "session-token")
	request.Header.Set(types.AUTH_KEY, "11")
	request.Header.Set(types.PROJECT_KEY, " ")
	response = httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(response)
	ctx.Request = request
	NewUserHTTPMiddleware(userResolver, authenticationMiddlewareTestLogger)(ctx)
	value, exists = Principal(ctx.Request.Context())
	if response.Code != http.StatusOK || ctx.IsAborted() || !exists || value.Tenant().ProjectID != 9 || userSource.projectID != 9 {
		t.Fatalf("fallback = status %d aborted %v principal %v tenant %+v", response.Code, ctx.IsAborted(), exists, value.Tenant())
	}

	// Case: repeated optional Project selectors use the first transport value.
	request = httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set(types.AUTHORIZATION_KEY, "session-token")
	request.Header.Set(types.AUTH_KEY, "11")
	request.Header[http.CanonicalHeaderKey(types.PROJECT_KEY)] = []string{"9", "10"}
	response = httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(response)
	ctx.Request = request
	NewUserHTTPMiddleware(userResolver, authenticationMiddlewareTestLogger)(ctx)
	value, exists = Principal(ctx.Request.Context())
	if response.Code != http.StatusOK || ctx.IsAborted() || !exists || value.Tenant().ProjectID != 9 || userSource.projectID != 9 || userSource.calls != 3 {
		t.Fatalf("repeated project = status %d aborted %v calls %d tenant %+v", response.Code, ctx.IsAborted(), userSource.calls, value.Tenant())
	}
}

func TestUserHTTPUsesOnlyTheOrganizationHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	userSource := &httpTestUserSource{}
	userResolver := resolver.NewUserPrincipalResolver(userSource)

	request := httptest.NewRequest(http.MethodGet, "/?x-organization-id=99", nil)
	request.Header.Set(types.AUTHORIZATION_KEY, "session-token")
	request.Header.Set(types.AUTH_KEY, "11")
	response := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(response)
	ctx.Request = request
	ctx.Params = gin.Params{{Key: types.ORGANIZATION_KEY, Value: "77"}}
	NewUserHTTPMiddleware(userResolver, authenticationMiddlewareTestLogger)(ctx)
	if response.Code != http.StatusOK || ctx.IsAborted() || userSource.organizationID != 0 {
		t.Fatalf("query/path selection = status %d aborted %v organization %d", response.Code, ctx.IsAborted(), userSource.organizationID)
	}

	request = httptest.NewRequest(http.MethodGet, "/?x-organization-id=99", nil)
	request.Header.Set(types.AUTHORIZATION_KEY, "session-token")
	request.Header.Set(types.AUTH_KEY, "11")
	request.Header.Set(types.ORGANIZATION_KEY, "8")
	response = httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(response)
	ctx.Request = request
	ctx.Params = gin.Params{{Key: types.ORGANIZATION_KEY, Value: "77"}}
	NewUserHTTPMiddleware(userResolver, authenticationMiddlewareTestLogger)(ctx)
	if response.Code != http.StatusOK || ctx.IsAborted() || userSource.organizationID != 8 {
		t.Fatalf("header selection = status %d aborted %v organization %d", response.Code, ctx.IsAborted(), userSource.organizationID)
	}

	for _, test := range []struct {
		name           string
		values         []string
		wantAuthorized bool
		wantID         uint64
	}{
		// Case: a blank optional selector is ignored.
		{name: "blank", values: []string{" "}, wantAuthorized: true},
		// Case: the first supplied selector is used.
		{name: "multiple", values: []string{"8", "9"}, wantAuthorized: true, wantID: 8},
		// Case: a malformed selected value is rejected.
		{name: "malformed", values: []string{"not-an-id"}},
		// Case: an out-of-range selected value is rejected.
		{name: "out of range", values: []string{"9223372036854775808"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			request.Header.Set(types.AUTHORIZATION_KEY, "session-token")
			request.Header.Set(types.AUTH_KEY, "11")
			request.Header[http.CanonicalHeaderKey(types.ORGANIZATION_KEY)] = test.values
			response := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(response)
			ctx.Request = request
			NewUserHTTPMiddleware(userResolver, authenticationMiddlewareTestLogger)(ctx)
			if test.wantAuthorized {
				if response.Code != http.StatusOK || ctx.IsAborted() || userSource.organizationID != test.wantID {
					t.Fatalf("status = %d aborted %v organization = %d", response.Code, ctx.IsAborted(), userSource.organizationID)
				}
			} else if response.Code != http.StatusUnauthorized || !ctx.IsAborted() {
				t.Fatalf("status = %d aborted %v", response.Code, ctx.IsAborted())
			}
		})
	}
	if userSource.calls != 4 {
		t.Fatalf("resolver calls = %d", userSource.calls)
	}
}

func TestUserHTTPSkipsOrganizationSelectionWithoutUserCredential(t *testing.T) {
	gin.SetMode(gin.TestMode)
	families := httpTestFamilies(t, false)
	user := families[len(families)-1]
	type credentialCase struct {
		name     string
		handlers []gin.HandlerFunc
		prepare  func(*http.Request)
	}
	tests := []credentialCase{
		{name: "selection only", handlers: []gin.HandlerFunc{user.handler}, prepare: func(*http.Request) {}},
	}
	for _, family := range families[:len(families)-1] {
		family := family
		tests = append(tests,
			credentialCase{name: family.name + " before user", handlers: []gin.HandlerFunc{family.handler, user.handler}, prepare: family.valid},
			credentialCase{name: "user before " + family.name, handlers: []gin.HandlerFunc{user.handler, family.handler}, prepare: family.valid},
		)
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			controllerCalls := 0
			engine := gin.New()
			engine.Use(test.handlers...)
			engine.GET("/conflict", func(ctx *gin.Context) {
				controllerCalls++
				ctx.Status(http.StatusNoContent)
			})
			request := httptest.NewRequest(http.MethodGet, "/conflict", nil)
			request.Header.Set(types.ORGANIZATION_KEY, "8")
			test.prepare(request)
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, request)
			if response.Code != http.StatusNoContent || controllerCalls != 1 {
				t.Fatalf("status = %d, controller calls = %d", response.Code, controllerCalls)
			}
		})
	}
}

func TestUserHTTPPreservesDirectProjectPrincipalWithSDKIdentifierHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	projectSource := &httpTestProjectSource{}
	userSource := &httpTestUserSource{}
	controllerCalls := 0
	engine := gin.New()
	engine.Use(
		NewProjectHTTPMiddleware(resolver.NewProjectPrincipalResolver(projectSource), authenticationMiddlewareTestLogger),
		NewUserHTTPMiddleware(resolver.NewUserPrincipalResolver(userSource), authenticationMiddlewareTestLogger),
	)
	engine.GET("/sdk", func(ctx *gin.Context) {
		controllerCalls++
		value, exists := Principal(ctx.Request.Context())
		_, delegated := value.Actor()
		if !exists || delegated || value.Subject().Type != principal.IdentityProjectCredential ||
			value.Proof().Method != principal.AuthenticationProjectCredential {
			t.Fatalf("project principal = %+v, exists %v, delegated %v", value.Subject(), exists, delegated)
		}
		ctx.Status(http.StatusNoContent)
	})

	request := httptest.NewRequest(http.MethodGet, "/sdk", nil)
	request.Header.Set(types.PROJECT_SCOPE_KEY, "rpd-prj-project")
	request.Header.Set(types.AUTH_KEY, "public-user")
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent || controllerCalls != 1 || projectSource.calls != 1 || userSource.calls != 0 {
		t.Fatalf("status %d controller %d project resolver %d user resolver %d", response.Code, controllerCalls, projectSource.calls, userSource.calls)
	}
}

func TestUserHTTPSkipsIncompleteCredentialsAndPreservesExistingPrincipal(t *testing.T) {
	gin.SetMode(gin.TestMode)
	direct := httpTestPrincipal(
		t,
		principal.Identity{Type: principal.IdentityProjectCredential, ID: 31},
		principal.Tenant{OrganizationID: 8, ProjectID: 9},
		nil,
	)
	delegated, err := principal.NewDelegatedPrincipal(
		principal.Identity{Type: principal.IdentityProjectCredential, ID: 31},
		principal.ServiceActor{ID: 1, Issuer: "internal"},
		principal.Tenant{OrganizationID: 8, ProjectID: 9},
		principal.Proof{
			Method: principal.AuthenticationServiceAssertion, Audience: principal.AudienceRapidaInternal,
			Reference: principal.ProofReference{Type: principal.ProofReferenceSigningKey, Value: "test-key"},
		},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name        string
		caseComment string
		attached    *principal.Principal
		prepare     func(*gin.Context)
	}{
		{name: "delegated project subject", caseComment: "An existing delegated Principal bypasses User authentication.", attached: &delegated, prepare: func(ctx *gin.Context) { ctx.Request.Header.Set(types.AUTH_KEY, "public-user") }},
		{name: "partial user without project", caseComment: "An identifier without authorization is incomplete and passes to policy.", prepare: func(ctx *gin.Context) { ctx.Request.Header.Set(types.AUTH_KEY, "public-user") }},
		{name: "blank identifier", caseComment: "A blank identifier is incomplete and passes to policy.", attached: &direct, prepare: func(ctx *gin.Context) { ctx.Request.Header.Set(types.AUTH_KEY, " ") }},
		{name: "duplicate identifier", caseComment: "Duplicate identifiers are incomplete and cannot replace an existing Principal.", attached: &direct, prepare: func(ctx *gin.Context) {
			ctx.Request.Header[http.CanonicalHeaderKey(types.AUTH_KEY)] = []string{"one", "two"}
		}},
		{name: "query identifier", caseComment: "A query identifier without authorization is incomplete.", attached: &direct, prepare: func(ctx *gin.Context) { ctx.Request.URL.RawQuery = types.AUTH_KEY + "=public-user" }},
		{name: "path identifier", caseComment: "A path identifier without authorization is incomplete.", attached: &direct, prepare: func(ctx *gin.Context) { ctx.Params = gin.Params{{Key: types.AUTH_KEY, Value: "public-user"}} }},
		{name: "blank authorization", caseComment: "Blank authorization is incomplete and cannot replace an existing Principal.", attached: &direct, prepare: func(ctx *gin.Context) {
			ctx.Request.Header.Set(types.AUTH_KEY, "public-user")
			ctx.Request.Header.Set(types.AUTHORIZATION_KEY, " ")
		}},
		{name: "duplicate authorization", caseComment: "Duplicate authorization values are incomplete and cannot replace an existing Principal.", attached: &direct, prepare: func(ctx *gin.Context) {
			ctx.Request.Header.Set(types.AUTH_KEY, "11")
			ctx.Request.Header[http.CanonicalHeaderKey(types.AUTHORIZATION_KEY)] = []string{"one", "two"}
		}},
		{name: "complete user credential", caseComment: "A complete later credential cannot replace the first Principal.", attached: &direct, prepare: func(ctx *gin.Context) {
			ctx.Request.Header.Set(types.AUTH_KEY, "11")
			ctx.Request.Header.Set(types.AUTHORIZATION_KEY, "session")
		}},
		{name: "organization selector", caseComment: "A tenant selector without a complete User credential cannot replace a Principal.", attached: &direct, prepare: func(ctx *gin.Context) {
			ctx.Request.Header.Set(types.AUTH_KEY, "public-user")
			ctx.Request.Header.Set(types.ORGANIZATION_KEY, "8")
		}},
		{name: "project selector", caseComment: "A Project selector without a complete User credential cannot replace a Principal.", attached: &direct, prepare: func(ctx *gin.Context) {
			ctx.Request.Header.Set(types.AUTH_KEY, "public-user")
			ctx.Request.Header.Set(types.PROJECT_KEY, "9")
		}},
	}

	userSource := &httpTestUserSource{}
	middleware := NewUserHTTPMiddleware(resolver.NewUserPrincipalResolver(userSource), authenticationMiddlewareTestLogger)
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Log(test.caseComment)
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			if test.attached != nil {
				requestContext, err := ContextWithPrincipal(request.Context(), *test.attached)
				if err != nil {
					t.Fatal(err)
				}
				request = request.WithContext(requestContext)
			}
			response := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(response)
			ctx.Request = request
			test.prepare(ctx)
			middleware(ctx)
			if response.Code != http.StatusOK || ctx.IsAborted() {
				t.Fatalf("status %d aborted %v", response.Code, ctx.IsAborted())
			}
		})
	}
	if userSource.calls != 0 {
		t.Fatalf("user resolver calls = %d", userSource.calls)
	}
}

func TestHTTPComposedFamilyMiddlewareUsesFirstCompleteCredential(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const familyCount = 4
	for left := 0; left < familyCount; left++ {
		for right := left + 1; right < familyCount; right++ {
			for _, order := range [][2]int{{left, right}, {right, left}} {
				order := order
				families := httpTestFamilies(t, false)
				first, second := families[order[0]], families[order[1]]
				t.Run(first.name+" then "+second.name, func(t *testing.T) {
					controllerCalls := 0
					engine := gin.New()
					engine.Use(first.handler, second.handler)
					engine.GET("/conflict", func(ctx *gin.Context) {
						controllerCalls++
						ctx.Status(http.StatusNoContent)
					})
					request := httptest.NewRequest(http.MethodGet, "/conflict", nil)
					first.valid(request)
					second.valid(request)
					response := httptest.NewRecorder()
					engine.ServeHTTP(response, request)
					if response.Code != http.StatusNoContent || controllerCalls != 1 {
						t.Fatalf("status %d controller calls %d", response.Code, controllerCalls)
					}
					if first.calls() >= 0 && first.calls() != 1 {
						t.Fatalf("first resolver calls = %d", first.calls())
					}
					if second.calls() >= 0 && second.calls() != 0 {
						t.Fatalf("second resolver calls = %d", second.calls())
					}
				})
			}
		}
	}
}

func TestHTTPIncompleteCredentialDefersToRoutePolicy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	policy := httpTestPolicy{http: map[string]authorizer.RoutePolicy{
		"GET /public":   {Authorization: authorizer.AuthorizationPublic},
		"GET /disabled": {Authorization: authorizer.AuthorizationDisabled},
	}}
	for path, expected := range map[string]struct {
		status          int
		controllerCalls int
	}{
		"/public":   {status: http.StatusNoContent, controllerCalls: 1},
		"/disabled": {status: http.StatusServiceUnavailable},
		"/unknown":  {status: http.StatusForbidden},
	} {
		path := path
		expected := expected
		t.Run(path, func(t *testing.T) {
			source := &httpTestProjectSource{}
			projectResolver := resolver.NewProjectPrincipalResolver(source)
			controllerCalls := 0
			engine := gin.New()
			engine.Use(NewProjectHTTPMiddleware(projectResolver, authenticationMiddlewareTestLogger), NewPolicyHTTPMiddleware(policy, authenticationMiddlewareTestLogger))
			engine.GET(path, func(ctx *gin.Context) {
				controllerCalls++
				ctx.Status(http.StatusNoContent)
			})
			request := httptest.NewRequest(http.MethodGet, path, nil)
			request.Header.Set(types.PROJECT_SCOPE_KEY, " ")
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, request)
			if response.Code != expected.status || controllerCalls != expected.controllerCalls || source.calls != 0 {
				t.Fatalf("status %d controller %d resolver %d", response.Code, controllerCalls, source.calls)
			}
		})
	}
}

func TestHTTPFactoriesRejectTypedNilDependencies(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var projectResolver *resolver.ProjectPrincipalResolver
	var organizationResolver *resolver.OrganizationPrincipalResolver
	var serviceResolver *resolver.ServicePrincipalResolver
	var userResolver *resolver.UserPrincipalResolver
	tests := []struct {
		name       string
		handler    gin.HandlerFunc
		complete   func(*http.Request)
		incomplete func(*http.Request)
	}{
		{name: "project nil", handler: NewProjectHTTPMiddleware(nil, authenticationMiddlewareTestLogger), complete: func(request *http.Request) { request.Header.Set(types.PROJECT_SCOPE_KEY, "rpd-prj-project") }, incomplete: func(request *http.Request) { request.Header.Set(types.PROJECT_SCOPE_KEY, " ") }},
		{name: "project typed nil", handler: NewProjectHTTPMiddleware(projectResolver, authenticationMiddlewareTestLogger), complete: func(request *http.Request) { request.Header.Set(types.PROJECT_SCOPE_KEY, "rpd-prj-project") }, incomplete: func(request *http.Request) { request.Header.Set(types.PROJECT_SCOPE_KEY, " ") }},
		{name: "organization nil", handler: NewOrganizationHTTPMiddleware(nil, authenticationMiddlewareTestLogger), complete: func(request *http.Request) { request.Header.Set(types.ORG_SCOPE_KEY, "organization") }, incomplete: func(request *http.Request) { request.Header.Set(types.ORG_SCOPE_KEY, " ") }},
		{name: "organization typed nil", handler: NewOrganizationHTTPMiddleware(organizationResolver, authenticationMiddlewareTestLogger), complete: func(request *http.Request) { request.Header.Set(types.ORG_SCOPE_KEY, "organization") }, incomplete: func(request *http.Request) { request.Header.Set(types.ORG_SCOPE_KEY, " ") }},
		{name: "service nil", handler: NewServiceHTTPMiddleware(nil, authenticationMiddlewareTestLogger), complete: func(request *http.Request) { request.Header.Set(types.SERVICE_SCOPE_KEY, "assertion") }, incomplete: func(request *http.Request) { request.Header.Set(types.SERVICE_SCOPE_KEY, " ") }},
		{name: "service typed nil", handler: NewServiceHTTPMiddleware(serviceResolver, authenticationMiddlewareTestLogger), complete: func(request *http.Request) { request.Header.Set(types.SERVICE_SCOPE_KEY, "assertion") }, incomplete: func(request *http.Request) { request.Header.Set(types.SERVICE_SCOPE_KEY, " ") }},
		{name: "user nil", handler: NewUserHTTPMiddleware(nil, authenticationMiddlewareTestLogger), complete: func(request *http.Request) {
			request.Header.Set(types.AUTHORIZATION_KEY, "session")
			request.Header.Set(types.AUTH_KEY, "11")
		}, incomplete: func(request *http.Request) { request.Header.Set(types.AUTHORIZATION_KEY, "session") }},
		{name: "user typed nil", handler: NewUserHTTPMiddleware(userResolver, authenticationMiddlewareTestLogger), complete: func(request *http.Request) {
			request.Header.Set(types.AUTHORIZATION_KEY, "session")
			request.Header.Set(types.AUTH_KEY, "11")
		}, incomplete: func(request *http.Request) { request.Header.Set(types.AUTHORIZATION_KEY, "session") }},
	}
	existing := httpTestPrincipal(t, principal.Identity{Type: principal.IdentityUser, ID: 11}, principal.Tenant{OrganizationID: 8}, nil)
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for name, prepare := range map[string]func(*http.Request){"incomplete": test.incomplete, "existing principal": test.complete} {
				response := httptest.NewRecorder()
				ctx, _ := gin.CreateTestContext(response)
				request := httptest.NewRequest(http.MethodGet, "/", nil)
				prepare(request)
				if name == "existing principal" {
					requestContext, err := ContextWithPrincipal(request.Context(), existing)
					if err != nil {
						t.Fatal(err)
					}
					request = request.WithContext(requestContext)
				}
				ctx.Request = request
				test.handler(ctx)
				if response.Code != http.StatusOK || ctx.IsAborted() {
					t.Fatalf("%s = status %d aborted %v", name, response.Code, ctx.IsAborted())
				}
			}

			response := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(response)
			ctx.Request = httptest.NewRequest(http.MethodGet, "/", nil)
			test.complete(ctx.Request)
			test.handler(ctx)
			if response.Code != http.StatusUnauthorized || !ctx.IsAborted() {
				t.Fatalf("complete = status %d aborted %v", response.Code, ctx.IsAborted())
			}
		})
	}

	var policy *httpTestPolicy
	response := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(response)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	NewPolicyHTTPMiddleware(policy, authenticationMiddlewareTestLogger)(ctx)
	if response.Code != http.StatusForbidden || !ctx.IsAborted() {
		t.Fatalf("typed nil policy = status %d aborted %v", response.Code, ctx.IsAborted())
	}
}

func TestPolicyHTTPCancellationPrecedesRouteDecision(t *testing.T) {
	gin.SetMode(gin.TestMode)
	policy := httpTestPolicy{http: map[string]authorizer.RoutePolicy{"GET /public": {Authorization: authorizer.AuthorizationPublic}}}
	for _, requestContext := range []context.Context{
		func() context.Context { ctx, cancel := context.WithCancel(context.Background()); cancel(); return ctx }(),
		func() context.Context {
			ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
			defer cancel()
			return ctx
		}(),
	} {
		response := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(response)
		ctx.Request = httptest.NewRequest(http.MethodGet, "/public", nil).WithContext(requestContext)
		NewPolicyHTTPMiddleware(policy, authenticationMiddlewareTestLogger)(ctx)
		if !ctx.IsAborted() || response.Body.Len() != 0 {
			t.Fatalf("aborted %v body %q", ctx.IsAborted(), response.Body.String())
		}
	}
}
