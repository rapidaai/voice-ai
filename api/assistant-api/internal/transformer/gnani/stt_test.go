package gnani

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rapidaai/api/assistant-api/internal/observability"
	internal_options "github.com/rapidaai/api/assistant-api/internal/options"
	testutil "github.com/rapidaai/api/assistant-api/internal/transformer/tests/testutil"
	internal_type "github.com/rapidaai/api/assistant-api/internal/type"
	"github.com/rapidaai/pkg/utils"
)

const (
	connectedEvent   = `{"type":"connected"}`
	messageTypeField = "type"
	transcriptEvent  = "transcript"
)

func newTestSTT(t *testing.T, opts utils.Option, serve func(*websocket.Conn, http.Header)) (*speechToText, *testutil.PacketCollector) {
	t.Helper()
	var handlers sync.WaitGroup
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlers.Add(1)
		defer handlers.Done()
		conn, err := upgrader.Upgrade(w, r, nil)
		if !assert.NoError(t, err) {
			return
		}
		defer func() {
			if err := conn.Close(); err != nil {
				assert.ErrorIs(t, err, net.ErrClosed)
			}
		}()
		serve(conn, r.Header)
	}))
	t.Cleanup(func() { server.Close(); handlers.Wait() })
	collector := testutil.NewPacketCollector()
	provider, err := NewSpeechToText(t.Context(), testutil.NewTestLogger(), testutil.BuildCredential(map[string]string{"key": "test-key"}), collector.OnPacket, opts)
	require.NoError(t, err)
	stt, ok := provider.(*speechToText)
	require.True(t, ok)
	stt.endpoint = "ws" + strings.TrimPrefix(server.URL, "http")
	t.Cleanup(func() { assert.NoError(t, stt.Close(context.Background())) })
	return stt, collector
}

func writeSTTEvent(t *testing.T, conn *websocket.Conn, event string) bool {
	t.Helper()
	return assert.NoError(t, conn.WriteMessage(websocket.TextMessage, []byte(event)))
}

func expectSocketClosed(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	if !assert.NoError(t, conn.SetReadDeadline(time.Now().Add(3*time.Second))) {
		return
	}
	_, _, err := conn.ReadMessage()
	if !assert.Error(t, err) {
		return
	}
	var timeout net.Error
	if errors.As(err, &timeout) {
		assert.False(t, timeout.Timeout(), "client did not close the socket: %v", err)
	}
}

func TestSTTFramesAndFinalTranscript(t *testing.T) {
	const turnID = "turn-1"
	// Rapida supplies 20 ms of PCM per packet. Gnani requires exactly 512 samples per frame.
	input := append(bytes.Repeat([]byte{1, 2}, 320), bytes.Repeat([]byte{3, 4}, 320)...)
	for _, tc := range []struct{ model, language, detected, wantLanguage string }{
		{prismaV25, "hi-IN", "", "hi-IN"},
		{prismaV30, detectLanguage, "bn-IN", "bn-IN"},
	} {
		t.Run(tc.model, func(t *testing.T) {
			stt, collector := newTestSTT(t, utils.Option{internal_options.ListenOptionModel: tc.model, internal_options.ListenOptionLanguage: tc.language}, func(conn *websocket.Conn, header http.Header) {
				assert.Equal(t, tc.model, header.Get("model"))
				assert.Equal(t, tc.language, header.Get("language_code"))
				assert.Equal(t, "16000", header.Get("x-sample-rate"))
				assert.Equal(t, "test-key", header.Get("x-api-key-id"))
				if !writeSTTEvent(t, conn, connectedEvent) {
					return
				}
				kind, first, err := conn.ReadMessage()
				if !assert.NoError(t, err) {
					return
				}
				assert.Equal(t, websocket.BinaryMessage, kind)
				assert.Equal(t, input[:1024], first)
				kind, tail, err := conn.ReadMessage()
				if !assert.NoError(t, err) {
					return
				}
				assert.Equal(t, websocket.BinaryMessage, kind)
				assert.Equal(t, append(bytes.Clone(input[1024:]), make([]byte, 768)...), tail)
				kind, commit, err := conn.ReadMessage()
				if !assert.NoError(t, err) {
					return
				}
				assert.Equal(t, websocket.TextMessage, kind)
				assert.JSONEq(t, `{"type":"commit"}`, string(commit))
				if !writeSTTEvent(t, conn, `{"type":"speech_start"}`) {
					return
				}
				if !assert.NoError(t, conn.WriteJSON(map[string]any{messageTypeField: transcriptEvent, "text": "namaste", "detected_language_code": tc.detected, "latency": 285.25})) {
					return
				}
				expectSocketClosed(t, conn)
			})
			require.NoError(t, stt.Initialize())
			for _, frame := range [][]byte{input[:640], input[640:]} {
				require.NoError(t, stt.Transform(t.Context(), internal_type.SpeechToTextAudioPacket{ContextID: turnID, Audio: frame}))
			}
			require.NoError(t, stt.Transform(t.Context(), internal_type.SpeechToTextEndPacket{ContextID: turnID}))
			collector.WaitForFinalTranscript(t, 3*time.Second)
			assert.Equal(t, []internal_type.SpeechToTextPacket{{ContextID: turnID, Script: "namaste", Language: tc.wantLanguage, Latency: 285250 * time.Microsecond}}, collector.TranscriptPackets())
			require.Len(t, collector.InterruptionDetectedPackets(), 1)
			assert.Equal(t, internal_type.InterruptionSourceWord, collector.InterruptionDetectedPackets()[0].Source)
			var latency []string
			for _, packet := range collector.MetricPackets() {
				for _, metric := range packet.Record.Metrics {
					if metric.Name == observability.MetricSTTLatencyMs {
						latency = append(latency, metric.Value)
					}
				}
			}
			assert.Equal(t, []string{"285"}, latency)
			require.Len(t, collector.EventPackets(), 1)
			assert.Equal(t, observability.STTCompleted, collector.EventPackets()[0].Record.Event)
		})
	}
}

