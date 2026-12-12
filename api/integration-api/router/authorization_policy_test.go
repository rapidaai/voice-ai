// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package integration_routers

import (
	"context"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	integration_config "github.com/rapidaai/api/integration-api/config"
	"github.com/rapidaai/config"
	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/authentication/authorizer"
	"github.com/rapidaai/pkg/authentication/policy"
	"github.com/rapidaai/pkg/authentication/resolver"
	"github.com/rapidaai/pkg/clients"
	"github.com/rapidaai/pkg/commons"
	"github.com/rapidaai/pkg/types"
)

func TestIntegrationAuthorizationPolicyExactlyMatchesRegisteredRoutes(t *testing.T) {
	server := grpc.NewServer()
	engine := gin.New()
	configuration := &integration_config.IntegrationConfig{}
	logger, err := commons.NewApplicationLogger(commons.Level("error"), commons.Name("integration-policy-test"))
	if err != nil {
		t.Fatal(err)
	}
	HealthCheckRoutes(configuration, engine, logger, nil)
	ProviderApiRoute(configuration, server, logger, nil)
	AuditLoggingApiRoute(configuration, server, logger, nil)

	authorizationPolicy, err := policy.NewIntegrationAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}
	registeredGRPC := map[string]struct{}{}
	for service, information := range server.GetServiceInfo() {
		for _, method := range information.Methods {
			registeredGRPC["/"+service+"/"+method.Name] = struct{}{}
		}
	}
	if len(authorizationPolicy.GRPCRoutes()) != len(registeredGRPC) {
		t.Errorf("gRPC policy routes = %d, registered routes = %d", len(authorizationPolicy.GRPCRoutes()), len(registeredGRPC))
	}
	for _, route := range authorizationPolicy.GRPCRoutes() {
		if _, exists := registeredGRPC[route]; !exists {
			t.Errorf("gRPC policy route %q is not registered", route)
		}
		delete(registeredGRPC, route)
	}
	for route := range registeredGRPC {
		t.Errorf("registered gRPC route %q has no policy", route)
	}

	registeredHTTP := map[string]struct{}{}
	for _, route := range engine.Routes() {
		registeredHTTP[route.Method+" "+route.Path] = struct{}{}
	}
	if len(authorizationPolicy.HTTPRoutes()) != len(registeredHTTP) {
		t.Errorf("HTTP policy routes = %d, registered routes = %d", len(authorizationPolicy.HTTPRoutes()), len(registeredHTTP))
	}
	for _, route := range authorizationPolicy.HTTPRoutes() {
		if _, exists := registeredHTTP[route]; !exists {
			t.Errorf("HTTP policy route %q is not registered", route)
		}
		delete(registeredHTTP, route)
	}
	for route := range registeredHTTP {
		t.Errorf("registered HTTP route %q has no policy", route)
	}
}

