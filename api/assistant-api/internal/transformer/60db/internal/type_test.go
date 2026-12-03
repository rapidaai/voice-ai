package sixtydb_internal

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTextToSpeechStreamTypes(t *testing.T) {
	request, err := json.Marshal(TextToSpeechStreamRequest{Text: "hello", VoiceID: "voice-1"})
	require.NoError(t, err)
	require.NotContains(t, string(request), `"wpm"`)

	var event TextToSpeechStreamEvent
	require.NoError(t, json.Unmarshal([]byte(`{"type":"chunk","result":{"audioContent":"AQID"}}`), &event))
	require.Equal(t, "chunk", event.Type)
	require.Equal(t, "AQID", event.Result.AudioContent)
}