func TestSTTRefusedHandshake(t *testing.T) {
	stt, collector := newTestSTT(t, nil, func(conn *websocket.Conn, h http.Header) {
		assert.Equal(t, "prisma-v3.0", h.Get("model"))
		assert.Equal(t, "en-IN", h.Get("language_code"))
		if !writeSTTEvent(t, conn, `{"type":"error","message":"invalid credentials"}`) {
			return
		}
	})
	require.ErrorContains(t, stt.Initialize(), "invalid credentials")
	assert.Empty(t, collector.TranscriptPackets())
}

func TestSTTInvalidOptions(t *testing.T) {
	for _, opts := range []utils.Option{
		{internal_options.ListenOptionModel: "unknown"},
		{internal_options.ListenOptionModel: prismaV25, internal_options.ListenOptionLanguage: detectLanguage},
		{internal_options.ListenOptionModel: prismaV25, internal_options.ListenOptionLanguage: "hi-IN,en-IN"},
	} {
		_, err := NewSpeechToText(t.Context(), nil, testutil.BuildCredential(map[string]string{"key": "test-key"}), testutil.NewPacketCollector().OnPacket, opts)
		require.Error(t, err)
	}
}

func TestSTTCloseInterruptsInitialization(t *testing.T) {
	upgraded := make(chan struct{})
	stt, collector := newTestSTT(t, nil, func(conn *websocket.Conn, _ http.Header) {
		close(upgraded)
		expectSocketClosed(t, conn)
	})
	initDone := make(chan error, 1)
	go func() { initDone <- stt.Initialize() }()
	select {
	case <-upgraded:
	case <-time.After(2 * time.Second):
		t.Fatal("server did not receive the connection")
	}
	closed := make(chan error, 1)
	go func() { closed <- stt.Close(t.Context()) }()
	select {
	case err := <-closed:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not cancel the pending acknowledgement")
	}
	require.Error(t, <-initDone)
	require.ErrorIs(t, stt.Initialize(), context.Canceled)
	require.Empty(t, collector.GetPackets())
}

