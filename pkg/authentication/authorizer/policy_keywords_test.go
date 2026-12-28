// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package authorizer_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/authentication/authorizer"
	pkg_errors "github.com/rapidaai/pkg/errors"
)

// TestRoutePolicyKeywordBehavior documents how each valid policy keyword affects admission.
func TestRoutePolicyKeywordBehavior(t *testing.T) {
	routeAuthorizer := authorizer.RouteAuthorizer{}
	projectTenant := authentication.Tenant{OrganizationID: 8, ProjectID: 9}
	organizationTenant := authentication.Tenant{OrganizationID: 8}
	user := directUserPrincipal(t, projectTenant, "organization.projects.read", "project.resources.read", "project.resources.update")
	userWithProjectPermission := directUserPrincipal(t, projectTenant, "project.resources.read")
	userWithoutPermissions := directUserPrincipal(t, projectTenant)
	userWithoutProject := directUserPrincipal(t, organizationTenant)
	organization := directOrganizationPrincipal(t)
	project := directProjectPrincipalWithAuthorities(t, "project.resources.read")
	delegatedProject := delegatedProjectPrincipalWithAuthorities(t, "project.resources.read")
	service := directServicePrincipal(t, projectTenant)
	tenantlessService := directServicePrincipal(t, authentication.Tenant{})
	delegatedUser := delegatedUserPrincipalWithActor(t, projectTenant, authentication.ServiceActor{ID: 9007, Issuer: "workflow-api"}, "project.resources.read")
	wrongCallerUser := delegatedUserPrincipalWithActor(t, projectTenant, authentication.ServiceActor{ID: 9008, Issuer: "other-api"}, "project.resources.read")

	managementProjectToken := &authorizer.ProjectTokenPolicy{
		Audience: authorizer.ProjectTokenAudienceManagement,
		Binding:  authorizer.ProjectTokenBindingProject,
	}
	runtimeProjectToken := &authorizer.ProjectTokenPolicy{
		Audience: authorizer.ProjectTokenAudienceRuntime,
		Binding:  authorizer.ProjectTokenBindingProject,
	}
	tests := []struct {
		name        string
		caseComment string
		principal   *authentication.Principal
		policy      authorizer.RoutePolicy
		allow       bool
		disabled    bool
	}{
		// Case: public ignores the Principal because the route does not require authentication.
		{name: "public without principal", caseComment: "public admits an unauthenticated request", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationPublic}, allow: true},
		// Case: disabled always stops the request with the distinct disabled decision.
		{name: "disabled", caseComment: "disabled returns the disabled decision", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationDisabled}, disabled: true},
		// Case: authenticated requires a Principal even when it does not require permissions.
		{name: "authenticated without principal", caseComment: "authenticated denies a missing Principal", policy: authenticatedUserPolicy()},
		// Case: actors admits a Principal whose subject type appears in the actor list.
		{name: "matching actor", caseComment: "actors admits a listed User subject", principal: &user, policy: authenticatedUserPolicy(), allow: true},
		// Case: actors rejects a Principal whose subject type is absent from the actor list.
		{name: "wrong actor", caseComment: "actors rejects an unlisted Organization subject", principal: &organization, policy: authenticatedUserPolicy()},
		// Case: actors is an any-match list, so either listed subject type can pass.
		{name: "one of multiple actors", caseComment: "actors admits any one listed subject type", principal: &service, policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated, Actors: []authentication.IdentityType{authentication.IdentityUser, authentication.IdentityService}, Context: authorizer.ContextProject}, allow: true},
		// Case: user context admits a User without requiring organization or project tenancy.
		{name: "user context", caseComment: "user context checks only the User subject type", principal: principalAddress(directUserPrincipal(t, authentication.Tenant{})), policy: authenticatedUserPolicy(), allow: true},
		// Case: user context rejects a listed non-User actor even when its credential is otherwise valid.
		{name: "user context wrong actor", caseComment: "user context rejects non-User subjects", principal: &project, policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated, Actors: []authentication.IdentityType{authentication.IdentityProjectCredential}, Context: authorizer.ContextUser, ProjectToken: managementProjectToken}},
		// Case: organization context admits a User with an organization tenant.
		{name: "organization context user", caseComment: "organization context admits a tenant-bound User", principal: &user, policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated, Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextOrganization}, allow: true},
		// Case: organization context admits an Organization credential with its organization tenant.
		{name: "organization context credential", caseComment: "organization context admits an Organization credential", principal: &organization, policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated, Actors: []authentication.IdentityType{authentication.IdentityOrganizationCredential}, Context: authorizer.ContextOrganization}, allow: true},
		// Case: organization context rejects a subject without an organization tenant.
		{name: "organization context missing tenant", caseComment: "organization context requires an organization tenant", principal: principalAddress(directUserPrincipal(t, authentication.Tenant{})), policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated, Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextOrganization}},
		// Case: organization context rejects a Project credential even when it has an organization tenant.
		{name: "organization context wrong actor", caseComment: "organization context rejects Project subjects", principal: &project, policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated, Actors: []authentication.IdentityType{authentication.IdentityProjectCredential}, Context: authorizer.ContextOrganization, ProjectToken: managementProjectToken}},
		// Case: project context admits a User with both organization and project tenancy.
		{name: "project context user", caseComment: "project context admits a project-bound User", principal: &user, policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated, Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextProject}, allow: true},
		// Case: project context admits a Project credential that satisfies its token predicate.
		{name: "project context credential", caseComment: "project context admits a project-bound Project credential", principal: &project, policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated, Actors: []authentication.IdentityType{authentication.IdentityProjectCredential}, Context: authorizer.ContextProject, ProjectToken: managementProjectToken}, allow: true},
		// Case: project context admits a Service with both organization and project tenancy.
		{name: "project context service", caseComment: "project context admits a project-bound Service", principal: &service, policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated, Actors: []authentication.IdentityType{authentication.IdentityService}, Context: authorizer.ContextProject}, allow: true},
		// Case: project context rejects a User that has no selected project.
		{name: "project context missing project", caseComment: "project context requires both organization and project tenancy", principal: &userWithoutProject, policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated, Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextProject}},
		// Case: project context rejects an Organization credential even when its organization matches.
		{name: "project context wrong actor", caseComment: "project context rejects Organization subjects", principal: &organization, policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated, Actors: []authentication.IdentityType{authentication.IdentityOrganizationCredential}, Context: authorizer.ContextProject}},
		// Case: service context admits only a direct, tenantless Service with a matching caller entry.
		{name: "service context", caseComment: "service context admits a direct tenantless Service", principal: &tenantlessService, policy: serviceContextPolicy(), allow: true},
		// Case: service context rejects an otherwise valid Service when it carries tenant state.
		{name: "service context with tenant", caseComment: "service context rejects tenant-bound Services", principal: &service, policy: serviceContextPolicy()},
		// Case: permission admits a Principal that owns every required permission.
		{name: "all permissions", caseComment: "permissions uses all-of semantics", principal: &user, policy: projectPermissionPolicy("project.resources.read", "project.resources.update"), allow: true},
		// Case: permission rejects a Principal missing one permission from the required list.
		{name: "one permission missing", caseComment: "permissions rejects a partial all-of match", principal: &project, policy: projectPermissionPolicy("project.resources.read", "project.resources.update")},
		// Case: permission rejects a Principal that has none of the required authorities.
		{name: "all permissions missing", caseComment: "permissions rejects a Principal with no matching authority", principal: &userWithoutPermissions, policy: projectPermissionPolicy("project.resources.read")},
		// Case: project context can require an organization-scoped permission for project work.
		{name: "organization permission in project context", caseComment: "project context accepts organization-scoped permission keys", principal: &user, policy: projectPermissionPolicy("organization.projects.read"), allow: true},
		// Case: caller_services admits a delegated subject asserted by the named immediate Service.
		{name: "matching caller service", caseComment: "caller_services admits the matching delegated caller", principal: &delegatedUser, policy: delegatedProjectPolicy(), allow: true},
		// Case: caller_services rejects a direct subject because it has no delegated Service caller.
		{name: "direct subject without caller", caseComment: "caller_services rejects a direct User", principal: &user, policy: delegatedProjectPolicy()},
		// Case: caller_services requires both issuer and actor ID to match one entry.
		{name: "wrong caller service", caseComment: "caller_services rejects a different issuer and actor ID", principal: &wrongCallerUser, policy: delegatedProjectPolicy()},
		// Case: a management project_token admits a direct management Project credential.
		{name: "management project token", caseComment: "management project_token admits direct management proof", principal: &project, policy: projectTokenPolicy(managementProjectToken), allow: true},
		// Case: a management project_token rejects a delegated runtime Project credential.
		{name: "management project token with runtime proof", caseComment: "management project_token rejects delegated runtime proof", principal: &delegatedProject, policy: projectTokenPolicy(managementProjectToken)},
		// Case: a runtime project_token also admits the stronger direct management proof.
		{name: "runtime project token with management proof", caseComment: "runtime project_token admits direct management proof", principal: &project, policy: projectTokenPolicy(runtimeProjectToken), allow: true},
		// Case: a runtime project_token admits a delegated runtime Project credential.
		{name: "runtime project token", caseComment: "runtime project_token admits delegated internal proof", principal: &delegatedProject, policy: projectTokenPolicy(runtimeProjectToken), allow: true},
		// Case: project_token is conditional and does not constrain a User in the same actor list.
		{name: "project token with user actor", caseComment: "project_token applies only to Project subjects", principal: &user, policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated, Actors: []authentication.IdentityType{authentication.IdentityUser, authentication.IdentityProjectCredential}, Context: authorizer.ContextProject, ProjectToken: managementProjectToken}, allow: true},
		// Case: any_of admits the request when only its first complete branch matches.
		{name: "any of first branch", caseComment: "any_of admits a complete first-branch match", principal: &user, policy: twoPermissionAlternatives(), allow: true},
		// Case: any_of admits the request when only its second complete branch matches.
		{name: "any of second branch", caseComment: "any_of admits a complete second-branch match", principal: &project, policy: twoPermissionAlternatives(), allow: true},
		// Case: any_of admits the request when more than one complete branch matches.
		{name: "any of multiple branches", caseComment: "any_of permits multiple matching branches", principal: principalAddress(directUserPrincipal(t, projectTenant, "organization.projects.read", "project.resources.read")), policy: twoUserPermissionAlternatives(), allow: true},
		// Case: any_of rejects the request when no individual branch matches completely.
		{name: "any of no complete branch", caseComment: "any_of does not combine predicates across branches", principal: &userWithoutPermissions, policy: twoPermissionAlternatives()},
		// Case: any_of cannot combine the actor from one branch with permission from another branch.
		{name: "any of split actor and permission", caseComment: "any_of requires one branch to satisfy every predicate", principal: &userWithProjectPermission, policy: twoPermissionAlternatives()},
		// Case: any_of supports an authenticated branch with no permission predicate.
		{name: "any of authenticated branch", caseComment: "any_of admits a complete authenticated branch", principal: &organization, policy: authenticatedAlternativePolicy(), allow: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.caseComment == "" {
				t.Fatal("test case is missing its contract comment")
			}
			t.Log(test.caseComment)
			err := routeAuthorizer.Authorize(test.principal, test.policy)
			if test.disabled {
				var disabled pkg_errors.RouteAuthorizationDisabledError
				if !errors.As(err, &disabled) {
					t.Fatalf("Authorize() error = %v, want disabled", err)
				}
				return
			}
			if test.allow && err != nil {
				t.Fatalf("Authorize() error = %v", err)
			}
			if !test.allow {
				var denied pkg_errors.RouteAuthorizationDeniedError
				if !errors.As(err, &denied) {
					t.Fatalf("Authorize() error = %v, want denied", err)
				}
			}
		})
	}
}

