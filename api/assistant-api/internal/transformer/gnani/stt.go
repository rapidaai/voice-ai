// Package gnani integrates Gnani AI speech with Rapida.
package gnani

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/rapidaai/api/assistant-api/internal/observability"
	internal_options "github.com/rapidaai/api/assistant-api/internal/options"
	internal_type "github.com/rapidaai/api/assistant-api/internal/type"
	"github.com/rapidaai/pkg/commons"
	"github.com/rapidaai/pkg/utils"
	"github.com/rapidaai/protos"
)

const (
	sttTimeout        = 10 * time.Second
	prismaV25         = "prisma-v2.5"
	prismaV30         = "prisma-v3.0"
	detectLanguage    = "indic-auto"
	providerAttribute = "provider"
)

var errStartTurn = errors.New("gnani-stt: start turn")

// Prisma does not echo a client turn ID or acknowledge a commit of silence.
// Keep each socket bound to the turn whose audio it has received.
type prismaStream struct {
	conn        *websocket.Conn
	turnID      *string
	uncommitted bool
	drain       *time.Timer
}

type speechToText struct {
	logger   commons.Logger
	ctx      context.Context
	cancel   context.CancelFunc
	endpoint string
	key      string
	model    string
	language string
	onPacket func(...internal_type.Packet) error

	mu         sync.Mutex
	stream     *prismaStream
	started    time.Time
	expired    bool
	failedTurn *string
	contextID  string
	reader     sync.WaitGroup
	frame      [1024]byte // Each Prisma binary message contains 512 mono PCM16 samples.
	used       int
}

// NewSpeechToText configures a Prisma stream using the assistant's vault credential.
func NewSpeechToText(ctx context.Context, logger commons.Logger, credential *protos.VaultCredential, onPacket func(...internal_type.Packet) error, opts utils.Option) (internal_type.SpeechToTextTransformer, error) {
	if onPacket == nil {
		return nil, errors.New("gnani-stt: packet callback is required")
	}
	key := credential.GetValue().GetFields()["key"].GetStringValue()
	if strings.TrimSpace(key) == "" {
		return nil, errors.New("gnani-stt: API key is required")
	}
	model, err := opts.GetString(internal_options.ListenOptionModel)
	if err != nil || model == "" {
		model = prismaV30
	}
	language, err := opts.GetString(internal_options.ListenOptionLanguage)
	if err != nil || language == "" {
		language = "en-IN"
	}
	switch model {
	case prismaV25:
		if language == detectLanguage || strings.Contains(language, ",") {
			return nil, errors.New("gnani-stt: Prisma v2.5 requires one language")
		}
	case prismaV30:
	default:
		return nil, fmt.Errorf("gnani-stt: unsupported model %q", model)
	}
	ctx, cancel := context.WithCancel(ctx)
	return &speechToText{
		ctx: ctx, cancel: cancel, endpoint: "wss://api.vachana.ai/stt/v3/stream",
		logger: logger, key: key, model: model, language: language, onPacket: onPacket,
	}, nil
}

func (*speechToText) Name() string { return "gnani-stt" }

func (s *speechToText) closeConn(conn io.Closer) {
	if err := conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) && s.logger != nil {
		s.logger.Warnf("gnani-stt: close connection: %v", err)
	}
}

func (s *speechToText) emit(packets ...internal_type.Packet) {
	if err := s.onPacket(packets...); err != nil && s.ctx.Err() == nil {
		if s.logger != nil {
			s.logger.Errorf("gnani-stt: deliver packets: %v", err)
		}
		s.cancel()
	}
}

// Initialize waits for Prisma's acknowledgement before accepting audio.
func (s *speechToText) Initialize() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.connect(s.ctx)
}

