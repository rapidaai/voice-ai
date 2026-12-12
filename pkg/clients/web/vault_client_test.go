package web_client

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"

	"github.com/rapidaai/config"
	"github.com/rapidaai/pkg/authentication"
	"github.com/rapidaai/pkg/clients"
	pkg_errors "github.com/rapidaai/pkg/errors"
	"github.com/rapidaai/protos"
)

type vaultGRPCClientStub struct {
	protos.VaultServiceClient
	response *protos.GetCredentialResponse
	err      error
	ctx      context.Context
	calls    int
}

func (c *vaultGRPCClientStub) GetCredential(ctx context.Context, _ *protos.GetCredentialRequest, _ ...grpc.CallOption) (*protos.GetCredentialResponse, error) {
	c.ctx = ctx
	c.calls++
	return c.response, c.err
}

type vaultInternalClientStub struct {
	clients.InternalClient
}

func (vaultInternalClientStub) WithAuth(ctx context.Context, principal authentication.Principal) (context.Context, error) {
	if principal.Tenant().OrganizationID == 0 {
		return nil, pkg_errors.AuthenticationPrincipalInvalidError{}
	}
	return ctx, nil
}

func (c *vaultGRPCClientStub) GetOauth2Credential(context.Context, *protos.GetCredentialRequest, ...grpc.CallOption) (*protos.GetCredentialResponse, error) {
	return c.response, nil
}

func TestNewVaultClientWithClientUsesProvidedGRPCClient(t *testing.T) {
	grpcClient := &vaultGRPCClientStub{}
	client := NewVaultClientWithClient(&config.AppConfig{}, nil, nil, grpcClient)

	if client.(*vaultServiceClient).vaultClient != grpcClient {
		t.Fatal("NewVaultClientWithClient() did not retain the provided gRPC client")
	}
}

func TestVaultServiceClientGetCredentialRequiresOrganization(t *testing.T) {
	client := &vaultServiceClient{InternalClient: vaultInternalClientStub{}}
	_, err := client.GetCredential(context.Background(), authentication.Principal{}, 1)
	var invalid pkg_errors.AuthenticationPrincipalInvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("GetCredential() error = %v", err)
	}
}

func TestVaultServiceClientGetCredentialUsesSynchronousBoundedRPC(t *testing.T) {
	principal, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityService, ID: 9007, Issuer: "workflow-api"},
		authentication.Tenant{OrganizationID: 7, ProjectID: 11},
		authentication.Proof{Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal, Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "key"}},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	grpcClient := &vaultGRPCClientStub{response: &protos.GetCredentialResponse{
		Success: true, Data: &protos.VaultCredential{Id: 31},
	}}
	client := &vaultServiceClient{InternalClient: vaultInternalClientStub{}, logger: testLogger(t), vaultClient: grpcClient}
	credential, err := client.GetCredential(context.Background(), principal, 31)
	if err != nil {
		t.Fatal(err)
	}
	if credential.GetId() != 31 || grpcClient.calls != 1 {
		t.Fatalf("GetCredential() = %+v, calls = %d", credential, grpcClient.calls)
	}
	deadline, exists := grpcClient.ctx.Deadline()
	if !exists || time.Until(deadline) > 5*time.Second || time.Until(deadline) < 4*time.Second {
		t.Fatalf("RPC deadline = %v, exists = %v", deadline, exists)
	}
}

func TestVaultServiceClientGetCredentialPreservesEarlierDeadline(t *testing.T) {
	principal, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityService, ID: 9007, Issuer: "workflow-api"},
		authentication.Tenant{OrganizationID: 7, ProjectID: 11},
		authentication.Proof{Method: authentication.AuthenticationServiceAssertion, Audience: authentication.AudienceRapidaInternal, Reference: authentication.ProofReference{Type: authentication.ProofReferenceSigningKey, Value: "key"}},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	grpcClient := &vaultGRPCClientStub{err: context.DeadlineExceeded}
	client := &vaultServiceClient{InternalClient: vaultInternalClientStub{}, logger: testLogger(t), vaultClient: grpcClient}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err = client.GetCredential(ctx, principal, 31)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("GetCredential() error = %v", err)
	}
	deadline, exists := grpcClient.ctx.Deadline()
	if !exists || time.Until(deadline) > 100*time.Millisecond {
		t.Fatalf("RPC deadline = %v, exists = %v", deadline, exists)
	}
}

func TestVaultServiceClientGetOauth2CredentialStopsOnAuthError(t *testing.T) {
	client := &vaultServiceClient{
		InternalClient: vaultInternalClientStub{},
	}
	_, err := client.GetOauth2Credential(context.Background(), authentication.Principal{}, 1)
	var invalid pkg_errors.AuthenticationPrincipalInvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("GetOauth2Credential() error = %v", err)
	}
}

func TestVaultServiceClientGetOauth2CredentialReturnsRemoteError(t *testing.T) {
	principal, principalErr := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityProjectCredential, ID: 11},
		authentication.Tenant{OrganizationID: 7, ProjectID: 11},
		authentication.Proof{Method: authentication.AuthenticationProjectCredential, Audience: authentication.AudienceManagement, Reference: authentication.ProofReference{Type: authentication.ProofReferenceCredential, Value: "11"}},
		nil,
	)
	if principalErr != nil {
		t.Fatal(principalErr)
	}
	client := &vaultServiceClient{
		InternalClient: vaultInternalClientStub{},
		cfg:            &config.AppConfig{Name: "test", ServiceID: 41, Secret: "secret"},
		logger:         testLogger(t),
		vaultClient: &vaultGRPCClientStub{response: &protos.GetCredentialResponse{
			Error: &protos.Error{HumanMessage: "credential rejected"},
		}},
	}

	_, err := client.GetOauth2Credential(context.Background(), principal, 1)
	if err == nil || !strings.Contains(err.Error(), "credential rejected") {
		t.Fatalf("GetOauth2Credential() error = %v", err)
	}
}
