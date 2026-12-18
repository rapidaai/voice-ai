// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package policy

import (
	"errors"
	"reflect"
	"testing"

	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/authentication/authorizer"
	pkg_errors "github.com/rapidaai/pkg/errors"
)

func TestAuthorizationPolicyConstructorsOwnTheirDeployable(t *testing.T) {
	tests := []struct {
		name        string
		constructor func() (*ServicePolicy, error)
		deployable  string
	}{
		// Case: Web loads only the embedded Web policy.
		{name: "web", constructor: NewWebAuthorizationPolicy, deployable: "web-api"},
		// Case: Assistant loads only the embedded Assistant policy.
		{name: "assistant", constructor: NewAssistantAuthorizationPolicy, deployable: "assistant-api"},
		// Case: Endpoint loads only the embedded Endpoint policy.
		{name: "endpoint", constructor: NewEndpointAuthorizationPolicy, deployable: "endpoint-api"},
		// Case: Integration loads only the embedded Integration policy.
		{name: "integration", constructor: NewIntegrationAuthorizationPolicy, deployable: "integration-api"},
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
			if len(servicePolicy.GRPCRoutes()) == 0 || len(servicePolicy.HTTPRoutes()) == 0 {
				t.Fatal("policy route inventory is empty")
			}
		})
	}
}

func TestServicePolicyReturnsDetachedState(t *testing.T) {
	source := []byte(`version: 1
deployable: snapshot-test
grpc:
  /snapshot.Test/Authorize:
    authorization: any_of
    any_of:
      - actors: [user]
        context: project
        permissions: [project.resources.read]
      - actors: [project]
        context: project
        project_token:
          audience: management
          binding: project
        permissions: [project.resources.read]
http:
  GET /healthz/:
    authorization: public
`)
	servicePolicy, err := newAuthorizationPolicy(source, "snapshot-test")
	if err != nil {
		t.Fatal(err)
	}

	// Case: mutating a returned route policy cannot mutate the embedded source of truth.
	routePolicy, exists := servicePolicy.GRPCPolicy("/snapshot.Test/Authorize")
	if !exists {
		t.Fatal("gRPC route is missing")
	}
	routePolicy.AnyOf[0].Actors[0] = authentication.IdentityService
	routePolicy.AnyOf[0].Permissions[0] = "project.resources.update"
	routePolicy.AnyOf[1].ProjectToken.Audience = authorizer.ProjectTokenAudienceRuntime
	again, exists := servicePolicy.GRPCPolicy("/snapshot.Test/Authorize")
	if !exists || again.AnyOf[0].Actors[0] != authentication.IdentityUser ||
		again.AnyOf[0].Permissions[0] != "project.resources.read" ||
		again.AnyOf[1].ProjectToken.Audience != authorizer.ProjectTokenAudienceManagement {
		t.Fatalf("stored route policy was mutated: %#v", again)
	}

	// Case: mutating a returned inventory cannot change subsequent route lookups.
	routes := servicePolicy.GRPCRoutes()
	routes[0] = "/snapshot.Test/Changed"
	if _, exists := servicePolicy.GRPCPolicy("/snapshot.Test/Authorize"); !exists {
		t.Fatal("stored route inventory was mutated")
	}
}

func TestServicePolicyExposesNoMutableState(t *testing.T) {
	// Case: callers can observe policies only through detached lookup methods.
	policyType := reflect.TypeOf(ServicePolicy{})
	for index := 0; index < policyType.NumField(); index++ {
		field := policyType.Field(index)
		if field.IsExported() {
			t.Errorf("ServicePolicy field %q is exported", field.Name)
		}
	}
}

func TestAuthorizationPolicyRejectsMismatchedDeployable(t *testing.T) {
	// Case: one deployable cannot load another service's embedded policy.
	_, err := newAuthorizationPolicy(webAPIV1, "assistant-api")
	var invalid pkg_errors.AuthenticationPolicyInvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("newAuthorizationPolicy() error = %v", err)
	}
}

func TestAuthorizationPolicyRejectsUnsafeYAML(t *testing.T) {
	tests := []struct {
		name        string
		caseComment string
		source      string
	}{
		{
			name:        "unknown field",
			caseComment: "Case: an unknown policy keyword fails closed.",
			source:      "version: 1\ndeployable: web-api\ngrpc: {/test.Service/Call: {authorization: public}}\nhttp: {GET /healthz/: {authorization: public}}\nextra: true\n",
		},
		{
			name:        "duplicate key",
			caseComment: "Case: duplicate YAML keys cannot shadow an earlier policy value.",
			source:      "version: 1\nversion: 1\ndeployable: web-api\ngrpc: {/test.Service/Call: {authorization: public}}\nhttp: {GET /healthz/: {authorization: public}}\n",
		},
		{
			name:        "alias",
			caseComment: "Case: aliases cannot duplicate mutable policy nodes.",
			source:      "version: 1\ndeployable: web-api\ngrpc: &routes {/test.Service/Call: {authorization: public}}\nhttp: *routes\n",
		},
		{
			name:        "trailing document",
			caseComment: "Case: trailing YAML documents cannot append a second policy.",
			source:      "version: 1\ndeployable: web-api\ngrpc: {/test.Service/Call: {authorization: public}}\nhttp: {GET /healthz/: {authorization: public}}\n---\nversion: 1\n",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Log(test.caseComment)
			_, err := newAuthorizationPolicy([]byte(test.source), "web-api")
			var invalid pkg_errors.AuthenticationPolicyInvalidError
			if !errors.As(err, &invalid) {
				t.Fatalf("newAuthorizationPolicy() error = %v", err)
			}
		})
	}
}
