package internal_transformer_sixtydb

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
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
	errorCalls atomic.Int32
}

func (logger *sixtyDBRecordingLogger) Errorf(string, ...interface{}) {
	logger.errorCalls.Add(1)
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
		firstFlush, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if first.SendText == nil || first.SendText.Text != "hello " {
			return fmt.Errorf("unexpected first text: %+v", first)
		}
		if firstFlush.FlushContext == nil || firstFlush.FlushContext.ContextID != sixtyDBTestContextID {
			return fmt.Errorf("unexpected first flush: %+v", firstFlush)
		}
		if err := connection.WriteJSON(map[string]any{
			sixtyDBAudioChunkKey: map[string]any{sixtyDBContextIDKey: sixtyDBTestContextID, sixtyDBAudioContentKey: base64.StdEncoding.EncodeToString(audio[:2])},
		}); err != nil {
			return err
		}
		if err := connection.WriteJSON(map[string]any{
			"flush_completed": map[string]any{sixtyDBContextIDKey: sixtyDBTestContextID},
		}); err != nil {
			return err
		}

		second, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		secondFlush, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if second.SendText == nil || second.SendText.Text != "world" {
			return fmt.Errorf("unexpected second text: %+v", second)
		}
		if secondFlush.FlushContext == nil || secondFlush.FlushContext.ContextID != sixtyDBTestContextID {
			return fmt.Errorf("unexpected second flush: %+v", secondFlush)
		}
		if err := connection.WriteJSON(map[string]any{
			sixtyDBAudioChunkKey: map[string]any{sixtyDBContextIDKey: sixtyDBTestContextID, sixtyDBAudioContentKey: base64.StdEncoding.EncodeToString(audio[2:])},
		}); err != nil {
			return err
		}
		if err := connection.WriteJSON(map[string]any{
			"flush_completed": map[string]any{sixtyDBContextIDKey: sixtyDBTestContextID},
		}); err != nil {
			return err
		}
		closeContext, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if closeContext.CloseContext == nil || closeContext.CloseContext.ContextID != sixtyDBTestContextID {
			return fmt.Errorf("unexpected close context: %+v", closeContext)
		}
		return connection.WriteJSON(map[string]any{
			"context_closed": map[string]any{sixtyDBContextIDKey: sixtyDBTestContextID},
		})
	})
	tts, collector := newSixtyDBTestTTS(t, server.endpoint, nil)

	require.NoError(t, tts.Initialize())
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: sixtyDBTestContextID, Text: "hello "}))
	collector.WaitFor(t, 3*time.Second, "first streaming audio packet", func() bool {
		return len(collector.AudioPackets()) == 1
	})
	require.Empty(t, collector.EndPackets())
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: sixtyDBTestContextID, Text: "world"}))
	collector.WaitFor(t, 3*time.Second, "second streaming audio packet", func() bool {
		return len(collector.AudioPackets()) == 2
	})
	require.Empty(t, collector.EndPackets())
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: sixtyDBTestContextID}))
	collector.WaitForTTSEnd(t, 3*time.Second)
	server.wait(t)

	require.Empty(t, sixtyDBErrorPackets(collector.GetPackets()))
	require.Len(t, collector.AudioPackets(), 2)
	require.Equal(t, audio[:2], collector.AudioPackets()[0].AudioChunk)
	require.Equal(t, audio[2:], collector.AudioPackets()[1].AudioChunk)
	require.Len(t, collector.EndPackets(), 1)
	require.Equal(t, sixtyDBTestContextID, collector.EndPackets()[0].ContextID)
	require.NotEmpty(t, collector.MetricPackets())
}