// TestRoutePolicyKeywordValidation documents every accepted and rejected keyword shape.
func TestRoutePolicyKeywordValidation(t *testing.T) {
	projectToken := &authorizer.ProjectTokenPolicy{Audience: authorizer.ProjectTokenAudienceManagement, Binding: authorizer.ProjectTokenBindingProject}
	authenticatedAlternative := authorizer.AlternativePolicy{Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextUser, Authenticated: true}
	permissionAlternative := authorizer.AlternativePolicy{Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextProject, Permissions: []authentication.PermissionKey{"project.resources.read"}}
	invalidUTF8 := authentication.PermissionKey(string([]byte{0xff}))

	tests := []struct {
		name        string
		caseComment string
		policy      authorizer.RoutePolicy
		valid       bool
	}{
		// Case: public is valid only when it has no authorization predicates.
		{name: "public", caseComment: "public accepts an empty policy body", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationPublic}, valid: true},
		// Case: public cannot add actor restrictions because it must remain unconditional.
		{name: "public with actors", caseComment: "public rejects actors", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationPublic, Actors: []authentication.IdentityType{authentication.IdentityUser}}},
		// Case: public cannot add caller restrictions because it must remain unconditional.
		{name: "public with callers", caseComment: "public rejects caller_services", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationPublic, CallerServices: []authorizer.CallerServicePolicy{{Issuer: "internal", ActorID: 1}}}},
		// Case: public cannot add context because it must remain unconditional.
		{name: "public with context", caseComment: "public rejects context", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationPublic, Context: authorizer.ContextUser}},
		// Case: public cannot add a Project-token predicate because it must remain unconditional.
		{name: "public with project token", caseComment: "public rejects project_token", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationPublic, ProjectToken: projectToken}},
		// Case: public cannot add permission predicates because it must remain unconditional.
		{name: "public with permissions", caseComment: "public rejects permissions", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationPublic, Permissions: []authentication.PermissionKey{"project.resources.read"}}},
		// Case: public cannot add alternatives because it must remain unconditional.
		{name: "public with alternatives", caseComment: "public rejects any_of", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationPublic, AnyOf: []authorizer.AlternativePolicy{authenticatedAlternative}}},
		// Case: disabled is valid only when it has no authorization predicates.
		{name: "disabled", caseComment: "disabled accepts an empty policy body", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationDisabled}, valid: true},
		// Case: disabled cannot carry an actor predicate because no request may reach the handler.
		{name: "disabled with actors", caseComment: "disabled rejects actors", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationDisabled, Actors: []authentication.IdentityType{authentication.IdentityUser}}},
		// Case: disabled cannot carry a caller predicate because no request may reach the handler.
		{name: "disabled with callers", caseComment: "disabled rejects caller_services", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationDisabled, CallerServices: []authorizer.CallerServicePolicy{{Issuer: "internal", ActorID: 1}}}},
		// Case: disabled cannot carry context because no request may reach the handler.
		{name: "disabled with context", caseComment: "disabled rejects context", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationDisabled, Context: authorizer.ContextUser}},
		// Case: disabled cannot carry a Project-token predicate because no request may reach the handler.
		{name: "disabled with project token", caseComment: "disabled rejects project_token", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationDisabled, ProjectToken: projectToken}},
		// Case: disabled cannot carry permissions because no request may reach the handler.
		{name: "disabled with permissions", caseComment: "disabled rejects permissions", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationDisabled, Permissions: []authentication.PermissionKey{"project.resources.read"}}},
		// Case: disabled cannot carry alternatives because no request may reach the handler.
		{name: "disabled with alternatives", caseComment: "disabled rejects any_of", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationDisabled, AnyOf: []authorizer.AlternativePolicy{authenticatedAlternative}}},
		// Case: unknown authorization values fail closed.
		{name: "unknown authorization", caseComment: "authorization rejects unknown values", policy: authorizer.RoutePolicy{Authorization: "unknown"}},
		// Case: authenticated accepts actors and a concrete context without permissions.
		{name: "authenticated", caseComment: "authenticated accepts actors plus context", policy: authenticatedUserPolicy(), valid: true},
		// Case: authenticated requires at least one actor.
		{name: "authenticated without actors", caseComment: "authenticated requires actors", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated, Context: authorizer.ContextUser}},
		// Case: actors rejects identity types outside the supported Principal types.
		{name: "unknown actor", caseComment: "actors rejects unknown identity types", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated, Actors: []authentication.IdentityType{"robot"}, Context: authorizer.ContextUser}},
		// Case: actors rejects duplicates so the policy has one canonical meaning.
		{name: "duplicate actor", caseComment: "actors rejects duplicate identity types", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated, Actors: []authentication.IdentityType{authentication.IdentityUser, authentication.IdentityUser}, Context: authorizer.ContextUser}},
		// Case: authenticated requires one concrete context.
		{name: "authenticated without context", caseComment: "authenticated requires context", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated, Actors: []authentication.IdentityType{authentication.IdentityUser}}},
		// Case: context rejects values outside user, organization, project, and service.
		{name: "unknown context", caseComment: "context rejects unknown values", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated, Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: "workspace"}},
		// Case: authenticated cannot carry permissions because that is a different authorization mode.
		{name: "authenticated with permissions", caseComment: "authenticated rejects permissions", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated, Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextProject, Permissions: []authentication.PermissionKey{"project.resources.read"}}},
		// Case: authenticated cannot carry any_of because alternatives are a different authorization mode.
		{name: "authenticated with alternatives", caseComment: "authenticated rejects any_of", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated, Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextUser, AnyOf: []authorizer.AlternativePolicy{authenticatedAlternative}}},
		// Case: permission accepts one or more valid permission keys.
		{name: "permission", caseComment: "permission accepts a non-empty valid permission list", policy: projectPermissionPolicy("project.resources.read"), valid: true},
		// Case: permission requires at least one permission key.
		{name: "permission without keys", caseComment: "permission requires permissions", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationPermission, Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextProject}},
		// Case: permission is not supported for user context because user-scoped keys do not exist.
		{name: "permission in user context", caseComment: "permission rejects user context", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationPermission, Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextUser, Permissions: []authentication.PermissionKey{"project.resources.read"}}},
		// Case: permission is not supported for service context because service-scoped keys do not exist.
		{name: "permission in service context", caseComment: "permission rejects service context", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationPermission, Actors: []authentication.IdentityType{authentication.IdentityService}, CallerServices: []authorizer.CallerServicePolicy{{Issuer: "internal", ActorID: 1}}, Context: authorizer.ContextService, Permissions: []authentication.PermissionKey{"project.resources.read"}}},
		// Case: organization context accepts only organization-scoped permission keys.
		{name: "project key in organization context", caseComment: "organization context rejects project permission keys", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationPermission, Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextOrganization, Permissions: []authentication.PermissionKey{"project.resources.read"}}},
		// Case: project context accepts both project-scoped and organization-scoped permission keys.
		{name: "organization key in project context", caseComment: "project context accepts organization permission keys", policy: projectPermissionPolicy("organization.projects.read"), valid: true},
		// Case: permission keys must use an accepted scope prefix.
		{name: "unknown permission scope", caseComment: "permissions rejects unknown scope prefixes", policy: projectPermissionPolicy("workspace.resources.read")},
		// Case: permission keys cannot be blank.
		{name: "blank permission", caseComment: "permissions rejects blank keys", policy: projectPermissionPolicy("")},
		// Case: permission keys cannot contain leading or trailing space.
		{name: "spaced permission", caseComment: "permissions rejects surrounding whitespace", policy: projectPermissionPolicy(" project.resources.read")},
		// Case: permission keys cannot contain a NUL byte.
		{name: "nul permission", caseComment: "permissions rejects NUL bytes", policy: projectPermissionPolicy("project.resources.read\x00")},
		// Case: permission keys must be valid UTF-8.
		{name: "invalid utf8 permission", caseComment: "permissions rejects invalid UTF-8", policy: projectPermissionPolicy(invalidUTF8)},
		// Case: permission keys cannot be duplicated.
		{name: "duplicate permission", caseComment: "permissions rejects duplicate keys", policy: projectPermissionPolicy("project.resources.read", "project.resources.read")},
		// Case: an authenticated Project policy requires an explicit proof predicate.
		{name: "authenticated project without token", caseComment: "authenticated rejects a Project actor without project_token", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated, Actors: []authentication.IdentityType{authentication.IdentityProjectCredential}, Context: authorizer.ContextProject}},
		// Case: a Project permission policy requires an explicit proof predicate.
		{name: "project permission without token", caseComment: "permission rejects a Project actor without project_token", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationPermission, Actors: []authentication.IdentityType{authentication.IdentityProjectCredential}, Context: authorizer.ContextProject, Permissions: []authentication.PermissionKey{"project.resources.read"}}},
		// Case: project_token is forbidden when the actor list contains no Project subject.
		{name: "project token without actor", caseComment: "project_token requires a Project actor", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated, Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextProject, ProjectToken: projectToken}},
		// Case: a valid Project actor and project_token pair is accepted.
		{name: "project actor with token", caseComment: "Project actors accept a complete project_token", policy: projectTokenPolicy(projectToken), valid: true},
		// Case: project_token accepts only management or runtime audiences.
		{name: "unknown project token audience", caseComment: "project_token rejects unknown audiences", policy: projectTokenPolicy(&authorizer.ProjectTokenPolicy{Audience: "public", Binding: authorizer.ProjectTokenBindingProject})},
		// Case: project_token currently requires project binding.
		{name: "unknown project token binding", caseComment: "project_token rejects unknown bindings", policy: projectTokenPolicy(&authorizer.ProjectTokenPolicy{Audience: authorizer.ProjectTokenAudienceManagement, Binding: "organization"})},
		// Case: caller_services accepts a nonblank issuer and positive signed-range actor ID.
		{name: "caller service", caseComment: "caller_services accepts a valid issuer and actor ID", policy: delegatedProjectPolicy(), valid: true},
		// Case: caller_services rejects a blank issuer.
		{name: "blank caller issuer", caseComment: "caller_services rejects blank issuers", policy: policyWithCaller(authorizer.CallerServicePolicy{Issuer: "", ActorID: 9007})},
		// Case: caller_services rejects leading or trailing space in an issuer.
		{name: "spaced caller issuer", caseComment: "caller_services rejects surrounding whitespace", policy: policyWithCaller(authorizer.CallerServicePolicy{Issuer: " internal", ActorID: 9007})},
		// Case: caller_services rejects a NUL byte in an issuer.
		{name: "nul caller issuer", caseComment: "caller_services rejects NUL bytes", policy: policyWithCaller(authorizer.CallerServicePolicy{Issuer: "internal\x00", ActorID: 9007})},
		// Case: caller_services rejects actor ID zero.
		{name: "zero caller actor", caseComment: "caller_services requires a positive actor ID", policy: policyWithCaller(authorizer.CallerServicePolicy{Issuer: "internal", ActorID: 0})},
		// Case: caller_services rejects IDs above the supported signed range.
		{name: "large caller actor", caseComment: "caller_services rejects actor IDs above MaxInt64", policy: policyWithCaller(authorizer.CallerServicePolicy{Issuer: "internal", ActorID: uint64(1) << 63})},
		// Case: caller_services rejects duplicate caller entries.
		{name: "duplicate caller", caseComment: "caller_services rejects duplicate entries", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated, Actors: []authentication.IdentityType{authentication.IdentityUser}, CallerServices: []authorizer.CallerServicePolicy{{Issuer: "internal", ActorID: 1}, {Issuer: "internal", ActorID: 1}}, Context: authorizer.ContextProject}},
		// Case: service context requires exactly the Service actor.
		{name: "service context wrong actor", caseComment: "service context rejects non-Service actors", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated, Actors: []authentication.IdentityType{authentication.IdentityUser}, CallerServices: []authorizer.CallerServicePolicy{{Issuer: "internal", ActorID: 1}}, Context: authorizer.ContextService}},
		// Case: service context cannot mix Service with another actor.
		{name: "service context multiple actors", caseComment: "service context requires exactly one Service actor", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated, Actors: []authentication.IdentityType{authentication.IdentityService, authentication.IdentityUser}, CallerServices: []authorizer.CallerServicePolicy{{Issuer: "internal", ActorID: 1}}, Context: authorizer.ContextService}},
		// Case: service context requires an explicit caller allowlist.
		{name: "service context without caller", caseComment: "service context requires caller_services", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAuthenticated, Actors: []authentication.IdentityType{authentication.IdentityService}, Context: authorizer.ContextService}},
		// Case: any_of accepts a complete permission alternative.
		{name: "any of permission", caseComment: "any_of accepts permission alternatives", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAnyOf, AnyOf: []authorizer.AlternativePolicy{permissionAlternative}}, valid: true},
		// Case: any_of accepts a complete authenticated alternative.
		{name: "any of authenticated", caseComment: "any_of accepts authenticated alternatives", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAnyOf, AnyOf: []authorizer.AlternativePolicy{authenticatedAlternative}}, valid: true},
		// Case: any_of requires at least one alternative.
		{name: "any of empty", caseComment: "any_of requires alternatives", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAnyOf}},
		// Case: any_of owns actor predicates inside each alternative, not at the parent.
		{name: "any of with parent actors", caseComment: "any_of rejects parent actors", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAnyOf, Actors: []authentication.IdentityType{authentication.IdentityUser}, AnyOf: []authorizer.AlternativePolicy{authenticatedAlternative}}},
		// Case: any_of owns caller predicates inside each alternative, not at the parent.
		{name: "any of with parent callers", caseComment: "any_of rejects parent caller_services", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAnyOf, CallerServices: []authorizer.CallerServicePolicy{{Issuer: "internal", ActorID: 1}}, AnyOf: []authorizer.AlternativePolicy{authenticatedAlternative}}},
		// Case: any_of owns context inside each alternative, not at the parent.
		{name: "any of with parent context", caseComment: "any_of rejects parent context", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAnyOf, Context: authorizer.ContextUser, AnyOf: []authorizer.AlternativePolicy{authenticatedAlternative}}},
		// Case: any_of owns project_token inside each alternative, not at the parent.
		{name: "any of with parent project token", caseComment: "any_of rejects parent project_token", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAnyOf, ProjectToken: projectToken, AnyOf: []authorizer.AlternativePolicy{authenticatedAlternative}}},
		// Case: any_of owns permissions inside each alternative, not at the parent.
		{name: "any of with parent permissions", caseComment: "any_of rejects parent permissions", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAnyOf, Permissions: []authentication.PermissionKey{"project.resources.read"}, AnyOf: []authorizer.AlternativePolicy{authenticatedAlternative}}},
		// Case: any_of rejects duplicate alternatives because they add no distinct path.
		{name: "any of duplicate alternatives", caseComment: "any_of rejects duplicate branches", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAnyOf, AnyOf: []authorizer.AlternativePolicy{authenticatedAlternative, authenticatedAlternative}}},
		// Case: an alternative requires at least one actor.
		{name: "alternative without actors", caseComment: "any_of alternatives require actors", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAnyOf, AnyOf: []authorizer.AlternativePolicy{{Context: authorizer.ContextUser, Authenticated: true}}}},
		// Case: an alternative requires a concrete context.
		{name: "alternative without context", caseComment: "any_of alternatives require context", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAnyOf, AnyOf: []authorizer.AlternativePolicy{{Actors: []authentication.IdentityType{authentication.IdentityUser}, Authenticated: true}}}},
		// Case: an alternative cannot be both authenticated-only and permission-protected.
		{name: "alternative mixes modes", caseComment: "any_of alternatives reject authenticated plus permissions", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAnyOf, AnyOf: []authorizer.AlternativePolicy{{Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextProject, Authenticated: true, Permissions: []authentication.PermissionKey{"project.resources.read"}}}}},
		// Case: an alternative must select either authenticated-only or permission-protected behavior.
		{name: "alternative without mode", caseComment: "any_of alternatives require authenticated or permissions", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAnyOf, AnyOf: []authorizer.AlternativePolicy{{Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextProject}}}},
		// Case: an authenticated Project alternative requires an explicit proof predicate.
		{name: "authenticated project alternative without token", caseComment: "any_of rejects an authenticated Project alternative without project_token", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAnyOf, AnyOf: []authorizer.AlternativePolicy{{Actors: []authentication.IdentityType{authentication.IdentityProjectCredential}, Context: authorizer.ContextProject, Authenticated: true}}}},
		// Case: a Project permission alternative requires an explicit proof predicate.
		{name: "project permission alternative without token", caseComment: "any_of rejects a Project permission alternative without project_token", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAnyOf, AnyOf: []authorizer.AlternativePolicy{{Actors: []authentication.IdentityType{authentication.IdentityProjectCredential}, Context: authorizer.ContextProject, Permissions: []authentication.PermissionKey{"project.resources.read"}}}}},
		// Case: an alternative cannot carry project_token without a Project actor.
		{name: "alternative project token without actor", caseComment: "any_of project_token requires a Project actor", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAnyOf, AnyOf: []authorizer.AlternativePolicy{{Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextProject, ProjectToken: projectToken, Authenticated: true}}}},
		// Case: an alternative rejects malformed project_token values.
		{name: "alternative malformed project token", caseComment: "any_of project_token rejects unknown audiences", policy: authorizer.RoutePolicy{Authorization: authorizer.AuthorizationAnyOf, AnyOf: []authorizer.AlternativePolicy{{Actors: []authentication.IdentityType{authentication.IdentityProjectCredential}, Context: authorizer.ContextProject, ProjectToken: &authorizer.ProjectTokenPolicy{Audience: "public", Binding: authorizer.ProjectTokenBindingProject}, Authenticated: true}}}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.caseComment == "" {
				t.Fatal("test case is missing its contract comment")
			}
			t.Log(test.caseComment)
			err := test.policy.Validate()
			if test.valid && err != nil {
				t.Fatalf("Validate() error = %v", err)
			}
			if !test.valid && err == nil {
				t.Fatal("Validate() accepted an invalid policy")
			}
		})
	}
}

