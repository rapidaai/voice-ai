package gnani

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rapidaai/api/assistant-api/internal/observability"
	testutil "github.com/rapidaai/api/assistant-api/internal/transformer/tests/testutil"
	internal_type "github.com/rapidaai/api/assistant-api/internal/type"
	policychannel "github.com/rapidaai/pkg/channel"
	"github.com/rapidaai/pkg/utils"
)

const (
	timbreCredentialField = "key"
	timbreTestKey         = "test-key"
)

func newTestTimbre(t *testing.T, handler http.HandlerFunc, opts utils.Option) (*timbreTTS, *testutil.PacketCollector) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	collector := testutil.NewPacketCollector()
	provider, err := NewTextToSpeech(t.Context(), testutil.NewTestLogger(), testutil.BuildCredential(map[string]string{timbreCredentialField: timbreTestKey}), func(_ context.Context, packets ...internal_type.Packet) error {
		return collector.OnPacket(packets...)
	}, opts)
	require.NoError(t, err)
	tts, ok := provider.(*timbreTTS)
	require.True(t, ok)
	tts.endpoint = server.URL
	t.Cleanup(func() { assert.NoError(t, tts.Close(context.Background())) })
	require.NoError(t, tts.Initialize())
	return tts, collector
}

func TestTimbreStreamsBeforeDoneAndCompletesOnce(t *testing.T) {
	const english, hindi = "en-IN", "hi-IN"
	for _, tc := range []struct {
		model, voice, language string
		opts                   utils.Option
	}{
		{"timbre-v2.5", "Nalini", english, utils.Option{"speak.model": timbreV25}},
		{"timbre-v3.0", "Shivani", english, nil},
		{"timbre-v3.0", "Rekha", hindi, utils.Option{"speak.voice.id": "Rekha", "speak.language": hindi}},
	} {
		t.Run(tc.model+"/"+tc.voice, func(t *testing.T) {
			const contextID = "turn"
			texts := make(chan string, 2)
			tts, packets := newTestTimbre(t, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodPost, r.Method)
				assert.Equal(t, timbreTestKey, r.Header.Get("X-API-Key-ID"))
				var req struct {
					Text, Model, Voice, Language string
					Audio                        struct {
						Container  string
						SampleRate int `json:"sample_rate"`
					} `json:"audio_config"`
				}
				if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&req)) {
					return
				}
				assert.Equal(t, tc.model, req.Model)
				assert.Equal(t, tc.voice, req.Voice)
				assert.Equal(t, tc.language, req.Language)
				assert.Equal(t, "raw", req.Audio.Container)
				assert.Equal(t, 16000, req.Audio.SampleRate)
				texts <- req.Text
				w.Header().Set("Content-Type", "text/event-stream")
				_, writeErr := fmt.Fprint(w, "event: chunk\ndata: {\"audio\":\"AQID\"}\n\nevent: complete\ndata: {\"audio\":\"BA==\",\"is_final\":true}\n\n")
				assert.NoError(t, writeErr)
			}, tc.opts)
			send := func(text string) {
				require.NoError(t, tts.Transform(t.Context(), internal_type.TextToSpeechTextPacket{ContextID: contextID, Text: text}))
			}
			done := internal_type.TextToSpeechDonePacket{ContextID: contextID, Text: "First. Second."}
			send("First.")
			require.Eventually(t, func() bool { return len(packets.AudioPackets()) == 2 }, 3*time.Second, time.Millisecond)
			require.Empty(t, packets.EndPackets())
			send("Second.")
			require.NoError(t, tts.Transform(t.Context(), done))
			require.NoError(t, tts.Transform(t.Context(), done))
			packets.WaitForTTSEnd(t, 3*time.Second)
			require.Equal(t, "First.", <-texts)
			require.Equal(t, "Second.", <-texts)
			require.Equal(t, []internal_type.TextToSpeechAudioPacket{
				{ContextID: contextID, AudioChunk: []byte{1, 2}}, {ContextID: contextID, AudioChunk: []byte{3, 4}},
				{ContextID: contextID, AudioChunk: []byte{1, 2}}, {ContextID: contextID, AudioChunk: []byte{3, 4}},
			}, packets.AudioPackets())
			require.Equal(t, []internal_type.TextToSpeechEndPacket{{ContextID: contextID}}, packets.EndPackets())
			var metrics, completions int
			for _, p := range packets.GetPackets() {
				switch p := p.(type) {
				case internal_type.ObservabilityMetricRecordPacket:
					for _, m := range p.Record.Metrics {
						if m.GetName() == observability.MetricTTSLatencyMs {
							metrics++
						}
					}
				case internal_type.ObservabilityEventRecordPacket:
					if p.Record.Event == observability.TTSCompleted {
						completions++
					}
				}
			}
			require.Equal(t, 1, metrics)
			require.Equal(t, 1, completions)
		})
	}
}

