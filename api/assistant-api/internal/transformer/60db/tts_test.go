package internal_transformer_sixtydb

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"

	"github.com/rapidaai/api/assistant-api/internal/observability"
	sixtydb_internal "github.com/rapidaai/api/assistant-api/internal/transformer/60db/internal"
	testutil "github.com/rapidaai/api/assistant-api/internal/transformer/tests/testutil"
	internal_type "github.com/rapidaai/api/assistant-api/internal/type"
	"github.com/rapidaai/pkg/commons"
	"github.com/rapidaai/pkg/utils"
)

const (
	sixtyDBTestContextID     = "message-1"
	sixtyDBContextCreatedKey = "context_created"
	sixtyDBAudioContentKey   = "audioContent"
	sixtyDBContextIDKey      = "context_id"
	sixtyDBAudioChunkKey     = "audio_chunk"
)

type sixtyDBTestServer struct {
	endpoint string
	done     chan error
	queries  chan url.Values
}

type sixtyDBRecordingLogger struct {
	commons.Logger
	errorCalls   atomic.Int32
	warningCalls atomic.Int32
}

func (logger *sixtyDBRecordingLogger) Errorf(string, ...interface{}) {
	logger.errorCalls.Add(1)
}

func (logger *sixtyDBRecordingLogger) Warnf(string, ...interface{}) {
	logger.warningCalls.Add(1)
}

func newSixtyDBTestServer(t *testing.T, handler func(*websocket.Conn, int32) error) *sixtyDBTestServer {
	t.Helper()
	var connections atomic.Int32
	done := make(chan error, 8)
	queries := make(chan url.Values, 8)
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		queries <- request.URL.Query()
		if request.URL.Query().Get("apiKey") != "test-key" {
			done <- fmt.Errorf("apiKey = %q", request.URL.Query().Get("apiKey"))
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		connection, err := upgrader.Upgrade(writer, request, nil)
		if err != nil {
			done <- err
			return
		}
		handlerErr := handler(connection, connections.Add(1))
		if closeErr := connection.Close(); handlerErr == nil {
			handlerErr = closeErr
		}
		done <- handlerErr
	}))
	t.Cleanup(server.Close)
	return &sixtyDBTestServer{
		endpoint: "ws" + strings.TrimPrefix(server.URL, "http"),
		done:     done,
		queries:  queries,
	}
}

func (server *sixtyDBTestServer) wait(t *testing.T) {
	t.Helper()
	select {
	case err := <-server.done:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for 60db WebSocket server")
	}
}

func authenticateSixtyDBConnection(connection *websocket.Conn) error {
	return connection.WriteJSON(map[string]any{
		"connection_established": map[string]any{"service": "tts"},
	})
}

func readSixtyDBInput(connection *websocket.Conn) (sixtydb_internal.TextToSpeechInput, error) {
	var input sixtydb_internal.TextToSpeechInput
	err := connection.ReadJSON(&input)
	return input, err
}

func prepareSixtyDBSynthesis(connection *websocket.Conn) (string, error) {
	if err := authenticateSixtyDBConnection(connection); err != nil {
		return "", err
	}
	create, err := readSixtyDBInput(connection)
	if err != nil {
		return "", err
	}
	if create.CreateContext == nil {
		return "", fmt.Errorf("expected create_context, got %+v", create)
	}
	contextID := create.CreateContext.ContextID
	if err := connection.WriteJSON(map[string]any{
		sixtyDBContextCreatedKey: map[string]any{sixtyDBContextIDKey: contextID},
	}); err != nil {
		return "", err
	}
	if _, err := readSixtyDBInput(connection); err != nil {
		return "", err
	}
	if _, err := readSixtyDBInput(connection); err != nil {
		return "", err
	}
	return contextID, nil
}

