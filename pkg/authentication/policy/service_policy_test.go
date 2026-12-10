// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package policy

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"google.golang.org/grpc/metadata"

	"github.com/rapidaai/config"
	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/authentication/authorizer"
	"github.com/rapidaai/pkg/authentication/resolver"
	"github.com/rapidaai/pkg/clients"
	pkg_errors "github.com/rapidaai/pkg/errors"
	"github.com/rapidaai/pkg/types"
)

func TestNewWebAuthorizationPolicy(t *testing.T) {
	servicePolicy, err := NewWebAuthorizationPolicy()
	if err != nil {
		t.Fatalf("NewWebAuthorizationPolicy() error = %v", err)
	}
	if servicePolicy.Version() != 1 || servicePolicy.Deployable() != "web-api" {
		t.Fatalf("service policy identity = (%d, %q)", servicePolicy.Version(), servicePolicy.Deployable())
	}
	policy, exists := servicePolicy.GRPCPolicy("/vault_api.VaultService/GetAllOrganizationCredential")
	if !exists || policy.Authorization != authorizer.AuthorizationAnyOf || len(policy.AnyOf) != 2 {
		t.Fatalf("Vault policy = %#v, exists = %v", policy, exists)
	}

	policy.AnyOf[0].Actors[0] = authentication.IdentityService
	again, _ := servicePolicy.GRPCPolicy("/vault_api.VaultService/GetAllOrganizationCredential")
	if again.AnyOf[0].Actors[0] == authentication.IdentityService {
		t.Fatal("GRPC() exposed mutable service policy state")
	}
}

func TestNewWebAuthorizationPolicyRouteAlternatives(t *testing.T) {
	servicePolicy, err := NewWebAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{
		"/vault_api.VaultService/CreateProviderCredential":     2,
		"/vault_api.VaultService/GetAllOrganizationCredential": 2,
		"/web_api.AccessManagementService/ListPermissions":     2,
		"/web_api.AccessManagementService/ListRoles":           2,
		"/web_api.AccessManagementService/GetRole":             2,
		"/web_api.ProjectService/CreateProjectCredential":      2,
		"/web_api.ProjectService/GetAllProjectCredential":      2,
		"/web_api.ProjectService/RevokeProjectCredential":      2,
	}
	for route, alternatives := range want {
		routePolicy, exists := servicePolicy.GRPCPolicy(route)
		if !exists {
			t.Fatalf("missing route %s", route)
		}
		if routePolicy.Authorization != authorizer.AuthorizationAnyOf || len(routePolicy.AnyOf) != alternatives {
			t.Fatalf("%s policy = %#v, want %d alternatives", route, routePolicy, alternatives)
		}
	}
	roles, _ := servicePolicy.GRPCPolicy("/web_api.AccessManagementService/ListRoles")
	for _, alternative := range roles.AnyOf {
		if alternative.Authenticated {
			t.Fatal("ListRoles retained authenticated-only selector alternative")
		}
	}
}

func TestWebProviderCredentialCreationAuthorizationMatrix(t *testing.T) {
	servicePolicy, err := NewWebAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}
	routePolicy, exists := servicePolicy.GRPCPolicy("/vault_api.VaultService/CreateProviderCredential")
	if !exists {
		t.Fatal("route policy is missing")
	}
	wantAlternatives := []authorizer.AlternativePolicy{
		{
			Actors:      []authentication.IdentityType{authentication.IdentityUser},
			Context:     authorizer.ContextProject,
			Permissions: []authentication.PermissionKey{"organization.provider_credentials.create"},
		},
		{
			Actors:      []authentication.IdentityType{authentication.IdentityUser},
			Context:     authorizer.ContextProject,
			Permissions: []authentication.PermissionKey{"project.provider_credentials.create"},
		},
	}
	if routePolicy.Authorization != authorizer.AuthorizationAnyOf || !reflect.DeepEqual(routePolicy.AnyOf, wantAlternatives) {
		t.Fatalf("route policy = %#v, want alternatives %#v", routePolicy, wantAlternatives)
	}

	principals := map[string]authentication.Principal{
		"organization creator": webPolicyUserPrincipal(
			t, authentication.Tenant{OrganizationID: 8, ProjectID: 9}, "organization.provider_credentials.create",
		),
		"project creator": webPolicyUserPrincipal(
			t, authentication.Tenant{OrganizationID: 8, ProjectID: 9}, "project.provider_credentials.create",
		),
		"delegated organization creator": webPolicyDelegatedUserPrincipal(
			t, authentication.Tenant{OrganizationID: 8, ProjectID: 9}, "organization.provider_credentials.create",
		),
		"delegated project creator": webPolicyDelegatedUserPrincipal(
			t, authentication.Tenant{OrganizationID: 8, ProjectID: 9}, "project.provider_credentials.create",
		),
		"organization creator without project": webPolicyUserPrincipal(
			t, authentication.Tenant{OrganizationID: 8}, "organization.provider_credentials.create",
		),
		"unprivileged user":       webPolicyUserPrincipal(t, authentication.Tenant{OrganizationID: 8, ProjectID: 9}),
		"project credential":      webPolicyProjectPrincipal(t, false),
		"organization credential": webPolicyOrganizationPrincipal(t),
		"service":                 webPolicyServicePrincipal(t),
	}
	allowed := map[string]bool{
		"organization creator":           true,
		"project creator":                true,
		"delegated organization creator": true,
		"delegated project creator":      true,
	}
	authorization := authorizer.RouteAuthorizer{}
	for name, principal := range principals {
		err := authorization.Authorize(&principal, routePolicy)
		if allowed[name] && err != nil {
			t.Errorf("%s was denied: %v", name, err)
		}
		if !allowed[name] && err == nil {
			t.Errorf("%s was allowed", name)
		}
	}
	if err := authorization.Authorize(nil, routePolicy); err == nil {
		t.Error("missing Principal was allowed")
	}
}