func TestTimbreProviderFailuresDoNotCompleteTurn(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		kind   internal_type.TTSErrorType
	}{
		{"credentials", http.StatusUnauthorized, "", internal_type.TTSAuthentication},
		{"rate limit", http.StatusTooManyRequests, "", internal_type.TTSRateLimit},
		{"invalid voice", http.StatusBadRequest, "", internal_type.TTSInvalidInput},
		{"invalid audio", http.StatusOK, "event: chunk\ndata: {\"audio\":\"!xx!\"}\n\n", internal_type.TTSUnknownError},
		{"incomplete sample", http.StatusOK, "event: complete\ndata: {\"audio\":\"Aw==\",\"is_final\":true}\n\n", internal_type.TTSUnknownError},
		{"only silence metadata", http.StatusOK, "event: complete\ndata: {\"is_final\":true}\n\n", internal_type.TTSUnknownError},
		{"truncated stream", http.StatusOK, "event: chunk\ndata: {\"audio\":\"AQI=\"}\n\n", internal_type.TTSNetworkTimeout},
		{"provider stream error", http.StatusOK, "event: error\ndata: {\"message\":\"synthesis failed\"}\n\n", internal_type.TTSUnknownError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tts, packets := newTestTimbre(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, writeErr := fmt.Fprint(w, tc.body)
				assert.NoError(t, writeErr)
			}, nil)
			require.NoError(t, tts.Transform(t.Context(), internal_type.TextToSpeechTextPacket{ContextID: "failed", Text: "Hello."}))
			require.NoError(t, tts.Transform(t.Context(), internal_type.TextToSpeechDonePacket{ContextID: "failed"}))
			var failures []internal_type.TextToSpeechErrorPacket
			require.Eventually(t, func() bool {
				for _, p := range packets.GetPackets() {
					if e, ok := p.(internal_type.TextToSpeechErrorPacket); ok {
						failures = append(failures, e)
					}
				}
				return len(failures) > 0
			}, 3*time.Second, time.Millisecond)
			require.Len(t, failures, 1)
			require.Equal(t, "failed", failures[0].ContextID)
			require.Equal(t, tc.kind, failures[0].Type)
			require.Empty(t, packets.EndPackets())
		})
	}
}

func TestTimbreCancelsQueuedAudio(t *testing.T) {
	const closeAction, replaceAction = "close", "replace"
	const newID, oldID, fresh = "new", "old", "Fresh."
	for _, action := range []string{"interrupt", replaceAction, closeAction, "caller cancel"} {
		t.Run(action, func(t *testing.T) {
			arrived, canceled := make(chan struct{}), make(chan struct{})
			tts, packets := newTestTimbre(t, func(w http.ResponseWriter, r *http.Request) {
				var req struct{ Text string }
				if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&req)) {
					return
				}
				switch req.Text {
				case "Old.":
					close(arrived)
					<-r.Context().Done()
					close(canceled)
				case fresh:
					_, writeErr := fmt.Fprint(w, "event: complete\ndata: {\"audio\":\"Bwg=\",\"is_final\":true}\n\n")
					assert.NoError(t, writeErr)
				default:
					t.Errorf("unexpected synthesis of %q", req.Text)
				}
			}, nil)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			require.NoError(t, tts.Transform(ctx, internal_type.TextToSpeechTextPacket{ContextID: oldID, Text: "Old."}))
			select {
			case <-arrived:
			case <-time.After(3 * time.Second):
				t.Fatal("old request did not arrive")
			}
			require.NoError(t, tts.Transform(ctx, internal_type.TextToSpeechTextPacket{ContextID: oldID, Text: "Never speak me."}))
			require.NoError(t, tts.Transform(ctx, internal_type.TextToSpeechDonePacket{ContextID: oldID}))
			sendFresh := func() {
				require.NoError(t, tts.Transform(t.Context(), internal_type.TextToSpeechTextPacket{ContextID: newID, Text: fresh}))
				require.NoError(t, tts.Transform(t.Context(), internal_type.TextToSpeechDonePacket{ContextID: newID}))
			}
			switch action {
			case "interrupt":
				require.NoError(t, tts.Transform(t.Context(), internal_type.TextToSpeechInterruptPacket{ContextID: oldID}))
			case replaceAction:
				sendFresh()
			case closeAction:
				require.NoError(t, tts.Close(context.Background()))
			case "caller cancel":
				cancel()
			}
			select {
			case <-canceled:
			case <-time.After(3 * time.Second):
				t.Fatal("HTTP request outlived", action)
			}
			if action == closeAction {
				require.ErrorIs(t, tts.Transform(t.Context(), internal_type.TextToSpeechTextPacket{ContextID: newID, Text: fresh}), context.Canceled)
				require.Empty(t, packets.EndPackets())
				require.Empty(t, packets.AudioPackets())
			} else {
				if action != replaceAction {
					sendFresh()
				}
				packets.WaitForTTSEnd(t, 3*time.Second)
				require.Equal(t, []internal_type.TextToSpeechAudioPacket{{ContextID: newID, AudioChunk: []byte{7, 8}}}, packets.AudioPackets())
				require.Equal(t, []internal_type.TextToSpeechEndPacket{{ContextID: newID}}, packets.EndPackets())
			}
			for _, p := range packets.GetPackets() {
				_, failed := p.(internal_type.TextToSpeechErrorPacket)
				require.False(t, failed, "unexpected provider failure: %v", p)
			}
		})
	}
}