func TestTextToSpeechDoneDrainsTextQueuedBehindFlush(t *testing.T) {
	firstFlushReceived := make(chan struct{})
	completeFirstFlush := make(chan struct{})
	releaseFirstFlush := sync.OnceFunc(func() { close(completeFirstFlush) })
	t.Cleanup(releaseFirstFlush)
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn, _ int32) error {
		if err := authenticateSixtyDBConnection(connection); err != nil {
			return err
		}
		create, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		contextID := create.CreateContext.ContextID
		if err := connection.WriteJSON(map[string]any{
			sixtyDBContextCreatedKey: map[string]any{sixtyDBContextIDKey: contextID},
		}); err != nil {
			return err
		}
		firstText, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		firstFlush, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if firstText.SendText == nil || firstText.SendText.Text != "first " || firstFlush.FlushContext == nil {
			return fmt.Errorf("unexpected first synthesis: %+v %+v", firstText, firstFlush)
		}
		close(firstFlushReceived)
		<-completeFirstFlush
		if err := connection.WriteJSON(map[string]any{
			"flush_completed": map[string]any{sixtyDBContextIDKey: contextID},
		}); err != nil {
			return err
		}

		queuedText, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		queuedFlush, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if queuedText.SendText == nil || queuedText.SendText.Text != "second" || queuedFlush.FlushContext == nil {
			return fmt.Errorf("unexpected queued synthesis: %+v %+v", queuedText, queuedFlush)
		}
		if err := connection.WriteJSON(map[string]any{
			sixtyDBAudioChunkKey: map[string]any{
				sixtyDBContextIDKey:    contextID,
				sixtyDBAudioContentKey: base64.StdEncoding.EncodeToString([]byte{3, 4}),
			},
		}); err != nil {
			return err
		}
		if err := connection.WriteJSON(map[string]any{
			"flush_completed": map[string]any{sixtyDBContextIDKey: contextID},
		}); err != nil {
			return err
		}
		closeContext, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if closeContext.CloseContext == nil || closeContext.CloseContext.ContextID != contextID {
			return fmt.Errorf("unexpected close context: %+v", closeContext)
		}
		return connection.WriteJSON(map[string]any{
			"context_closed": map[string]any{sixtyDBContextIDKey: contextID},
		})
	})
	tts, collector := newSixtyDBTestTTS(t, server.endpoint, nil)

	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: sixtyDBTestContextID, Text: "first "}))
	select {
	case <-firstFlushReceived:
	case <-time.After(time.Second):
		t.Fatal("first flush was not sent")
	}
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: sixtyDBTestContextID, Text: "second"}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: sixtyDBTestContextID}))
	require.Empty(t, collector.EndPackets())
	releaseFirstFlush()
	collector.WaitForTTSEnd(t, 3*time.Second)
	server.wait(t)

	require.Empty(t, sixtyDBErrorPackets(collector.GetPackets()))
	require.Len(t, collector.AudioPackets(), 1)
	require.Equal(t, []byte{3, 4}, collector.AudioPackets()[0].AudioChunk)
	require.Len(t, collector.EndPackets(), 1)
}

func TestTextToSpeechFlushCompletionRequiresDone(t *testing.T) {
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn, _ int32) error {
		if err := authenticateSixtyDBConnection(connection); err != nil {
			return err
		}
		create, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		contextID := create.CreateContext.ContextID
		if err := connection.WriteJSON(map[string]any{
			sixtyDBContextCreatedKey: map[string]any{sixtyDBContextIDKey: contextID},
		}); err != nil {
			return err
		}
		text, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		flush, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if text.SendText == nil || text.SendText.Text != "hello" || flush.FlushContext == nil {
			return fmt.Errorf("unexpected synthesis: %+v %+v", text, flush)
		}
		if err := connection.WriteJSON(map[string]any{
			"flush_completed": map[string]any{sixtyDBContextIDKey: contextID},
		}); err != nil {
			return err
		}
		if err := connection.WriteJSON(map[string]any{
			sixtyDBAudioChunkKey: map[string]any{
				sixtyDBContextIDKey:    contextID,
				sixtyDBAudioContentKey: base64.StdEncoding.EncodeToString([]byte{1, 2}),
			},
		}); err != nil {
			return err
		}
		closeContext, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if closeContext.CloseContext == nil || closeContext.CloseContext.ContextID != contextID {
			return fmt.Errorf("unexpected close context: %+v", closeContext)
		}
		return connection.WriteJSON(map[string]any{
			"context_closed": map[string]any{sixtyDBContextIDKey: contextID},
		})
	})
	tts, collector := newSixtyDBTestTTS(t, server.endpoint, nil)

	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{
		ContextID: sixtyDBTestContextID,
		Text:      "hello",
	}))
	collector.WaitFor(t, 3*time.Second, "audio after completed flush", func() bool {
		return len(collector.AudioPackets()) == 1
	})
	require.Empty(t, collector.EndPackets())
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: sixtyDBTestContextID}))
	collector.WaitForTTSEnd(t, 3*time.Second)
	server.wait(t)

	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{
		ContextID: sixtyDBTestContextID,
		Text:      "late",
	}))
	require.Len(t, collector.EndPackets(), 1)
	require.Empty(t, sixtyDBErrorPackets(collector.GetPackets()))
	require.Equal(t, 1, len(server.queries))
}