func TestSTTReportsProviderErrors(t *testing.T) {
	stt, collector := newTestSTT(t, nil, func(conn *websocket.Conn, _ http.Header) {
		if !writeSTTEvent(t, conn, connectedEvent) {
			return
		}
		_, _, err := conn.ReadMessage()
		if !assert.NoError(t, err) {
			return
		}
		if !writeSTTEvent(t, conn, `{"type":"error","message":"invalid audio"}`) {
			return
		}
		if !writeSTTEvent(t, conn, `{"type":"transcript","text":"   "}`) {
			return
		}
		expectSocketClosed(t, conn)
	})
	require.NoError(t, stt.Initialize())
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, stt.Transform(canceled, internal_type.SpeechToTextEndPacket{ContextID: "canceled"}), context.Canceled)
	require.NoError(t, stt.Transform(t.Context(), internal_type.SpeechToTextEndPacket{ContextID: "turn"}))
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		for _, pkt := range collector.GetPackets() {
			if e, ok := pkt.(internal_type.SpeechToTextErrorPacket); ok {
				assert.Equal(c, "turn", e.ContextID)
				assert.ErrorContains(c, e.Error, "invalid audio")
				return
			}
		}
		c.Errorf("missing provider error")
	}, 2*time.Second, time.Millisecond)
	require.NoError(t, stt.Close(t.Context()))
	require.Empty(t, collector.TranscriptPackets())
	require.Empty(t, collector.InterruptionDetectedPackets())
}

func TestSTTResumesAfterPrismaClosesExpiredSession(t *testing.T) {
	var sessions atomic.Int32
	stt, collector := newTestSTT(t, nil, func(conn *websocket.Conn, _ http.Header) {
		if !writeSTTEvent(t, conn, connectedEvent) {
			return
		}
		if sessions.Add(1) == 1 {
			if !assert.NoError(t, conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseGoingAway, "session expired"), time.Now().Add(time.Second))) {
				return
			}
			return
		}
		kind, pcm, err := conn.ReadMessage()
		if !assert.NoError(t, err) {
			return
		}
		assert.Equal(t, websocket.BinaryMessage, kind)
		assert.Equal(t, bytes.Repeat([]byte{9}, 1024), pcm)
		if !writeSTTEvent(t, conn, `{"type":"transcript","text":"welcome back","detected_language_code":"en-IN","latency":100}`) {
			return
		}
		expectSocketClosed(t, conn)
	})
	require.NoError(t, stt.Initialize())
	collector.WaitFor(t, time.Second, "expired session", func() bool {
		for _, packet := range collector.GetPackets() {
			if _, ok := packet.(internal_type.SpeechToTextErrorPacket); ok {
				return true
			}
		}
		return false
	})
	require.NoError(t, stt.Transform(t.Context(), internal_type.SpeechToTextAudioPacket{ContextID: "next-turn", Audio: bytes.Repeat([]byte{9}, 1024)}))
	collector.WaitForFinalTranscript(t, time.Second)
	assert.Equal(t, "next-turn", collector.FinalTranscripts()[0].ContextID)
	assert.Equal(t, "welcome back", collector.FinalTranscripts()[0].Script)
	assert.Equal(t, int32(2), sessions.Load())
}

