package internal_transformer_sixtydb

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"

	sixtydb_internal "github.com/rapidaai/api/assistant-api/internal/transformer/60db/internal"
	testutil "github.com/rapidaai/api/assistant-api/internal/transformer/tests/testutil"
	internal_type "github.com/rapidaai/api/assistant-api/internal/type"
	"github.com/rapidaai/pkg/commons"
	"github.com/rapidaai/pkg/utils"
)

const sixtyDBTestContextID = "message-1"

type sixtyDBTestServer struct {
	endpoint string
	done     chan error
}

type sixtyDBTestLogger struct {
	commons.Logger
	mu       sync.Mutex
	messages []string
}

func (logger *sixtyDBTestLogger) Debugf(format string, args ...interface{}) {
	logger.mu.Lock()
	logger.messages = append(logger.messages, fmt.Sprintf(format, args...))
	logger.mu.Unlock()
}

func (logger *sixtyDBTestLogger) contains(message string) bool {
	logger.mu.Lock()
	defer logger.mu.Unlock()
	return strings.Contains(strings.Join(logger.messages, "\n"), message)
}

func newSixtyDBTestServer(t *testing.T, handler func(*websocket.Conn) error) *sixtyDBTestServer {
	t.Helper()
	done := make(chan error, 1)
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("X-API-Key") != "test-key" {
			done <- fmt.Errorf("X-API-Key is missing")
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		connection, err := upgrader.Upgrade(writer, request, nil)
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

func (server *sixtyDBTestServer) wait(t *testing.T) {
	t.Helper()
	select {
	case err := <-server.done:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for 60db test server")
	}
}

func readSixtyDBInput(connection *websocket.Conn) (sixtydb_internal.TextToSpeechInput, error) {
	var input sixtydb_internal.TextToSpeechInput
	err := connection.ReadJSON(&input)
	return input, err
}

func newSixtyDBTestTTS(t *testing.T, endpoint string) (*sixtyDBKaakTTS, *testutil.PacketCollector) {
	t.Helper()
	collector := testutil.NewPacketCollector()
	transformer, err := NewSixtyDBTextToSpeech(
		context.Background(),
		testutil.NewTestLogger(),
		sixtyDBCredential(t, map[string]any{"api_key": "test-key", "deployment_type": "60db-kaak", "endpoint": endpoint}),
		collector.OnPacket,
		utils.Option{"speak.voice.id": "voice-1"},
	)
	require.NoError(t, err)
	tts, ok := transformer.(*sixtyDBKaakTTS)
	require.True(t, ok)
	return tts, collector
}

func sixtyDBErrorPackets(packets []internal_type.Packet) []internal_type.TextToSpeechErrorPacket {
	var errors []internal_type.TextToSpeechErrorPacket
	for _, packet := range packets {
		if failure, ok := packet.(internal_type.TextToSpeechErrorPacket); ok {
			errors = append(errors, failure)
		}
	}
	return errors
}

func TestTextToSpeechReusesContextAcrossTurns(t *testing.T) {
	audio := []byte{1, 2, 3, 4}
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn) error {
		create, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if create.CreateContext == nil || create.CreateContext.ContextID != sixtyDBTestContextID || create.CreateContext.VoiceID != "voice-1" {
			return fmt.Errorf("unexpected create_context: %+v", create)
		}
		if err := connection.WriteJSON(map[string]any{
			"context_created": map[string]any{"context_id": sixtyDBTestContextID, "session_id": "session-1"},
		}); err != nil {
			return err
		}

		for index, text := range []string{"First sentence.", "Second sentence."} {
			send, err := readSixtyDBInput(connection)
			if err != nil {
				return err
			}
			flush, err := readSixtyDBInput(connection)
			if err != nil {
				return err
			}
			if send.SendText == nil || send.SendText.Text != text || flush.FlushContext == nil {
				return fmt.Errorf("unexpected synthesis messages: %+v %+v", send, flush)
			}
			if index == 0 {
				if err := connection.WriteJSON(map[string]any{"ping": 123}); err != nil {
					return err
				}
				pong, err := readSixtyDBInput(connection)
				if err != nil || string(pong.Pong) != "123" {
					return fmt.Errorf("unexpected pong: %s: %w", pong.Pong, err)
				}
			}
			if err := connection.WriteJSON(map[string]any{
				"audio_chunk": map[string]any{
					"context_id":   sixtyDBTestContextID,
					"audioContent": base64.StdEncoding.EncodeToString(audio[index*2 : index*2+2]),
				},
			}); err != nil {
				return err
			}
			if err := connection.WriteJSON(map[string]any{
				"flush_completed": map[string]any{"context_id": sixtyDBTestContextID},
			}); err != nil {
				return err
			}
		}

		closeContext, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if closeContext.CloseContext == nil {
			return fmt.Errorf("expected close_context, got %+v", closeContext)
		}
		return nil
	})
	tts, collector := newSixtyDBTestTTS(t, server.endpoint)

	require.NoError(t, tts.Initialize())
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{
		ContextID: sixtyDBTestContextID,
		Text:      "First sentence.",
	}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: sixtyDBTestContextID}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TurnChangePacket{
		ContextID:         "message-2",
		PreviousContextID: sixtyDBTestContextID,
	}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{
		ContextID: "message-2",
		Text:      "Second sentence.",
	}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: "message-2"}))
	require.NoError(t, tts.Close(context.Background()))
	server.wait(t)

	require.Empty(t, sixtyDBErrorPackets(collector.GetPackets()))
	require.Len(t, collector.AudioPackets(), 2)
	require.Equal(t, sixtyDBTestContextID, collector.AudioPackets()[0].ContextID)
	require.Equal(t, "message-2", collector.AudioPackets()[1].ContextID)
	require.Equal(t, audio[:2], collector.AudioPackets()[0].AudioChunk)
	require.Equal(t, audio[2:], collector.AudioPackets()[1].AudioChunk)
	require.Len(t, collector.EndPackets(), 2)
}