func TestWebProjectCredentialAuthorizationMatrix(t *testing.T) {
	servicePolicy, err := NewWebAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}

	wantAlternatives := []authorizer.AlternativePolicy{
		{
			Actors:      []authentication.IdentityType{authentication.IdentityUser},
			Context:     authorizer.ContextProject,
			Permissions: []authentication.PermissionKey{"organization.access.manage"},
		},
		{
			Actors:      []authentication.IdentityType{authentication.IdentityUser},
			Context:     authorizer.ContextProject,
			Permissions: []authentication.PermissionKey{"project.access.manage"},
		},
	}
	principals := map[string]authentication.Principal{
		"direct organization manager": webPolicyUserPrincipal(t, authentication.Tenant{OrganizationID: 8, ProjectID: 9}, "organization.access.manage"),
		"direct project manager":      webPolicyUserPrincipal(t, authentication.Tenant{OrganizationID: 8, ProjectID: 9}, "project.access.manage"),
		"direct manager with both":    webPolicyUserPrincipal(t, authentication.Tenant{OrganizationID: 8, ProjectID: 9}, "organization.access.manage", "project.access.manage"),
		"delegated organization manager": webPolicyDelegatedUserPrincipal(
			t, authentication.Tenant{OrganizationID: 8, ProjectID: 9}, "organization.access.manage",
		),
		"delegated project manager": webPolicyDelegatedUserPrincipal(
			t, authentication.Tenant{OrganizationID: 8, ProjectID: 9}, "project.access.manage",
		),
		"delegated manager with both": webPolicyDelegatedUserPrincipal(
			t, authentication.Tenant{OrganizationID: 8, ProjectID: 9}, "organization.access.manage", "project.access.manage",
		),
		"unprivileged user":          webPolicyUserPrincipal(t, authentication.Tenant{OrganizationID: 8, ProjectID: 9}),
		"organization-only user":     webPolicyUserPrincipal(t, authentication.Tenant{OrganizationID: 8}, "organization.access.manage"),
		"project credential":         webPolicyProjectPrincipal(t, false),
		"organization credential":    webPolicyOrganizationPrincipal(t),
		"service":                    webPolicyServicePrincipal(t),
		"delegated non-user subject": webPolicyProjectPrincipal(t, true),
	}
	allowed := map[string]bool{
		"direct organization manager":    true,
		"direct project manager":         true,
		"direct manager with both":       true,
		"delegated organization manager": true,
		"delegated project manager":      true,
		"delegated manager with both":    true,
	}

	routeAuthorizer := authorizer.RouteAuthorizer{}
	for _, route := range []string{
		"/web_api.ProjectService/CreateProjectCredential",
		"/web_api.ProjectService/GetAllProjectCredential",
	} {
		t.Run(route, func(t *testing.T) {
			routePolicy, exists := servicePolicy.GRPCPolicy(route)
			if !exists {
				t.Fatal("route policy is missing")
			}
			if routePolicy.Authorization != authorizer.AuthorizationAnyOf || !reflect.DeepEqual(routePolicy.AnyOf, wantAlternatives) {
				t.Fatalf("route policy = %#v, want alternatives %#v", routePolicy, wantAlternatives)
			}
			for name, principal := range principals {
				err := routeAuthorizer.Authorize(&principal, routePolicy)
				if allowed[name] && err != nil {
					t.Errorf("%s was denied: %v", name, err)
				}
				if !allowed[name] && err == nil {
					t.Errorf("%s was allowed", name)
				}
			}
			if err := routeAuthorizer.Authorize(nil, routePolicy); err == nil {
				t.Error("missing Principal was allowed")
			}
		})
	}
}

func TestWebAccessManagementAuthorizationMatrix(t *testing.T) {
	servicePolicy, err := NewWebAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}

	principals := map[string]authentication.Principal{
		"organization reader":     webPolicyUserPrincipal(t, authentication.Tenant{OrganizationID: 8}, "organization.roles.read"),
		"organization creator":    webPolicyUserPrincipal(t, authentication.Tenant{OrganizationID: 8}, "organization.roles.create"),
		"organization updater":    webPolicyUserPrincipal(t, authentication.Tenant{OrganizationID: 8}, "organization.roles.update"),
		"organization archiver":   webPolicyUserPrincipal(t, authentication.Tenant{OrganizationID: 8}, "organization.roles.archive"),
		"project reader":          webPolicyUserPrincipal(t, authentication.Tenant{OrganizationID: 8, ProjectID: 9}, "project.roles.read"),
		"project credential":      webPolicyProjectPrincipal(t, false),
		"runtime project":         webPolicyProjectPrincipal(t, true),
		"organization credential": webPolicyOrganizationPrincipal(t),
		"service":                 webPolicyServicePrincipal(t),
		"unprivileged user":       webPolicyUserPrincipal(t, authentication.Tenant{OrganizationID: 8}),
	}

	tests := []struct {
		route   string
		allowed []string
	}{
		{route: "/web_api.AccessManagementService/ListPermissions", allowed: []string{"organization reader", "project reader", "project credential"}},
		{route: "/web_api.AccessManagementService/ListRoles", allowed: []string{"organization reader", "project reader", "project credential"}},
		{route: "/web_api.AccessManagementService/GetRole", allowed: []string{"organization reader", "project reader", "project credential"}},
		{route: "/web_api.AccessManagementService/CreateCustomRole", allowed: []string{"organization creator"}},
		{route: "/web_api.AccessManagementService/UpdateCustomRole", allowed: []string{"organization updater"}},
		{route: "/web_api.AccessManagementService/ReduceCustomRolePermissions", allowed: []string{"organization updater"}},
		{route: "/web_api.AccessManagementService/ArchiveCustomRole", allowed: []string{"organization archiver"}},
	}

	routeAuthorizer := authorizer.RouteAuthorizer{}
	for _, test := range tests {
		t.Run(test.route, func(t *testing.T) {
			routePolicy, exists := servicePolicy.GRPCPolicy(test.route)
			if !exists {
				t.Fatal("route policy is missing")
			}
			allowed := make(map[string]struct{}, len(test.allowed))
			for _, name := range test.allowed {
				allowed[name] = struct{}{}
			}
			for name, principal := range principals {
				_, wantAllowed := allowed[name]
				err := routeAuthorizer.Authorize(&principal, routePolicy)
				if wantAllowed && err != nil {
					t.Errorf("%s was denied: %v", name, err)
				}
				if !wantAllowed && err == nil {
					t.Errorf("%s was allowed", name)
				}
			}
			if err := routeAuthorizer.Authorize(nil, routePolicy); err == nil {
				t.Error("unauthenticated request was allowed")
			}
		})
	}

	accessManagementRoutes := 0
	for _, route := range servicePolicy.GRPCRoutes() {
		if strings.HasPrefix(route, "/web_api.AccessManagementService/") {
			accessManagementRoutes++
		}
	}
	if accessManagementRoutes != len(tests) {
		t.Fatalf("Access Management policy routes = %d, tested routes = %d", accessManagementRoutes, len(tests))
	}
}