func TestTextToSpeechCanceledQueuedTextIsNotSynthesized(t *testing.T) {
	firstFlushReceived := make(chan struct{})
	completeFirstFlush := make(chan struct{})
	releaseFirstFlush := sync.OnceFunc(func() { close(completeFirstFlush) })
	t.Cleanup(releaseFirstFlush)
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn, _ int32) error {
		if err := authenticateSixtyDBConnection(connection); err != nil {
			return err
		}
		create, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		contextID := create.CreateContext.ContextID
		if err := connection.WriteJSON(map[string]any{
			sixtyDBContextCreatedKey: map[string]any{sixtyDBContextIDKey: contextID},
		}); err != nil {
			return err
		}
		firstText, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		firstFlush, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if firstText.SendText == nil || firstText.SendText.Text != "first" || firstFlush.FlushContext == nil {
			return fmt.Errorf("unexpected first synthesis: %+v %+v", firstText, firstFlush)
		}
		close(firstFlushReceived)
		<-completeFirstFlush
		if err := connection.WriteJSON(map[string]any{
			"flush_completed": map[string]any{sixtyDBContextIDKey: contextID},
		}); err != nil {
			return err
		}
		next, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if next.CloseContext == nil || next.CloseContext.ContextID != contextID {
			return fmt.Errorf("canceled text reached provider: %+v", next)
		}
		return connection.WriteJSON(map[string]any{
			"context_closed": map[string]any{sixtyDBContextIDKey: contextID},
		})
	})
	tts, collector := newSixtyDBTestTTS(t, server.endpoint, nil)

	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{
		ContextID: sixtyDBTestContextID,
		Text:      "first",
	}))
	select {
	case <-firstFlushReceived:
	case <-time.After(time.Second):
		t.Fatal("first flush was not sent")
	}
	queuedContext, cancelQueued := context.WithCancel(context.Background())
	require.NoError(t, tts.Transform(queuedContext, internal_type.TextToSpeechTextPacket{
		ContextID: sixtyDBTestContextID,
		Text:      "canceled",
	}))
	cancelQueued()
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: sixtyDBTestContextID}))
	releaseFirstFlush()
	collector.WaitForTTSEnd(t, 3*time.Second)
	server.wait(t)

	require.Empty(t, sixtyDBErrorPackets(collector.GetPackets()))
	require.Len(t, collector.EndPackets(), 1)
}