func TestTextToSpeechInterruptAbortsFlushAndDropsLateAudio(t *testing.T) {
	flushStarted := make(chan struct{})
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn) error {
		create, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if err := connection.WriteJSON(map[string]any{
			"context_created": map[string]any{"context_id": create.CreateContext.ContextID},
		}); err != nil {
			return err
		}
		if _, err := readSixtyDBInput(connection); err != nil {
			return err
		}
		if _, err := readSixtyDBInput(connection); err != nil {
			return err
		}
		close(flushStarted)
		abort, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if abort.AbortContext == nil {
			return fmt.Errorf("expected abort_context, got %+v", abort)
		}
		if err := connection.WriteJSON(map[string]any{
			"audio_chunk": map[string]any{
				"context_id":   create.CreateContext.ContextID,
				"audioContent": base64.StdEncoding.EncodeToString([]byte{1, 2}),
			},
		}); err != nil {
			return err
		}
		if err := connection.WriteJSON(map[string]any{
			"error": map[string]any{
				"context_id": create.CreateContext.ContextID,
				"code":       499,
				"message":    "Synthesis interrupted.",
			},
		}); err != nil {
			return err
		}
		if err := connection.WriteJSON(map[string]any{
			"context_aborted": map[string]any{"context_id": create.CreateContext.ContextID},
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
		if send.SendText == nil || send.SendText.Text != "New response." || flush.FlushContext == nil {
			return fmt.Errorf("unexpected post-abort synthesis: %+v %+v", send, flush)
		}
		if err := connection.WriteJSON(map[string]any{
			"audio_chunk": map[string]any{
				"context_id":   create.CreateContext.ContextID,
				"audioContent": base64.StdEncoding.EncodeToString([]byte{3, 4}),
			},
		}); err != nil {
			return err
		}
		if err := connection.WriteJSON(map[string]any{
			"flush_completed": map[string]any{"context_id": create.CreateContext.ContextID},
		}); err != nil {
			return err
		}
		closeContext, err := readSixtyDBInput(connection)
		if err != nil || closeContext.CloseContext == nil {
			return fmt.Errorf("expected close_context: %+v: %w", closeContext, err)
		}
		return nil
	})
	tts, collector := newSixtyDBTestTTS(t, server.endpoint)

	logger := &sixtyDBTestLogger{Logger: testutil.NewTestLogger()}
	tts.logger = logger
	firstDone := make(chan error, 1)
	go func() {
		firstDone <- tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{
			ContextID: sixtyDBTestContextID,
			Text:      "Interrupted response.",
		})
	}()
	select {
	case <-flushStarted:
	case <-time.After(time.Second):
		t.Fatal("first flush did not start")
	}
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechInterruptPacket{ContextID: sixtyDBTestContextID}))
	require.NoError(t, <-firstDone)
	require.NoError(t, tts.Transform(context.Background(), internal_type.TurnChangePacket{
		ContextID:         "message-2",
		PreviousContextID: sixtyDBTestContextID,
	}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{
		ContextID: "message-2",
		Text:      "New response.",
	}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: "message-2"}))
	require.NoError(t, tts.Close(context.Background()))
	server.wait(t)

	require.Empty(t, sixtyDBErrorPackets(collector.GetPackets()))
	require.True(t, logger.contains("provider error for retired context"))
	require.True(t, logger.contains("context aborted for retired context"))
	require.Len(t, collector.AudioPackets(), 1)
	require.Equal(t, "message-2", collector.AudioPackets()[0].ContextID)
	require.Equal(t, []byte{3, 4}, collector.AudioPackets()[0].AudioChunk)
	require.Len(t, collector.EndPackets(), 1)
}

