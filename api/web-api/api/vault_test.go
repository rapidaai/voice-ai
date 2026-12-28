package web_api

import (
	"context"
	"strings"
	"testing"

	internal_entity "github.com/rapidaai/api/web-api/internal/entity"
	internal_service "github.com/rapidaai/api/web-api/internal/service"
	"github.com/rapidaai/pkg/authentication"
	middleware_authentication "github.com/rapidaai/pkg/middlewares/authentication"
	gorm_models "github.com/rapidaai/pkg/models/gorm"
	gorm_types "github.com/rapidaai/pkg/models/gorm/types"
	"github.com/rapidaai/protos"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

type providerCredentialServiceStub struct {
	internal_service.VaultService
	create func(context.Context, authentication.Principal, string, string, map[string]interface{}) (*internal_entity.Vault, error)
}

func (stub *providerCredentialServiceStub) Create(ctx context.Context, principal authentication.Principal, provider, name string, credential map[string]interface{}) (*internal_entity.Vault, error) {
	return stub.create(ctx, principal, provider, name, credential)
}

func providerCredentialContext(t *testing.T) context.Context {
	t.Helper()
	principal, err := authentication.NewDirectPrincipal(
		authentication.Identity{Type: authentication.IdentityUser, ID: 7},
		authentication.Tenant{OrganizationID: 8, ProjectID: 9},
		authentication.Proof{
			Method: authentication.AuthenticationUserSession,
			Reference: authentication.ProofReference{
				Type: authentication.ProofReferenceUserSession, Value: "provider-credential-test",
			},
		},
		[]authentication.PermissionKey{"project.provider_credentials.create"},
	)
	require.NoError(t, err)
	ctx, err := middleware_authentication.ContextWithPrincipal(context.Background(), principal)
	require.NoError(t, err)
	return ctx
}

func TestCreateProviderCredentialValidatesRequestBeforeService(t *testing.T) {
	credential, err := structpb.NewStruct(map[string]interface{}{"api_key": "secret"})
	require.NoError(t, err)
	emptyCredential, err := structpb.NewStruct(map[string]interface{}{})
	require.NoError(t, err)

	tests := []struct {
		name    string
		request *protos.CreateProviderCredentialRequest
	}{
		{name: "blank provider", request: &protos.CreateProviderCredentialRequest{Provider: " ", Name: "OpenAI", Credential: credential}},
		{name: "noncanonical provider", request: &protos.CreateProviderCredentialRequest{Provider: " openai", Name: "OpenAI", Credential: credential}},
		{name: "oversized provider", request: &protos.CreateProviderCredentialRequest{Provider: strings.Repeat("界", 201), Name: "OpenAI", Credential: credential}},
		{name: "blank name", request: &protos.CreateProviderCredentialRequest{Provider: "openai", Name: " ", Credential: credential}},
		{name: "noncanonical name", request: &protos.CreateProviderCredentialRequest{Provider: "openai", Name: " OpenAI", Credential: credential}},
		{name: "oversized name", request: &protos.CreateProviderCredentialRequest{Provider: "openai", Name: strings.Repeat("界", 201), Credential: credential}},
		{name: "missing credential", request: &protos.CreateProviderCredentialRequest{Provider: "openai", Name: "OpenAI"}},
		{name: "empty credential", request: &protos.CreateProviderCredentialRequest{Provider: "openai", Name: "OpenAI", Credential: emptyCredential}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			api := &webVaultGRPCApi{webVaultApi: webVaultApi{vaultService: &providerCredentialServiceStub{
				create: func(context.Context, authentication.Principal, string, string, map[string]interface{}) (*internal_entity.Vault, error) {
					calls++
					return nil, nil
				},
			}}}
			_, err := api.CreateProviderCredential(providerCredentialContext(t), test.request)
			require.Equal(t, codes.InvalidArgument, status.Code(err))
			require.Zero(t, calls)
		})
	}
}

func TestCreateProviderCredentialPassesValidatedRequestToService(t *testing.T) {
	credential, err := structpb.NewStruct(map[string]interface{}{"api_key": "secret"})
	require.NoError(t, err)
	calls := 0
	api := &webVaultGRPCApi{webVaultApi: webVaultApi{vaultService: &providerCredentialServiceStub{
		create: func(_ context.Context, principal authentication.Principal, provider, name string, values map[string]interface{}) (*internal_entity.Vault, error) {
			calls++
			require.Equal(t, authentication.Identity{Type: authentication.IdentityUser, ID: 7}, principal.Subject())
			require.Equal(t, "openai", provider)
			require.Equal(t, "OpenAI", name)
			require.Equal(t, map[string]interface{}{"api_key": "secret"}, values)
			return &internal_entity.Vault{
				Audited:        gorm_models.Audited{Id: 10},
				Organizational: gorm_models.Organizational{OrganizationId: 8, ProjectId: 9},
				Provider:       provider,
				Name:           name,
				Value:          gorm_types.InterfaceMap(values),
			}, nil
		},
	}}}
	response, err := api.CreateProviderCredential(providerCredentialContext(t), &protos.CreateProviderCredentialRequest{
		Provider: "openai", Name: "OpenAI", Credential: credential,
	})
	require.NoError(t, err)
	require.Equal(t, 1, calls)
	require.True(t, response.GetSuccess())
	require.Equal(t, uint64(10), response.GetData().GetId())
	require.Equal(t, "openai", response.GetData().GetProvider())
	require.Equal(t, "OpenAI", response.GetData().GetName())
}

func TestVaultControllersRequireProjectBeforeService(t *testing.T) {
	ctx, err := middleware_authentication.ContextWithPrincipal(context.Background(), onboardingAuthentication(t, 11, 21))
	require.NoError(t, err)
	api := &webVaultGRPCApi{}
	for _, test := range []struct {
		name string
		call func() error
	}{
		{"CreateProviderCredential", func() error {
			_, err := api.CreateProviderCredential(ctx, &protos.CreateProviderCredentialRequest{})
			return err
		}},
		{"DeleteCredential", func() error { _, err := api.DeleteCredential(ctx, &protos.DeleteCredentialRequest{}); return err }},
		{"GetAllOrganizationCredential", func() error {
			_, err := api.GetAllOrganizationCredential(ctx, &protos.GetAllOrganizationCredentialRequest{})
			return err
		}},
		{"GetOauth2Credential", func() error { _, err := api.GetOauth2Credential(ctx, &protos.GetCredentialRequest{}); return err }},
		{"GetCredential", func() error { _, err := api.GetCredential(ctx, &protos.GetCredentialRequest{}); return err }},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := test.call()
			require.Equal(t, codes.PermissionDenied, status.Code(err))
			require.Equal(t, "project context is required", status.Convert(err).Message())
		})
	}
}