func TestSTTPreservesTurnWhileTranscriptionIsPending(t *testing.T) {
	const turnA, turnB = "turn A", "turn B"
	for _, model := range []string{prismaV25, prismaV30} {
		for _, tc := range []struct {
			name          string
			first, second byte
			earlyStart    bool
		}{
			{"next turn armed", 1, 0, false},
			{"next turn already sending", 1, 2, false},
			{"start received but transcript delayed", 1, 2, true},
			{"first turn is silent", 0, 2, false},
		} {
			t.Run(model+"/"+tc.name, func(t *testing.T) {
				release := make(chan struct{})
				receivedStart := make(chan struct{})
				stt, collector := newTestSTT(t, utils.Option{internal_options.ListenOptionModel: model}, func(conn *websocket.Conn, _ http.Header) {
					if !assert.NoError(t, conn.WriteJSON(map[string]string{messageTypeField: "connected"})) {
						return
					}
					var audio byte
					var index int
					sendStart := func(id string) bool {
						start := map[string]string{messageTypeField: "speech_start"}
						if model == prismaV30 {
							start["utterance_id"] = id
						}
						return assert.NoError(t, conn.WriteJSON(start))
					}
					for {
						kind, data, err := conn.ReadMessage()
						if err != nil {
							return
						}
						if kind == websocket.BinaryMessage {
							audio = data[0]
							if audio == 1 && tc.earlyStart {
								if !sendStart("first") {
									return
								}
								conn.SetPongHandler(func(string) error { close(receivedStart); return nil })
								if !assert.NoError(t, conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(time.Second))) {
									return
								}
							}
							continue
						}
						if !assert.JSONEq(t, `{"type":"commit"}`, string(data)) {
							return
						}
						if audio == 0 { // Prisma does not acknowledge silent commits.
							continue
						}
						id := "second"
						if audio == 1 {
							id = "first"
							select {
							case <-release:
							case <-t.Context().Done():
								return
							}
						}
						if (audio != 1 || !tc.earlyStart) && !sendStart(id) {
							return
						}
						index++
						if !assert.NoError(t, conn.WriteJSON(map[string]any{messageTypeField: transcriptEvent, "utterance_id": id, "segment_index": index, "text": id})) {
							return
						}
						audio = 0
					}
				})
				ctx := t.Context()
				require.NoError(t, stt.Initialize())
				require.NoError(t, stt.Transform(ctx, internal_type.SpeechToTextAudioPacket{ContextID: turnA, Audio: bytes.Repeat([]byte{tc.first}, 1024)}))
				if tc.earlyStart {
					select {
					case <-receivedStart:
					case <-time.After(time.Second):
						t.Fatal("client did not read the first speech start")
					}
				}
				require.NoError(t, stt.Transform(ctx, internal_type.SpeechToTextEndPacket{ContextID: turnA}))
				require.NoError(t, stt.Transform(ctx, internal_type.SpeechToTextStartPacket{ContextID: turnB}))
				if tc.second != 0 {
					require.NoError(t, stt.Transform(ctx, internal_type.SpeechToTextAudioPacket{ContextID: turnB, Audio: bytes.Repeat([]byte{tc.second}, 1024)}))
					require.NoError(t, stt.Transform(ctx, internal_type.SpeechToTextEndPacket{ContextID: turnB}))
				}
				close(release)
				type result struct{ script, contextID string }
				var want []result
				if tc.first != 0 {
					want = append(want, result{"first", turnA})
				}
				if tc.second != 0 {
					want = append(want, result{"second", turnB})
				}
				collector.WaitFor(t, 2*time.Second, "all spoken turns", func() bool {
					return len(collector.FinalTranscripts()) >= len(want)
				})
				finals := collector.FinalTranscripts()
				got := make([]result, 0, len(finals))
				for _, transcript := range finals {
					got = append(got, result{transcript.Script, transcript.ContextID})
				}
				require.ElementsMatch(t, want, got)
			})
		}
	}
}

func TestSTTFailedTurnDoesNotRedialForEveryFrame(t *testing.T) {
	const failedTurn = "failed"
	var sessions atomic.Int32
	stt, collector := newTestSTT(t, nil, func(conn *websocket.Conn, _ http.Header) {
		n := sessions.Add(1)
		if n == 2 {
			if !writeSTTEvent(t, conn, `{"type":"error","message":"session limit"}`) {
				return
			}
			return
		}
		if !writeSTTEvent(t, conn, connectedEvent) {
			return
		}
		for {
			kind, frame, err := conn.ReadMessage()
			if err != nil {
				return
			}
			if n == 1 && kind == websocket.BinaryMessage {
				// The first turn ended without an explicit End packet. Its buffered
				// 640 bytes must not be mixed into the next turn's audio.
				if !assert.Equal(t, append(bytes.Repeat([]byte{1}, 640), make([]byte, 384)...), frame) {
					return
				}
			}
			if n == 3 && kind == websocket.BinaryMessage {
				if !writeSTTEvent(t, conn, `{"type":"transcript","text":"recovered"}`) {
					return
				}
			}
		}
	})
	event := func(id string, audio []byte) error {
		return stt.Transform(t.Context(), internal_type.SpeechToTextAudioPacket{ContextID: id, Audio: audio})
	}
	require.NoError(t, stt.Initialize())
	require.NoError(t, event("first", bytes.Repeat([]byte{1}, 640)))
	require.ErrorContains(t, event(failedTurn, make([]byte, 1024)), "session limit")
	require.Error(t, event(failedTurn, make([]byte, 1024)))
	require.EqualValues(t, 2, sessions.Load())
	var failures []string
	for _, p := range collector.GetPackets() {
		if failure, ok := p.(internal_type.SpeechToTextErrorPacket); ok {
			failures = append(failures, failure.ContextID)
		}
	}
	require.Equal(t, []string{failedTurn}, failures)
	require.NoError(t, event("next", make([]byte, 1024)))
	collector.WaitForFinalTranscript(t, time.Second)
	require.Equal(t, "next", collector.FinalTranscripts()[0].ContextID)
	require.Equal(t, "recovered", collector.FinalTranscripts()[0].Script)
}

