// Package gnani connects Rapida's speech transformers to Gnani AI.
package gnani

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/openai/openai-go/v3/packages/ssestream"

	"github.com/rapidaai/api/assistant-api/internal/observability"
	internal_options "github.com/rapidaai/api/assistant-api/internal/options"

	internal_type "github.com/rapidaai/api/assistant-api/internal/type"
	"github.com/rapidaai/pkg/commons"
	"github.com/rapidaai/pkg/utils"
	"github.com/rapidaai/protos"
)

const (
	timbreV25           = "timbre-v2.5"
	timbreV30           = "timbre-v3.0"
	timbreEndpoint      = "https://api.vachana.ai/api/v1/tts/sse"
	timbreMaxCharacters = 2048
)

// Gnani's custom credential header must not follow a redirect to another host.
var timbreClient = &http.Client{
	Timeout:       time.Minute,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

type timbreText struct {
	text       string
	stopCancel func() bool
}

// One worker consumes the sentence queue in order, including all audio from each request.
type timbreTurn struct {
	id       string
	queue    chan timbreText
	cancel   context.CancelFunc
	stopDone func() bool
	done     chan struct{}
	closed   bool
}

func (turn *timbreTurn) closeInput() {
	if !turn.closed {
		turn.closed = true
		close(turn.queue)
	}
}

type timbreTTS struct {
	ctx           context.Context
	cancel        context.CancelFunc
	logger        commons.Logger
	onPacket      func(context.Context, ...internal_type.Packet) error
	client        *http.Client
	key, endpoint string
	request       timbreRequest

	mu      sync.Mutex
	turn    *timbreTurn
	turns   map[string]*timbreTurn // A nil entry marks a finished or interrupted turn.
	started time.Time
	workers sync.WaitGroup
}

// NewTextToSpeech creates a transformer that streams Timbre audio for each sentence.
func NewTextToSpeech(ctx context.Context, logger commons.Logger, credential *protos.VaultCredential, onPacket func(context.Context, ...internal_type.Packet) error, opts utils.Option) (internal_type.TextToSpeechTransformer, error) {
	key := strings.TrimSpace(credential.GetValue().GetFields()["key"].GetStringValue())
	if key == "" {
		return nil, errors.New("gnani-tts: API key is required")
	}
	if onPacket == nil {
		return nil, errors.New("gnani-tts: packet callback is required")
	}
	option := func(key, fallback string) string {
		if value, err := opts.GetString(key); err == nil && value != "" {
			return value
		}
		return fallback
	}
	model := option(internal_options.SpeakOptionModel, timbreV30)
	var defaultVoice string
	switch model {
	case timbreV30:
		defaultVoice = "Shivani"
	case timbreV25:
		defaultVoice = "Nalini"
	default:
		return nil, fmt.Errorf("gnani-tts: unsupported model %q", model)
	}
	lifetime, cancel := context.WithCancel(ctx)
	return &timbreTTS{
		ctx: lifetime, cancel: cancel, logger: logger, onPacket: onPacket, key: key, endpoint: timbreEndpoint, client: timbreClient,
		turns: make(map[string]*timbreTurn),
		request: timbreRequest{
			Model:       model,
			Voice:       option(internal_options.SpeakOptionVoiceID, defaultVoice),
			Language:    option(internal_options.SpeakOptionLanguage, "en-IN"),
			AudioConfig: timbreAudioConfig{Container: "raw", SampleRate: 16000},
		},
	}, nil
}

func (*timbreTTS) Name() string { return "gnani-tts" }

func (t *timbreTTS) Initialize() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if err := t.ctx.Err(); err != nil {
		return err
	}
	if t.started.IsZero() {
		t.started = time.Now()
	}
	return nil
}

func (t *timbreTTS) Transform(ctx context.Context, packet internal_type.Packet) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	t.mu.Lock()
	retired, err := t.accept(ctx, packet)
	t.mu.Unlock()
	if retired != nil {
		<-retired.done
	}
	return err
}

// accept runs under mu. The caller joins a retired worker after releasing mu.
func (t *timbreTTS) accept(ctx context.Context, packet internal_type.Packet) (*timbreTurn, error) {
	if err := t.ctx.Err(); err != nil {
		return nil, err
	}
	id := packet.ContextId()
	var text string
	switch p := packet.(type) {
	case internal_type.TextToSpeechTextPacket:
		text = p.Text
		if strings.TrimSpace(text) == "" {
			return nil, nil
		}
	case internal_type.TextToSpeechDonePacket:
	case internal_type.TextToSpeechInterruptPacket:
		return t.interrupt(id), nil
	case internal_type.TurnChangePacket:
		return nil, nil
	default:
		return nil, fmt.Errorf("gnani-tts: unsupported packet %T", packet)
	}
	if id == "" {
		return nil, nil
	}
	turn, known := t.turns[id]
	if known && (turn == nil || turn.closed) {
		return nil, nil
	}
	var previous *timbreTurn
	if !known {
		previous = t.turn
		turn = t.startTurn(id, previous)
	}
	if text == "" {
		turn.stopDone = context.AfterFunc(ctx, turn.cancel)
		turn.closeInput()
	} else if err := turn.queueSentence(ctx, text); err != nil {
		return turn, err
	}
	return previous, nil
}