// TestRoutePolicySnapshotDetachesEveryKeyword verifies that lookup snapshots cannot mutate policy state.
func TestRoutePolicySnapshotDetachesEveryKeyword(t *testing.T) {
	// Case: a valid permission policy detaches every top-level slice and pointer.
	permissionPolicy := authorizer.RoutePolicy{
		Authorization:  authorizer.AuthorizationPermission,
		Actors:         []authentication.IdentityType{authentication.IdentityUser},
		CallerServices: []authorizer.CallerServicePolicy{{Issuer: "internal", ActorID: 1}},
		Context:        authorizer.ContextProject,
		ProjectToken: &authorizer.ProjectTokenPolicy{
			Audience: authorizer.ProjectTokenAudienceRuntime,
			Binding:  authorizer.ProjectTokenBindingProject,
		},
		Permissions: []authentication.PermissionKey{"project.resources.read"},
	}
	permissionPolicy.Actors = append(permissionPolicy.Actors, authentication.IdentityProjectCredential)
	if err := permissionPolicy.Validate(); err != nil {
		t.Fatalf("permission policy is invalid: %v", err)
	}
	wantPermissionPolicy := permissionPolicy.Snapshot()
	permissionSnapshot := permissionPolicy.Snapshot()
	permissionSnapshot.Actors[0] = authentication.IdentityService
	permissionSnapshot.CallerServices[0].ActorID = 2
	permissionSnapshot.ProjectToken.Audience = authorizer.ProjectTokenAudienceManagement
	permissionSnapshot.Permissions[0] = "project.resources.delete"
	if !reflect.DeepEqual(permissionPolicy, wantPermissionPolicy) {
		t.Fatalf("Snapshot() retained top-level policy storage: got %#v, want %#v", permissionPolicy, wantPermissionPolicy)
	}

	// Case: a valid any_of policy detaches every slice and pointer inside each alternative.
	alternativePolicy := authorizer.RoutePolicy{
		Authorization: authorizer.AuthorizationAnyOf,
		AnyOf: []authorizer.AlternativePolicy{{
			Actors:         []authentication.IdentityType{authentication.IdentityUser},
			CallerServices: []authorizer.CallerServicePolicy{{Issuer: "workflow-api", ActorID: 9007}},
			Context:        authorizer.ContextProject,
			Permissions:    []authentication.PermissionKey{"project.resources.update"},
		}, {
			Actors:  []authentication.IdentityType{authentication.IdentityProjectCredential},
			Context: authorizer.ContextProject,
			ProjectToken: &authorizer.ProjectTokenPolicy{
				Audience: authorizer.ProjectTokenAudienceManagement,
				Binding:  authorizer.ProjectTokenBindingProject,
			},
			Authenticated: true,
		}},
	}
	if err := alternativePolicy.Validate(); err != nil {
		t.Fatalf("any_of policy is invalid: %v", err)
	}
	wantAlternativePolicy := alternativePolicy.Snapshot()
	alternativeSnapshot := alternativePolicy.Snapshot()
	alternativeSnapshot.AnyOf[0].Actors[0] = authentication.IdentityService
	alternativeSnapshot.AnyOf[0].CallerServices[0].ActorID = 9008
	alternativeSnapshot.AnyOf[0].Permissions[0] = "project.resources.create"
	alternativeSnapshot.AnyOf[1].Actors[0] = authentication.IdentityUser
	alternativeSnapshot.AnyOf[1].ProjectToken.Audience = authorizer.ProjectTokenAudienceRuntime
	if !reflect.DeepEqual(alternativePolicy, wantAlternativePolicy) {
		t.Fatalf("Snapshot() retained alternative policy storage: got %#v, want %#v", alternativePolicy, wantAlternativePolicy)
	}
}