func TestTextToSpeechEmptyAudioCompletesFlushWithoutError(t *testing.T) {
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn) error {
		create, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if err := connection.WriteJSON(map[string]any{
			"context_created": map[string]any{"context_id": create.CreateContext.ContextID},
		}); err != nil {
			return err
		}
		if _, err := readSixtyDBInput(connection); err != nil {
			return err
		}
		if _, err := readSixtyDBInput(connection); err != nil {
			return err
		}
		if err := connection.WriteJSON(map[string]any{
			"error": map[string]any{"code": 204, "message": "Synthesis produced no audio."},
		}); err != nil {
			return err
		}
		closeContext, err := readSixtyDBInput(connection)
		if err != nil || closeContext.CloseContext == nil {
			return fmt.Errorf("expected close_context: %+v: %w", closeContext, err)
		}
		return nil
	})
	tts, collector := newSixtyDBTestTTS(t, server.endpoint)

	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{
		ContextID: sixtyDBTestContextID,
		Text:      "Hello.",
	}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: sixtyDBTestContextID}))
	require.NoError(t, tts.Close(context.Background()))
	server.wait(t)

	require.Empty(t, sixtyDBErrorPackets(collector.GetPackets()))
	require.Len(t, collector.EndPackets(), 1)
}

func TestTextToSpeechWaitsForCanceledContextCreation(t *testing.T) {
	createReceived := make(chan struct{})
	startNextText := make(chan struct{})
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn) error {
		create, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		close(createReceived)
		<-startNextText

		nextInput := make(chan struct {
			input sixtydb_internal.TextToSpeechInput
			err   error
		}, 1)
		go func() {
			input, err := readSixtyDBInput(connection)
			nextInput <- struct {
				input sixtydb_internal.TextToSpeechInput
				err   error
			}{input: input, err: err}
		}()
		select {
		case input := <-nextInput:
			return fmt.Errorf("received input before context_created: %+v: %v", input.input, input.err)
		case <-time.After(100 * time.Millisecond):
		}

		if err := connection.WriteJSON(map[string]any{
			"context_created": map[string]any{"context_id": create.CreateContext.ContextID},
		}); err != nil {
			return err
		}
		send := <-nextInput
		if send.err != nil || send.input.SendText == nil || send.input.SendText.Text != "Second attempt." {
			return fmt.Errorf("unexpected send_text: %+v: %w", send.input, send.err)
		}
		flush, err := readSixtyDBInput(connection)
		if err != nil || flush.FlushContext == nil {
			return fmt.Errorf("expected flush_context: %+v: %w", flush, err)
		}
		if err := connection.WriteJSON(map[string]any{
			"flush_completed": map[string]any{"context_id": create.CreateContext.ContextID},
		}); err != nil {
			return err
		}
		closeContext, err := readSixtyDBInput(connection)
		if err != nil || closeContext.CloseContext == nil {
			return fmt.Errorf("expected close_context: %+v: %w", closeContext, err)
		}
		return nil
	})
	tts, _ := newSixtyDBTestTTS(t, server.endpoint)

	ctx, cancel := context.WithCancel(context.Background())
	firstDone := make(chan error, 1)
	go func() {
		firstDone <- tts.Transform(ctx, internal_type.TextToSpeechTextPacket{
			ContextID: sixtyDBTestContextID,
			Text:      "Canceled attempt.",
		})
	}()
	<-createReceived
	cancel()
	require.ErrorIs(t, <-firstDone, context.Canceled)

	secondDone := make(chan error, 1)
	go func() {
		secondDone <- tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{
			ContextID: sixtyDBTestContextID,
			Text:      "Second attempt.",
		})
	}()
	close(startNextText)
	require.NoError(t, <-secondDone)
	require.NoError(t, tts.Close(context.Background()))
	server.wait(t)
}

