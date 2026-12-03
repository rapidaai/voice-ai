package internal_transformer_sixtydb

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/rapidaai/pkg/utils"
	"github.com/rapidaai/protos"
)

func sixtyDBCredential(t *testing.T, values map[string]any) *protos.VaultCredential {
	t.Helper()
	value, err := structpb.NewStruct(values)
	require.NoError(t, err)
	return &protos.VaultCredential{Value: value}
}

func TestNewSixtyDBOption(t *testing.T) {
	config, err := NewSixtyDBOption(
		sixtyDBCredential(t, map[string]any{"api_key": "secret"}),
		utils.Option{"speak.voice.id": "voice-1"},
	)
	require.NoError(t, err)
	require.Equal(t, "secret", config.key)
	require.Equal(t, "voice-1", config.voiceID)
	require.Equal(t, 1.0, config.speed)
	require.Equal(t, 50, config.stability)
	require.Equal(t, 75, config.similarity)
}

func TestNewSixtyDBOptionOverrides(t *testing.T) {
	config, err := NewSixtyDBOption(
		sixtyDBCredential(t, map[string]any{"api_key": "secret"}),
		utils.Option{
			"speak.voice.id":   "voice-1",
			"speak.speed":      "1.25",
			"speak.stability":  "40",
			"speak.similarity": "80",
		},
	)
	require.NoError(t, err)
	require.Equal(t, 1.25, config.speed)
	require.Equal(t, 40, config.stability)
	require.Equal(t, 80, config.similarity)
}

func TestNewSixtyDBOptionRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name       string
		credential *protos.VaultCredential
		options    utils.Option
		wantError  string
	}{
		{name: "nil credential", options: utils.Option{"speak.voice.id": "voice-1"}, wantError: "60db-tts: vault credential is required"},
		{name: "missing api key", credential: sixtyDBCredential(t, map[string]any{}), options: utils.Option{"speak.voice.id": "voice-1"}, wantError: "60db-tts: api_key is required in credentials"},
		{name: "missing voice", credential: sixtyDBCredential(t, map[string]any{"api_key": "secret"}), options: utils.Option{}, wantError: "60db-tts: speak.voice.id is required"},
		{name: "invalid speed", credential: sixtyDBCredential(t, map[string]any{"api_key": "secret"}), options: utils.Option{"speak.voice.id": "voice-1", "speak.speed": "3"}, wantError: "60db-tts: speak.speed must be between 0.5 and 2"},
		{name: "non-finite speed", credential: sixtyDBCredential(t, map[string]any{"api_key": "secret"}), options: utils.Option{"speak.voice.id": "voice-1", "speak.speed": "NaN"}, wantError: "60db-tts: speak.speed must be between 0.5 and 2"},
		{name: "malformed speed", credential: sixtyDBCredential(t, map[string]any{"api_key": "secret"}), options: utils.Option{"speak.voice.id": "voice-1", "speak.speed": "fast"}, wantError: "60db-tts: speak.speed must be a number: strconv.ParseFloat: parsing \"fast\": invalid syntax"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewSixtyDBOption(test.credential, test.options)
			require.EqualError(t, err, test.wantError)
		})
	}
}