func newSixtyDBTestTTS(t *testing.T, endpoint string, onPacket func(...internal_type.Packet) error) (*sixtyDBTTS, *testutil.PacketCollector) {
	t.Helper()
	collector := testutil.NewPacketCollector()
	if onPacket == nil {
		onPacket = collector.OnPacket
	}
	transformer, err := NewSixtyDBTextToSpeech(
		context.Background(),
		testutil.NewTestLogger(),
		sixtyDBCredential(t, map[string]any{"api_key": "test-key", "endpoint": endpoint}),
		onPacket,
		utils.Option{"speak.voice.id": "voice-1"},
	)
	require.NoError(t, err)
	tts, ok := transformer.(*sixtyDBTTS)
	require.True(t, ok)
	t.Cleanup(func() { require.NoError(t, tts.Close(context.Background())) })
	return tts, collector
}

func sixtyDBErrorPackets(packets []internal_type.Packet) []internal_type.TextToSpeechErrorPacket {
	var failures []internal_type.TextToSpeechErrorPacket
	for _, packet := range packets {
		if failure, ok := packet.(internal_type.TextToSpeechErrorPacket); ok {
			failures = append(failures, failure)
		}
	}
	return failures
}

func TestTextToSpeechWebSocketLifecycle(t *testing.T) {
	audio := []byte{1, 2, 3, 4}
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn, _ int32) error {
		if err := authenticateSixtyDBConnection(connection); err != nil {
			return err
		}
		create, readErr := readSixtyDBInput(connection)
		if readErr != nil {
			return readErr
		}
		if create.CreateContext == nil || create.CreateContext.ContextID != sixtyDBTestContextID || create.CreateContext.VoiceID != "voice-1" {
			return fmt.Errorf("unexpected create context: %+v", create)
		}
		if create.CreateContext.Audio.Encoding != "LINEAR16" || create.CreateContext.Audio.SampleRate != 16000 {
			return fmt.Errorf("unexpected audio config: %+v", create.CreateContext.Audio)
		}
		if create.CreateContext.Speed != 1 || create.CreateContext.Stability != 50 || create.CreateContext.Similarity != 75 {
			return fmt.Errorf("unexpected voice settings: %+v", create.CreateContext)
		}
		if writeErr := connection.WriteJSON(map[string]any{
			sixtyDBContextCreatedKey: map[string]any{sixtyDBContextIDKey: sixtyDBTestContextID, "session_id": "session-1"},
		}); writeErr != nil {
			return writeErr
		}
		first, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		second, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		flush, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if first.SendText == nil || first.SendText.Text != "hello " || second.SendText == nil || second.SendText.Text != "world" {
			return fmt.Errorf("unexpected text messages: %+v %+v", first, second)
		}
		if flush.FlushContext == nil || flush.FlushContext.ContextID != sixtyDBTestContextID {
			return fmt.Errorf("unexpected flush: %+v", flush)
		}
		if err := connection.WriteJSON(map[string]any{
			sixtyDBAudioChunkKey: map[string]any{sixtyDBContextIDKey: sixtyDBTestContextID, sixtyDBAudioContentKey: base64.StdEncoding.EncodeToString(audio)},
		}); err != nil {
			return err
		}
		return connection.WriteJSON(map[string]any{
			"flush_completed": map[string]any{sixtyDBContextIDKey: sixtyDBTestContextID},
		})
	})
	tts, collector := newSixtyDBTestTTS(t, server.endpoint, nil)

	require.NoError(t, tts.Initialize())
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: sixtyDBTestContextID, Text: "hello "}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: sixtyDBTestContextID, Text: "world"}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: sixtyDBTestContextID}))
	collector.WaitForTTSEnd(t, 3*time.Second)
	server.wait(t)

	require.Empty(t, sixtyDBErrorPackets(collector.GetPackets()))
	require.Len(t, collector.AudioPackets(), 1)
	require.Equal(t, audio, collector.AudioPackets()[0].AudioChunk)
	require.Len(t, collector.EndPackets(), 1)
	require.Equal(t, sixtyDBTestContextID, collector.EndPackets()[0].ContextID)
	require.NotEmpty(t, collector.MetricPackets())
}

