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
	sttErrorEvent     = "error"
)

var errStartTurn = errors.New("gnani-stt: start turn")

// Prisma does not echo a client turn ID or acknowledge a commit of silence.
// Keep each socket bound to the turn whose audio it has received.
type prismaStream struct {
	conn          *websocket.Conn
	turnID        *string
	uncommitted   bool
	drain         *time.Timer
	lastAudioAt   time.Time
	speechEndedAt time.Time
}

type speechToText struct {
	logger   commons.Logger
	ctx      context.Context
	cancel   context.CancelFunc
	endpoint string
	dialTCP  func(context.Context, string, string) (net.Conn, error)
	key      string
	model    string
	language string
	onPacket func(...internal_type.Packet) error

	inputMu    sync.Mutex // Serializes handshakes and outgoing packets.
	mu         sync.Mutex // Protects the state shared with socket readers.
	stream     *prismaStream
	started    time.Time
	reconnect  bool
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
		logger: logger, key: key, model: model, language: language, onPacket: onPacket, dialTCP: (&net.Dialer{}).DialContext,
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
	s.inputMu.Lock()
	defer s.inputMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.connect(s.ctx)
}

// connect is entered with both locks. Keep input ordered while older sockets drain.
func (s *speechToText) connect(ctx context.Context) error {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	if s.stream != nil {
		return nil
	}
	s.reconnect = false
	start := time.Now()
	s.mu.Unlock()
	conn, stopClose, err := s.dial(ctx)
	s.mu.Lock()
	if err != nil {
		return err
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

func (s *speechToText) dial(ctx context.Context) (*websocket.Conn, func() bool, error) {
	ctx, cancel := context.WithCancel(ctx)
	stopLifetime := context.AfterFunc(s.ctx, cancel)
	defer cancel()
	defer stopLifetime()
	var stopClose, stopHandshake func() bool
	dialer := websocket.Dialer{
		Proxy: http.ProxyFromEnvironment, HandshakeTimeout: sttTimeout,
		NetDialContext: func(dialCtx context.Context, network, addr string) (net.Conn, error) {
			conn, err := s.dialTCP(dialCtx, network, addr)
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
			return nil, nil, fmt.Errorf("gnani-stt: connect (HTTP %d): %w", response.StatusCode, err)
		}
		return nil, nil, fmt.Errorf("gnani-stt: connect: %w", err)
	}
	if err := readPrismaReady(conn); err != nil {
		stopClose()
		s.closeConn(conn)
		return nil, nil, fmt.Errorf("gnani-stt: start stream: %w", err)
	}

	return conn, stopClose, nil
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
		received := time.Now()
		s.mu.Lock()
		id := s.contextID
		if stream.turnID != nil {
			id = *stream.turnID
		}
		expectedClose := err != nil && s.disconnected(stream, err)
		latency := stream.observeTiming(msg, received)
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
		case sttErrorEvent, "transcript":
			pending = max(0, pending-1)
			if msg.Type == sttErrorEvent {
				s.emit(internal_type.SpeechToTextErrorPacket{ContextID: id, Error: fmt.Errorf("gnani-stt: %s", msg.Message), Type: internal_type.STTNetworkTimeout})
			} else {
				s.emitTranscript(id, msg, latency)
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
		s.reconnect = normal || stream.turnID == nil
		if !s.reconnect {
			// An interrupted turn has already reported its transport error. Retry
			// when the next turn has audio, not for every frame of this one.
			s.failedTurn = stream.turnID
		}
	}
	return stream.drain != nil && (!stream.drain.Stop() || normal)
}

// Prefer the service's measurement. Without it, time recognition from the local
// commit or Prisma's processing event. A final without either uses the last audio.
func (stream *prismaStream) observeTiming(msg sttMessage, received time.Time) time.Duration {
	switch msg.Type {
	case "processing":
		if stream.speechEndedAt.IsZero() {
			stream.speechEndedAt = received
		}
		return 0
	case sttErrorEvent:
		stream.speechEndedAt = time.Time{}
		return 0
	case "transcript":
	default:
		return 0
	}
	end := stream.speechEndedAt
	stream.speechEndedAt = time.Time{}
	if msg.Latency != nil {
		return time.Duration(*msg.Latency * float64(time.Millisecond))
	}
	if end.IsZero() {
		end = stream.lastAudioAt
	}
	if end.IsZero() {
		return 0
	}
	return max(0, received.Sub(end))
}

func (s *speechToText) emitTranscript(id string, msg sttMessage, latency time.Duration) {
	if strings.TrimSpace(msg.Text) == "" {
		return
	}
	// Prisma v2.5 only transcribes the configured language and does not echo it.
	if msg.Language == "" && s.model == prismaV25 {
		msg.Language = s.language
	}
	s.emit(
		internal_type.InterruptionDetectedPacket{ContextID: id, Source: internal_type.InterruptionSourceWord},
		internal_type.SpeechToTextPacket{ContextID: id, Script: msg.Text, Language: msg.Language, Latency: latency},
		internal_type.ObservabilityEventRecordPacket{ContextID: id, Scope: internal_type.ObservabilityRecordScopeUserMessage,
			Record: observability.NewMessageRecord(id, observability.ComponentSTT, observability.STTCompleted, observability.MessageRoleUser,
				observability.Attributes{providerAttribute: s.Name(), "language": msg.Language, "script": msg.Text})},
		internal_type.ObservabilityMetricRecordPacket{ContextID: id, Scope: internal_type.ObservabilityRecordScopeUserMessage,
			Record: observability.NewMetricSTTLatencyMs(latency, observability.Attributes{providerAttribute: s.Name()})},
	)
}

func (s *speechToText) Transform(ctx context.Context, packet internal_type.Packet) error {
	s.inputMu.Lock()
	s.mu.Lock()
	id := packet.ContextId()
	if id == "" {
		id = s.contextID
	}
	err := s.transform(ctx, id, packet)
	s.mu.Unlock()
	s.inputMu.Unlock()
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
		s.reconnect = true
	}
	if s.reconnect || (s.failedTurn != nil && *s.failedTurn != id) {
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
		stream.lastAudioAt = time.Now()
		err = s.sendAudio(conn, audio)
	} else {
		stream.speechEndedAt = time.Now()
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
	// Wait for an in-flight handshake to finish admitting its reader.
	s.inputMu.Lock()
	started := s.started
	s.started = time.Time{}
	s.inputMu.Unlock()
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