func TestTextToSpeechBlockedAudioDoesNotBlockControl(t *testing.T) {
	for _, test := range []struct {
		name   string
		packet internal_type.Packet
	}{
		{name: "done", packet: internal_type.TextToSpeechDonePacket{ContextID: sixtyDBTestContextID}},
		{name: "interrupt", packet: internal_type.TextToSpeechInterruptPacket{ContextID: sixtyDBTestContextID}},
	} {
		t.Run(test.name, func(t *testing.T) {
			entered := make(chan struct{})
			unblock := make(chan struct{})
			release := sync.OnceFunc(func() { close(unblock) })
			t.Cleanup(release)
			collector := testutil.NewPacketCollector()
			tts := &sixtyDBTTS{
				ctx:       context.Background(),
				retired:   make(map[string]struct{}),
				contextID: sixtyDBTestContextID,
				logger:    testutil.NewTestLogger(),
				onPacket: func(packets ...internal_type.Packet) error {
					for _, packet := range packets {
						if _, ok := packet.(internal_type.TextToSpeechAudioPacket); ok {
							close(entered)
							<-unblock
						}
					}
					return collector.OnPacket(packets...)
				},
			}

			audioFinished := make(chan struct{})
			go func() {
				tts.handleAudioChunk(nil, sixtydb_internal.AudioChunk{
					ContextID:    sixtyDBTestContextID,
					AudioContent: base64.StdEncoding.EncodeToString([]byte{1, 2}),
				})
				close(audioFinished)
			}()
			select {
			case <-entered:
			case <-time.After(time.Second):
				t.Fatal("audio callback did not block")
			}

			controlFinished := make(chan error, 1)
			go func() { controlFinished <- tts.Transform(context.Background(), test.packet) }()
			select {
			case err := <-controlFinished:
				require.NoError(t, err)
			case <-time.After(time.Second):
				t.Fatal("control packet waited for the blocked audio callback")
			}

			release()
			select {
			case <-audioFinished:
			case <-time.After(time.Second):
				t.Fatal("audio callback did not finish")
			}
		})
	}
}

func TestTextToSpeechInterruptDropsAudioPendingPublication(t *testing.T) {
	collector := testutil.NewPacketCollector()
	tts := &sixtyDBTTS{
		ctx:       context.Background(),
		retired:   make(map[string]struct{}),
		contextID: sixtyDBTestContextID,
		logger:    testutil.NewTestLogger(),
		onPacket:  collector.OnPacket,
	}
	publish := make(chan struct{})
	releasePublish := sync.OnceFunc(func() { close(publish) })
	t.Cleanup(releasePublish)
	published := make(chan struct{})
	go func() {
		<-publish
		tts.publishAudioPackets(nil, sixtyDBTestContextID, internal_type.TextToSpeechAudioPacket{
			ContextID:  sixtyDBTestContextID,
			AudioChunk: []byte{1, 2},
		})
		close(published)
	}()

	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechInterruptPacket{
		ContextID: sixtyDBTestContextID,
	}))
	releasePublish()
	select {
	case <-published:
	case <-time.After(time.Second):
		t.Fatal("pending audio publication did not finish")
	}

	require.Empty(t, collector.AudioPackets())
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
			"error": map[string]any{sixtyDBContextIDKey: create.CreateContext.ContextID, "message": "Invalid voice_id"},
		})
	})
	tts, collector := newSixtyDBTestTTS(t, server.endpoint, nil)

	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: sixtyDBTestContextID, Text: "hello"}))
	collector.WaitFor(t, 3*time.Second, "TTS error packet", func() bool {
		return len(sixtyDBErrorPackets(collector.GetPackets())) == 1
	})
	server.wait(t)

	require.EqualError(t, sixtyDBErrorPackets(collector.GetPackets())[0].Error, "60db-tts: Invalid voice_id")
	require.Equal(t, internal_type.TTSInvalidInput, sixtyDBErrorPackets(collector.GetPackets())[0].Type)
	require.Empty(t, collector.EndPackets())
}

