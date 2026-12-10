// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.
package policy

import (
	"context"
	"reflect"
	"testing"

	"google.golang.org/grpc/metadata"

	"github.com/rapidaai/config"
	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/authentication/authorizer"
	"github.com/rapidaai/pkg/authentication/resolver"
	"github.com/rapidaai/pkg/clients"
	"github.com/rapidaai/pkg/types"
)

func TestWebVaultCredentialPolicyAllowsInternalAndPrivilegedUse(t *testing.T) {
	servicePolicy, err := NewWebAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}
	routePolicy, exists := servicePolicy.GRPCPolicy("/vault_api.VaultService/GetCredential")
	wantAlternatives := []authorizer.AlternativePolicy{
		{
			Actors: []authentication.IdentityType{
				authentication.IdentityUser, authentication.IdentityProjectCredential, authentication.IdentityService,
			},
			CallerServices: []authorizer.CallerServicePolicy{{Issuer: "internal", ActorID: 1}},
			Context:        authorizer.ContextProject,
			ProjectToken: &authorizer.ProjectTokenPolicy{
				Audience: authorizer.ProjectTokenAudienceRuntime,
				Binding:  authorizer.ProjectTokenBindingProject,
			},
			Authenticated: true,
		},
		{
			Actors:  []authentication.IdentityType{authentication.IdentityUser, authentication.IdentityProjectCredential},
			Context: authorizer.ContextProject,
			ProjectToken: &authorizer.ProjectTokenPolicy{
				Audience: authorizer.ProjectTokenAudienceManagement,
				Binding:  authorizer.ProjectTokenBindingProject,
			},
			Permissions: []authentication.PermissionKey{"project.provider_credentials.use"},
		},
	}
	if !exists || routePolicy.Authorization != authorizer.AuthorizationAnyOf ||
		!reflect.DeepEqual(routePolicy.AnyOf, wantAlternatives) || len(routePolicy.Actors) != 0 ||
		len(routePolicy.CallerServices) != 0 || routePolicy.Context != "" || routePolicy.ProjectToken != nil ||
		len(routePolicy.Permissions) != 0 {
		t.Fatalf("GetCredential policy = %#v, exists = %v", routePolicy, exists)
	}
	caller := authentication.ServiceActor{ID: 1, Issuer: "internal"}
	proof := authentication.Proof{
		Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal,
		Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "internal-key"},
	}
	tenant := authentication.Tenant{OrganizationID: 8, ProjectID: 9}
	delegated, err := authentication.NewDelegatedPrincipal(
		authentication.Identity{Type: authentication.IdentityUser, ID: 7}, caller, tenant, proof,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	runtimeProject, err := authentication.NewDelegatedPrincipal(
		authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 9}, caller, tenant, proof,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	service, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityService, ID: 1, Issuer: "internal"}, tenant, proof, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	privilegedForeignUser, err := authentication.NewDelegatedPrincipal(
		authentication.Identity{Type: authentication.IdentityUser, ID: 7},
		authentication.ServiceActor{ID: 9007, Issuer: "workflow-api"}, tenant, proof,
		[]authentication.PermissionKey{"project.provider_credentials.use"},
	)
	if err != nil {
		t.Fatal(err)
	}
	unprivilegedForeignUser, err := authentication.NewDelegatedPrincipal(
		authentication.Identity{Type: authentication.IdentityUser, ID: 7},
		authentication.ServiceActor{ID: 9007, Issuer: "workflow-api"}, tenant, proof, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	privilegedForeignProject, err := authentication.NewDelegatedPrincipal(
		authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 9},
		authentication.ServiceActor{ID: 9007, Issuer: "workflow-api"}, tenant, proof,
		[]authentication.PermissionKey{"project.provider_credentials.use"},
	)
	if err != nil {
		t.Fatal(err)
	}
	foreignService, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityService, ID: 9007, Issuer: "workflow-api"}, tenant,
		proof, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	incompleteTenant, err := authentication.NewDelegatedPrincipal(
		authentication.Identity{Type: authentication.IdentityUser, ID: 7}, caller,
		authentication.Tenant{OrganizationID: 8}, proof, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	organization, err := authentication.NewDelegatedPrincipal(
		authentication.Identity{Type: authentication.IdentityOrganizationCredential, ID: 8}, caller,
		authentication.Tenant{OrganizationID: 8}, proof, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	managementProject, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 9}, tenant,
		authentication.Proof{
			Method: authentication.AuthenticationProjectCredential, Audience: authentication.AudienceManagement,
			Reference: authentication.ProofReference{Type: authentication.ProofReferenceCredential, Value: "9"},
		}, []authentication.PermissionKey{"project.provider_credentials.use"},
	)
	if err != nil {
		t.Fatal(err)
	}
	managementProjectWithoutPermission, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 9}, tenant,
		authentication.Proof{
			Method: authentication.AuthenticationProjectCredential, Audience: authentication.AudienceManagement,
			Reference: authentication.ProofReference{Type: authentication.ProofReferenceCredential, Value: "9"},
		}, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	authorization := authorizer.RouteAuthorizer{}
	for _, candidate := range []struct {
		name        string
		caseComment string
		principal   authentication.Principal
	}{
		// Case: a trusted internal User does not need credential-use authority.
		{name: "internal user", caseComment: "internal User passes the authenticated caller branch", principal: delegated},
		// Case: a trusted internal runtime Project does not need credential-use authority.
		{name: "internal project", caseComment: "internal runtime Project passes with its delegated proof", principal: runtimeProject},
		// Case: a tenant-bound trusted Service is admitted directly.
		{name: "internal service", caseComment: "tenant-bound internal Service passes without subject permissions", principal: service},
		// Case: a direct User with credential-use authority passes the privileged branch.
		{name: "privileged user", caseComment: "User credential-use authority passes without an internal caller", principal: webPolicyUserPrincipal(t, tenant, "project.provider_credentials.use")},
		// Case: a delegated User with credential-use authority has the same actor-based admission.
		{name: "privileged delegated user", caseComment: "delegated User credential-use authority passes regardless of caller provenance", principal: privilegedForeignUser},
		// Case: a management Project with credential-use authority passes the privileged branch.
		{name: "privileged project", caseComment: "management Project proof and credential-use authority pass", principal: managementProject},
	} {
		t.Run(candidate.name, func(t *testing.T) {
			t.Log(candidate.caseComment)
			if err := authorization.Authorize(&candidate.principal, routePolicy); err != nil {
				t.Fatalf("eligible principal denied: %v", err)
			}
		})
	}
	for _, candidate := range []struct {
		name        string
		caseComment string
		principal   authentication.Principal
	}{
		// Case: an untrusted caller cannot use the permissionless internal branch.
		{name: "unprivileged foreign caller", caseComment: "foreign delegated User without credential-use is denied", principal: unprivilegedForeignUser},
		// Case: a foreign delegated Project cannot satisfy the management proof in the privileged branch.
		{name: "foreign project", caseComment: "foreign delegated Project with credential-use is denied", principal: privilegedForeignProject},
		// Case: only the configured internal Service can use the permissionless Service path.
		{name: "foreign service", caseComment: "non-internal Service is denied by both branches", principal: foreignService},
		// Case: exact Project context remains mandatory for internal callers.
		{name: "incomplete tenant", caseComment: "organization-only internal User is denied", principal: incompleteTenant},
		// Case: Organization credentials are not supported plaintext subjects.
		{name: "organization", caseComment: "Organization actor is denied by both branches", principal: organization},
		// Case: a direct User without credential-use cannot use either branch.
		{name: "unprivileged user", caseComment: "direct User without credential-use is denied", principal: webPolicyUserPrincipal(t, tenant)},
		// Case: a management Project without credential-use cannot use the privileged branch.
		{name: "unprivileged project", caseComment: "management Project without credential-use is denied", principal: managementProjectWithoutPermission},
	} {
		t.Run(candidate.name, func(t *testing.T) {
			t.Log(candidate.caseComment)
			if err := authorization.Authorize(&candidate.principal, routePolicy); err == nil {
				t.Fatal("ineligible principal allowed")
			}
		})
	}
	if err := authorization.Authorize(nil, routePolicy); err == nil {
		t.Fatal("missing Principal was allowed")
	}
}