func TestIntegrationAuthorizationPolicyRules(t *testing.T) {
	servicePolicy, err := policy.NewIntegrationAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}
	projectToken := &authorizer.ProjectTokenPolicy{Audience: authorizer.ProjectTokenAudienceRuntime, Binding: authorizer.ProjectTokenBindingProject}
	internalCaller := []authorizer.CallerServicePolicy{{Issuer: "internal", ActorID: 1}}
	auditRule := authorizer.RoutePolicy{
		Authorization:  authorizer.AuthorizationPermission,
		Actors:         []authentication.IdentityType{authentication.IdentityUser, authentication.IdentityProjectCredential},
		CallerServices: internalCaller,
		Context:        authorizer.ContextProject,
		ProjectToken:   projectToken,
		Permissions:    []authentication.PermissionKey{"project.audit.read"},
	}
	runtimeRule := auditRule.Snapshot()
	runtimeRule.Permissions = []authentication.PermissionKey{"project.runtime.invoke"}
	tests := []struct {
		name        string
		caseComment string
		transport   string
		routes      []string
		want        authorizer.RoutePolicy
	}{
		{
			name:        "disabled operations",
			caseComment: "Case: unsupported audit creation and credential verification remain unavailable.",
			transport:   "grpc",
			routes: []string{
				"/integration_api.AuditLoggingService/CreateMetadata",
				"/integration_api.UnifiedProviderService/VerifyCredential",
			},
			want: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationDisabled},
		},
		{
			name:        "audit read",
			caseComment: "Case: trusted internal delegation and project.audit.read are both required for audit reads.",
			transport:   "grpc",
			routes: []string{
				"/integration_api.AuditLoggingService/GetAllAuditLog",
				"/integration_api.AuditLoggingService/GetAuditLog",
			},
			want: auditRule,
		},
		{
			name:        "provider execution",
			caseComment: "Case: trusted internal delegation and project.runtime.invoke are both required for live provider execution.",
			transport:   "grpc",
			routes: []string{
				"/integration_api.UnifiedProviderService/Chat",
				"/integration_api.UnifiedProviderService/Embedding",
				"/integration_api.UnifiedProviderService/Reranking",
				"/integration_api.UnifiedProviderService/StreamChat",
			},
			want: runtimeRule,
		},
		{
			name:        "health checks",
			caseComment: "Case: health and readiness probes are intentionally public.",
			transport:   "http",
			routes:      []string{"GET /healthz/", "GET /readiness/"},
			want:        authorizer.RoutePolicy{Authorization: authorizer.AuthorizationPublic},
		},
	}

	coveredGRPC := make(map[string]struct{})
	coveredHTTP := make(map[string]struct{})
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Log(test.caseComment)
			for _, route := range test.routes {
				t.Run(route, func(t *testing.T) {
					got, exists := servicePolicy.GRPCPolicy(route)
					if test.transport == "http" {
						got, exists = servicePolicy.HTTPPolicy(route)
						coveredHTTP[route] = struct{}{}
					} else {
						coveredGRPC[route] = struct{}{}
					}
					if !exists || !reflect.DeepEqual(got, test.want) {
						t.Fatalf("policy = %#v, exists = %v, want %#v", got, exists, test.want)
					}
				})
			}
		})
	}
	if len(coveredGRPC) != len(servicePolicy.GRPCRoutes()) || len(coveredHTTP) != len(servicePolicy.HTTPRoutes()) {
		t.Fatalf("covered gRPC/HTTP routes = %d/%d, policy routes = %d/%d", len(coveredGRPC), len(coveredHTTP), len(servicePolicy.GRPCRoutes()), len(servicePolicy.HTTPRoutes()))
	}

	tenant := authentication.Tenant{OrganizationID: 8, ProjectID: 9}
	allowedPermissions := []authentication.PermissionKey{"project.audit.read", "project.runtime.invoke"}
	delegatedUser, err := authentication.NewDelegatedPrincipal(
		authentication.Identity{Type: authentication.IdentityUser, ID: 7},
		authentication.ServiceActor{ID: 1, Issuer: "internal"}, tenant,
		authentication.Proof{Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal, Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "internal-key"}},
		allowedPermissions,
	)
	if err != nil {
		t.Fatal(err)
	}
	delegatedProject, err := authentication.NewDelegatedPrincipal(
		authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 9},
		authentication.ServiceActor{ID: 1, Issuer: "internal"}, tenant,
		authentication.Proof{Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal, Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "internal-key"}},
		allowedPermissions,
	)
	if err != nil {
		t.Fatal(err)
	}
	directUser, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityUser, ID: 7}, tenant,
		authentication.Proof{Method: authentication.AuthenticationUserSession, Reference: authentication.ProofReference{Type: authentication.ProofReferenceUserSession, Value: "session-7"}},
		allowedPermissions,
	)
	if err != nil {
		t.Fatal(err)
	}
	wrongCaller, err := authentication.NewDelegatedPrincipal(
		authentication.Identity{Type: authentication.IdentityUser, ID: 7},
		authentication.ServiceActor{ID: 2, Issuer: "other"}, tenant,
		authentication.Proof{Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal, Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "other-key"}},
		allowedPermissions,
	)
	if err != nil {
		t.Fatal(err)
	}
	missingPermissions, err := authentication.NewDelegatedPrincipal(
		authentication.Identity{Type: authentication.IdentityUser, ID: 7},
		authentication.ServiceActor{ID: 1, Issuer: "internal"}, tenant,
		authentication.Proof{Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal, Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "internal-key"}}, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	routeAuthorizer := authorizer.RouteAuthorizer{}
	for _, test := range tests {
		for _, route := range test.routes {
			routePolicy, _ := servicePolicy.GRPCPolicy(route)
			if test.transport == "http" {
				routePolicy, _ = servicePolicy.HTTPPolicy(route)
			}
			switch routePolicy.Authorization {
			case authorizer.AuthorizationPublic:
				if err := routeAuthorizer.Authorize(nil, routePolicy); err != nil {
					t.Errorf("%s denied public access: %v", route, err)
				}
			case authorizer.AuthorizationDisabled:
				if err := routeAuthorizer.Authorize(&delegatedUser, routePolicy); err == nil {
					t.Errorf("%s allowed disabled access", route)
				}
			default:
				for _, candidate := range []struct {
					name      string
					principal authentication.Principal
				}{
					{name: "delegated user", principal: delegatedUser},
					{name: "delegated project", principal: delegatedProject},
				} {
					if err := routeAuthorizer.Authorize(&candidate.principal, routePolicy); err != nil {
						t.Errorf("%s denied %s: %v", route, candidate.name, err)
					}
				}
				for _, candidate := range []struct {
					name      string
					principal authentication.Principal
				}{
					{name: "direct user", principal: directUser},
					{name: "wrong caller", principal: wrongCaller},
					{name: "missing permissions", principal: missingPermissions},
				} {
					if err := routeAuthorizer.Authorize(&candidate.principal, routePolicy); err == nil {
						t.Errorf("%s allowed %s", route, candidate.name)
					}
				}
			}
		}
	}
}