func webPolicyUserPrincipal(t *testing.T, tenant authentication.Tenant, authorities ...authentication.PermissionKey) authentication.Principal {
	t.Helper()
	principal, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityUser, ID: 7},
		tenant,
		authentication.Proof{
			Method: authentication.AuthenticationUserSession,
			Reference: authentication.ProofReference{
				Type: authentication.ProofReferenceUserSession, Value: "session-7",
			},
		},
		authorities,
	)
	if err != nil {
		t.Fatal(err)
	}
	return principal
}

func webPolicyDelegatedUserPrincipal(t *testing.T, tenant authentication.Tenant, authorities ...authentication.PermissionKey) authentication.Principal {
	t.Helper()
	principal, err := authentication.NewDelegatedPrincipal(
		authentication.Identity{Type: authentication.IdentityUser, ID: 7},
		authentication.ServiceActor{ID: 1, Issuer: "internal"},
		tenant,
		authentication.Proof{
			Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal,
			Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "internal-key"},
		},
		authorities,
	)
	if err != nil {
		t.Fatal(err)
	}
	return principal
}

func webPolicyProjectPrincipal(t *testing.T, delegated bool) authentication.Principal {
	t.Helper()
	subject := authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 9}
	tenant := authentication.Tenant{OrganizationID: 8, ProjectID: 9}
	authorities := []authentication.PermissionKey{"project.roles.read"}
	if delegated {
		principal, err := authentication.NewDelegatedPrincipal(
			subject,
			authentication.ServiceActor{ID: 1, Issuer: "internal"},
			tenant,
			authentication.Proof{
				Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal,
				Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "internal-key"},
			},
			authorities,
		)
		if err != nil {
			t.Fatal(err)
		}
		return principal
	}
	principal, err := authentication.NewDirectPrincipal(
		subject,
		tenant,
		authentication.Proof{
			Method: authentication.AuthenticationProjectCredential, Audience: authentication.AudienceManagement,
			Reference: authentication.ProofReference{Type: authentication.ProofReferenceCredential, Value: "9"},
		},
		authorities,
	)
	if err != nil {
		t.Fatal(err)
	}
	return principal
}

func webPolicyOrganizationPrincipal(t *testing.T) authentication.Principal {
	t.Helper()
	principal, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityOrganizationCredential, ID: 10},
		authentication.Tenant{OrganizationID: 8},
		authentication.Proof{
			Method:    authentication.AuthenticationOrganizationCredential,
			Reference: authentication.ProofReference{Type: authentication.ProofReferenceCredential, Value: "10"},
		},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	return principal
}

func webPolicyServicePrincipal(t *testing.T) authentication.Principal {
	t.Helper()
	principal, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityService, ID: 11, Issuer: "internal"},
		authentication.Tenant{OrganizationID: 8},
		authentication.Proof{
			Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal,
			Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "internal-key"},
		},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	return principal
}

func TestNewWebAuthorizationPolicyUsesGenericInternalServiceCaller(t *testing.T) {
	servicePolicy, err := NewWebAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{
		"/billing_api.ProductUsageService/CreateProductUsage",
		"/web_api.AuthenticationService/VerifyToken",
	} {
		routePolicy, exists := servicePolicy.GRPCPolicy(route)
		if !exists || len(routePolicy.CallerServices) != 1 ||
			routePolicy.CallerServices[0] != (authorizer.CallerServicePolicy{Issuer: "internal", ActorID: 1}) {
			t.Fatalf("%s caller services = %#v, exists = %v", route, routePolicy.CallerServices, exists)
		}
	}
	for _, route := range []string{
		"/authentication.AuthenticationResolverService/ResolveOrganizationCredential",
		"/authentication.AuthenticationResolverService/ResolveProjectCredential",
		"/authentication.AuthenticationResolverService/ResolveUserCredential",
	} {
		if _, exists := servicePolicy.GRPCPolicy(route); exists {
			t.Fatalf("removed resolver route %s remains in policy", route)
		}
	}
}

