package internal_transformer_sixtydb

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"

	testutil "github.com/rapidaai/api/assistant-api/internal/transformer/tests/testutil"
	internal_type "github.com/rapidaai/api/assistant-api/internal/type"
	"github.com/rapidaai/pkg/utils"
)

func newSixtyDBCloudTestServer(t *testing.T, handler func(*websocket.Conn) error) *sixtyDBTestServer {
	t.Helper()
	done := make(chan error, 1)
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Query().Get("apiKey") != "test-key" {
			done <- fmt.Errorf("apiKey is missing")
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		connection, err := upgrader.Upgrade(writer, request, nil)
		if err == nil {
			err = connection.WriteJSON(map[string]any{
				"connection_established": map[string]any{"service": "tts"},
			})
		}
		if err == nil {
			err = handler(connection)
		}
		if connection != nil {
			_ = connection.Close()
		}
		done <- err
	}))
	t.Cleanup(server.Close)
	return &sixtyDBTestServer{
		endpoint: "ws" + strings.TrimPrefix(server.URL, "http"),
		done:     done,
	}
}

func TestCloudTextToSpeechLifecycle(t *testing.T) {
	audio := []byte{1, 2, 3, 4}
	server := newSixtyDBCloudTestServer(t, func(connection *websocket.Conn) error {
		for index, contextID := range []string{sixtyDBTestContextID, "message-2"} {
			create, err := readSixtyDBInput(connection)
			if err != nil {
				return err
			}
			if create.CreateContext == nil || create.CreateContext.ContextID != contextID || create.CreateContext.VoiceID != "voice-1" {
				return fmt.Errorf("unexpected create_context: %+v", create)
			}
			if err := connection.WriteJSON(map[string]any{
				"context_created": map[string]any{"context_id": contextID},
			}); err != nil {
				return err
			}

			send, err := readSixtyDBInput(connection)
			if err != nil {
				return err
			}
			flush, err := readSixtyDBInput(connection)
			if err != nil {
				return err
			}
			if send.SendText == nil || send.SendText.ContextID != contextID || send.SendText.Text != []string{"Hello.", "Again."}[index] {
				return fmt.Errorf("unexpected send_text: %+v", send)
			}
			if flush.FlushContext == nil || flush.FlushContext.ContextID != contextID {
				return fmt.Errorf("unexpected flush_context: %+v", flush)
			}
			if err := connection.WriteJSON(map[string]any{
				"audio_chunk": map[string]any{
					"context_id":   contextID,
					"audioContent": base64.StdEncoding.EncodeToString(audio[index*2 : index*2+2]),
				},
			}); err != nil {
				return err
			}
			if err := connection.WriteJSON(map[string]any{
				"flush_completed": map[string]any{"context_id": contextID},
			}); err != nil {
				return err
			}

			closeContext, err := readSixtyDBInput(connection)
			if err != nil {
				return err
			}
			if closeContext.CloseContext == nil || closeContext.CloseContext.ContextID != contextID {
				return fmt.Errorf("unexpected close_context: %+v", closeContext)
			}
			if err := connection.WriteJSON(map[string]any{
				"context_closed": map[string]any{"context_id": contextID},
			}); err != nil {
				return err
			}
		}
		return nil
	})

	collector := testutil.NewPacketCollector()
	transformer, err := NewSixtyDBTextToSpeech(
		context.Background(),
		testutil.NewTestLogger(),
		sixtyDBCredential(t, map[string]any{
			"api_key":         "test-key",
			"deployment_type": "60db-cloud",
			"endpoint":        server.endpoint,
		}),
		collector.OnPacket,
		utils.Option{"speak.voice.id": "voice-1"},
	)
	require.NoError(t, err)
	tts, ok := transformer.(*sixtyDBCloudTTS)
	require.True(t, ok)

	require.NoError(t, tts.Initialize())
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{
		ContextID: sixtyDBTestContextID,
		Text:      "Hello.",
	}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{
		ContextID: sixtyDBTestContextID,
	}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TurnChangePacket{
		ContextID:         "message-2",
		PreviousContextID: sixtyDBTestContextID,
	}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{
		ContextID: "message-2",
		Text:      "Again.",
	}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{
		ContextID: "message-2",
	}))
	require.NoError(t, tts.Close(context.Background()))
	server.wait(t)

	require.Empty(t, sixtyDBErrorPackets(collector.GetPackets()))
	require.Len(t, collector.AudioPackets(), 2)
	require.Equal(t, audio[:2], collector.AudioPackets()[0].AudioChunk)
	require.Equal(t, sixtyDBTestContextID, collector.AudioPackets()[0].ContextID)
	require.Equal(t, audio[2:], collector.AudioPackets()[1].AudioChunk)
	require.Equal(t, "message-2", collector.AudioPackets()[1].ContextID)
	require.Len(t, collector.EndPackets(), 2)
}

func TestNewSixtyDBTextToSpeechSelectsDeployment(t *testing.T) {
	tests := []struct {
		name       string
		credential map[string]any
		want       any
	}{
		{
			name: "kaak",
			credential: map[string]any{
				"api_key":         "test-key",
				"deployment_type": "60db-kaak",
				"endpoint":        "ws://kaak.example/tts/v1/voice:streamBidirectional",
			},
			want: (*sixtyDBKaakTTS)(nil),
		},
		{
			name: "cloud",
			credential: map[string]any{
				"api_key": "test-key",
			},
			want: (*sixtyDBCloudTTS)(nil),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			transformer, err := NewSixtyDBTextToSpeech(
				context.Background(),
				testutil.NewTestLogger(),
				sixtyDBCredential(t, test.credential),
				func(...internal_type.Packet) error { return nil },
				utils.Option{"speak.voice.id": "voice-1"},
			)
			require.NoError(t, err)
			require.IsType(t, test.want, transformer)
			require.NoError(t, transformer.Close(context.Background()))
		})
	}
}

func TestCloudInitializeRejectsUnexpectedService(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		connection, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(writer, request, nil)
		if err != nil {
			return
		}
		defer connection.Close()
		_ = connection.WriteJSON(map[string]any{
			"connection_established": map[string]any{"service": "stt"},
		})
	}))
	defer server.Close()

	collector := testutil.NewPacketCollector()
	transformer, err := NewSixtyDBTextToSpeech(
		context.Background(),
		testutil.NewTestLogger(),
		sixtyDBCredential(t, map[string]any{
			"api_key":         "test-key",
			"deployment_type": "60db-cloud",
			"endpoint":        "ws" + strings.TrimPrefix(server.URL, "http"),
		}),
		collector.OnPacket,
		utils.Option{"speak.voice.id": "voice-1"},
	)
	require.NoError(t, err)
	require.EqualError(t, transformer.Initialize(), `60db-tts: unexpected service "stt"`)
	require.NoError(t, transformer.Close(context.Background()))
}
