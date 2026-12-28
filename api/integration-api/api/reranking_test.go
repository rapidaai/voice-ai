// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package integration_api

import (
	"context"
	"errors"
	"testing"

	internal_callers "github.com/rapidaai/api/integration-api/internal/type"
	"github.com/rapidaai/pkg/authentication"
	middleware_authentication "github.com/rapidaai/pkg/middlewares/authentication"
	"github.com/rapidaai/protos"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type rerankingCallerStub struct {
	data  []*protos.Reranking
	err   error
	calls int
	ctx   context.Context
}

func (stub *rerankingCallerStub) GetReranking(
	ctx context.Context,
	_ string,
	_ map[int32]string,
	_ *internal_callers.RerankerOptions,
) ([]*protos.Reranking, []*protos.Metric, error) {
	stub.calls++
	stub.ctx = ctx
	return stub.data, nil, stub.err
}

func TestRerankingInitializesAdditionalDataAndReturnsSuccess(t *testing.T) {
	ctx := contextWithIntegrationPrincipal(
		t,
		authentication.Identity{Type: authentication.IdentityUser, ID: 1},
		authentication.Tenant{OrganizationID: 7, ProjectID: 8},
	)
	request := &protos.RerankingRequest{Query: "query", Content: map[int32]string{0: "content"}}
	want := []*protos.Reranking{{Index: 0, Content: "content", RelevanceScore: 1}}

	response, err := (&integrationApi{}).Reranking(ctx, request, "cohere", &rerankingCallerStub{data: want})
	if err != nil {
		t.Fatalf("Reranking() error = %v", err)
	}
	if !response.GetSuccess() || response.GetCode() != 200 || len(response.GetData()) != 1 {
		t.Fatalf("Reranking() response = %#v", response)
	}
	if request.GetAdditionalData()["provider_name"] != "cohere" {
		t.Fatalf("provider metadata = %q", request.GetAdditionalData()["provider_name"])
	}
}

func TestRerankingReturnsProviderFailureStatus(t *testing.T) {
	tests := []struct {
		name string
		err  error
		code codes.Code
	}{
		{name: "provider failure", err: errors.New("provider unavailable"), code: codes.Unavailable},
		{name: "canceled", err: context.Canceled, code: codes.Canceled},
		{name: "deadline exceeded", err: context.DeadlineExceeded, code: codes.DeadlineExceeded},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := contextWithIntegrationPrincipal(
				t,
				authentication.Identity{Type: authentication.IdentityUser, ID: 1},
				authentication.Tenant{OrganizationID: 7, ProjectID: 8},
			)
			request := &protos.RerankingRequest{AdditionalData: map[string]string{}}

			response, err := (&integrationApi{}).Reranking(
				ctx,
				request,
				"cohere",
				&rerankingCallerStub{err: test.err},
			)
			if response != nil {
				t.Fatalf("Reranking() response = %#v, want nil", response)
			}
			if status.Code(err) != test.code {
				t.Fatalf("Reranking() status = %v, want %v", status.Code(err), test.code)
			}
		})
	}
}

func TestRerankingRetainsAllowedProjectIdentities(t *testing.T) {
	for _, test := range []struct {
		name      string
		subject   authentication.Identity
		delegated bool
	}{
		{"project credential", authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 3}, false},
		{"service", authentication.Identity{Type: authentication.IdentityService, ID: 3, Issuer: "workflow-api"}, false},
		{"delegated user", authentication.Identity{Type: authentication.IdentityUser, ID: 3}, true},
		{"delegated project credential", authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 3}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			tenant := authentication.Tenant{OrganizationID: 7, ProjectID: 8}
			proof := authentication.Proof{Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal, Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "test-key"}}
			var principal authentication.Principal
			var err error
			if test.delegated {
				principal, err = authentication.NewDelegatedPrincipal(test.subject, authentication.ServiceActor{ID: 9, Issuer: "workflow-api"}, tenant, proof, nil)
			} else {
				if test.subject.Type == authentication.IdentityProjectCredential {
					proof = authentication.Proof{Method: authentication.AuthenticationProjectCredential, Audience: authentication.AudienceManagement, Reference: authentication.ProofReference{Type: authentication.ProofReferenceCredential, Value: "3"}}
				}
				principal, err = authentication.NewDirectPrincipal(test.subject, tenant, proof, nil)
			}
			if err != nil {
				t.Fatal(err)
			}
			ctx, err := middleware_authentication.ContextWithPrincipal(context.Background(), principal)
			if err != nil {
				t.Fatal(err)
			}
			caller := &rerankingCallerStub{data: []*protos.Reranking{{Index: 0, RelevanceScore: 1}}}
			response, err := (&integrationApi{}).Reranking(ctx, &protos.RerankingRequest{Query: "query", Content: map[int32]string{0: "content"}}, "cohere", caller)
			if err != nil || !response.GetSuccess() || caller.calls != 1 || caller.ctx != ctx {
				t.Fatalf("allowed identity response=%v error=%v calls=%d", response, err, caller.calls)
			}
		})
	}
}
