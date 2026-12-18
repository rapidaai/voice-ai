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
	"github.com/rapidaai/protos"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type rerankingCallerStub struct {
	data []*protos.Reranking
	err  error
}

func (stub rerankingCallerStub) GetReranking(
	context.Context,
	string,
	map[int32]string,
	*internal_callers.RerankerOptions,
) ([]*protos.Reranking, []*protos.Metric, error) {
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

	response, err := (&integrationApi{}).Reranking(ctx, request, "cohere", rerankingCallerStub{data: want})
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
				rerankingCallerStub{err: test.err},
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