func TestTextToSpeechEmptyAudioErrorAfterFlushIsFailure(t *testing.T) {
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn, _ int32) error {
		contextID, err := prepareSixtyDBSynthesis(connection)
		if err != nil {
			return err
		}
		return connection.WriteJSON(map[string]any{
			"error": map[string]any{sixtyDBContextIDKey: contextID, "message": "Synthesis produced no audio."},
		})
	})
	tts, collector := newSixtyDBTestTTS(t, server.endpoint, nil)

	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: sixtyDBTestContextID, Text: "hello"}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: sixtyDBTestContextID}))
	collector.WaitFor(t, 3*time.Second, "TTS error packet", func() bool {
		return len(sixtyDBErrorPackets(collector.GetPackets())) == 1
	})
	server.wait(t)

	require.EqualError(t, sixtyDBErrorPackets(collector.GetPackets())[0].Error, "60db-tts: Synthesis produced no audio.")
	require.Empty(t, collector.EndPackets())
}

func TestTextToSpeechMalformedFrameDoesNotAbortContext(t *testing.T) {
	audio := []byte{4, 3, 2, 1}
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn, _ int32) error {
		contextID, err := prepareSixtyDBSynthesis(connection)
		if err != nil {
			return err
		}
		if err := connection.WriteMessage(websocket.TextMessage, []byte("{")); err != nil {
			return err
		}
		if err := connection.WriteJSON(map[string]any{
			sixtyDBAudioChunkKey: map[string]any{
				sixtyDBContextIDKey:    contextID,
				sixtyDBAudioContentKey: base64.StdEncoding.EncodeToString(audio),
			},
		}); err != nil {
			return err
		}
		return connection.WriteJSON(map[string]any{
			"flush_completed": map[string]any{sixtyDBContextIDKey: contextID},
		})
	})
	tts, collector := newSixtyDBTestTTS(t, server.endpoint, nil)

	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: sixtyDBTestContextID, Text: "hello"}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: sixtyDBTestContextID}))
	collector.WaitForTTSEnd(t, 3*time.Second)
	server.wait(t)

	require.Empty(t, sixtyDBErrorPackets(collector.GetPackets()))
	require.Equal(t, audio, collector.AudioPackets()[0].AudioChunk)
}

func TestTextToSpeechLogsAdvisoryWarningAndContinues(t *testing.T) {
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn, _ int32) error {
		contextID, err := prepareSixtyDBSynthesis(connection)
		if err != nil {
			return err
		}
		if err := connection.WriteJSON(map[string]any{
			"warning": map[string]any{
				sixtyDBContextIDKey: contextID,
				"code":              "provider_notice",
				"message":           "synthesis is still available",
			},
		}); err != nil {
			return err
		}
		return connection.WriteJSON(map[string]any{
			"flush_completed": map[string]any{sixtyDBContextIDKey: contextID},
		})
	})
	logger := &sixtyDBRecordingLogger{Logger: testutil.NewTestLogger()}
	collector := testutil.NewPacketCollector()
	transformer, err := NewSixtyDBTextToSpeech(
		context.Background(),
		logger,
		sixtyDBCredential(t, map[string]any{"api_key": "test-key", "endpoint": server.endpoint}),
		collector.OnPacket,
		utils.Option{"speak.voice.id": "voice-1"},
	)
	require.NoError(t, err)
	tts := transformer.(*sixtyDBTTS)
	t.Cleanup(func() { require.NoError(t, tts.Close(context.Background())) })

	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: sixtyDBTestContextID, Text: "hello"}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: sixtyDBTestContextID}))
	collector.WaitForTTSEnd(t, 3*time.Second)
	server.wait(t)

	require.EqualValues(t, 1, logger.warningCalls.Load())
	require.Empty(t, sixtyDBErrorPackets(collector.GetPackets()))
	require.Len(t, collector.EndPackets(), 1)
}