func TestEndpointInvokePolicyAllowsDirectAndDelegatedCredentials(t *testing.T) {
	servicePolicy, err := NewEndpointAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}
	routePolicy, exists := servicePolicy.GRPCPolicy("/endpoint_api.Deployment/Invoke")
	if !exists || routePolicy.Authorization != authorizer.AuthorizationPermission {
		t.Fatalf("Invoke policy = %#v, exists = %v", routePolicy, exists)
	}
	if len(routePolicy.CallerServices) != 0 {
		t.Fatalf("Invoke caller services = %#v, want none", routePolicy.CallerServices)
	}
	tenant := authentication.Tenant{OrganizationID: 8, ProjectID: 9}
	authorities := []authentication.PermissionKey{"project.provider_credentials.use", "project.runtime.invoke"}
	if routePolicy.Context != authorizer.ContextProject || !reflect.DeepEqual(routePolicy.Permissions, authorities) {
		t.Fatalf("Invoke context and permissions = %q, %#v", routePolicy.Context, routePolicy.Permissions)
	}
	authorization := authorizer.RouteAuthorizer{}
	for _, candidate := range []struct {
		name        string
		caseComment string
		principal   authentication.Principal
	}{
		// Case: a direct User credential is governed by tenant and permissions without a caller predicate.
		{name: "direct user", caseComment: "direct User satisfies actor, tenant, and permission predicates", principal: webPolicyUserPrincipal(t, tenant, authorities...)},
		// Case: an internally delegated User remains compatible with the same policy.
		{name: "delegated user", caseComment: "delegated User satisfies the same actor, tenant, and permission predicates", principal: webPolicyDelegatedUserPrincipal(t, tenant, authorities...)},
		// Case: a direct management Project credential satisfies the runtime-minimum Project proof.
		{name: "direct project", caseComment: "management Project satisfies actor, token, tenant, and permission predicates", principal: runtimePolicyDirectProjectPrincipal(t, authorities...)},
		// Case: an internally delegated runtime Project remains compatible.
		{name: "delegated project", caseComment: "runtime Project satisfies actor, token, tenant, and permission predicates", principal: runtimePolicyDelegatedProjectPrincipal(t, authentication.ServiceActor{ID: 1, Issuer: "internal"}, authorities...)},
	} {
		t.Run(candidate.name, func(t *testing.T) {
			t.Log(candidate.caseComment)
			if err := authorization.Authorize(&candidate.principal, routePolicy); err != nil {
				t.Fatalf("eligible credential denied: %v", err)
			}
		})
	}
	for _, candidate := range []struct {
		name        string
		caseComment string
		principal   authentication.Principal
	}{
		// Case: provider-credential use authority remains mandatory.
		{name: "missing credential use", caseComment: "missing project.provider_credentials.use is denied", principal: webPolicyUserPrincipal(t, tenant, "project.runtime.invoke")},
		// Case: runtime invocation authority remains mandatory.
		{name: "missing runtime invoke", caseComment: "missing project.runtime.invoke is denied", principal: webPolicyUserPrincipal(t, tenant, "project.provider_credentials.use")},
		// Case: Project context remains mandatory.
		{name: "missing project", caseComment: "organization-only User is denied", principal: webPolicyUserPrincipal(t, authentication.Tenant{OrganizationID: 8})},
		// Case: Organization credentials are not runtime subjects.
		{name: "organization", caseComment: "Organization credential is denied by actors", principal: webPolicyOrganizationPrincipal(t)},
		// Case: Service credentials are not runtime subjects.
		{name: "service", caseComment: "Service credential is denied by actors", principal: webPolicyServicePrincipal(t)},
	} {
		t.Run(candidate.name, func(t *testing.T) {
			t.Log(candidate.caseComment)
			if err := authorization.Authorize(&candidate.principal, routePolicy); err == nil {
				t.Fatal("ineligible credential allowed")
			}
		})
	}
}

