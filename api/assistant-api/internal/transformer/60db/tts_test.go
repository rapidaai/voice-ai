package internal_transformer_sixtydb

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	testutil "github.com/rapidaai/api/assistant-api/internal/transformer/tests/testutil"
	internal_type "github.com/rapidaai/api/assistant-api/internal/type"
	"github.com/rapidaai/pkg/utils"
	"github.com/stretchr/testify/require"
)

const sixtyDBTestAudio = "SUQzBAAAAAAAI1RTU0UAAAAPAAADTGF2ZjU3LjcxLjEwMAAAAAAAAAAAAAAA//NgxAAdI/3kAUMYAAAAKu7uBgAAIREREd3d3dwMAAABOuaAYt+J/+iIhaIiIiJ/u7u5//9cAEJ/6O7u7/u7u5/+7ufEAwN3f0R3d3d3f//9E///93d+u7u7v//ERHf93c/0L9Hd3d3d0LiIiF/7u7l/+iAYGBu7vo7u/9cAEIGJdRkMtpsbBo9D6hoNBqLv8AvDJXXo/zsRNehi"

type sixtyDBTestTransport func(*http.Request) (*http.Response, error)

func (transport sixtyDBTestTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func newSixtyDBTestTTS(
	t *testing.T,
	transport sixtyDBTestTransport,
) (*sixtyDBTTS, *testutil.PacketCollector) {
	t.Helper()
	client := http.DefaultClient
	http.DefaultClient = &http.Client{Transport: transport}
	t.Cleanup(func() { http.DefaultClient = client })
	collector := testutil.NewPacketCollector()
	transformer, err := NewSixtyDBTextToSpeech(
		context.Background(),
		testutil.NewTestLogger(),
		sixtyDBCredential(t, map[string]any{"api_key": "test-key"}),
		collector.OnPacket,
		utils.Option{"speak.voice.id": "voice-1"},
	)
	require.NoError(t, err)
	tts := transformer.(*sixtyDBTTS)
	t.Cleanup(func() { require.NoError(t, tts.Close(context.Background())) })
	return tts, collector
}

func errorPackets(packets []internal_type.Packet) []internal_type.TextToSpeechErrorPacket {
	var errors []internal_type.TextToSpeechErrorPacket
	for _, packet := range packets {
		if typed, ok := packet.(internal_type.TextToSpeechErrorPacket); ok {
			errors = append(errors, typed)
		}
	}
	return errors
}

func TestTextToSpeechStreamsAudioOnDone(t *testing.T) {
	tts, collector := newSixtyDBTestTTS(t, func(request *http.Request) (*http.Response, error) {
		require.Equal(t, http.MethodPost, request.Method)
		require.Equal(t, defaultEndpoint, request.URL.String())
		require.Equal(t, "Bearer test-key", request.Header.Get("Authorization"))
		require.Equal(t, "application/json", request.Header.Get("Content-Type"))

		var body map[string]any
		require.NoError(t, json.NewDecoder(request.Body).Decode(&body))
		require.Equal(t, map[string]any{
			"text":       "hello world",
			"voice_id":   "voice-1",
			"enhance":    true,
			"speed":      1.0,
			"stability":  float64(50),
			"similarity": float64(75),
		}, body)

		stream := strings.Join([]string{
			`{"type":"chunk","result":{"audioContent":"` + sixtyDBTestAudio + `"}}`,
			`{"type":"complete"}`,
		}, "\n")
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/x-ndjson"}},
			Body:       io.NopCloser(strings.NewReader(stream)),
		}, nil
	})

	require.NoError(t, tts.Initialize())
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: "message-1", Text: "hello "}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: "message-1", Text: "world"}))
	require.Empty(t, collector.AudioPackets())
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: "message-1"}))
	collector.WaitFor(t, 3*time.Second, "TTS terminal packet", func() bool {
		return len(collector.EndPackets())+len(errorPackets(collector.GetPackets())) > 0
	})

	require.Empty(t, errorPackets(collector.GetPackets()))
	require.NotEmpty(t, collector.AudioPackets())
	for _, packet := range collector.AudioPackets() {
		require.NotEmpty(t, packet.AudioChunk)
	}
	require.Equal(t, "message-1", collector.EndPackets()[0].ContextID)
	require.Len(t, collector.EndPackets(), 1)
	require.NotEmpty(t, collector.MetricPackets())
}

func TestTextToSpeechProviderError(t *testing.T) {
	tts, collector := newSixtyDBTestTTS(t, func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"type":"error","message":"Invalid voice_id"}`)),
		}, nil
	})

	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: "message-1", Text: "hello"}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: "message-1"}))
	collector.WaitFor(t, 3*time.Second, "TTS error packet", func() bool {
		return len(errorPackets(collector.GetPackets())) == 1
	})

	require.EqualError(t, errorPackets(collector.GetPackets())[0].Error, "60db-tts: Invalid voice_id")
	require.Empty(t, collector.EndPackets())
}

func TestTextToSpeechRejectsMalformedAudio(t *testing.T) {
	tts, collector := newSixtyDBTestTTS(t, func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"type":"chunk","result":{"audioContent":"not-base64"}}`)),
		}, nil
	})

	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: "message-1", Text: "hello"}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: "message-1"}))
	collector.WaitFor(t, 3*time.Second, "TTS error packet", func() bool {
		return len(errorPackets(collector.GetPackets())) == 1
	})
	require.Contains(t, errorPackets(collector.GetPackets())[0].Error.Error(), "decode audio chunk")
	require.Empty(t, collector.EndPackets())
}