func TestTextToSpeechIgnoresPacketCallbackErrors(t *testing.T) {
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn, _ int32) error {
		contextID, err := prepareSixtyDBSynthesis(connection)
		if err != nil {
			return err
		}
		if err := connection.WriteJSON(map[string]any{
			sixtyDBAudioChunkKey: map[string]any{
				sixtyDBContextIDKey:    contextID,
				sixtyDBAudioContentKey: base64.StdEncoding.EncodeToString([]byte{1}),
			},
		}); err != nil {
			return err
		}
		return connection.WriteJSON(map[string]any{
			"flush_completed": map[string]any{sixtyDBContextIDKey: contextID},
		})
	})
	collector := testutil.NewPacketCollector()
	tts, _ := newSixtyDBTestTTS(t, server.endpoint, func(packets ...internal_type.Packet) error {
		_ = collector.OnPacket(packets...)
		return errors.New("callback failed")
	})

	require.NoError(t, tts.Initialize())
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: sixtyDBTestContextID, Text: "hello"}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: sixtyDBTestContextID}))
	collector.WaitForTTSEnd(t, 3*time.Second)
	require.NoError(t, tts.Close(context.Background()))
	server.wait(t)

	require.Empty(t, sixtyDBErrorPackets(collector.GetPackets()))
	require.Len(t, collector.AudioPackets(), 1)
	require.Len(t, collector.EndPackets(), 1)
}

func TestTextToSpeechProviderError(t *testing.T) {
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn, _ int32) error {
		if err := authenticateSixtyDBConnection(connection); err != nil {
			return err
		}
		create, readErr := readSixtyDBInput(connection)
		if readErr != nil {
			return readErr
		}
		return connection.WriteJSON(map[string]any{
			"error": map[string]any{sixtyDBContextIDKey: create.CreateContext.ContextID, "message": "Synthesis produced no audio."},
		})
	})
	tts, collector := newSixtyDBTestTTS(t, server.endpoint, nil)

	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: sixtyDBTestContextID, Text: "hello"}))
	collector.WaitFor(t, 3*time.Second, "TTS error packet", func() bool {
		return len(sixtyDBErrorPackets(collector.GetPackets())) == 1
	})
	server.wait(t)

	require.EqualError(t, sixtyDBErrorPackets(collector.GetPackets())[0].Error, "60db-tts: Synthesis produced no audio.")
	require.Equal(t, internal_type.TTSInvalidInput, sixtyDBErrorPackets(collector.GetPackets())[0].Type)
	require.Empty(t, collector.EndPackets())
}

func TestTextToSpeechContextCreationTimeout(t *testing.T) {
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn, _ int32) error {
		if err := authenticateSixtyDBConnection(connection); err != nil {
			return err
		}
		if _, err := readSixtyDBInput(connection); err != nil {
			return err
		}
		if _, _, err := connection.ReadMessage(); err == nil {
			return fmt.Errorf("context creation timeout left connection open")
		}
		return nil
	})
	tts, collector := newSixtyDBTestTTS(t, server.endpoint, nil)

	result := make(chan error, 1)
	go func() {
		result <- tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{
			ContextID: sixtyDBTestContextID,
			Text:      "hello",
		})
	}()
	select {
	case err := <-result:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for context creation timeout")
	}
	server.wait(t)

	failures := sixtyDBErrorPackets(collector.GetPackets())
	require.Len(t, failures, 1)
	require.Equal(t, internal_type.TTSNetworkTimeout, failures[0].Type)
	require.ErrorContains(t, failures[0].Error, "context creation timed out")
	require.Empty(t, collector.EndPackets())
}

func TestTextToSpeechContextCreationCallerCancellation(t *testing.T) {
	contextRequested := make(chan struct{})
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn, _ int32) error {
		if err := authenticateSixtyDBConnection(connection); err != nil {
			return err
		}
		if _, err := readSixtyDBInput(connection); err != nil {
			return err
		}
		close(contextRequested)
		if _, _, err := connection.ReadMessage(); err == nil {
			return fmt.Errorf("caller cancellation left connection open")
		}
		return nil
	})
	tts, collector := newSixtyDBTestTTS(t, server.endpoint, nil)
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		result <- tts.Transform(ctx, internal_type.TextToSpeechTextPacket{
			ContextID: sixtyDBTestContextID,
			Text:      "hello",
		})
	}()
	select {
	case <-contextRequested:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for context creation request")
	}
	cancel()

	select {
	case err := <-result:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for canceled transform")
	}
	server.wait(t)

	require.Empty(t, sixtyDBErrorPackets(collector.GetPackets()))
	require.Empty(t, collector.EndPackets())
}