func TestSTTRetiringTurnDrainsDuringNextHandshake(t *testing.T) {
	const oldID, nextID = "retiring", "connecting"
	var sessions atomic.Int32
	handshake := make(chan struct{})
	ready := make(chan struct{})
	release := sync.OnceFunc(func() { close(ready) })
	defer release()
	stt, collector := newTestSTT(t, nil, func(conn *websocket.Conn, _ http.Header) {
		first := sessions.Add(1) == 1
		if !first {
			close(handshake)
			select {
			case <-ready:
			case <-t.Context().Done():
				return
			}
		}
		if !writeSTTEvent(t, conn, connectedEvent) {
			return
		}
		_, _, err := conn.ReadMessage()
		if !assert.NoError(t, err) {
			return
		}
		if first {
			_, _, err = conn.ReadMessage() // The commit for the retiring turn.
			if !assert.NoError(t, err) {
				return
			}
			select {
			case <-handshake:
			case <-t.Context().Done():
				return
			}
			if !writeSTTEvent(t, conn, `{"type":"speech_start"}`) {
				return
			}
			writeSTTEvent(t, conn, `{"type":"transcript","text":"old final"}`)
		}
		expectSocketClosed(t, conn)
	})
	require.NoError(t, stt.Initialize())
	audio := internal_type.SpeechToTextAudioPacket{ContextID: oldID, Audio: make([]byte, 1024)}
	require.NoError(t, stt.Transform(t.Context(), audio))
	require.NoError(t, stt.Transform(t.Context(), internal_type.SpeechToTextEndPacket{ContextID: oldID}))
	audio.ContextID = nextID
	write := make(chan error, 1)
	go func() { write <- stt.Transform(t.Context(), audio) }()
	collector.WaitForFinalTranscript(t, 2*time.Second)
	got := collector.FinalTranscripts()
	require.Len(t, got, 1)
	require.Equal(t, oldID, got[0].ContextID)
	require.Equal(t, "old final", got[0].Script)
	select {
	case err := <-write:
		t.Fatalf("sent audio before the next stream was ready: %v", err)
	default:
	}
	release()
	require.NoError(t, <-write)
}

func TestSTTRecoversNextTurnAfterUnexpectedDisconnect(t *testing.T) {
	const interrupted, next = "interrupted", "after disconnect"
	var sessions atomic.Int32
	stt, collector := newTestSTT(t, nil, func(conn *websocket.Conn, _ http.Header) {
		n := sessions.Add(1)
		if !writeSTTEvent(t, conn, connectedEvent) {
			return
		}
		_, _, err := conn.ReadMessage()
		if !assert.NoError(t, err) || n == 1 {
			return // An unannounced TCP close, with no WebSocket close frame.
		}
		writeSTTEvent(t, conn, `{"type":"transcript","text":"back online"}`)
		expectSocketClosed(t, conn)
	})
	require.NoError(t, stt.Initialize())
	audio := internal_type.SpeechToTextAudioPacket{ContextID: interrupted, Audio: make([]byte, 1024)}
	require.NoError(t, stt.Transform(t.Context(), audio))
	collector.WaitFor(t, time.Second, "interrupted stream error", func() bool {
		for _, packet := range collector.GetPackets() {
			if fail, ok := packet.(internal_type.SpeechToTextErrorPacket); ok && fail.ContextID == interrupted {
				return true
			}
		}
		return false
	})
	require.Error(t, stt.Transform(t.Context(), audio))
	require.EqualValues(t, 1, sessions.Load())
	audio.ContextID = next
	require.NoError(t, stt.Transform(t.Context(), audio))
	collector.WaitForFinalTranscript(t, time.Second)
	require.Equal(t, next, collector.FinalTranscripts()[0].ContextID)
	require.Equal(t, "back online", collector.FinalTranscripts()[0].Script)
	require.EqualValues(t, 2, sessions.Load())
}