func TestTextToSpeechEmptyAudioDuringCloseCompletes(t *testing.T) {
	audio := []byte{1, 2}
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn, _ int32) error {
		if err := authenticateSixtyDBConnection(connection); err != nil {
			return err
		}
		create, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		contextID := create.CreateContext.ContextID
		if err := connection.WriteJSON(map[string]any{
			sixtyDBContextCreatedKey: map[string]any{sixtyDBContextIDKey: contextID},
		}); err != nil {
			return err
		}
		for range 2 {
			if _, err := readSixtyDBInput(connection); err != nil {
				return err
			}
		}
		if err := connection.WriteJSON(map[string]any{
			sixtyDBAudioChunkKey: map[string]any{
				sixtyDBContextIDKey:    contextID,
				sixtyDBAudioContentKey: base64.StdEncoding.EncodeToString(audio),
			},
		}); err != nil {
			return err
		}
		if err := connection.WriteJSON(map[string]any{
			"flush_completed": map[string]any{sixtyDBContextIDKey: contextID},
		}); err != nil {
			return err
		}
		closeContext, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if closeContext.CloseContext == nil || closeContext.CloseContext.ContextID != contextID {
			return fmt.Errorf("unexpected close context: %+v", closeContext)
		}
		return connection.WriteJSON(map[string]any{
			"error": map[string]any{
				sixtyDBContextIDKey: contextID,
				"code":              "empty_audio",
				"message":           "Synthesis produced no audio.",
			},
		})
	})
	tts, collector := newSixtyDBTestTTS(t, server.endpoint, nil)

	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: sixtyDBTestContextID, Text: "hello"}))
	collector.WaitFor(t, 3*time.Second, "audio packet", func() bool {
		return len(collector.AudioPackets()) == 1
	})
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: sixtyDBTestContextID}))
	collector.WaitForTTSEnd(t, 3*time.Second)
	server.wait(t)

	require.Empty(t, sixtyDBErrorPackets(collector.GetPackets()))
	require.Len(t, collector.EndPackets(), 1)
}

func TestTextToSpeechEmptyAudioDuringFinalFlushCompletes(t *testing.T) {
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn, _ int32) error {
		if err := authenticateSixtyDBConnection(connection); err != nil {
			return err
		}
		create, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		contextID := create.CreateContext.ContextID
		if err := connection.WriteJSON(map[string]any{
			sixtyDBContextCreatedKey: map[string]any{sixtyDBContextIDKey: contextID},
		}); err != nil {
			return err
		}
		for range 2 {
			if _, err := readSixtyDBInput(connection); err != nil {
				return err
			}
		}
		if err := connection.WriteJSON(map[string]any{
			"error": map[string]any{
				sixtyDBContextIDKey: contextID,
				"code":              "empty_audio",
				"message":           "Synthesis produced no audio.",
			},
		}); err != nil {
			return err
		}
		closeContext, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if closeContext.CloseContext == nil || closeContext.CloseContext.ContextID != contextID {
			return fmt.Errorf("unexpected close context: %+v", closeContext)
		}
		return connection.WriteJSON(map[string]any{
			"context_closed": map[string]any{sixtyDBContextIDKey: contextID},
		})
	})
	tts, collector := newSixtyDBTestTTS(t, server.endpoint, nil)

	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: sixtyDBTestContextID, Text: "OK."}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: sixtyDBTestContextID}))
	collector.WaitForTTSEnd(t, 3*time.Second)
	server.wait(t)

	require.Empty(t, sixtyDBErrorPackets(collector.GetPackets()))
	require.Len(t, collector.EndPackets(), 1)
}