func TestTextToSpeechRejectsMalformedAudio(t *testing.T) {
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn, _ int32) error {
		if err := authenticateSixtyDBConnection(connection); err != nil {
			return err
		}
		create, createErr := readSixtyDBInput(connection)
		if createErr != nil {
			return createErr
		}
		contextID := create.CreateContext.ContextID
		if writeErr := connection.WriteJSON(map[string]any{sixtyDBContextCreatedKey: map[string]any{sixtyDBContextIDKey: contextID}}); writeErr != nil {
			return writeErr
		}
		if _, readErr := readSixtyDBInput(connection); readErr != nil {
			return readErr
		}
		if _, readErr := readSixtyDBInput(connection); readErr != nil {
			return readErr
		}
		return connection.WriteJSON(map[string]any{
			sixtyDBAudioChunkKey: map[string]any{sixtyDBContextIDKey: contextID, sixtyDBAudioContentKey: "not-base64"},
		})
	})
	tts, collector := newSixtyDBTestTTS(t, server.endpoint, nil)

	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: sixtyDBTestContextID, Text: "hello"}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: sixtyDBTestContextID}))
	collector.WaitFor(t, 3*time.Second, "TTS error packet", func() bool {
		return len(sixtyDBErrorPackets(collector.GetPackets())) == 1
	})
	server.wait(t)

	require.Contains(t, sixtyDBErrorPackets(collector.GetPackets())[0].Error.Error(), "decode audio chunk")
	require.Empty(t, collector.EndPackets())
}

func TestTextToSpeechInterruptClosesConnectionAndReconnects(t *testing.T) {
	firstClosed := make(chan struct{})
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn, number int32) error {
		if err := authenticateSixtyDBConnection(connection); err != nil {
			return err
		}
		create, createErr := readSixtyDBInput(connection)
		if createErr != nil {
			return createErr
		}
		contextID := create.CreateContext.ContextID
		if writeErr := connection.WriteJSON(map[string]any{sixtyDBContextCreatedKey: map[string]any{sixtyDBContextIDKey: contextID}}); writeErr != nil {
			return writeErr
		}
		if _, readErr := readSixtyDBInput(connection); readErr != nil {
			return readErr
		}
		if number == 1 {
			if _, _, readErr := connection.ReadMessage(); readErr == nil {
				return fmt.Errorf("interrupted connection remained open")
			}
			close(firstClosed)
			return nil
		}
		flush, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if flush.FlushContext == nil {
			return fmt.Errorf("expected flush, got %+v", flush)
		}
		if err := connection.WriteJSON(map[string]any{
			sixtyDBAudioChunkKey: map[string]any{sixtyDBContextIDKey: contextID, sixtyDBAudioContentKey: base64.StdEncoding.EncodeToString([]byte{5, 6})},
		}); err != nil {
			return err
		}
		return connection.WriteJSON(map[string]any{"flush_completed": map[string]any{sixtyDBContextIDKey: contextID}})
	})
	tts, collector := newSixtyDBTestTTS(t, server.endpoint, nil)

	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: "old", Text: "old text"}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechInterruptPacket{ContextID: "old"}))
	select {
	case <-firstClosed:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for interrupted connection to close")
	}
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: "fresh", Text: "fresh text"}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: "fresh"}))
	collector.WaitForTTSEnd(t, 3*time.Second)
	server.wait(t)
	server.wait(t)

	require.Len(t, collector.AudioPackets(), 1)
	require.Equal(t, "fresh", collector.AudioPackets()[0].ContextID)
	require.Len(t, collector.EndPackets(), 1)
	require.Equal(t, "fresh", collector.EndPackets()[0].ContextID)
	require.Empty(t, sixtyDBErrorPackets(collector.GetPackets()))
}