func TestSTTFinalWithoutLatencyUsesSpeechEnd(t *testing.T) {
	const id = "timed speech"
	reply := make(chan struct{})
	stt, collector := newTestSTT(t, nil, func(conn *websocket.Conn, _ http.Header) {
		if !writeSTTEvent(t, conn, connectedEvent) {
			return
		}
		for _, want := range []int{websocket.BinaryMessage, websocket.TextMessage} {
			kind, _, err := conn.ReadMessage()
			if !assert.NoError(t, err) || !assert.Equal(t, want, kind) {
				return
			}
		}
		select {
		case <-reply:
		case <-t.Context().Done():
			return
		}
		writeSTTEvent(t, conn, `{"type":"transcript","text":"local timing"}`)
		expectSocketClosed(t, conn)
	})
	require.NoError(t, stt.Initialize())
	require.NoError(t, stt.Transform(t.Context(), internal_type.SpeechToTextAudioPacket{ContextID: id, Audio: make([]byte, 1024)}))
	before := time.Now()
	require.NoError(t, stt.Transform(t.Context(), internal_type.SpeechToTextEndPacket{ContextID: id}))
	committed := time.Now()
	time.Sleep(12 * time.Millisecond) // Simulate a recognizer that finishes after speech ends.
	minLatency := time.Since(committed)
	close(reply)
	collector.WaitForFinalTranscript(t, time.Second)
	latency := collector.FinalTranscripts()[0].Latency
	require.GreaterOrEqual(t, latency, minLatency)
	require.LessOrEqual(t, latency, time.Since(before))
	var samples []string
	for _, packet := range collector.MetricPackets() {
		for _, metric := range packet.Record.Metrics {
			if metric.Name == observability.MetricSTTLatencyMs {
				require.Equal(t, id, packet.ContextID)
				samples = append(samples, metric.Value)
			}
		}
	}
	require.Equal(t, []string{strconv.FormatInt(latency.Milliseconds(), 10)}, samples)
}

func TestSTTLatencyWithoutClientSpeechEnd(t *testing.T) {
	lastAudio := time.Unix(100, 0)
	stream := &prismaStream{lastAudioAt: lastAudio}

	// A failed segment's boundary must not be reused by the following speech.
	processing := sttMessage{Type: "processing"}
	stream.observeTiming(processing, lastAudio.Add(time.Millisecond))
	stream.observeTiming(sttMessage{Type: "error"}, lastAudio.Add(2*time.Millisecond))
	stream.observeTiming(processing, lastAudio.Add(10*time.Millisecond))
	final := sttMessage{Type: transcriptEvent}
	require.Equal(t, 4*time.Millisecond, stream.observeTiming(final, lastAudio.Add(14*time.Millisecond)))
	// With no explicit end or processing event, the last audio is the last known boundary.
	require.Equal(t, 18*time.Millisecond, stream.observeTiming(final, lastAudio.Add(18*time.Millisecond)))
}

func TestSTTCloseCancelsTurnBeforeTCPConnects(t *testing.T) {
	stt, _ := newTestSTT(t, nil, func(conn *websocket.Conn, _ http.Header) {
		if writeSTTEvent(t, conn, connectedEvent) {
			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					return
				}
			}
		}
	})
	require.NoError(t, stt.Initialize())
	audio := internal_type.SpeechToTextAudioPacket{ContextID: "open", Audio: make([]byte, 1024)}
	require.NoError(t, stt.Transform(t.Context(), audio))
	entered := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	stt.dialTCP = func(ctx context.Context, _, _ string) (net.Conn, error) {
		close(entered)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-release:
			return nil, errors.New("test dial released")
		}
	}
	audio.ContextID = "rotated"
	written := make(chan error, 1)
	go func() { written <- stt.Transform(t.Context(), audio) }()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("next turn did not enter the TCP dial")
	}
	closed := make(chan error, 1)
	go func() { closed <- stt.Close(t.Context()) }()
	select {
	case err := <-closed:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("Close did not cancel the pending TCP dial")
	}
	require.ErrorIs(t, <-written, context.Canceled)
}