func authenticatedUserPolicy() authorizer.RoutePolicy {
	return authorizer.RoutePolicy{
		Authorization: authorizer.AuthorizationAuthenticated,
		Actors:        []authentication.IdentityType{authentication.IdentityUser},
		Context:       authorizer.ContextUser,
	}
}

func projectPermissionPolicy(permissions ...authentication.PermissionKey) authorizer.RoutePolicy {
	return authorizer.RoutePolicy{
		Authorization: authorizer.AuthorizationPermission,
		Actors:        []authentication.IdentityType{authentication.IdentityUser, authentication.IdentityProjectCredential},
		Context:       authorizer.ContextProject,
		ProjectToken: &authorizer.ProjectTokenPolicy{
			Audience: authorizer.ProjectTokenAudienceRuntime,
			Binding:  authorizer.ProjectTokenBindingProject,
		},
		Permissions: permissions,
	}
}

func projectTokenPolicy(projectToken *authorizer.ProjectTokenPolicy) authorizer.RoutePolicy {
	return authorizer.RoutePolicy{
		Authorization: authorizer.AuthorizationAuthenticated,
		Actors:        []authentication.IdentityType{authentication.IdentityProjectCredential},
		Context:       authorizer.ContextProject,
		ProjectToken:  projectToken,
	}
}