func TestTextToSpeechWaitsForCanceledFlush(t *testing.T) {
	flushReceived := make(chan struct{})
	startNextText := make(chan struct{})
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn) error {
		create, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if err := connection.WriteJSON(map[string]any{
			"context_created": map[string]any{"context_id": create.CreateContext.ContextID},
		}); err != nil {
			return err
		}
		if _, err := readSixtyDBInput(connection); err != nil {
			return err
		}
		if _, err := readSixtyDBInput(connection); err != nil {
			return err
		}
		close(flushReceived)
		<-startNextText

		nextInput := make(chan struct {
			input sixtydb_internal.TextToSpeechInput
			err   error
		}, 1)
		go func() {
			input, err := readSixtyDBInput(connection)
			nextInput <- struct {
				input sixtydb_internal.TextToSpeechInput
				err   error
			}{input: input, err: err}
		}()
		select {
		case input := <-nextInput:
			return fmt.Errorf("received input before prior flush_completed: %+v: %v", input.input, input.err)
		case <-time.After(100 * time.Millisecond):
		}

		if err := connection.WriteJSON(map[string]any{
			"flush_completed": map[string]any{"context_id": create.CreateContext.ContextID},
		}); err != nil {
			return err
		}
		send := <-nextInput
		if send.err != nil || send.input.SendText == nil || send.input.SendText.Text != "Second sentence." {
			return fmt.Errorf("unexpected send_text: %+v: %w", send.input, send.err)
		}
		flush, err := readSixtyDBInput(connection)
		if err != nil || flush.FlushContext == nil {
			return fmt.Errorf("expected flush_context: %+v: %w", flush, err)
		}
		if err := connection.WriteJSON(map[string]any{
			"flush_completed": map[string]any{"context_id": create.CreateContext.ContextID},
		}); err != nil {
			return err
		}
		closeContext, err := readSixtyDBInput(connection)
		if err != nil || closeContext.CloseContext == nil {
			return fmt.Errorf("expected close_context: %+v: %w", closeContext, err)
		}
		return nil
	})
	tts, _ := newSixtyDBTestTTS(t, server.endpoint)

	ctx, cancel := context.WithCancel(context.Background())
	firstDone := make(chan error, 1)
	go func() {
		firstDone <- tts.Transform(ctx, internal_type.TextToSpeechTextPacket{
			ContextID: sixtyDBTestContextID,
			Text:      "First sentence.",
		})
	}()
	<-flushReceived
	cancel()
	require.ErrorIs(t, <-firstDone, context.Canceled)

	secondDone := make(chan error, 1)
	go func() {
		secondDone <- tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{
			ContextID: sixtyDBTestContextID,
			Text:      "Second sentence.",
		})
	}()
	close(startNextText)
	require.NoError(t, <-secondDone)
	require.NoError(t, tts.Close(context.Background()))
	server.wait(t)
}

func TestTextToSpeechRespondsToPingWhileCreatingContext(t *testing.T) {
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn) error {
		create, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if err := connection.WriteJSON(map[string]any{"ping": 123}); err != nil {
			return err
		}
		pong, err := readSixtyDBInput(connection)
		if err != nil || string(pong.Pong) != "123" {
			return fmt.Errorf("unexpected pong: %s: %w", pong.Pong, err)
		}
		if err := connection.WriteJSON(map[string]any{
			"context_created": map[string]any{"context_id": create.CreateContext.ContextID},
		}); err != nil {
			return err
		}
		if _, err := readSixtyDBInput(connection); err != nil {
			return err
		}
		flush, err := readSixtyDBInput(connection)
		if err != nil || flush.FlushContext == nil {
			return fmt.Errorf("expected flush_context: %+v: %w", flush, err)
		}
		if err := connection.WriteJSON(map[string]any{
			"flush_completed": map[string]any{"context_id": create.CreateContext.ContextID},
		}); err != nil {
			return err
		}
		closeContext, err := readSixtyDBInput(connection)
		if err != nil || closeContext.CloseContext == nil {
			return fmt.Errorf("expected close_context: %+v: %w", closeContext, err)
		}
		return nil
	})
	tts, _ := newSixtyDBTestTTS(t, server.endpoint)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	require.NoError(t, tts.Transform(ctx, internal_type.TextToSpeechTextPacket{
		ContextID: sixtyDBTestContextID,
		Text:      "Hello.",
	}))
	require.NoError(t, tts.Close(context.Background()))
	server.wait(t)
}

func TestInitializeReportsUpgradeStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		require.Equal(t, "test-key", request.Header.Get("X-API-Key"))
		writer.WriteHeader(http.StatusForbidden)
	}))
	t.Cleanup(server.Close)
	tts, _ := newSixtyDBTestTTS(t, "ws"+strings.TrimPrefix(server.URL, "http"))

	require.EqualError(t, tts.Initialize(), "60db-tts: connect: HTTP 403 Forbidden: websocket: bad handshake")
}
