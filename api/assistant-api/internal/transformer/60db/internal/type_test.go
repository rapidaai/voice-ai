package sixtydb_internal

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTextToSpeechWebSocketTypes(t *testing.T) {
	request, err := json.Marshal(TextToSpeechInput{CreateContext: &CreateContext{
		ContextID: "message-1",
		VoiceID:   "voice-1",
		Audio: AudioConfig{
			Encoding:   "LINEAR16",
			SampleRate: 16000,
		},
		Speed:      1,
		Stability:  50,
		Similarity: 75,
	}})
	require.NoError(t, err)
	require.JSONEq(t, `{
		"create_context": {
			"context_id": "message-1",
			"voice_id": "voice-1",
			"audio_config": {"audio_encoding": "LINEAR16", "sample_rate_hertz": 16000},
			"speed": 1,
			"stability": 50,
			"similarity": 75
		}
	}`, string(request))
	closeRequest, err := json.Marshal(TextToSpeechInput{CloseContext: &Context{ContextID: "message-1"}})
	require.NoError(t, err)
	require.JSONEq(t, `{"close_context":{"context_id":"message-1"}}`, string(closeRequest))

	var output TextToSpeechOutput
	require.NoError(t, json.Unmarshal([]byte(`{"audio_chunk":{"context_id":"message-1","audioContent":"AQID"}}`), &output))
	require.Equal(t, "message-1", output.AudioChunk.ContextID)
	require.Equal(t, "AQID", output.AudioChunk.AudioContent)

	require.NoError(t, json.Unmarshal([]byte(`{"error":{"code":204,"message":"Synthesis produced no audio."}}`), &output))
	require.EqualValues(t, 204, output.Error.Code)
}