func TestTextToSpeechInterruptDuringConnectRetiresContext(t *testing.T) {
	connected := make(chan struct{})
	releaseAuthentication := make(chan struct{})
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn, _ int32) error {
		close(connected)
		<-releaseAuthentication
		if err := authenticateSixtyDBConnection(connection); err != nil {
			return err
		}
		if err := connection.SetReadDeadline(time.Now().Add(250 * time.Millisecond)); err != nil {
			return err
		}
		if _, _, err := connection.ReadMessage(); err == nil {
			return fmt.Errorf("interrupted context was sent after connect")
		}
		return nil
	})
	tts, collector := newSixtyDBTestTTS(t, server.endpoint, nil)

	result := make(chan error, 1)
	go func() {
		result <- tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{
			ContextID: sixtyDBTestContextID,
			Text:      "old response",
		})
	}()
	select {
	case <-connected:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for 60db connection")
	}
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechInterruptPacket{ContextID: sixtyDBTestContextID}))
	close(releaseAuthentication)
	select {
	case err := <-result:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for interrupted transform")
	}
	server.wait(t)

	require.Empty(t, collector.AudioPackets())
	require.Empty(t, collector.EndPackets())
	require.Empty(t, sixtyDBErrorPackets(collector.GetPackets()))
}

func TestNewSixtyDBTextToSpeechReturnsValidationErrorWithoutLogging(t *testing.T) {
	logger := &sixtyDBRecordingLogger{Logger: testutil.NewTestLogger()}

	transformer, err := NewSixtyDBTextToSpeech(
		context.Background(),
		logger,
		sixtyDBCredential(t, map[string]any{}),
		func(...internal_type.Packet) error { return nil },
		utils.Option{"speak.voice.id": "voice-1"},
	)

	require.Nil(t, transformer)
	require.EqualError(t, err, "60db-tts: api_key is required in credentials")
	require.Zero(t, logger.errorCalls.Load())
}

func TestTextToSpeechAuthenticationFailure(t *testing.T) {
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn, _ int32) error {
		return connection.WriteJSON(map[string]any{"error": map[string]any{"message": "invalid API key"}})
	})
	tts, _ := newSixtyDBTestTTS(t, server.endpoint, nil)

	require.EqualError(t, tts.Initialize(), "60db-tts: authenticate: invalid API key")
	server.wait(t)
}

func TestTextToSpeechCustomEndpointPreservesQuery(t *testing.T) {
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn, _ int32) error {
		if err := authenticateSixtyDBConnection(connection); err != nil {
			return err
		}
		if _, _, err := connection.ReadMessage(); err == nil {
			return fmt.Errorf("closed transformer connection remained open")
		}
		return nil
	})
	tts, _ := newSixtyDBTestTTS(t, server.endpoint+"?workspace=custom", nil)

	require.NoError(t, tts.Initialize())
	select {
	case query := <-server.queries:
		require.Equal(t, "test-key", query.Get("apiKey"))
		require.Equal(t, "custom", query.Get("workspace"))
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for custom endpoint request")
	}
	require.NoError(t, tts.Close(context.Background()))
	server.wait(t)
}

func TestTextToSpeechCloseIsIdempotent(t *testing.T) {
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn, _ int32) error {
		if err := authenticateSixtyDBConnection(connection); err != nil {
			return err
		}
		_, _, readErr := connection.ReadMessage()
		if readErr == nil {
			return fmt.Errorf("closed transformer connection remained open")
		}
		return nil
	})
	tts, collector := newSixtyDBTestTTS(t, server.endpoint, nil)

	require.NoError(t, tts.Initialize())
	require.NoError(t, tts.Close(context.Background()))
	require.NoError(t, tts.Close(context.Background()))
	server.wait(t)

	closedEvents := 0
	for _, packet := range collector.EventPackets() {
		if packet.Record.Event == observability.TTSClosed {
			closedEvents++
		}
	}
	require.Equal(t, 1, closedEvents)
}