func TestTextToSpeechReportsHTTPError(t *testing.T) {
	tts, collector := newSixtyDBTestTTS(t, func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusUnauthorized,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"message":"invalid API key"}`)),
		}, nil
	})

	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: "message-1", Text: "hello"}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: "message-1"}))
	collector.WaitFor(t, 3*time.Second, "TTS error packet", func() bool {
		return len(errorPackets(collector.GetPackets())) == 1
	})

	require.EqualError(t, errorPackets(collector.GetPackets())[0].Error, "60db-tts: unexpected status code: 401")
	require.Equal(t, internal_type.TTSAuthentication, errorPackets(collector.GetPackets())[0].Type)
	require.Empty(t, collector.EndPackets())
}

func TestTextToSpeechCountsUnicodeCharacters(t *testing.T) {
	requestReceived := make(chan struct{}, 1)
	tts, collector := newSixtyDBTestTTS(t, func(*http.Request) (*http.Response, error) {
		requestReceived <- struct{}{}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body: io.NopCloser(strings.NewReader(strings.Join([]string{
				`{"type":"chunk","result":{"audioContent":"` + sixtyDBTestAudio + `"}}`,
				`{"type":"complete"}`,
			}, "\n"))),
		}, nil
	})

	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{
		ContextID: "message-1",
		Text:      strings.Repeat("界", 5000),
	}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: "message-1"}))
	select {
	case <-requestReceived:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for 60db request")
	}
	collector.WaitForTTSEnd(t, 3*time.Second)
	require.Empty(t, errorPackets(collector.GetPackets()))
}

type blockingBody struct {
	closed chan struct{}
	once   sync.Once
}

func (body *blockingBody) Read([]byte) (int, error) {
	<-body.closed
	return 0, errors.New("body closed")
}

func (body *blockingBody) Close() error {
	body.once.Do(func() { close(body.closed) })
	return nil
}

func TestTextToSpeechInterruptCancelsStream(t *testing.T) {
	body := &blockingBody{closed: make(chan struct{})}
	started := make(chan struct{}, 1)
	tts, collector := newSixtyDBTestTTS(t, func(*http.Request) (*http.Response, error) {
		started <- struct{}{}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: body}, nil
	})

	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: "message-1", Text: "hello"}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: "message-1"}))
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for 60db request")
	}
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechInterruptPacket{ContextID: "message-1"}))
	select {
	case <-body.closed:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for response body cancellation")
	}
	time.Sleep(20 * time.Millisecond)
	require.Empty(t, collector.AudioPackets())
	require.Empty(t, collector.EndPackets())
	require.Empty(t, errorPackets(collector.GetPackets()))
}

func TestTextToSpeechInterruptWaitsForActiveAudioEmission(t *testing.T) {
	collector := testutil.NewPacketCollector()
	audioEntered := make(chan struct{})
	releaseAudio := make(chan struct{})
	var audioEnteredOnce sync.Once
	var releaseAudioOnce sync.Once
	t.Cleanup(func() { releaseAudioOnce.Do(func() { close(releaseAudio) }) })
	client := http.DefaultClient
	t.Cleanup(func() { http.DefaultClient = client })
	transformer, err := NewSixtyDBTextToSpeech(
		context.Background(),
		testutil.NewTestLogger(),
		sixtyDBCredential(t, map[string]any{"api_key": "test-key"}),
		func(packets ...internal_type.Packet) error {
			for _, packet := range packets {
				if _, ok := packet.(internal_type.TextToSpeechAudioPacket); ok {
					audioEnteredOnce.Do(func() { close(audioEntered) })
					<-releaseAudio
					break
				}
			}
			return collector.OnPacket(packets...)
		},
		utils.Option{"speak.voice.id": "voice-1"},
	)
	require.NoError(t, err)
	tts := transformer.(*sixtyDBTTS)
	http.DefaultClient = &http.Client{Transport: sixtyDBTestTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body: io.NopCloser(strings.NewReader(strings.Join([]string{
				`{"type":"chunk","result":{"audioContent":"` + sixtyDBTestAudio + `"}}`,
				`{"type":"complete"}`,
			}, "\n"))),
		}, nil
	})}
	t.Cleanup(func() { require.NoError(t, tts.Close(context.Background())) })

	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechTextPacket{ContextID: "message-1", Text: "hello"}))
	require.NoError(t, tts.Transform(context.Background(), internal_type.TextToSpeechDonePacket{ContextID: "message-1"}))
	select {
	case <-audioEntered:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for active audio emission")
	}

	interruptReturned := make(chan error, 1)
	go func() {
		interruptReturned <- tts.Transform(context.Background(), internal_type.TextToSpeechInterruptPacket{ContextID: "message-1"})
	}()
	select {
	case err := <-interruptReturned:
		t.Fatalf("interrupt returned before active audio emission completed: %v", err)
	case <-time.After(50 * time.Millisecond):
	}

	releaseAudioOnce.Do(func() { close(releaseAudio) })
	select {
	case err := <-interruptReturned:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for interrupt to return")
	}
	audioCount := len(collector.AudioPackets())
	endCount := len(collector.EndPackets())
	time.Sleep(20 * time.Millisecond)
	require.Len(t, collector.AudioPackets(), audioCount)
	require.Len(t, collector.EndPackets(), endCount)
	require.Empty(t, errorPackets(collector.GetPackets()))
}
