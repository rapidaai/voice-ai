package web_api

import (
	"context"
	"testing"

	middleware_authentication "github.com/rapidaai/pkg/middlewares/authentication"
	"github.com/rapidaai/protos"
	"github.com/stretchr/testify/require"
)

func TestConnectControllersPreserveMissingTenantResponse(t *testing.T) {
	api := &webConnectGRPCApi{}
	projectless, err := middleware_authentication.ContextWithPrincipal(context.Background(), onboardingAuthentication(t, 11, 21))
	require.NoError(t, err)
	connected, err := api.GeneralConnect(projectless, &protos.GeneralConnectRequest{})
	require.EqualError(t, err, "unauthenticated request")
	require.EqualValues(t, 401, connected.GetCode())
	require.False(t, connected.GetSuccess())
	require.EqualValues(t, 401, connected.GetError().GetErrorCode())
	require.Equal(t, "unauthenticated request", connected.GetError().GetErrorMessage())

	organizationless, err := middleware_authentication.ContextWithPrincipal(context.Background(), onboardingAuthentication(t, 11, 0))
	require.NoError(t, err)
	files, err := api.GetConnectorFiles(organizationless, &protos.GetConnectorFilesRequest{})
	require.EqualError(t, err, "unauthenticated request")
	require.EqualValues(t, 401, files.GetCode())
	require.False(t, files.GetSuccess())
	require.EqualValues(t, 401, files.GetError().GetErrorCode())
	require.Equal(t, "unauthenticated request", files.GetError().GetErrorMessage())
}
