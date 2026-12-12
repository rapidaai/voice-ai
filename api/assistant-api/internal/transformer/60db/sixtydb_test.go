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
		sixtyDBCredential(t, map[string]any{"api_key": "secret", "deployment_type": "60db-cloud"}),
		utils.Option{"speak.voice.id": "voice-1"},
	)
	require.NoError(t, err)
	require.Equal(t, sixtyDBDeploymentCloud, config.deploymentType)
	require.Equal(t, "secret", config.key)
	require.Equal(t, defaultEndpoint, config.endpoint)
	require.Equal(t, "voice-1", config.voiceID)
	require.Equal(t, 1.0, config.speed)
	require.Equal(t, 50.0, config.stability)
	require.Equal(t, 75.0, config.similarity)
}

func TestNewSixtyDBOptionDeploymentType(t *testing.T) {
	kaak, err := NewSixtyDBOption(
		sixtyDBCredential(t, map[string]any{
			"api_key":         "secret",
			"deployment_type": "60db-kaak",
			"endpoint":        "ws://kaak.example/tts/v1/voice:streamBidirectional",
		}),
		utils.Option{"speak.voice.id": "voice-1"},
	)
	require.NoError(t, err)
	require.Equal(t, sixtyDBDeploymentKaak, kaak.deploymentType)

	cloud, err := NewSixtyDBOption(
		sixtyDBCredential(t, map[string]any{"api_key": "secret"}),
		utils.Option{"speak.voice.id": "voice-1"},
	)
	require.NoError(t, err)
	require.Equal(t, sixtyDBDeploymentCloud, cloud.deploymentType)
	require.Equal(t, defaultEndpoint, cloud.endpoint)

	cloud, err = NewSixtyDBOption(
		sixtyDBCredential(t, map[string]any{"api_key": "secret", "deployment_type": "  "}),
		utils.Option{"speak.voice.id": "voice-1"},
	)
	require.NoError(t, err)
	require.Equal(t, sixtyDBDeploymentCloud, cloud.deploymentType)

	_, err = NewSixtyDBOption(
		sixtyDBCredential(t, map[string]any{"api_key": "secret", "deployment_type": 42}),
		utils.Option{"speak.voice.id": "voice-1"},
	)
	require.EqualError(t, err, "60db-tts: deployment_type must be a string")

	_, err = NewSixtyDBOption(
		sixtyDBCredential(t, map[string]any{"api_key": "secret", "deployment_type": "other"}),
		utils.Option{"speak.voice.id": "voice-1"},
	)
	require.EqualError(t, err, "60db-tts: unsupported deployment_type \"other\"")

	_, err = NewSixtyDBOption(
		sixtyDBCredential(t, map[string]any{"api_key": "secret", "deployment_type": "60db-kaak"}),
		utils.Option{"speak.voice.id": "voice-1"},
	)
	require.EqualError(t, err, "60db-tts: endpoint is required for 60db-kaak")
}

func TestNewSixtyDBOptionEndpoint(t *testing.T) {
	tests := []struct {
		name     string
		endpoint any
		want     string
	}{
		{name: "missing", want: defaultEndpoint},
		{name: "blank", endpoint: "  ", want: defaultEndpoint},
		{name: "custom", endpoint: " wss://custom.60db.example/ws/tts?region=in ", want: "wss://custom.60db.example/ws/tts?region=in"},
		{name: "development", endpoint: "ws://localhost:8080/ws/tts", want: "ws://localhost:8080/ws/tts"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			credential := map[string]any{"api_key": "secret", "deployment_type": "60db-cloud"}
			if test.endpoint != nil {
				credential["endpoint"] = test.endpoint
			}
			config, err := NewSixtyDBOption(
				sixtyDBCredential(t, credential),
				utils.Option{"speak.voice.id": "voice-1"},
			)
			require.NoError(t, err)
			require.Equal(t, test.want, config.endpoint)
		})
	}
}

func TestNewSixtyDBOptionOverrides(t *testing.T) {
	config, err := NewSixtyDBOption(
		sixtyDBCredential(t, map[string]any{"api_key": "secret", "deployment_type": "60db-cloud"}),
		utils.Option{
			"speak.voice.id":   "voice-1",
			"speak.speed":      "2",
			"speak.stability":  "50",
			"speak.similarity": "75",
		},
	)
	require.NoError(t, err)
	require.Equal(t, 2.0, config.speed)
	require.Equal(t, 50.0, config.stability)
	require.Equal(t, 75.0, config.similarity)
}