func TestWebVaultCredentialPolicyKeepsConnectorFilesPermissionProtected(t *testing.T) {
	servicePolicy, err := NewWebAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}
	routePolicy, exists := servicePolicy.GRPCPolicy("/connect_api.ConnectService/GetConnectorFiles")
	wantActors := []authentication.IdentityType{authentication.IdentityUser, authentication.IdentityProjectCredential}
	wantPermissions := []authentication.PermissionKey{"project.provider_credentials.use"}
	if !exists || routePolicy.Authorization != authorizer.AuthorizationPermission ||
		!reflect.DeepEqual(routePolicy.Actors, wantActors) || routePolicy.Context != authorizer.ContextProject ||
		len(routePolicy.CallerServices) != 0 || routePolicy.ProjectToken == nil ||
		routePolicy.ProjectToken.Audience != authorizer.ProjectTokenAudienceManagement ||
		routePolicy.ProjectToken.Binding != authorizer.ProjectTokenBindingProject ||
		!reflect.DeepEqual(routePolicy.Permissions, wantPermissions) || len(routePolicy.AnyOf) != 0 {
		t.Fatalf("GetConnectorFiles policy = %#v, exists = %v", routePolicy, exists)
	}
}

func TestWebVaultCredentialPolicyAcceptsDebuggerAndWidgetInternalAssertions(t *testing.T) {
	servicePolicy, err := NewWebAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}
	routePolicy, exists := servicePolicy.GRPCPolicy("/vault_api.VaultService/GetCredential")
	if !exists {
		t.Fatal("GetCredential policy is missing")
	}
	tenant := authentication.Tenant{OrganizationID: 8, ProjectID: 9}
	principals := []struct {
		name        string
		caseComment string
		principal   authentication.Principal
	}{
		{
			name:        "debugger user",
			caseComment: "a debugger User with runtime invocation can use Vault only after trusted internal delegation",
			principal:   webPolicyUserPrincipal(t, tenant, "project.runtime.invoke"),
		},
		{
			name:        "widget project",
			caseComment: "a management-audience widget Project token becomes a delegated Service-assertion Principal before Vault authorization",
			principal:   runtimePolicyDirectProjectPrincipal(t, "project.runtime.invoke"),
		},
	}
	appConfig := &config.AppConfig{Secret: "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8="}
	client := clients.NewInternalClient(appConfig, "web-api", nil, nil)
	principalResolver := resolver.NewServicePrincipalResolver("web-api", appConfig.ServiceAuthenticationKey())
	authorization := authorizer.RouteAuthorizer{}

	for _, test := range principals {
		t.Run(test.name, func(t *testing.T) {
			t.Log(test.caseComment)
			if test.principal.Subject().Type == authentication.IdentityProjectCredential &&
				(test.principal.Proof().Method != authentication.AuthenticationProjectCredential ||
					test.principal.Proof().Audience != authentication.AudienceManagement) {
				t.Fatalf("widget proof = %+v", test.principal.Proof())
			}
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
			if err := authorization.Authorize(&delegated, routePolicy); err != nil {
				t.Fatalf("trusted internal Vault call denied: %v", err)
			}
		})
	}
}
