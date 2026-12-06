// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.
package policy

import (
	"testing"

	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/authentication/authorizer"
)

func TestWebVaultCredentialPolicyAllowsTrustedInternalRuntimeUse(t *testing.T) {
	servicePolicy, err := NewWebAuthorizationPolicy()
	if err != nil {
		t.Fatal(err)
	}
	routePolicy, exists := servicePolicy.GRPCPolicy("/vault_api.VaultService/GetCredential")
	if !exists || routePolicy.Authorization != authorizer.AuthorizationAnyOf || len(routePolicy.AnyOf) != 2 {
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
		[]authentication.PermissionKey{"project.provider_credentials.use"},
	)
	if err != nil {
		t.Fatal(err)
	}
	runtimeProject, err := authentication.NewDelegatedPrincipal(
		authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 9}, caller, tenant, proof,
		[]authentication.PermissionKey{"project.provider_credentials.use"},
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
	missingPermission, err := authentication.NewDelegatedPrincipal(
		authentication.Identity{Type: authentication.IdentityUser, ID: 7}, caller, tenant, proof, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := authentication.NewDelegatedPrincipal(
		authentication.Identity{Type: authentication.IdentityUser, ID: 7},
		authentication.ServiceActor{ID: 9007, Issuer: "workflow-api"}, tenant, proof,
		[]authentication.PermissionKey{"project.provider_credentials.use"},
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
	authorization := authorizer.RouteAuthorizer{}
	for name, principal := range map[string]authentication.Principal{
		"delegated user": delegated, "runtime project": runtimeProject, "service": service,
	} {
		if err := authorization.Authorize(&principal, routePolicy); err != nil {
			t.Fatalf("%s principal denied: %v", name, err)
		}
	}
	for name, principal := range map[string]authentication.Principal{
		"missing permission": missingPermission,
		"foreign caller":     foreign,
		"direct user":        webPolicyUserPrincipal(t, tenant, "project.provider_credentials.use"),
		"management project": managementProject,
	} {
		if err := authorization.Authorize(&principal, routePolicy); err == nil {
			t.Fatalf("%s principal allowed", name)
		}
	}
}
