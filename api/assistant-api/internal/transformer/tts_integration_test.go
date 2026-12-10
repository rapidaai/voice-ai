package internal_transformer

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	testutil "github.com/rapidaai/api/assistant-api/internal/transformer/tests/testutil"
	internal_type "github.com/rapidaai/api/assistant-api/internal/type"
	"github.com/rapidaai/pkg/utils"
)

func TestTTSGnaniFactory(t *testing.T) {
	const vaultKeyField = "key"
	credential := testutil.BuildCredential(map[string]string{vaultKeyField: "test-key"})
	collector := testutil.NewPacketCollector()
	onPacket := collector.OnPacket
	tts, err := GetTextToSpeechTransformer(t.Context(), nil, "gnani", credential, onPacket, nil)
	require.NoError(t, err)
	require.Equal(t, "gnani-tts", tts.Name())
	require.NoError(t, tts.Transform(t.Context(), internal_type.TextToSpeechDonePacket{ContextID: "empty"}))
	collector.WaitForTTSEnd(t, time.Second)
	require.Equal(t, "empty", collector.EndPackets()[0].ContextID)
	require.NoError(t, tts.Close(context.Background()))

	_, err = GetTextToSpeechTransformer(t.Context(), nil, "gnani", nil, onPacket, nil)
	require.ErrorContains(t, err, "API key")
	_, err = GetTextToSpeechTransformer(t.Context(), nil, "gnani", credential, onPacket, utils.Option{"speak.model": "evon-v3.5"})
	require.ErrorContains(t, err, "model")
}