func TestTimbreIgnoresTextForRetiredTurns(t *testing.T) {
	const oldID, currentID = "retired-turn", "current-turn"
	for _, state := range []string{"interrupted before first text", "interrupted during another turn", "replaced by another turn"} {
		t.Run(state, func(t *testing.T) {
			requests := make(chan string, 4)
			resume := make(chan struct{})
			tts, packets := newTestTimbre(t, func(w http.ResponseWriter, r *http.Request) {
				var request timbreRequest
				if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&request)) {
					return
				}
				requests <- request.Text
				switch request.Text {
				case "Original.":
					<-r.Context().Done()
					return
				case "Current.":
					select {
					case <-r.Context().Done():
						return
					case <-resume:
					}
				}
				_, err := fmt.Fprint(w, "event: complete\ndata: {\"audio\":\"Bwg=\",\"is_final\":true}\n\n")
				assert.NoError(t, err)
			}, nil)
			send := func(packet internal_type.Packet) { require.NoError(t, tts.Transform(t.Context(), packet)) }
			waitRequest := func(want string) {
				t.Helper()
				select {
				case text := <-requests:
					require.Equal(t, want, text)
				case <-time.After(3 * time.Second):
					t.Fatal("missing synthesis request for", want)
				}
			}
			late := func() {
				send(internal_type.TextToSpeechTextPacket{ContextID: oldID, Text: "Late."})
				send(internal_type.TextToSpeechDonePacket{ContextID: oldID})
			}
			interrupt := internal_type.TextToSpeechInterruptPacket{ContextID: oldID}
			switch state {
			case "interrupted before first text":
				send(interrupt)
				late()
				tts.workers.Wait()
				require.Empty(t, requests)
			case "replaced by another turn":
				send(internal_type.TextToSpeechTextPacket{ContextID: oldID, Text: "Original."})
				waitRequest("Original.")
			}
			send(internal_type.TextToSpeechTextPacket{ContextID: currentID, Text: "Current."})
			waitRequest("Current.")
			if state == "interrupted during another turn" {
				send(interrupt)
			}
			late()
			send(internal_type.TextToSpeechDonePacket{ContextID: currentID})
			close(resume)
			tts.workers.Wait()
			require.Empty(t, requests)
			require.Equal(t, []internal_type.TextToSpeechAudioPacket{{ContextID: currentID, AudioChunk: []byte{7, 8}}}, packets.AudioPackets())
			require.Equal(t, []internal_type.TextToSpeechEndPacket{{ContextID: currentID}}, packets.EndPackets())
		})
	}
}