func TestTextToSpeechProviderInterruptionReflushes(t *testing.T) {
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn, _ int32) error {
		if err := authenticateSixtyDBConnection(connection); err != nil {
			return err
		}
		create, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		contextID := create.CreateContext.ContextID
		if err := connection.WriteJSON(map[string]any{
			sixtyDBContextCreatedKey: map[string]any{sixtyDBContextIDKey: contextID},
		}); err != nil {
			return err
		}
		for range 2 {
			if _, err := readSixtyDBInput(connection); err != nil {
				return err
			}
		}
		if err := connection.WriteJSON(map[string]any{
			"warning": map[string]any{
				sixtyDBContextIDKey: contextID,
				"code":              "synthesis_interrupted",
				"message":           "Synthesis interrupted by new text",
			},
		}); err != nil {
			return err
		}
		reflush, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if reflush.FlushContext == nil || reflush.FlushContext.ContextID != contextID {
			return fmt.Errorf("unexpected reflush: %+v", reflush)
		}
		if err := connection.WriteJSON(map[string]any{
			sixtyDBAudioChunkKey: map[string]any{
				sixtyDBContextIDKey:    contextID,
				sixtyDBAudioContentKey: base64.StdEncoding.EncodeToString([]byte{1, 2}),
			},
		}); err != nil {
			return err
		}
		if err := connection.WriteJSON(map[string]any{
			"flush_completed": map[string]any{sixtyDBContextIDKey: contextID},
		}); err != nil {
			return err
		}
		closeContext, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if closeContext.CloseContext == nil || closeContext.CloseContext.ContextID != contextID {
			return fmt.Errorf("unexpected close context: %+v", closeContext)
		}
		return connection.WriteJSON(map[string]any{
			"context_closed": map[string]any{sixtyDBContextIDKey: contextID},
		})
	})
	tts, collector := newSixtyDBTestTTS(t, server.endpoint, nil)

	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: sixtyDBTestContextID, Text: "hello"}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: sixtyDBTestContextID}))
	collector.WaitForTTSEnd(t, 3*time.Second)
	server.wait(t)

	require.Empty(t, sixtyDBErrorPackets(collector.GetPackets()))
	require.Len(t, collector.AudioPackets(), 1)
	require.Len(t, collector.EndPackets(), 1)
}

func TestTextToSpeechRepeatedProviderInterruptionReflushesAgain(t *testing.T) {
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn, _ int32) error {
		if err := authenticateSixtyDBConnection(connection); err != nil {
			return err
		}
		create, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		contextID := create.CreateContext.ContextID
		if err := connection.WriteJSON(map[string]any{
			sixtyDBContextCreatedKey: map[string]any{sixtyDBContextIDKey: contextID},
		}); err != nil {
			return err
		}
		for range 2 {
			if _, err := readSixtyDBInput(connection); err != nil {
				return err
			}
		}
		warning := map[string]any{
			"warning": map[string]any{
				sixtyDBContextIDKey: contextID,
				"code":              "synthesis_interrupted",
			},
		}
		if err := connection.WriteJSON(warning); err != nil {
			return err
		}
		reflush, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if reflush.FlushContext == nil || reflush.FlushContext.ContextID != contextID {
			return fmt.Errorf("unexpected reflush: %+v", reflush)
		}
		if err := connection.WriteJSON(warning); err != nil {
			return err
		}
		reflush, err = readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if reflush.FlushContext == nil || reflush.FlushContext.ContextID != contextID {
			return fmt.Errorf("unexpected second reflush: %+v", reflush)
		}
		if err := connection.WriteJSON(map[string]any{
			"flush_completed": map[string]any{sixtyDBContextIDKey: contextID},
		}); err != nil {
			return err
		}
		closeContext, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if closeContext.CloseContext == nil || closeContext.CloseContext.ContextID != contextID {
			return fmt.Errorf("unexpected close context: %+v", closeContext)
		}
		return connection.WriteJSON(map[string]any{
			"context_closed": map[string]any{sixtyDBContextIDKey: contextID},
		})
	})
	tts, collector := newSixtyDBTestTTS(t, server.endpoint, nil)

	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: sixtyDBTestContextID, Text: "hello"}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: sixtyDBTestContextID}))
	collector.WaitForTTSEnd(t, 3*time.Second)
	server.wait(t)

	require.Empty(t, sixtyDBErrorPackets(collector.GetPackets()))
	require.Len(t, collector.EndPackets(), 1)
}