func TestIntegrationRuntimePoliciesRequireDelegatedInternalCaller(t *testing.T) {
	tenant := authentication.Tenant{OrganizationID: 8, ProjectID: 9}
	allowedUser := webPolicyDelegatedUserPrincipal(t, tenant, "project.runtime.invoke")
	allowedProject := runtimePolicyDelegatedProjectPrincipal(
		t, authentication.ServiceActor{ID: 1, Issuer: "internal"},
		"project.runtime.invoke",
	)
	missingRuntimeInvoke := webPolicyDelegatedUserPrincipal(t, tenant, "project.provider_credentials.use")
	directUser := webPolicyUserPrincipal(t, tenant, "project.runtime.invoke")
	directService, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityService, ID: 1, Issuer: "internal"}, tenant,
		authentication.Proof{
			Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal,
			Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "internal-key"},
		}, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	directProject := runtimePolicyDirectProjectPrincipal(t, "project.runtime.invoke")
	wrongCaller := runtimePolicyDelegatedUserPrincipal(
		t, authentication.ServiceActor{ID: 2, Issuer: "other"},
		"project.provider_credentials.use", "project.runtime.invoke",
	)

	tests := []struct {
		name        string
		constructor func() (*ServicePolicy, error)
		route       string
	}{
		{name: "integration chat", constructor: NewIntegrationAuthorizationPolicy, route: "/integration_api.UnifiedProviderService/Chat"},
		{name: "integration stream chat", constructor: NewIntegrationAuthorizationPolicy, route: "/integration_api.UnifiedProviderService/StreamChat"},
		{name: "integration embedding", constructor: NewIntegrationAuthorizationPolicy, route: "/integration_api.UnifiedProviderService/Embedding"},
		{name: "integration reranking", constructor: NewIntegrationAuthorizationPolicy, route: "/integration_api.UnifiedProviderService/Reranking"},
	}
	authorization := authorizer.RouteAuthorizer{}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			servicePolicy, err := test.constructor()
			if err != nil {
				t.Fatal(err)
			}
			routePolicy, exists := servicePolicy.GRPCPolicy(test.route)
			if !exists || routePolicy.Authorization != authorizer.AuthorizationPermission {
				t.Fatalf("route policy = %#v, exists = %v", routePolicy, exists)
			}
			if !reflect.DeepEqual(routePolicy.Permissions, []authentication.PermissionKey{"project.runtime.invoke"}) {
				t.Fatalf("route permissions = %#v", routePolicy.Permissions)
			}
			allowed := []struct {
				name        string
				caseComment string
				principal   authentication.Principal
			}{
				// Case: the internal service may delegate a runtime-authorized User.
				{name: "delegated user", caseComment: "delegated User satisfies the actor, caller, tenant, and permission predicates", principal: allowedUser},
				// Case: the internal service may delegate a runtime-authorized Project.
				{name: "delegated project", caseComment: "delegated Project satisfies the actor, caller, token, tenant, and permission predicates", principal: allowedProject},
			}
			for _, candidate := range allowed {
				t.Run(candidate.name, func(t *testing.T) {
					t.Log(candidate.caseComment)
					if err := authorization.Authorize(&candidate.principal, routePolicy); err != nil {
						t.Fatalf("eligible delegated caller denied: %v", err)
					}
				})
			}
			denied := []struct {
				name        string
				caseComment string
				principal   authentication.Principal
			}{
				// Case: every runtime route requires runtime invocation authority.
				{name: "missing runtime invoke", caseComment: "missing project.runtime.invoke is denied", principal: missingRuntimeInvoke},
				// Case: a direct User has no trusted immediate Service caller.
				{name: "direct user", caseComment: "direct User is denied by caller_services", principal: directUser},
				// Case: a direct Project has no trusted immediate Service caller.
				{name: "direct project", caseComment: "direct Project is denied by caller_services", principal: directProject},
				// Case: a direct Service is not an allowed effective runtime actor.
				{name: "direct service", caseComment: "direct Service is denied by actors", principal: directService},
				// Case: an Organization credential is not an allowed effective runtime actor.
				{name: "organization", caseComment: "Organization credential is denied by actors", principal: webPolicyOrganizationPrincipal(t)},
				// Case: delegation from a Service outside the internal allowlist is denied.
				{name: "wrong caller", caseComment: "unlisted delegated caller is denied", principal: wrongCaller},
			}
			for _, candidate := range denied {
				t.Run(candidate.name, func(t *testing.T) {
					t.Log(candidate.caseComment)
					if err := authorization.Authorize(&candidate.principal, routePolicy); err == nil {
						t.Fatal("ineligible principal allowed")
					}
				})
			}
		})
	}
}

func TestIntegrationRuntimePoliciesAcceptTrustedInternalAssertions(t *testing.T) {
	servicePolicy, err := NewIntegrationAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}
	tenant := authentication.Tenant{OrganizationID: 8, ProjectID: 9}
	principals := []struct {
		name        string
		caseComment string
		principal   authentication.Principal
	}{
		{
			name:        "debugger user",
			caseComment: "a runtime-authorized debugger User is delegated by the trusted internal service",
			principal:   webPolicyUserPrincipal(t, tenant, "project.runtime.invoke"),
		},
		{
			name:        "widget project",
			caseComment: "a runtime-authorized widget Project is delegated by the trusted internal service",
			principal:   runtimePolicyDirectProjectPrincipal(t, "project.runtime.invoke"),
		},
	}
	routes := []string{
		"/integration_api.UnifiedProviderService/Chat",
		"/integration_api.UnifiedProviderService/StreamChat",
		"/integration_api.UnifiedProviderService/Embedding",
		"/integration_api.UnifiedProviderService/Reranking",
	}
	appConfig := &config.AppConfig{Secret: "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8="}
	client := clients.NewInternalClient(appConfig, "integration-api", nil, nil)
	principalResolver := resolver.NewServicePrincipalResolver("integration-api", appConfig.ServiceAuthenticationKey())
	authorization := authorizer.RouteAuthorizer{}

	for _, test := range principals {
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
			if delegated.Proof().Method != authentication.AuthenticationServiceAssertion ||
				delegated.Proof().Audience != authentication.AudienceRapidaInternal {
				t.Fatalf("delegated proof = %+v", delegated.Proof())
			}
			if actor, ok := delegated.Actor(); !ok || actor != (authentication.ServiceActor{ID: 1, Issuer: "internal"}) {
				t.Fatalf("delegated actor = %+v, %v", actor, ok)
			}
			for _, route := range routes {
				routePolicy, exists := servicePolicy.GRPCPolicy(route)
				if !exists {
					t.Fatalf("missing route policy %s", route)
				}
				if err := authorization.Authorize(&delegated, routePolicy); err != nil {
					t.Fatalf("%s denied trusted runtime assertion: %v", route, err)
				}
			}
		})
	}
}

func runtimePolicyDelegatedUserPrincipal(t *testing.T, actor authentication.ServiceActor, authorities ...authentication.PermissionKey) authentication.Principal {
	t.Helper()
	principal, err := authentication.NewDelegatedPrincipal(
		authentication.Identity{Type: authentication.IdentityUser, ID: 7}, actor,
		authentication.Tenant{OrganizationID: 8, ProjectID: 9},
		authentication.Proof{
			Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal,
			Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "internal-key"},
		}, authorities,
	)
	if err != nil {
		t.Fatal(err)
	}
	return principal
}