func TestTimbreCompletesEmptyTurnOnce(t *testing.T) {
	tts, packets := newTestTimbre(t, func(http.ResponseWriter, *http.Request) {
		t.Error("an empty or retired turn requested synthesis")
	}, nil)
	const empty = "empty"
	send := func(p internal_type.Packet) { require.NoError(t, tts.Transform(t.Context(), p)) }
	send(internal_type.TextToSpeechTextPacket{ContextID: empty, Text: "  "})
	send(internal_type.TextToSpeechDonePacket{ContextID: empty})
	send(internal_type.TextToSpeechDonePacket{ContextID: empty})
	tts.workers.Wait()
	require.Equal(t, []internal_type.TextToSpeechEndPacket{{ContextID: empty}}, packets.EndPackets())
	send(internal_type.TextToSpeechTextPacket{ContextID: empty, Text: "Late."})
	send(internal_type.TextToSpeechDonePacket{ContextID: empty})
	send(internal_type.TextToSpeechInterruptPacket{ContextID: "retired"})
	send(internal_type.TextToSpeechDonePacket{ContextID: "retired"})
	send(internal_type.TextToSpeechDonePacket{})
	tts.workers.Wait()
	require.Equal(t, []internal_type.TextToSpeechEndPacket{{ContextID: empty}}, packets.EndPackets())
	require.Empty(t, packets.AudioPackets())
	require.Len(t, packets.EventPackets(), 1)
	require.Equal(t, observability.TTSCompleted, packets.EventPackets()[0].Record.Event)
}

type timbreResponse struct{ status int }

func (r timbreResponse) RoundTrip(*http.Request) (*http.Response, error) {
	const final = "event: chunk\ndata: {\"audio\":\"AQI=\"}\n\nevent: complete\ndata: {\"audio\":\"Bwg=\",\"is_final\":true}\n\n"
	return &http.Response{StatusCode: r.status, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(final))}, nil
}

func newTimbrePublicationTest(t *testing.T, kind internal_type.PacketName, publish func(context.Context, ...internal_type.Packet) error) *timbreTTS {
	t.Helper()
	provider, err := NewTextToSpeech(t.Context(), nil, testutil.BuildCredential(map[string]string{timbreCredentialField: timbreTestKey}), publish, nil)
	require.NoError(t, err)
	tts, ok := provider.(*timbreTTS)
	require.True(t, ok)
	status := http.StatusOK
	if kind == internal_type.PacketNameTextToSpeechError {
		status = http.StatusBadRequest
	}
	tts.client = &http.Client{Transport: timbreResponse{status: status}}
	return tts
}

func TestTimbreRetirementWaitsForDelivery(t *testing.T) {
	for _, kind := range []internal_type.PacketName{
		internal_type.PacketNameTextToSpeechAudio, internal_type.PacketNameTextToSpeechEnd, internal_type.PacketNameTextToSpeechError,
	} {
		for _, action := range []string{"interrupt during callback", "replace during callback"} {
			t.Run(string(kind)+"/"+action, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					entered, release := make(chan struct{}), make(chan struct{})
					packets := testutil.NewPacketCollector()
					const oldID = "retiring-turn"
					tts := newTimbrePublicationTest(t, kind, func(_ context.Context, pkts ...internal_type.Packet) error {
						for _, p := range pkts {
							if p.ContextId() == oldID && p.PacketName() == kind {
								close(entered)
								<-release
							}
						}
						return packets.OnPacket(pkts...)
					})
					require.NoError(t, tts.Transform(t.Context(), internal_type.TextToSpeechTextPacket{ContextID: oldID, Text: "Previous."}))
					require.NoError(t, tts.Transform(t.Context(), internal_type.TextToSpeechDonePacket{ContextID: oldID}))
					<-entered
					retired := make(chan error, 2)
					retire := func(p internal_type.Packet) {
						go func() { retired <- tts.Transform(t.Context(), p) }()
					}
					interrupt := internal_type.TextToSpeechInterruptPacket{ContextID: oldID}
					if action == "replace during callback" {
						retire(internal_type.TextToSpeechTextPacket{ContextID: "replacement", Text: "Next."})
					} else {
						retire(interrupt)
					}
					synctest.Wait()
					// A second interrupt must also join the old turn after a replacement.
					retire(interrupt)
					synctest.Wait()
					assert.Empty(t, retired, "retirement returned before the in-flight packet was delivered")
					close(release)
					require.NoError(t, <-retired)
					require.NoError(t, <-retired)
					require.NoError(t, tts.Close(t.Context()))
					count := 0
					for _, p := range packets.GetPackets() {
						if p.ContextId() == oldID && p.PacketName() == kind {
							count++
						}
					}
					require.Equal(t, 1, count, "the already admitted packet must finish delivery")
				})
			})
		}
	}
}