func TestTextToSpeechBlockedProviderErrorDoesNotBlockFreshContext(t *testing.T) {
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn, _ int32) error {
		if err := authenticateSixtyDBConnection(connection); err != nil {
			return err
		}
		oldCreate, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		oldContextID := oldCreate.CreateContext.ContextID
		if err := connection.WriteJSON(map[string]any{
			sixtyDBContextCreatedKey: map[string]any{sixtyDBContextIDKey: oldContextID},
		}); err != nil {
			return err
		}
		for range 2 {
			if _, err := readSixtyDBInput(connection); err != nil {
				return err
			}
		}
		if err := connection.WriteJSON(map[string]any{
			"error": map[string]any{sixtyDBContextIDKey: oldContextID, "message": "synthesis failed"},
		}); err != nil {
			return err
		}

		freshCreate, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		freshContextID := freshCreate.CreateContext.ContextID
		if err := connection.WriteJSON(map[string]any{
			sixtyDBContextCreatedKey: map[string]any{sixtyDBContextIDKey: freshContextID},
		}); err != nil {
			return err
		}
		for range 2 {
			if _, err := readSixtyDBInput(connection); err != nil {
				return err
			}
		}
		if err := connection.WriteJSON(map[string]any{
			sixtyDBAudioChunkKey: map[string]any{
				sixtyDBContextIDKey:    freshContextID,
				sixtyDBAudioContentKey: base64.StdEncoding.EncodeToString([]byte{7, 8}),
			},
		}); err != nil {
			return err
		}
		if err := connection.WriteJSON(map[string]any{
			"flush_completed": map[string]any{sixtyDBContextIDKey: freshContextID},
		}); err != nil {
			return err
		}
		closeContext, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if closeContext.CloseContext == nil || closeContext.CloseContext.ContextID != freshContextID {
			return fmt.Errorf("unexpected close context: %+v", closeContext)
		}
		return connection.WriteJSON(map[string]any{
			"context_closed": map[string]any{sixtyDBContextIDKey: freshContextID},
		})
	})
	collector := testutil.NewPacketCollector()
	entered := make(chan struct{})
	unblock := make(chan struct{})
	release := sync.OnceFunc(func() { close(unblock) })
	tts, _ := newSixtyDBTestTTS(t, server.endpoint, func(packets ...internal_type.Packet) error {
		if err := collector.OnPacket(packets...); err != nil {
			return err
		}
		for _, packet := range packets {
			if failure, ok := packet.(internal_type.TextToSpeechErrorPacket); ok && failure.ContextID == "old" {
				close(entered)
				<-unblock
			}
		}
		return nil
	})
	t.Cleanup(release)

	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: "old", Text: "old text"}))
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("provider error callback did not block")
	}
	freshFinished := make(chan error, 1)
	go func() {
		freshFinished <- tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: "fresh", Text: "fresh text"})
	}()
	select {
	case err := <-freshFinished:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("fresh context waited for the blocked provider error callback")
	}
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: "fresh"}))
	collector.WaitForTTSEnd(t, 3*time.Second)
	release()
	server.wait(t)

	require.Len(t, sixtyDBErrorPackets(collector.GetPackets()), 1)
	require.Len(t, collector.AudioPackets(), 1)
	require.Equal(t, "fresh", collector.AudioPackets()[0].ContextID)
	require.Len(t, collector.EndPackets(), 1)
	require.Equal(t, "fresh", collector.EndPackets()[0].ContextID)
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

