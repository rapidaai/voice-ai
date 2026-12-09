package internal_callers_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	callers "github.com/rapidaai/api/integration-api/internal/caller"
	testutil "github.com/rapidaai/api/integration-api/internal/caller/internal/testutil"
)

func TestEvonFactory(t *testing.T) {
	logger := testutil.NewTestLogger()
	credential := testutil.BuildCredential(map[string]string{"key": "test-key"})
	_, err := callers.GetChat(logger, "gnani", credential, nil)
	require.NoError(t, err)
	stream, err := callers.GetChatStream(logger, "gnani", credential, nil)
	require.NoError(t, err)
	require.Same(t, credential, stream.GetCredential())
	_, err = callers.GetVerifier(logger, "gnani", credential)
	require.NoError(t, err)
	_, err = callers.GetChat(logger, "gnani", nil, nil)
	require.Error(t, err)
	_, err = callers.GetChatStream(logger, "gnani", nil, nil)
	require.Error(t, err)
	_, err = callers.GetEmbeddingCaller(logger, "gnani", credential)
	require.Error(t, err)
	_, err = callers.GetRerankingCaller(logger, "gnani", credential)
	require.Error(t, err)
}