func (t *timbreTTS) interrupt(id string) *timbreTurn {
	turn := t.turns[id]
	if turn != nil {
		turn.cancel()
		turn.closeInput()
	} else if id != "" {
		t.turns[id] = nil
	}
	return turn
}

func (t *timbreTTS) startTurn(id string, previous *timbreTurn) *timbreTurn {
	if previous != nil {
		previous.cancel()
		previous.closeInput()
	}
	ctx, cancel := context.WithCancel(t.ctx)
	turn := &timbreTurn{id: id, cancel: cancel, queue: make(chan timbreText, 32), done: make(chan struct{})}
	t.turn, t.turns[id] = turn, turn
	start := time.Now()
	t.workers.Go(func() {
		if previous != nil {
			<-previous.done
		}
		t.run(ctx, turn, start)
		t.mu.Lock()
		if t.turn == turn {
			t.turn = nil
		}
		t.turns[id] = nil
		close(turn.done)
		t.mu.Unlock()
	})
	return turn
}

func (turn *timbreTurn) queueSentence(ctx context.Context, text string) error {
	job := timbreText{text: text, stopCancel: context.AfterFunc(ctx, turn.cancel)}
	select {
	case turn.queue <- job:
		return nil
	default:
		job.stopCancel()
		turn.cancel()
		turn.closeInput()
		return errors.New("gnani-tts: pending sentence queue is full")
	}
}

func (t *timbreTTS) run(ctx context.Context, turn *timbreTurn, started time.Time) {
	defer turn.cancel()
	emit := func(audio []byte) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		packet := internal_type.TextToSpeechAudioPacket{ContextID: turn.id, AudioChunk: audio}
		if started.IsZero() {
			return t.onPacket(ctx, packet)
		}
		latency := time.Since(started)
		started = time.Time{}
		return t.onPacket(ctx, internal_type.ObservabilityMetricRecordPacket{
			ContextID: turn.id, Scope: internal_type.ObservabilityRecordScopeAssistantMessage,
			Record: observability.NewMetricTTSLatencyMs(latency, observability.Attributes{"provider": t.Name()}),
		}, packet)
	}
	kind, failure := t.speakTurn(ctx, turn, emit)
	t.mu.Lock()
	turn.closeInput()
	stopDone := turn.stopDone
	turn.stopDone = nil
	t.mu.Unlock()
	for pending := range turn.queue {
		pending.stopCancel()
	}
	if stopDone != nil {
		defer stopDone()
	}
	if ctx.Err() != nil {
		return
	}
	var err error
	if failure != nil {
		err = t.onPacket(ctx, internal_type.TextToSpeechErrorPacket{ContextID: turn.id, Type: kind, Error: failure})
	} else {
		err = t.onPacket(ctx, internal_type.TextToSpeechEndPacket{ContextID: turn.id}, internal_type.ObservabilityEventRecordPacket{
			ContextID: turn.id, Scope: internal_type.ObservabilityRecordScopeAssistantMessage,
			Record: observability.RecordEvent{Component: observability.ComponentTTS, Event: observability.TTSCompleted, OccurredAt: time.Now()},
		})
	}
	if err != nil && ctx.Err() == nil && t.logger != nil {
		t.logger.Warnf("gnani-tts: deliver terminal packet: %v", err)
	}
}

func (t *timbreTTS) speakTurn(ctx context.Context, turn *timbreTurn, emit func([]byte) error) (internal_type.TTSErrorType, error) {
	for {
		select {
		case <-ctx.Done():
			return internal_type.TTSUnknownError, ctx.Err()
		case job, ok := <-turn.queue:
			if !ok {
				return internal_type.TTSUnknownError, nil
			}
			kind, err := t.speakSentence(ctx, job.text, emit)
			job.stopCancel()
			if err != nil {
				return kind, err
			}
		}
	}
}