func TestTextToSpeechContextAcknowledgementBeforeTimeout(t *testing.T) {
	contextRequested := make(chan struct{})
	acknowledgeContext := make(chan struct{})
	acknowledgementSent := make(chan struct{})
	textReceived := make(chan struct{})
	server := newSixtyDBTestServer(t, func(connection *websocket.Conn, _ int32) error {
		if err := authenticateSixtyDBConnection(connection); err != nil {
			return err
		}
		if _, err := readSixtyDBInput(connection); err != nil {
			return err
		}
		close(contextRequested)
		<-acknowledgeContext
		if err := connection.WriteJSON(map[string]any{
			sixtyDBContextCreatedKey: map[string]any{sixtyDBContextIDKey: sixtyDBTestContextID},
		}); err != nil {
			return err
		}
		close(acknowledgementSent)
		text, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if text.SendText == nil || text.SendText.Text != "hello" {
			return fmt.Errorf("unexpected text after context acknowledgement: %+v", text)
		}
		flush, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if flush.FlushContext == nil || flush.FlushContext.ContextID != sixtyDBTestContextID {
			return fmt.Errorf("unexpected flush after context acknowledgement: %+v", flush)
		}
		close(textReceived)
		if _, _, err := connection.ReadMessage(); err == nil {
			return fmt.Errorf("closed transformer connection remained open")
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
	case <-contextRequested:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for context creation request")
	}

	close(acknowledgeContext)
	select {
	case <-acknowledgementSent:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for context acknowledgement")
	}

	select {
	case err := <-result:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for acknowledged transform")
	}
	select {
	case <-textReceived:
	case <-time.After(3 * time.Second):
		t.Fatal("acknowledged text was not sent")
	}
	require.NoError(t, tts.Close(context.Background()))
	server.wait(t)
	require.Empty(t, sixtyDBErrorPackets(collector.GetPackets()))
}

func TestTextToSpeechCancellationWinsPendingTimeout(t *testing.T) {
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
			return fmt.Errorf("canceled context left connection open")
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
}

func TestTextToSpeechSessionCancellationWinsPendingTimeout(t *testing.T) {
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
			return fmt.Errorf("canceled session left connection open")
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
	case <-contextRequested:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for context creation request")
	}

	tts.ctxCancel()

	select {
	case err := <-result:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for canceled session")
	}
	server.wait(t)
	require.Empty(t, sixtyDBErrorPackets(collector.GetPackets()))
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
		flush, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if flush.FlushContext == nil || flush.FlushContext.ContextID != contextID {
			return fmt.Errorf("expected flush, got %+v", flush)
		}
		if number == 1 {
			if _, _, readErr := connection.ReadMessage(); readErr == nil {
				return fmt.Errorf("interrupted connection remained open")
			}
			close(firstClosed)
			return nil
		}
		if err := connection.WriteJSON(map[string]any{
			sixtyDBAudioChunkKey: map[string]any{sixtyDBContextIDKey: contextID, sixtyDBAudioContentKey: base64.StdEncoding.EncodeToString([]byte{5, 6})},
		}); err != nil {
			return err
		}
		if err := connection.WriteJSON(map[string]any{"flush_completed": map[string]any{sixtyDBContextIDKey: contextID}}); err != nil {
			return err
		}
		closeContext, err := readSixtyDBInput(connection)
		if err != nil {
			return err
		}
		if closeContext.CloseContext == nil || closeContext.CloseContext.ContextID != contextID {
			return fmt.Errorf("expected close context, got %+v", closeContext)
		}
		return connection.WriteJSON(map[string]any{"context_closed": map[string]any{sixtyDBContextIDKey: contextID}})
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

func TestTextToSpeechCloseWaitsForOwnedErrorCallback(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	entered := make(chan struct{})
	unblock := make(chan struct{})
	tts := &sixtyDBTTS{
		ctx:       ctx,
		ctxCancel: cancel,
		retired:   make(map[string]struct{}),
		logger:    testutil.NewTestLogger(),
		onPacket: func(packets ...internal_type.Packet) error {
			for _, packet := range packets {
				if _, ok := packet.(internal_type.TextToSpeechErrorPacket); ok {
					close(entered)
					<-unblock
				}
			}
			return nil
		},
	}
	tts.publishError(sixtyDBTestContextID, internal_type.TTSUnknownError, fmt.Errorf("provider error"))
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("error callback did not block")
	}

	closed := make(chan error, 1)
	go func() { closed <- tts.Close(context.Background()) }()
	select {
	case err := <-closed:
		t.Fatalf("Close returned before the error callback finished: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(unblock)
	select {
	case err := <-closed:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("Close did not join the error callback")
	}
}