func runtimePolicyDelegatedProjectPrincipal(t *testing.T, actor authentication.ServiceActor, authorities ...authentication.PermissionKey) authentication.Principal {
	t.Helper()
	principal, err := authentication.NewDelegatedPrincipal(
		authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 9}, actor,
		authentication.Tenant{OrganizationID: 8, ProjectID: 9},
		authentication.Proof{
			Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal,
			Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "internal-key"},
		}, authorities,
	)
	if err != nil {
		t.Fatal(err)
	}
	return principal
}

func runtimePolicyDirectProjectPrincipal(t *testing.T, authorities ...authentication.PermissionKey) authentication.Principal {
	t.Helper()
	principal, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 9},
		authentication.Tenant{OrganizationID: 8, ProjectID: 9},
		authentication.Proof{
			Method: authentication.AuthenticationProjectCredential, Audience: authentication.AudienceManagement,
			Reference: authentication.ProofReference{Type: authentication.ProofReferenceCredential, Value: "9"},
		}, authorities,
	)
	if err != nil {
		t.Fatal(err)
	}
	return principal
}

func TestWebTalkPolicyAllowsSupportedUserAndProjectCredentials(t *testing.T) {
	servicePolicy, err := NewAssistantAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}
	routePolicy, exists := servicePolicy.GRPCPolicy("/talk_api.WebRTC/WebTalk")
	if !exists || routePolicy.Authorization != authorizer.AuthorizationAnyOf {
		t.Fatalf("WebTalk policy = %#v, exists = %v", routePolicy, exists)
	}
	tenant := authentication.Tenant{OrganizationID: 8, ProjectID: 9}
	user := webPolicyUserPrincipal(t, tenant, "project.runtime.invoke")
	project, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 9}, tenant,
		authentication.Proof{
			Method: authentication.AuthenticationProjectCredential, Audience: authentication.AudienceManagement,
			Reference: authentication.ProofReference{Type: authentication.ProofReferenceCredential, Value: "9"},
		}, []authentication.PermissionKey{"project.runtime.invoke"},
	)
	if err != nil {
		t.Fatal(err)
	}
	runtimeProject, err := authentication.NewDelegatedPrincipal(
		authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 9},
		authentication.ServiceActor{ID: 1, Issuer: "internal"}, tenant,
		authentication.Proof{
			Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal,
			Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "internal-key"},
		}, []authentication.PermissionKey{"project.runtime.invoke"},
	)
	if err != nil {
		t.Fatal(err)
	}
	delegatedUser, err := authentication.NewDelegatedPrincipal(
		authentication.Identity{Type: authentication.IdentityUser, ID: 7},
		authentication.ServiceActor{ID: 1, Issuer: "internal"}, tenant,
		authentication.Proof{
			Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal,
			Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "internal-key"},
		}, []authentication.PermissionKey{"project.runtime.invoke"},
	)
	if err != nil {
		t.Fatal(err)
	}
	missingPermission := webPolicyUserPrincipal(t, tenant)
	authorization := authorizer.RouteAuthorizer{}
	for name, principal := range map[string]authentication.Principal{
		"user": user, "delegated user": delegatedUser, "management project": project, "runtime project": runtimeProject,
	} {
		if err := authorization.Authorize(&principal, routePolicy); err != nil {
			t.Fatalf("%s credential denied: %v", name, err)
		}
	}
	for name, principal := range map[string]authentication.Principal{
		"missing permission": missingPermission,
		"organization":       webPolicyOrganizationPrincipal(t),
		"service":            webPolicyServicePrincipal(t),
	} {
		if err := authorization.Authorize(&principal, routePolicy); err == nil {
			t.Fatalf("%s credential allowed", name)
		}
	}
}

func TestNewAuthorizationPoliciesOwnTheirDeployable(t *testing.T) {
	tests := []struct {
		name        string
		constructor func() (*ServicePolicy, error)
		deployable  string
		grpcRoutes  int
		httpRoutes  int
	}{
		{name: "web", constructor: NewWebAuthorizationPolicy, deployable: "web-api", grpcRoutes: 138, httpRoutes: 18},
		{name: "assistant", constructor: NewAssistantAuthorizationPolicy, deployable: "assistant-api", grpcRoutes: 78, httpRoutes: 33},
		{name: "endpoint", constructor: NewEndpointAuthorizationPolicy, deployable: "endpoint-api", grpcRoutes: 16, httpRoutes: 2},
		{name: "integration", constructor: NewIntegrationAuthorizationPolicy, deployable: "integration-api", grpcRoutes: 8, httpRoutes: 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			servicePolicy, err := test.constructor()
			if err != nil {
				t.Fatal(err)
			}
			if servicePolicy.Version() != 1 || servicePolicy.Deployable() != test.deployable {
				t.Fatalf("policy identity = (%d, %q)", servicePolicy.Version(), servicePolicy.Deployable())
			}
			if routes := servicePolicy.GRPCRoutes(); len(routes) != test.grpcRoutes {
				t.Fatalf("gRPC routes = %d, want %d", len(routes), test.grpcRoutes)
			}
			if routes := servicePolicy.HTTPRoutes(); len(routes) != test.httpRoutes {
				t.Fatalf("HTTP routes = %d, want %d", len(routes), test.httpRoutes)
			}
		})
	}
}

func TestServicePolicyExposesNoMutableState(t *testing.T) {
	policyType := reflect.TypeOf(ServicePolicy{})
	for index := 0; index < policyType.NumField(); index++ {
		field := policyType.Field(index)
		if field.IsExported() {
			t.Errorf("ServicePolicy field %q is exported", field.Name)
		}
	}
}