// connect holds mu across the handshake so concurrent audio cannot overtake it.
func (s *speechToText) connect(ctx context.Context) error {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	if s.stream != nil {
		return nil
	}
	s.expired = false
	start := time.Now()
	var stopClose, stopHandshake func() bool
	dialer := websocket.Dialer{
		Proxy: http.ProxyFromEnvironment, HandshakeTimeout: sttTimeout,
		NetDialContext: func(dialCtx context.Context, network, addr string) (net.Conn, error) {
			conn, err := (&net.Dialer{}).DialContext(dialCtx, network, addr)
			if err == nil {
				// Closing the TCP connection also interrupts an in-flight HTTP upgrade or ready frame.
				stopClose = context.AfterFunc(s.ctx, func() { s.closeConn(conn) })
				stopHandshake = context.AfterFunc(ctx, func() { s.closeConn(conn) })
			}
			return conn, err
		},
	}
	headers := http.Header{}
	headers.Set("X-Api-Key-Id", s.key)
	headers.Set("model", s.model)
	headers.Set("language_code", s.language)
	headers.Set("X-Sample-Rate", "16000")
	conn, response, err := dialer.DialContext(ctx, s.endpoint, headers)
	if stopHandshake != nil {
		defer stopHandshake()
	}
	if response != nil {
		if closeErr := response.Body.Close(); closeErr != nil && s.logger != nil {
			s.logger.Warnf("gnani-stt: close handshake response: %v", closeErr)
		}
	}
	if err != nil {
		if stopClose != nil {
			stopClose()
		}
		if response != nil {
			return fmt.Errorf("gnani-stt: connect (HTTP %d): %w", response.StatusCode, err)
		}
		return fmt.Errorf("gnani-stt: connect: %w", err)
	}
	if err := readPrismaReady(conn); err != nil {
		stopClose()
		s.closeConn(conn)
		return fmt.Errorf("gnani-stt: start stream: %w", err)
	}

	stream := &prismaStream{conn: conn}
	s.stream = stream
	connected := time.Now()
	if s.started.IsZero() {
		s.started = connected
	}
	s.reader.Go(func() {
		defer stopClose()
		defer s.closeConn(conn)
		s.emit(internal_type.ObservabilityMetricRecordPacket{
			Scope: internal_type.ObservabilityRecordScopeConversation,
			Record: observability.NewConversationMetricRecord([]*protos.Metric{{
				Name: observability.MetricSTTInitLatencyMs, Value: strconv.FormatInt(connected.Sub(start).Milliseconds(), 10),
			}}),
		})
		s.read(stream)
	})
	return nil
}

func readPrismaReady(conn *websocket.Conn) error {
	conn.SetReadLimit(1 << 20)
	if err := conn.SetReadDeadline(time.Now().Add(sttTimeout)); err != nil {
		return err
	}
	var hello sttMessage
	if err := conn.ReadJSON(&hello); err != nil {
		return err
	}
	if hello.Type != "connected" {
		return fmt.Errorf("unexpected %q message: %s", hello.Type, hello.Message)
	}
	return conn.SetReadDeadline(time.Time{})
}

func (s *speechToText) read(stream *prismaStream) {
	pending := 0
	for {
		var msg sttMessage
		err := stream.conn.ReadJSON(&msg)
		s.mu.Lock()
		id := s.contextID
		if stream.turnID != nil {
			id = *stream.turnID
		}
		expectedClose := err != nil && s.disconnected(stream, err)
		s.mu.Unlock()
		if s.ctx.Err() != nil {
			return
		}
		if err != nil {
			if !expectedClose || pending > 0 {
				s.emit(internal_type.SpeechToTextErrorPacket{ContextID: id, Error: fmt.Errorf("gnani-stt: read: %w", err), Type: internal_type.STTNetworkTimeout})
			}
			return
		}
		switch msg.Type {
		case "speech_start":
			pending++
		case "error", "transcript":
			pending = max(0, pending-1)
			if msg.Type == "error" {
				s.emit(internal_type.SpeechToTextErrorPacket{ContextID: id, Error: fmt.Errorf("gnani-stt: %s", msg.Message), Type: internal_type.STTNetworkTimeout})
			} else {
				s.emitTranscript(id, msg)
			}
		}
	}
}

// disconnected is called with mu held. A retiring socket may close quietly
// after silence, but must still report an unexpected transport failure.
func (s *speechToText) disconnected(stream *prismaStream, err error) bool {
	normal := websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway)
	if stream == s.stream {
		s.stream = nil
		s.used = 0
		s.expired = normal
	}
	return stream.drain != nil && (!stream.drain.Stop() || normal)
}

func (s *speechToText) emitTranscript(id string, msg sttMessage) {
	if strings.TrimSpace(msg.Text) == "" {
		return
	}
	// Prisma v2.5 only transcribes the configured language and does not echo it.
	if msg.Language == "" && s.model == prismaV25 {
		msg.Language = s.language
	}
	transcript := internal_type.SpeechToTextPacket{ContextID: id, Script: msg.Text, Language: msg.Language}
	if msg.Latency != nil {
		transcript.Latency = time.Duration(*msg.Latency * float64(time.Millisecond))
	}
	packets := []internal_type.Packet{
		internal_type.InterruptionDetectedPacket{ContextID: id, Source: internal_type.InterruptionSourceWord},
		transcript,
		internal_type.ObservabilityEventRecordPacket{ContextID: id, Scope: internal_type.ObservabilityRecordScopeUserMessage,
			Record: observability.NewMessageRecord(id, observability.ComponentSTT, observability.STTCompleted, observability.MessageRoleUser,
				observability.Attributes{providerAttribute: s.Name(), "language": msg.Language, "script": msg.Text})},
	}
	if msg.Latency != nil {
		packets = append(packets, internal_type.ObservabilityMetricRecordPacket{ContextID: id, Scope: internal_type.ObservabilityRecordScopeUserMessage,
			Record: observability.NewMetricSTTLatencyMs(transcript.Latency, observability.Attributes{providerAttribute: s.Name()})})
	}
	s.emit(packets...)
}