func serviceContextPolicy() authorizer.RoutePolicy {
	return authorizer.RoutePolicy{
		Authorization:  authorizer.AuthorizationAuthenticated,
		Actors:         []authentication.IdentityType{authentication.IdentityService},
		CallerServices: []authorizer.CallerServicePolicy{{Issuer: "workflow-api", ActorID: 9007}},
		Context:        authorizer.ContextService,
	}
}

func delegatedProjectPolicy() authorizer.RoutePolicy {
	return authorizer.RoutePolicy{
		Authorization:  authorizer.AuthorizationPermission,
		Actors:         []authentication.IdentityType{authentication.IdentityUser},
		CallerServices: []authorizer.CallerServicePolicy{{Issuer: "workflow-api", ActorID: 9007}},
		Context:        authorizer.ContextProject,
		Permissions:    []authentication.PermissionKey{"project.resources.read"},
	}
}

func policyWithCaller(caller authorizer.CallerServicePolicy) authorizer.RoutePolicy {
	policy := delegatedProjectPolicy()
	policy.CallerServices = []authorizer.CallerServicePolicy{caller}
	return policy
}

func twoPermissionAlternatives() authorizer.RoutePolicy {
	return authorizer.RoutePolicy{
		Authorization: authorizer.AuthorizationAnyOf,
		AnyOf: []authorizer.AlternativePolicy{
			{
				Actors:      []authentication.IdentityType{authentication.IdentityUser},
				Context:     authorizer.ContextProject,
				Permissions: []authentication.PermissionKey{"organization.projects.read"},
			},
			{
				Actors:  []authentication.IdentityType{authentication.IdentityProjectCredential},
				Context: authorizer.ContextProject,
				ProjectToken: &authorizer.ProjectTokenPolicy{
					Audience: authorizer.ProjectTokenAudienceRuntime,
					Binding:  authorizer.ProjectTokenBindingProject,
				},
				Permissions: []authentication.PermissionKey{"project.resources.read"},
			},
		},
	}
}