func TestDownstreamAuthorizationPoliciesPreserveDelegatedProjectCallers(t *testing.T) {
	tests := []struct {
		name        string
		constructor func() (*ServicePolicy, error)
		route       string
	}{
		{name: "assistant", constructor: NewAssistantAuthorizationPolicy, route: "/assistant_api.AssistantService/GetAssistant"},
		{name: "endpoint", constructor: NewEndpointAuthorizationPolicy, route: "/endpoint_api.EndpointService/GetEndpoint"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			servicePolicy, err := test.constructor()
			if err != nil {
				t.Fatal(err)
			}
			routePolicy, exists := servicePolicy.GRPCPolicy(test.route)
			if !exists || routePolicy.Authorization != authorizer.AuthorizationAnyOf || len(routePolicy.AnyOf) != 3 {
				t.Fatalf("route policy = %#v, exists = %v", routePolicy, exists)
			}
			directProject := routePolicy.AnyOf[1]
			if directProject.ProjectToken == nil || directProject.ProjectToken.Audience != authorizer.ProjectTokenAudienceManagement || len(directProject.CallerServices) != 0 {
				t.Fatalf("direct Project branch = %#v", directProject)
			}
			delegatedProject := routePolicy.AnyOf[2]
			if delegatedProject.ProjectToken == nil || delegatedProject.ProjectToken.Audience != authorizer.ProjectTokenAudienceRuntime ||
				len(delegatedProject.CallerServices) != 1 || delegatedProject.CallerServices[0] != (authorizer.CallerServicePolicy{Issuer: "internal", ActorID: 1}) {
				t.Fatalf("delegated Project branch = %#v", delegatedProject)
			}
		})
	}
}

func TestAssistantAuthorizationPolicyEnablesLiveTalkRoutes(t *testing.T) {
	servicePolicy, err := NewAssistantAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}
	for route, permission := range map[string]authentication.PermissionKey{
		"/assistant_api.AssistantService/GetAllConversationMessage": "project.conversations.read",
		"/talk_api.TalkService/CreateConversationMetric":            "project.runtime.invoke",
		"/talk_api.TalkService/CreateMessageMetric":                 "project.runtime.invoke",
		"/talk_api.TalkService/GetAllConversationMessage":           "project.conversations.read",
	} {
		routePolicy, exists := servicePolicy.GRPCPolicy(route)
		if !exists || routePolicy.Authorization != authorizer.AuthorizationAnyOf || len(routePolicy.AnyOf) != 3 {
			t.Fatalf("%s policy = %#v, exists = %v", route, routePolicy, exists)
		}
		for _, alternative := range routePolicy.AnyOf {
			if len(alternative.Permissions) != 1 || alternative.Permissions[0] != permission {
				t.Errorf("%s alternative = %#v", route, alternative)
			}
		}
	}
}

func TestAssistantAuthorizationPolicyActivatesTelephonyIngress(t *testing.T) {
	servicePolicy, err := NewAssistantAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{
		"GET /v1/talk/:telephony/event/:assistantId",
		"POST /v1/talk/:telephony/event/:assistantId",
		"GET /v1/talk/:telephony/call/:assistantId",
		"POST /v1/talk/:telephony/call/:assistantId",
	} {
		routePolicy, exists := servicePolicy.HTTPPolicy(route)
		if !exists || routePolicy.Authorization != authorizer.AuthorizationAnyOf || len(routePolicy.AnyOf) != 3 {
			t.Fatalf("%s policy = %#v, exists = %v", route, routePolicy, exists)
		}
		// Contract: initial and catch-all routes retain direct User, direct Project, and delegated Project alternatives.
		if routePolicy.AnyOf[0].Actors[0] != authentication.IdentityUser || routePolicy.AnyOf[0].Context != authorizer.ContextProject ||
			routePolicy.AnyOf[1].Actors[0] != authentication.IdentityProjectCredential || routePolicy.AnyOf[1].ProjectToken == nil ||
			routePolicy.AnyOf[2].Actors[0] != authentication.IdentityProjectCredential || len(routePolicy.AnyOf[2].CallerServices) != 1 ||
			routePolicy.AnyOf[2].ProjectToken == nil {
			t.Errorf("%s alternatives = %#v", route, routePolicy.AnyOf)
		}
		for _, alternative := range routePolicy.AnyOf {
			if len(alternative.Permissions) != 1 || alternative.Permissions[0] != "project.runtime.invoke" {
				t.Errorf("%s alternative = %#v", route, alternative)
			}
		}
	}
}

func TestAssistantContinuationPoliciesArePublic(t *testing.T) {
	servicePolicy, err := NewAssistantAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}
	routes := []string{
		"GET /v1/talk/calls/:contextId/media",
		"GET /v1/talk/calls/:contextId/events",
		"POST /v1/talk/calls/:contextId/events",
		"POST /v1/talk/calls/:contextId/answer",
	}
	for _, route := range routes {
		routePolicy, exists := servicePolicy.HTTPPolicy(route)
		// Provider continuations authenticate downstream work from CallContext, not the HTTP request.
		if !exists || routePolicy.Authorization != authorizer.AuthorizationPublic || len(routePolicy.AnyOf) != 0 {
			t.Fatalf("%s policy = %#v, exists = %v", route, routePolicy, exists)
		}
	}
	for _, route := range []string{
		"GET /v1/talk/:telephony/ctx/:contextId",
		"GET /v1/talk/:telephony/ctx/:contextId/event",
		"POST /v1/talk/:telephony/ctx/:contextId/event",
	} {
		// Contract: legacy continuation policies are removed with their routes.
		if routePolicy, exists := servicePolicy.HTTPPolicy(route); exists {
			t.Errorf("legacy route policy %s = %#v", route, routePolicy)
		}
	}
}

