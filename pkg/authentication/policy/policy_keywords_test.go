// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package policy

import (
	"reflect"
	"testing"

	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/authentication/authorizer"
)

// TestAuthorizationPolicyKeywordSchema documents the exact YAML spelling and decoded meaning of every policy keyword.
func TestAuthorizationPolicyKeywordSchema(t *testing.T) {
	// Case: one any_of policy exercises actors, caller_services, context, project_token, authenticated, and permissions.
	source := []byte(`version: 1
deployable: keyword-test
grpc:
  /keyword.Test/Authorize:
    authorization: any_of
    any_of:
      - actors:
          - user
        caller_services:
          - issuer: internal
            actor_id: 1
        context: project
        permissions:
          - project.resources.read
      - actors:
          - project
        context: project
        project_token:
          audience: runtime
          binding: project
        authenticated: true
http:
  GET /health:
    authorization: public
`)
	servicePolicy, err := newAuthorizationPolicy(source, "keyword-test")
	if err != nil {
		t.Fatalf("newAuthorizationPolicy() error = %v", err)
	}
	want := authorizer.RoutePolicy{
		Authorization: authorizer.AuthorizationAnyOf,
		AnyOf: []authorizer.AlternativePolicy{
			{
				Actors:         []authentication.IdentityType{authentication.IdentityUser},
				CallerServices: []authorizer.CallerServicePolicy{{Issuer: "internal", ActorID: 1}},
				Context:        authorizer.ContextProject,
				Permissions:    []authentication.PermissionKey{"project.resources.read"},
			},
			{
				Actors:  []authentication.IdentityType{authentication.IdentityProjectCredential},
				Context: authorizer.ContextProject,
				ProjectToken: &authorizer.ProjectTokenPolicy{
					Audience: authorizer.ProjectTokenAudienceRuntime,
					Binding:  authorizer.ProjectTokenBindingProject,
				},
				Authenticated: true,
			},
		},
	}
	got, exists := servicePolicy.GRPCPolicy("/keyword.Test/Authorize")
	if !exists || !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded policy = %#v, exists = %v, want %#v", got, exists, want)
	}
}

// TestAuthorizationPolicyKeywordSchemaRejectsAliases documents that misspelled or alternate keyword names fail closed.
func TestAuthorizationPolicyKeywordSchemaRejectsAliases(t *testing.T) {
	tests := []struct {
		name        string
		caseComment string
		policyBody  string
	}{
		// Case: authorization is the only accepted name for the route mode.
		{name: "authorization", caseComment: "mode is not an alias for authorization", policyBody: "    mode: public\n"},
		// Case: any_of uses snake case and rejects camel case.
		{name: "any of", caseComment: "anyOf is not an alias for any_of", policyBody: "    authorization: any_of\n    anyOf:\n      - actors: [user]\n        context: user\n        authenticated: true\n"},
		// Case: actors is plural and rejects the singular spelling.
		{name: "actors", caseComment: "actor is not an alias for actors", policyBody: "    authorization: authenticated\n    actor: [user]\n    context: user\n"},
		// Case: caller_services uses its complete snake-case spelling.
		{name: "caller services", caseComment: "callers is not an alias for caller_services", policyBody: "    authorization: authenticated\n    actors: [user]\n    callers: [{issuer: internal, actor_id: 1}]\n    context: project\n"},
		// Case: context is the only accepted name for the tenant requirement.
		{name: "context", caseComment: "tenant is not an alias for context", policyBody: "    authorization: authenticated\n    actors: [user]\n    tenant: project\n"},
		// Case: project_token uses snake case and rejects camel case.
		{name: "project token", caseComment: "projectToken is not an alias for project_token", policyBody: "    authorization: authenticated\n    actors: [project]\n    context: project\n    projectToken: {audience: runtime, binding: project}\n"},
		// Case: authenticated is the explicit flag for an authenticated-only alternative.
		{name: "authenticated", caseComment: "authenticated_only is not an alias for authenticated", policyBody: "    authorization: any_of\n    any_of:\n      - actors: [user]\n        context: user\n        authenticated_only: true\n"},
		// Case: permissions is plural and rejects the singular spelling.
		{name: "permissions", caseComment: "permission is not an alias for permissions", policyBody: "    authorization: permission\n    actors: [user]\n    context: project\n    permission: [project.resources.read]\n"},
		// Case: issuer is the exact caller-service identity field.
		{name: "caller issuer", caseComment: "service is not an alias for issuer", policyBody: "    authorization: authenticated\n    actors: [user]\n    caller_services: [{service: internal, actor_id: 1}]\n    context: project\n"},
		// Case: actor_id uses snake case and rejects camel case.
		{name: "caller actor id", caseComment: "actorId is not an alias for actor_id", policyBody: "    authorization: authenticated\n    actors: [user]\n    caller_services: [{issuer: internal, actorId: 1}]\n    context: project\n"},
		// Case: audience is the exact Project-token proof field.
		{name: "token audience", caseComment: "scope is not an alias for audience", policyBody: "    authorization: authenticated\n    actors: [project]\n    context: project\n    project_token: {scope: runtime, binding: project}\n"},
		// Case: binding is the exact Project-token tenant field.
		{name: "token binding", caseComment: "bound_to is not an alias for binding", policyBody: "    authorization: authenticated\n    actors: [project]\n    context: project\n    project_token: {audience: runtime, bound_to: project}\n"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.caseComment == "" {
				t.Fatal("test case is missing its contract comment")
			}
			t.Log(test.caseComment)
			source := []byte("version: 1\ndeployable: keyword-test\ngrpc:\n  /keyword.Test/Authorize:\n" + test.policyBody + "http:\n  GET /health:\n    authorization: public\n")
			if _, err := newAuthorizationPolicy(source, "keyword-test"); err == nil {
				t.Fatal("newAuthorizationPolicy() accepted an unknown keyword")
			}
		})
	}
}
