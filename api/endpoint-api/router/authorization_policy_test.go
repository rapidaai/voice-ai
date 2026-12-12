// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package endpoint_router

import (
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"

	endpoint_config "github.com/rapidaai/api/endpoint-api/config"
	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/authentication/authorizer"
	"github.com/rapidaai/pkg/authentication/policy"
	"github.com/rapidaai/pkg/commons"
)

func TestEndpointAuthorizationPolicyExactlyMatchesRegisteredRoutes(t *testing.T) {
	server := grpc.NewServer()
	engine := gin.New()
	configuration := &endpoint_config.EndpointConfig{}
	logger, err := commons.NewApplicationLogger(commons.Level("error"), commons.Name("endpoint-policy-test"))
	if err != nil {
		t.Fatal(err)
	}
	HealthCheckRoutes(configuration, engine, logger, nil)
	EndpointReaderApiRoute(configuration, server, logger, nil, nil)
	InvokeApiRoute(configuration, server, logger, nil, nil)

	authorizationPolicy, err := policy.NewEndpointAuthorizationPolicy()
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

func TestEndpointAuthorizationPolicyRules(t *testing.T) {
	servicePolicy, err := policy.NewEndpointAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name        string
		caseComment string
		transport   string
		routes      []string
		want        authorizer.RoutePolicy
	}{
		{
			name:        "runtime invocation",
			caseComment: "Case: invocation accepts User or runtime-capable Project credentials carrying both runtime permissions.",
			transport:   "grpc",
			routes:      []string{"/endpoint_api.Deployment/Invoke"},
			want: authorizer.RoutePolicy{
				Authorization: authorizer.AuthorizationPermission,
				Actors:        []authentication.IdentityType{authentication.IdentityUser, authentication.IdentityProjectCredential},
				Context:       authorizer.ContextProject,
				ProjectToken:  endpointProjectToken(authorizer.ProjectTokenAudienceRuntime),
				Permissions: []authentication.PermissionKey{
					"project.provider_credentials.use", "project.runtime.invoke",
				},
			},
		},
		{
			name:        "disabled deployment methods",
			caseComment: "Case: unimplemented deployment operations remain unavailable to every principal.",
			transport:   "grpc",
			routes: []string{
				"/endpoint_api.Deployment/Probe",
				"/endpoint_api.Deployment/Update",
				"/endpoint_api.EndpointService/ForkEndpoint",
			},
			want: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationDisabled},
		},
		{
			name:        "resource creation",
			caseComment: "Case: endpoint creation requires project.resources.create through a supported User or Project branch.",
			transport:   "grpc",
			routes:      []string{"/endpoint_api.EndpointService/CreateEndpoint"},
			want:        endpointProjectRule("project.resources.create"),
		},
		{
			name:        "resource update",
			caseComment: "Case: endpoint model and configuration mutations require project.resources.update.",
			transport:   "grpc",
			routes: []string{
				"/endpoint_api.EndpointService/CreateEndpointCacheConfiguration",
				"/endpoint_api.EndpointService/CreateEndpointProviderModel",
				"/endpoint_api.EndpointService/CreateEndpointRetryConfiguration",
				"/endpoint_api.EndpointService/CreateEndpointTag",
				"/endpoint_api.EndpointService/UpdateEndpointDetail",
				"/endpoint_api.EndpointService/UpdateEndpointVersion",
			},
			want: endpointProjectRule("project.resources.update"),
		},
		{
			name:        "resource read",
			caseComment: "Case: endpoint and provider-model reads require project.resources.read.",
			transport:   "grpc",
			routes: []string{
				"/endpoint_api.EndpointService/GetAllEndpoint",
				"/endpoint_api.EndpointService/GetAllEndpointProviderModel",
				"/endpoint_api.EndpointService/GetEndpoint",
			},
			want: endpointProjectRule("project.resources.read"),
		},
		{
			name:        "observability read",
			caseComment: "Case: endpoint log reads require project.observability.read.",
			transport:   "grpc",
			routes: []string{
				"/endpoint_api.EndpointService/GetAllEndpointLog",
				"/endpoint_api.EndpointService/GetEndpointLog",
			},
			want: endpointProjectRule("project.observability.read"),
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
	allPermissions := []authentication.PermissionKey{
		"project.observability.read", "project.provider_credentials.use", "project.resources.create",
		"project.resources.read", "project.resources.update", "project.runtime.invoke",
	}
	user, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityUser, ID: 7}, tenant,
		authentication.Proof{Method: authentication.AuthenticationUserSession, Reference: authentication.ProofReference{Type: authentication.ProofReferenceUserSession, Value: "session-7"}},
		allPermissions,
	)
	if err != nil {
		t.Fatal(err)
	}
	managementProject, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 9}, tenant,
		authentication.Proof{Method: authentication.AuthenticationProjectCredential, Audience: authentication.AudienceManagement, Reference: authentication.ProofReference{Type: authentication.ProofReferenceCredential, Value: "9"}},
		allPermissions,
	)
	if err != nil {
		t.Fatal(err)
	}
	runtimeProject, err := authentication.NewDelegatedPrincipal(
		authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 9},
		authentication.ServiceActor{ID: 1, Issuer: "internal"}, tenant,
		authentication.Proof{Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal, Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "internal-key"}},
		allPermissions,
	)
	if err != nil {
		t.Fatal(err)
	}
	missingPermissions, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityUser, ID: 7}, tenant,
		authentication.Proof{Method: authentication.AuthenticationUserSession, Reference: authentication.ProofReference{Type: authentication.ProofReferenceUserSession, Value: "session-7"}}, nil,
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
				if err := routeAuthorizer.Authorize(&user, routePolicy); err == nil {
					t.Errorf("%s allowed disabled access", route)
				}
			default:
				for _, candidate := range []struct {
					name      string
					principal authentication.Principal
				}{
					{name: "user", principal: user},
					{name: "management project", principal: managementProject},
					{name: "runtime project", principal: runtimeProject},
				} {
					if err := routeAuthorizer.Authorize(&candidate.principal, routePolicy); err != nil {
						t.Errorf("%s denied %s: %v", route, candidate.name, err)
					}
				}
				if err := routeAuthorizer.Authorize(&missingPermissions, routePolicy); err == nil {
					t.Errorf("%s allowed missing permissions", route)
				}
			}
		}
	}
}

func endpointProjectToken(audience authorizer.ProjectTokenAudience) *authorizer.ProjectTokenPolicy {
	return &authorizer.ProjectTokenPolicy{Audience: audience, Binding: authorizer.ProjectTokenBindingProject}
}

func endpointProjectRule(permission authentication.PermissionKey) authorizer.RoutePolicy {
	return authorizer.RoutePolicy{
		Authorization: authorizer.AuthorizationAnyOf,
		AnyOf: []authorizer.AlternativePolicy{
			{Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextProject, Permissions: []authentication.PermissionKey{permission}},
			{Actors: []authentication.IdentityType{authentication.IdentityProjectCredential}, Context: authorizer.ContextProject, ProjectToken: endpointProjectToken(authorizer.ProjectTokenAudienceManagement), Permissions: []authentication.PermissionKey{permission}},
			{Actors: []authentication.IdentityType{authentication.IdentityProjectCredential}, CallerServices: []authorizer.CallerServicePolicy{{Issuer: "internal", ActorID: 1}}, Context: authorizer.ContextProject, ProjectToken: endpointProjectToken(authorizer.ProjectTokenAudienceRuntime), Permissions: []authentication.PermissionKey{permission}},
		},
	}
}