func TestAssistantTelephonyPoliciesAuthorizeDirectAndDelegatedPrincipals(t *testing.T) {
	servicePolicy, err := NewAssistantAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}
	tenant := authentication.Tenant{OrganizationID: 8, ProjectID: 9}
	directUser := webPolicyUserPrincipal(t, tenant, "project.runtime.invoke")
	directProject := runtimePolicyDirectProjectPrincipal(t, "project.runtime.invoke")
	delegatedProject := runtimePolicyDelegatedProjectPrincipal(t, authentication.ServiceActor{ID: 1, Issuer: "internal"}, "project.runtime.invoke")
	delegatedUser := runtimePolicyDelegatedUserPrincipal(t, authentication.ServiceActor{ID: 1, Issuer: "internal"}, "project.runtime.invoke")
	missingPermission := webPolicyUserPrincipal(t, tenant)
	authorization := authorizer.RouteAuthorizer{}

	tests := []struct {
		name        string
		caseComment string
		route       string
		principals  []authentication.Principal
	}{
		// Contract: initial callbacks admit direct platform and delegated internal callers.
		{name: "initial", caseComment: "initial call uses runtime alternatives", route: "POST /v1/talk/:telephony/call/:assistantId", principals: []authentication.Principal{directUser, directProject, delegatedUser, delegatedProject}},
		// Contract: catch-all callbacks admit direct platform and delegated internal callers.
		{name: "catch all", caseComment: "catch-all event uses runtime alternatives", route: "POST /v1/talk/:telephony/event/:assistantId", principals: []authentication.Principal{directUser, directProject, delegatedUser, delegatedProject}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Log(test.caseComment)
			routePolicy, exists := servicePolicy.HTTPPolicy(test.route)
			if !exists {
				t.Fatalf("missing route policy %s", test.route)
			}
			for _, principal := range test.principals {
				if err := authorization.Authorize(&principal, routePolicy); err != nil {
					t.Errorf("principal %+v denied: %v", principal.Subject(), err)
				}
			}
			if err := authorization.Authorize(&missingPermission, routePolicy); err == nil {
				t.Error("principal without project.runtime.invoke was allowed")
			}
		})
	}
}

func TestIntegrationAuthorizationPolicyEnablesLiveProviderExecution(t *testing.T) {
	servicePolicy, err := NewIntegrationAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{
		"/integration_api.UnifiedProviderService/Chat",
		"/integration_api.UnifiedProviderService/Embedding",
		"/integration_api.UnifiedProviderService/Reranking",
		"/integration_api.UnifiedProviderService/StreamChat",
	} {
		routePolicy, exists := servicePolicy.GRPCPolicy(route)
		if !exists || routePolicy.Authorization != authorizer.AuthorizationPermission ||
			len(routePolicy.CallerServices) != 1 ||
			!reflect.DeepEqual(routePolicy.Permissions, []authentication.PermissionKey{"project.runtime.invoke"}) {
			t.Errorf("%s policy = %#v, exists = %v", route, routePolicy, exists)
		}
	}
	verifyCredential, exists := servicePolicy.GRPCPolicy("/integration_api.UnifiedProviderService/VerifyCredential")
	if !exists || verifyCredential.Authorization != authorizer.AuthorizationDisabled {
		t.Errorf("VerifyCredential policy = %#v, exists = %v", verifyCredential, exists)
	}
	audit, exists := servicePolicy.GRPCPolicy("/integration_api.AuditLoggingService/GetAuditLog")
	if !exists || audit.Authorization != authorizer.AuthorizationPermission || len(audit.CallerServices) != 1 ||
		audit.CallerServices[0] != (authorizer.CallerServicePolicy{Issuer: "internal", ActorID: 1}) {
		t.Fatalf("audit policy = %#v, exists = %v", audit, exists)
	}
}

func TestEndpointAuthorizationPolicyDisablesUnimplementedDeploymentMethods(t *testing.T) {
	servicePolicy, err := NewEndpointAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{
		"/endpoint_api.Deployment/Probe",
		"/endpoint_api.Deployment/Update",
		"/endpoint_api.EndpointService/ForkEndpoint",
	} {
		routePolicy, exists := servicePolicy.GRPCPolicy(route)
		if !exists || routePolicy.Authorization != authorizer.AuthorizationDisabled {
			t.Errorf("%s policy = %#v, exists = %v", route, routePolicy, exists)
		}
	}
}

func TestAuthorizationPolicyRejectsMismatchedDeployable(t *testing.T) {
	original := assistantAPIV1
	t.Cleanup(func() { assistantAPIV1 = original })
	assistantAPIV1 = webAPIV1

	_, err := NewAssistantAuthorizationPolicy()
	var invalid pkg_errors.AuthenticationPolicyInvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("NewAssistantAuthorizationPolicy() error = %v", err)
	}
}

func TestNewWebAuthorizationPolicyRejectsUnsafePolicy(t *testing.T) {
	original := webAPIV1
	t.Cleanup(func() { webAPIV1 = original })
	tests := map[string]string{
		"unknown field": "version: 1\ndeployable: web-api\ngrpc: {}\nhttp: {}\nextra: true\n",
		"duplicate key": "version: 1\nversion: 1\ndeployable: web-api\ngrpc: {}\nhttp: {}\n",
		"alias":         "version: 1\ndeployable: web-api\ngrpc: &routes {}\nhttp: *routes\n",
		"trailing":      "version: 1\ndeployable: web-api\ngrpc: {}\nhttp: {}\n---\nversion: 1\n",
	}
	for name, source := range tests {
		t.Run(name, func(t *testing.T) {
			webAPIV1 = []byte(source)
			_, err := NewWebAuthorizationPolicy()
			var invalid pkg_errors.AuthenticationPolicyInvalidError
			if !errors.As(err, &invalid) {
				t.Fatalf("NewWebAuthorizationPolicy() error = %v", err)
			}
		})
	}
}