func TestNewSixtyDBOptionAcceptsDocumentedRanges(t *testing.T) {
	config, err := NewSixtyDBOption(
		sixtyDBCredential(t, map[string]any{"api_key": "secret", "deployment_type": "60db-cloud"}),
		utils.Option{
			"speak.voice.id":   "voice-1",
			"speak.speed":      "2",
			"speak.stability":  "50",
			"speak.similarity": "75",
		},
	)
	require.NoError(t, err)
	require.Equal(t, 2.0, config.speed)
	require.Equal(t, 50.0, config.stability)
	require.Equal(t, 75.0, config.similarity)

	config, err = NewSixtyDBOption(
		sixtyDBCredential(t, map[string]any{"api_key": "secret", "deployment_type": "60db-cloud"}),
		utils.Option{"speak.voice.id": "voice-1", "speak.stability": "0"},
	)
	require.NoError(t, err)
	require.Equal(t, 0.0, config.stability)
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
		{name: "missing voice", credential: sixtyDBCredential(t, map[string]any{"api_key": "secret", "deployment_type": "60db-cloud"}), options: utils.Option{}, wantError: "60db-tts: speak.voice.id is required"},
		{name: "endpoint is not a string", credential: sixtyDBCredential(t, map[string]any{"api_key": "secret", "deployment_type": "60db-cloud", "endpoint": 42}), options: utils.Option{"speak.voice.id": "voice-1"}, wantError: "60db-tts: endpoint must be a WebSocket URL"},
		{name: "endpoint is malformed", credential: sixtyDBCredential(t, map[string]any{"api_key": "secret", "deployment_type": "60db-cloud", "endpoint": "wss://%"}), options: utils.Option{"speak.voice.id": "voice-1"}, wantError: "60db-tts: endpoint must be a WebSocket URL: parse \"wss://%\": invalid URL escape \"%\""},
		{name: "endpoint has invalid scheme", credential: sixtyDBCredential(t, map[string]any{"api_key": "secret", "deployment_type": "60db-cloud", "endpoint": "https://api.60db.ai/ws/tts"}), options: utils.Option{"speak.voice.id": "voice-1"}, wantError: "60db-tts: endpoint must use ws or wss"},
		{name: "endpoint has no host", credential: sixtyDBCredential(t, map[string]any{"api_key": "secret", "deployment_type": "60db-cloud", "endpoint": "wss:///ws/tts"}), options: utils.Option{"speak.voice.id": "voice-1"}, wantError: "60db-tts: endpoint must include a host"},
		{name: "invalid speed", credential: sixtyDBCredential(t, map[string]any{"api_key": "secret", "deployment_type": "60db-cloud"}), options: utils.Option{"speak.voice.id": "voice-1", "speak.speed": "3"}, wantError: "60db-tts: speak.speed must be between 0.5 and 2"},
		{name: "non-finite speed", credential: sixtyDBCredential(t, map[string]any{"api_key": "secret", "deployment_type": "60db-cloud"}), options: utils.Option{"speak.voice.id": "voice-1", "speak.speed": "NaN"}, wantError: "60db-tts: speak.speed must be between 0.5 and 2"},
		{name: "malformed speed", credential: sixtyDBCredential(t, map[string]any{"api_key": "secret", "deployment_type": "60db-cloud"}), options: utils.Option{"speak.voice.id": "voice-1", "speak.speed": "fast"}, wantError: "60db-tts: speak.speed must be a number: strconv.ParseFloat: parsing \"fast\": invalid syntax"},
		{name: "invalid stability", credential: sixtyDBCredential(t, map[string]any{"api_key": "secret", "deployment_type": "60db-cloud"}), options: utils.Option{"speak.voice.id": "voice-1", "speak.stability": "101"}, wantError: "60db-tts: speak.stability must be between 0 and 100"},
		{name: "invalid similarity", credential: sixtyDBCredential(t, map[string]any{"api_key": "secret", "deployment_type": "60db-cloud"}), options: utils.Option{"speak.voice.id": "voice-1", "speak.similarity": "101"}, wantError: "60db-tts: speak.similarity must be between 0 and 100"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewSixtyDBOption(test.credential, test.options)
			require.EqualError(t, err, test.wantError)
		})
	}
}