func TestIntegrationRuntimePolicyAcceptsSignedRuntimePrincipals(t *testing.T) {
	servicePolicy, err := policy.NewIntegrationAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}
	tenant := authentication.Tenant{OrganizationID: 8, ProjectID: 9}
	permissions := []authentication.PermissionKey{"project.runtime.invoke"}
	tests := []struct {
		name        string
		caseComment string
		principal   authentication.Principal
	}{
		{
			name:        "debugger user",
			caseComment: "Case: a debugger User keeps its exact tenant and runtime authority through the signed internal assertion.",
			principal:   integrationRuntimePrincipal(t, authentication.IdentityUser, tenant, permissions),
		},
		{
			name:        "management project",
			caseComment: "Case: a management Project credential keeps its exact tenant and runtime authority through the signed internal assertion.",
			principal:   integrationRuntimePrincipal(t, authentication.IdentityProjectCredential, tenant, permissions),
		},
	}
	appConfig := &config.AppConfig{Secret: "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8="}
	client := clients.NewInternalClient(appConfig, "integration-api", nil, nil)
	principalResolver := resolver.NewServicePrincipalResolver("integration-api", appConfig.ServiceAuthenticationKey())
	routeAuthorizer := authorizer.RouteAuthorizer{}
	routes := []string{
		"/integration_api.UnifiedProviderService/Chat",
		"/integration_api.UnifiedProviderService/Embedding",
		"/integration_api.UnifiedProviderService/Reranking",
		"/integration_api.UnifiedProviderService/StreamChat",
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Log(test.caseComment)
			authContext, err := client.WithAuth(context.Background(), test.principal)
			if err != nil {
				t.Fatal(err)
			}
			outgoingMetadata, ok := metadata.FromOutgoingContext(authContext)
			assertions := outgoingMetadata.Get(types.SERVICE_SCOPE_KEY)
			if !ok || len(assertions) != 1 {
				t.Fatalf("service assertion metadata = %v", outgoingMetadata)
			}
			delegated, err := principalResolver.Resolve(
				context.Background(), resolver.ServiceAssertionCredential{Assertion: assertions[0]},
			)
			if err != nil {
				t.Fatal(err)
			}
			if delegated.Subject() != test.principal.Subject() || delegated.Tenant() != tenant ||
				!reflect.DeepEqual(delegated.Authorities(), permissions) {
				t.Fatalf("delegated Principal = subject %+v tenant %+v authorities %v",
					delegated.Subject(), delegated.Tenant(), delegated.Authorities())
			}
			if actor, delegatedByService := delegated.Actor(); !delegatedByService ||
				actor != (authentication.ServiceActor{ID: 1, Issuer: "internal"}) {
				t.Fatalf("delegated actor = %+v, %v", actor, delegatedByService)
			}
			for _, route := range routes {
				routePolicy, exists := servicePolicy.GRPCPolicy(route)
				if !exists {
					t.Fatalf("runtime policy %q is missing", route)
				}
				if err := routeAuthorizer.Authorize(&delegated, routePolicy); err != nil {
					t.Errorf("%s denied signed runtime Principal: %v", route, err)
				}
			}
		})
	}
}

func integrationRuntimePrincipal(t *testing.T, identityType authentication.IdentityType, tenant authentication.Tenant,
	permissions []authentication.PermissionKey,
) authentication.Principal {
	t.Helper()
	identity := authentication.Identity{Type: identityType, ID: 7}
	proof := authentication.Proof{
		Method: authentication.AuthenticationUserSession,
		Reference: authentication.ProofReference{
			Type:  authentication.ProofReferenceUserSession,
			Value: "session-7",
		},
	}
	if identityType == authentication.IdentityProjectCredential {
		identity.ID = tenant.ProjectID
		proof = authentication.Proof{
			Method:   authentication.AuthenticationProjectCredential,
			Audience: authentication.AudienceManagement,
			Reference: authentication.ProofReference{
				Type:  authentication.ProofReferenceCredential,
				Value: "9",
			},
		}
	}
	principal, err := authentication.NewDirectPrincipal(identity, tenant, proof, permissions)
	if err != nil {
		t.Fatal(err)
	}
	return principal
}