func TestTimbreReplacementCancelsBlockedPublication(t *testing.T) {
	for _, kind := range []internal_type.PacketName{
		internal_type.PacketNameTextToSpeechAudio, internal_type.PacketNameTextToSpeechEnd, internal_type.PacketNameTextToSpeechError,
		internal_type.PacketNameObservabilityMetricRecord, internal_type.PacketNameObservabilityEventRecord,
	} {
		t.Run(string(kind), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// A competing publisher filled the slot freed by the dispatcher before it accepted the replacement.
				queue, err := policychannel.New[internal_type.Packet](policychannel.Config{CapacityPolicy: policychannel.FixedCapacity(1), OverflowPolicy: policychannel.BlockWhenFull})
				require.NoError(t, err)
				_, err = queue.Send(t.Context(), internal_type.TextToSpeechTextPacket{ContextID: "other"})
				require.NoError(t, err)
				const oldID = "old"
				waiting := make(chan struct{})
				tts := newTimbrePublicationTest(t, kind, func(ctx context.Context, packets ...internal_type.Packet) error {
					for _, p := range packets {
						if p.ContextId() == oldID && p.PacketName() == kind {
							close(waiting)
							_, sendErr := queue.Send(ctx, p)
							return sendErr
						}
					}
					return nil
				})
				require.NoError(t, tts.Transform(t.Context(), internal_type.TextToSpeechTextPacket{ContextID: oldID, Text: "Before replacement."}))
				require.NoError(t, tts.Transform(t.Context(), internal_type.TextToSpeechDonePacket{ContextID: oldID}))
				<-waiting
				completed := make(chan error, 1)
				go func() {
					completed <- tts.Transform(t.Context(), internal_type.TextToSpeechTextPacket{ContextID: "new", Text: "Next."})
				}()
				synctest.Wait()
				select {
				case err = <-completed:
					require.NoError(t, err)
				default:
					t.Error("replacing the turn must release a blocked publication without draining the queue")
					_, err = queue.TryReceive()
					require.NoError(t, err)
					require.NoError(t, <-completed)
				}
				require.Zero(t, queue.RemoveIf(func(p internal_type.Packet) bool { return p.ContextId() == oldID }))
				require.NoError(t, tts.Close(t.Context()))
			})
		})
	}
}

func TestTimbreCloseUsesCallerContextForUsage(t *testing.T) {
	tts := newTimbrePublicationTest(t, internal_type.PacketNameObservabilityUsageRecord, func(ctx context.Context, _ ...internal_type.Packet) error {
		return context.Cause(ctx)
	})
	require.NoError(t, tts.Initialize())
	ctx, cancel := context.WithCancelCause(t.Context())
	cause := errors.New("caller stopped waiting for usage")
	cancel(cause)
	require.ErrorIs(t, tts.Close(ctx), cause)
}

func TestTimbreSplitsLongSentencesAtWordBoundaries(t *testing.T) {
	text := strings.Repeat("क", 2046) + " देर है।"
	first, rest := timbreSentence(text)
	require.Equal(t, strings.Repeat("क", 2046), first)
	require.Equal(t, " देर है।", rest)
	first, rest = timbreSentence(strings.Repeat("अ", 2050))
	require.Equal(t, strings.Repeat("अ", 2048), first)
	require.Equal(t, "अअ", rest)
}

func TestTimbreRejectsRedirect(t *testing.T) {
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("Gnani credentials followed a redirect")
		w.WriteHeader(http.StatusForbidden)
	}))
	t.Cleanup(destination.Close)
	tts, packets := newTestTimbre(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, destination.URL, http.StatusTemporaryRedirect)
	}, nil)
	require.NoError(t, tts.Transform(t.Context(), internal_type.TextToSpeechTextPacket{ContextID: "redirect", Text: "Hello."}))
	packets.WaitFor(t, 3*time.Second, "redirect refusal", func() bool {
		for _, p := range packets.GetPackets() {
			if e, ok := p.(internal_type.TextToSpeechErrorPacket); ok {
				return strings.Contains(e.Error.Error(), "HTTP 307")
			}
		}
		return false
	})
	require.Empty(t, packets.AudioPackets())
}