func (s *speechToText) Transform(ctx context.Context, packet internal_type.Packet) error {
	s.mu.Lock()
	id := packet.ContextId()
	if id == "" {
		id = s.contextID
	}
	err := s.transform(ctx, id, packet)
	s.mu.Unlock()
	if errors.Is(err, errStartTurn) && ctx.Err() == nil && s.ctx.Err() == nil {
		// The audio dispatcher consumes failures from the packet callback.
		s.emit(internal_type.SpeechToTextErrorPacket{ContextID: id, Error: err, Type: internal_type.STTNetworkTimeout})
	}
	return err
}

func (s *speechToText) transform(ctx context.Context, id string, packet internal_type.Packet) error {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	switch p := packet.(type) {
	case internal_type.SpeechToTextStartPacket, internal_type.TurnChangePacket:
		s.contextID = id
	case internal_type.SpeechToTextAudioPacket:
		if len(p.Audio) > 0 {
			return s.audio(ctx, id, p.Audio)
		}
	case internal_type.SpeechToTextEndPacket:
		if s.stream == nil {
			return errors.New("gnani-stt: stream is not connected")
		}
		if s.stream.turnID == nil || id == *s.stream.turnID {
			s.contextID = id
			return s.write(ctx, s.stream, nil)
		}
	}
	return nil
}

func (s *speechToText) audio(ctx context.Context, id string, pcm []byte) error {
	stream := s.stream
	if stream != nil && stream.turnID != nil && *stream.turnID != id {
		if stream.uncommitted {
			if err := s.write(ctx, stream, nil); err != nil {
				return err
			}
		}
		// A final transcript can arrive after the next turn starts. Silence may
		// never produce a transcript, so also put a deadline on the old reader.
		stream.drain = time.AfterFunc(sttTimeout, func() { s.closeConn(stream.conn) })
		s.stream = nil
		s.expired = true
	}
	if s.expired || (s.failedTurn != nil && *s.failedTurn != id) {
		// After a refused handshake, retry on a different turn, not on every frame.
		if err := s.connect(ctx); err != nil {
			s.failedTurn = &id
			return fmt.Errorf("%w: %w", errStartTurn, err)
		}
		s.failedTurn = nil
	}
	if s.stream == nil {
		return errors.New("gnani-stt: stream is not connected")
	}
	s.contextID = id
	if s.stream.turnID == nil {
		s.stream.turnID = &id
	}
	return s.write(ctx, s.stream, pcm)
}

// A nil audio buffer commits the current utterance, padding only its last frame.
func (s *speechToText) write(ctx context.Context, stream *prismaStream, audio []byte) error {
	conn := stream.conn
	deadline := time.Now().Add(sttTimeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	stop := context.AfterFunc(ctx, func() { s.closeConn(conn) })
	defer stop()
	if err := conn.SetWriteDeadline(deadline); err != nil {
		return err
	}
	var err error
	if audio != nil {
		err = s.sendAudio(conn, audio)
	} else {
		err = s.commit(conn)
	}
	if err != nil {
		s.closeConn(conn)
		return fmt.Errorf("gnani-stt: send: %w", err)
	}
	stream.uncommitted = audio != nil
	return nil
}

func (s *speechToText) sendAudio(conn *websocket.Conn, data []byte) error {
	for len(data) > 0 {
		n := copy(s.frame[s.used:], data)
		s.used += n
		data = data[n:]
		if s.used == len(s.frame) {
			if err := conn.WriteMessage(websocket.BinaryMessage, s.frame[:]); err != nil {
				return err
			}
			s.used = 0
		}
	}
	return nil
}

func (s *speechToText) commit(conn *websocket.Conn) error {
	if s.used > 0 {
		clear(s.frame[s.used:])
		if err := conn.WriteMessage(websocket.BinaryMessage, s.frame[:]); err != nil {
			return err
		}
		s.used = 0
	}
	return conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"commit"}`))
}

func (s *speechToText) Close(context.Context) error {
	s.cancel()
	// Synchronize with Initialize before waiting for the reader it started.
	s.mu.Lock()
	started := s.started
	s.started = time.Time{}
	s.mu.Unlock()
	s.reader.Wait()
	if !started.IsZero() {
		duration := time.Since(started)
		s.emit(
			internal_type.ObservabilityMetricRecordPacket{Scope: internal_type.ObservabilityRecordScopeConversation,
				Record: observability.NewMetricSTTDuration(duration, observability.Attributes{providerAttribute: s.Name()})},
			internal_type.ObservabilityUsageRecordPacket{Scope: internal_type.ObservabilityRecordScopeConversation,
				Record: observability.NewSTTDurationUsageRecord(s.Name(), duration, nil)},
		)
	}
	return nil
}