func twoUserPermissionAlternatives() authorizer.RoutePolicy {
	return authorizer.RoutePolicy{
		Authorization: authorizer.AuthorizationAnyOf,
		AnyOf: []authorizer.AlternativePolicy{
			{Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextProject, Permissions: []authentication.PermissionKey{"organization.projects.read"}},
			{Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextProject, Permissions: []authentication.PermissionKey{"project.resources.read"}},
		},
	}
}

func authenticatedAlternativePolicy() authorizer.RoutePolicy {
	return authorizer.RoutePolicy{
		Authorization: authorizer.AuthorizationAnyOf,
		AnyOf: []authorizer.AlternativePolicy{
			{Actors: []authentication.IdentityType{authentication.IdentityOrganizationCredential}, Context: authorizer.ContextOrganization, Authenticated: true},
			{Actors: []authentication.IdentityType{authentication.IdentityUser}, Context: authorizer.ContextProject, Permissions: []authentication.PermissionKey{"project.resources.read"}},
		},
	}
}

func principalAddress(principal authentication.Principal) *authentication.Principal {
	return &principal
}

func delegatedUserPrincipalWithActor(t *testing.T, tenant authentication.Tenant, actor authentication.ServiceActor, authorities ...authentication.PermissionKey) authentication.Principal {
	t.Helper()
	principal, err := authentication.NewDelegatedPrincipal(
		authentication.Identity{Type: authentication.IdentityUser, ID: 11},
		actor,
		tenant,
		authentication.Proof{Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal, Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "key-1"}},
		authorities,
	)
	if err != nil {
		t.Fatal(err)
	}
	return principal
}

func delegatedProjectPrincipalWithAuthorities(t *testing.T, authorities ...authentication.PermissionKey) authentication.Principal {
	t.Helper()
	principal, err := authentication.NewDelegatedPrincipal(
		authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 12},
		authentication.ServiceActor{ID: 9007, Issuer: "workflow-api"},
		authentication.Tenant{OrganizationID: 8, ProjectID: 9},
		authentication.Proof{Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal, Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "key-1"}},
		authorities,
	)
	if err != nil {
		t.Fatal(err)
	}
	return principal
}