func (t *timbreTTS) speakSentence(ctx context.Context, text string, emit func([]byte) error) (internal_type.TTSErrorType, error) {
	for text = strings.TrimSpace(text); text != "" && ctx.Err() == nil; {
		part, rest := timbreSentence(text)
		if kind, err := t.stream(ctx, part, emit); err != nil {
			return kind, err
		}
		text = strings.TrimSpace(rest)
	}
	return internal_type.TTSUnknownError, ctx.Err()
}

// Split only when a Rapida sentence exceeds the provider's character limit.
func timbreSentence(text string) (string, string) {
	var count, space int
	for i, r := range text {
		if count == timbreMaxCharacters {
			if space > 0 {
				i = space
			}
			return text[:i], text[i:]
		}
		if unicode.IsSpace(r) {
			space = i
		}
		count++
	}
	return text, ""
}

func (t *timbreTTS) stream(ctx context.Context, text string, emit func([]byte) error) (internal_type.TTSErrorType, error) {
	request := t.request
	request.Text = text
	body, err := json.Marshal(request)
	if err != nil {
		return internal_type.TTSInvalidInput, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.endpoint, bytes.NewReader(body))
	if err != nil {
		return internal_type.TTSInvalidInput, err
	}
	req.Header.Set("X-API-Key-ID", t.key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	res, err := t.client.Do(req)
	if err != nil {
		return internal_type.TTSNetworkTimeout, fmt.Errorf("gnani-tts: request failed: %w", err)
	}
	defer func() {
		if err := res.Body.Close(); err != nil && t.logger != nil {
			t.logger.Debugf("gnani-tts: close response body: %v", err)
		}
	}()
	if res.StatusCode != http.StatusOK {
		kind := internal_type.TTSUnknownError
		switch res.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			kind = internal_type.TTSAuthentication
		case http.StatusTooManyRequests:
			kind = internal_type.TTSRateLimit
		case http.StatusBadRequest, http.StatusUnprocessableEntity:
			kind = internal_type.TTSInvalidInput
		}
		return kind, fmt.Errorf("gnani-tts: synthesis returned HTTP %d", res.StatusCode)
	}
	return readTimbreStream(ssestream.NewDecoder(res), emit)
}

func readTimbreStream(decoder ssestream.Decoder, emit func([]byte) error) (internal_type.TTSErrorType, error) {
	var pending []byte
	heard := false
	for decoder.Next() {
		event := decoder.Event()
		switch event.Type {
		case "error":
			return internal_type.TTSUnknownError, errors.New("gnani-tts: provider reported a synthesis error")
		case "chunk", "complete":
		default:
			continue
		}
		var chunk timbreChunk
		if err := json.Unmarshal(event.Data, &chunk); err != nil {
			return internal_type.TTSUnknownError, fmt.Errorf("gnani-tts: invalid audio event: %w", err)
		}
		data := chunk.Audio
		if len(pending) != 0 {
			data = append(pending, data...)
		}
		// SSE frames can divide a 16-bit PCM sample between two events.
		n := len(data) &^ 1
		pending = data[n:]
		if n > 0 {
			heard = true
			if err := emit(data[:n:n]); err != nil {
				return internal_type.TTSUnknownError, err
			}
		}
		if chunk.Final && (!heard || len(pending) > 0) {
			return internal_type.TTSUnknownError, fmt.Errorf("gnani-tts: incomplete PCM audio: %w", io.ErrUnexpectedEOF)
		}
		if chunk.Final {
			return internal_type.TTSUnknownError, nil
		}
	}
	if err := decoder.Err(); err != nil {
		return internal_type.TTSNetworkTimeout, fmt.Errorf("gnani-tts: read event stream: %w", err)
	}
	return internal_type.TTSNetworkTimeout, fmt.Errorf("gnani-tts: stream ended before completion: %w", io.ErrUnexpectedEOF)
}

func (t *timbreTTS) Close(ctx context.Context) error {
	t.mu.Lock()
	t.cancel()
	if t.turn != nil {
		t.turn.closeInput()
	}
	started := t.started
	t.started = time.Time{}
	t.mu.Unlock()
	t.workers.Wait()
	t.mu.Lock()
	t.turns = nil
	t.mu.Unlock()
	if !started.IsZero() {
		duration := time.Since(started)
		return t.onPacket(ctx, internal_type.ObservabilityMetricRecordPacket{
			Scope:  internal_type.ObservabilityRecordScopeConversation,
			Record: observability.NewMetricTTSDuration(duration, observability.Attributes{"provider": t.Name()}),
		}, internal_type.ObservabilityUsageRecordPacket{
			Scope:  internal_type.ObservabilityRecordScopeConversation,
			Record: observability.NewTTSDurationUsageRecord(t.Name(), duration, observability.Attributes{}),
		})
	}
	return nil
}
