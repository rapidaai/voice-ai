// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package internal_transformer_sixtydb

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/rapidaai/api/assistant-api/internal/observability"
	sixtydb_internal "github.com/rapidaai/api/assistant-api/internal/transformer/60db/internal"
	internal_type "github.com/rapidaai/api/assistant-api/internal/type"
	"github.com/rapidaai/pkg/commons"
	"github.com/rapidaai/pkg/utils"
	"github.com/rapidaai/protos"
)

const (
	sixtyDBAttributeType          = "type"
	sixtyDBContextCreationTimeout = 2 * time.Second
)

var errSixtyDBContextRetired = errors.New("60db-tts: context retired")

type pendingTextWrite struct {
	text        string
	writeCtx    context.Context
	cancelWrite context.CancelFunc
	stopBridge  func() bool
	callerDone  <-chan struct{}
}

type sixtyDBTTS struct {
	*SixtyDBOption

	stateMu   sync.Mutex
	writeMu   sync.Mutex
	ctx       context.Context
	ctxCancel context.CancelFunc
	readers   sync.WaitGroup
	callbacks sync.WaitGroup
	closed    bool
	retired   map[string]struct{}

	connection     *websocket.Conn
	contextID      string
	contextReady   chan error
	textClosed     bool
	flushInFlight  bool
	closeInFlight  bool
	pendingText    []pendingTextWrite
	ttsConnectedAt time.Time
	ttsStartedAt   time.Time

	dialer   *websocket.Dialer
	logger   commons.Logger
	onPacket func(...internal_type.Packet) error
}

func (tts *sixtyDBTTS) discardPendingTextLocked() {
	for _, pending := range tts.pendingText {
		pending.stopBridge()
		pending.cancelWrite()
	}
	tts.pendingText = nil
}

// NewSixtyDBTextToSpeech creates a WebSocket 60dB transformer.
func NewSixtyDBTextToSpeech(
	ctx context.Context,
	logger commons.Logger,
	credential *protos.VaultCredential,
	onPacket func(...internal_type.Packet) error,
	options utils.Option,
) (internal_type.TextToSpeechTransformer, error) {
	providerOptions, err := NewSixtyDBOption(credential, options)
	if err != nil {
		return nil, err
	}
	if onPacket == nil {
		return nil, fmt.Errorf("60db-tts: packet callback is required")
	}

	providerCtx, contextCancel := context.WithCancel(ctx)
	dialer := *websocket.DefaultDialer
	return &sixtyDBTTS{
		SixtyDBOption: providerOptions,
		ctx:           providerCtx,
		ctxCancel:     contextCancel,
		retired:       make(map[string]struct{}),
		dialer:        &dialer,
		logger:        logger,
		onPacket:      onPacket,
	}, nil
}

func (*sixtyDBTTS) Name() string {
	return "60db-tts"
}

func (tts *sixtyDBTTS) Initialize() error {
	tts.writeMu.Lock()
	defer tts.writeMu.Unlock()
	_, err := tts.connect(tts.ctx)
	return err
}

// connect requires writeMu so initialization and text packets share one connection owner.
func (tts *sixtyDBTTS) connect(ctx context.Context) (internal_type.TTSErrorType, error) {
	if err := ctx.Err(); err != nil {
		return internal_type.TTSNetworkTimeout, err
	}
	if err := tts.ctx.Err(); err != nil {
		return internal_type.TTSNetworkTimeout, err
	}
	tts.stateMu.Lock()
	connected := tts.connection != nil
	tts.stateMu.Unlock()
	if connected {
		return internal_type.TTSUnknownError, nil
	}

	endpoint, err := url.Parse(tts.endpoint)
	if err != nil {
		return internal_type.TTSInvalidInput, fmt.Errorf("60db-tts: parse WebSocket endpoint: %w", err)
	}
	query := endpoint.Query()
	query.Set("apiKey", tts.key)
	endpoint.RawQuery = query.Encode()

	start := time.Now()
	dialCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	stopSession := context.AfterFunc(tts.ctx, cancel)
	defer stopSession()
	connection, response, err := tts.dialer.DialContext(dialCtx, endpoint.String(), nil)
	if response != nil && response.Body != nil {
		if closeErr := response.Body.Close(); closeErr != nil {
			tts.logger.Debugf("60db-tts: close upgrade response: %v", closeErr)
		}
	}
	if err != nil {
		return internal_type.TTSNetworkTimeout, fmt.Errorf("60db-tts: connect: %w", err)
	}

	stopHandshake := context.AfterFunc(dialCtx, func() { tts.closeConnection(connection) })
	defer stopHandshake()
	errorType, err := tts.authenticate(connection)
	if err != nil {
		tts.closeConnection(connection)
		return errorType, err
	}
	if !stopHandshake() {
		tts.closeConnection(connection)
		return internal_type.TTSNetworkTimeout, dialCtx.Err()
	}
	if err := tts.ctx.Err(); err != nil {
		tts.closeConnection(connection)
		return internal_type.TTSNetworkTimeout, err
	}

	tts.stateMu.Lock()
	if tts.closed {
		tts.stateMu.Unlock()
		tts.closeConnection(connection)
		return internal_type.TTSNetworkTimeout, context.Canceled
	}
	tts.connection = connection
	if tts.ttsConnectedAt.IsZero() {
		tts.ttsConnectedAt = time.Now()
	}
	tts.stateMu.Unlock()
	tts.readers.Go(func() { tts.readLoop(connection) })

	return internal_type.TTSUnknownError, tts.onPacket(
		internal_type.ObservabilityMetricRecordPacket{
			Scope: internal_type.ObservabilityRecordScopeConversation,
			Record: observability.RecordMetric{
				Metrics: []*protos.Metric{{
					Name:        observability.MetricTTSInitLatencyMs,
					Value:       strconv.FormatInt(time.Since(start).Milliseconds(), 10),
					Description: "TTS initialization latency in milliseconds",
				}},
				Attributes: observability.Attributes{"provider": tts.Name()},
			},
		},
		internal_type.ObservabilityLogRecordPacket{
			Scope: internal_type.ObservabilityRecordScopeConversation,
			Record: observability.RecordLog{
				Level:      observability.LevelInfo,
				Message:    "60db-tts: initialization completed",
				Attributes: observability.Attributes{"component": observability.ComponentTTS.String(), "provider": tts.Name()},
				OccurredAt: time.Now(),
			},
		},
	)
}

func (tts *sixtyDBTTS) authenticate(connection *websocket.Conn) (internal_type.TTSErrorType, error) {
	for {
		var output sixtydb_internal.TextToSpeechOutput
		if err := connection.ReadJSON(&output); err != nil {
			return internal_type.TTSNetworkTimeout, fmt.Errorf("60db-tts: authenticate: %w", err)
		}
		if output.Error != nil {
			return internal_type.TTSAuthentication, fmt.Errorf("60db-tts: authenticate: %s", strings.TrimSpace(output.Error.Message))
		}
		if output.ConnectionEstablished == nil {
			continue
		}
		if output.ConnectionEstablished.Service != "" && output.ConnectionEstablished.Service != "tts" {
			return internal_type.TTSUnknownError, fmt.Errorf("60db-tts: unexpected service %q", output.ConnectionEstablished.Service)
		}
		return internal_type.TTSUnknownError, nil
	}
}

func (tts *sixtyDBTTS) closeConnection(connection *websocket.Conn) {
	if connection == nil {
		return
	}
	if err := connection.Close(); err != nil {
		tts.logger.Debugf("60db-tts: close connection: %v", err)
	}
}

// readLoop owns one provider connection until replacement, interruption, or shutdown.
func (tts *sixtyDBTTS) readLoop(connection *websocket.Conn) {
	stop := context.AfterFunc(tts.ctx, func() { tts.closeConnection(connection) })
	defer stop()
	defer tts.closeConnection(connection)
	for {
		var output sixtydb_internal.TextToSpeechOutput
		if err := connection.ReadJSON(&output); err != nil {
			tts.stateMu.Lock()
			if tts.connection != connection {
				tts.stateMu.Unlock()
				return
			}
			tts.connection = nil
			contextID := tts.contextID
			ready := tts.contextReady
			tts.contextReady = nil
			if contextID != "" {
				tts.retired[contextID] = struct{}{}
				tts.contextID = ""
			}
			tts.flushInFlight = false
			tts.closeInFlight = false
			tts.discardPendingTextLocked()
			tts.stateMu.Unlock()
			if ready != nil {
				ready <- err
			}
			if contextID != "" && tts.ctx.Err() == nil {
				tts.publishError(contextID, internal_type.TTSNetworkTimeout, fmt.Errorf("60db-tts: connection lost: %w", err))
			}
			return
		}
		tts.handleOutput(connection, output)
	}
}

func (tts *sixtyDBTTS) handleOutput(connection *websocket.Conn, output sixtydb_internal.TextToSpeechOutput) {
	switch {
	case output.ContextCreated != nil:
		tts.handleContextCreated(connection, *output.ContextCreated)
	case output.AudioChunk != nil:
		tts.handleAudioChunk(connection, *output.AudioChunk)
	case output.FlushCompleted != nil:
		tts.handleFlushCompleted(connection, output.FlushCompleted.ContextID)
	case output.ContextClosed != nil:
		tts.handleContextClosed(connection, output.ContextClosed.ContextID)
	case output.Warning != nil && output.Warning.Code == "synthesis_interrupted":
		tts.handleProviderInterruption(connection, output.Warning.ContextID)
	case output.Error != nil:
		tts.handleProviderError(connection, *output.Error)
	case output.ContextAborted != nil:
		tts.failContext(connection, output.ContextAborted.ContextID, internal_type.TTSUnknownError, fmt.Errorf("60db-tts: context aborted"))
	}
}

func (tts *sixtyDBTTS) handleContextCreated(connection *websocket.Conn, created sixtydb_internal.ContextCreated) {
	tts.stateMu.Lock()
	defer tts.stateMu.Unlock()
	if tts.connection == connection && tts.contextID == created.ContextID && tts.contextReady != nil {
		tts.contextReady <- nil
		tts.contextReady = nil
	}
}

func (tts *sixtyDBTTS) handleAudioChunk(connection *websocket.Conn, chunk sixtydb_internal.AudioChunk) {
	tts.stateMu.Lock()
	_, retired := tts.retired[chunk.ContextID]
	if tts.connection != connection || chunk.ContextID == "" || chunk.ContextID != tts.contextID || retired {
		tts.stateMu.Unlock()
		return
	}
	startedAt := tts.ttsStartedAt
	tts.ttsStartedAt = time.Time{}
	tts.stateMu.Unlock()

	audio, err := base64.StdEncoding.DecodeString(chunk.AudioContent)
	if err != nil {
		tts.failContext(connection, chunk.ContextID, internal_type.TTSInvalidInput, fmt.Errorf("60db-tts: decode audio chunk: %w", err))
		return
	}
	if len(audio) == 0 {
		return
	}
	packets := make([]internal_type.Packet, 0, 2)
	if !startedAt.IsZero() {
		packets = append(packets, internal_type.ObservabilityMetricRecordPacket{
			ContextID: chunk.ContextID,
			Scope:     internal_type.ObservabilityRecordScopeAssistantMessage,
			Record:    observability.NewMetricTTSLatencyMs(time.Since(startedAt), observability.Attributes{"provider": tts.Name()}),
		})
	}
	packets = append(packets, internal_type.TextToSpeechAudioPacket{ContextID: chunk.ContextID, AudioChunk: audio})
	tts.publishAudioPackets(connection, chunk.ContextID, packets...)
}

func (tts *sixtyDBTTS) publishAudioPackets(connection *websocket.Conn, contextID string, packets ...internal_type.Packet) {
	tts.stateMu.Lock()
	_, retired := tts.retired[contextID]
	active := tts.connection == connection && contextID != "" && contextID == tts.contextID && !retired
	tts.stateMu.Unlock()
	if !active {
		return
	}
	if err := tts.onPacket(packets...); err != nil {
		tts.failContext(connection, contextID, internal_type.TTSUnknownError, fmt.Errorf("60db-tts: publish audio: %w", err))
	}
}

func (tts *sixtyDBTTS) handleFlushCompleted(connection *websocket.Conn, contextID string) {
	tts.writeMu.Lock()
	defer tts.writeMu.Unlock()
	tts.stateMu.Lock()
	_, retired := tts.retired[contextID]
	if tts.connection != connection || contextID == "" || contextID != tts.contextID || retired || !tts.flushInFlight {
		tts.stateMu.Unlock()
		return
	}
	tts.flushInFlight = false
	for len(tts.pendingText) > 0 {
		pending := tts.pendingText[0]
		tts.pendingText[0] = pendingTextWrite{}
		tts.pendingText = tts.pendingText[1:]
		select {
		case <-pending.callerDone:
			pending.stopBridge()
			pending.cancelWrite()
			continue
		default:
		}
		tts.stateMu.Unlock()
		_ = tts.flushText(pending.writeCtx, connection, contextID, pending.text)
		pending.stopBridge()
		pending.cancelWrite()
		return
	}
	if !tts.textClosed {
		tts.stateMu.Unlock()
		return
	}
	tts.stateMu.Unlock()
	_ = tts.closeProviderContext(tts.ctx, connection, contextID)
}

func (tts *sixtyDBTTS) handleContextClosed(connection *websocket.Conn, contextID string) {
	tts.stateMu.Lock()
	_, retired := tts.retired[contextID]
	if tts.connection != connection || contextID == "" || contextID != tts.contextID || retired || !tts.textClosed || !tts.closeInFlight {
		tts.stateMu.Unlock()
		return
	}
	tts.connection = nil
	tts.retired[contextID] = struct{}{}
	tts.contextID = ""
	tts.closeInFlight = false
	tts.stateMu.Unlock()
	tts.closeConnection(connection)
	tts.publishCompletion(contextID)
}

func (tts *sixtyDBTTS) publishCompletion(contextID string) {
	if err := tts.onPacket(
		internal_type.TextToSpeechEndPacket{ContextID: contextID},
		internal_type.ObservabilityEventRecordPacket{
			ContextID: contextID,
			Scope:     internal_type.ObservabilityRecordScopeAssistantMessage,
			Record: observability.RecordEvent{
				Component:  observability.ComponentTTS,
				Event:      observability.TTSCompleted,
				Attributes: observability.Attributes{sixtyDBAttributeType: "completed"},
				OccurredAt: time.Now(),
			},
		},
	); err != nil {
		tts.logger.Errorf("60db-tts: publish synthesis completion: %v", err)
	}
}

func (tts *sixtyDBTTS) handleProviderInterruption(connection *websocket.Conn, contextID string) {
	tts.writeMu.Lock()
	tts.stateMu.Lock()
	if tts.connection != connection || contextID == "" || contextID != tts.contextID || !tts.flushInFlight {
		tts.stateMu.Unlock()
		tts.writeMu.Unlock()
		return
	}
	tts.stateMu.Unlock()
	active, writeErr := tts.writeMessage(tts.ctx, connection, contextID, sixtydb_internal.TextToSpeechInput{
		FlushContext: &sixtydb_internal.Context{ContextID: contextID},
	})
	tts.writeMu.Unlock()
	if writeErr != nil {
		_ = tts.handleWriteError(tts.ctx, connection, contextID, writeErr)
		return
	}
	if !active {
		return
	}
	if err := tts.onPacket(internal_type.ObservabilityEventRecordPacket{
		ContextID: contextID,
		Scope:     internal_type.ObservabilityRecordScopeAssistantMessage,
		Record: observability.RecordEvent{
			Component:  observability.ComponentTTS,
			Event:      observability.TTSInterrupted,
			Attributes: observability.Attributes{sixtyDBAttributeType: "interrupted"},
			OccurredAt: time.Now(),
		},
	}); err != nil {
		tts.logger.Errorf("60db-tts: publish interruption: %v", err)
	}
}

func (tts *sixtyDBTTS) handleProviderError(connection *websocket.Conn, providerError sixtydb_internal.ProviderMessage) {
	contextID := providerError.ContextID
	if contextID == "" {
		tts.stateMu.Lock()
		contextID = tts.contextID
		tts.stateMu.Unlock()
	}
	message := strings.TrimSpace(providerError.Message)
	if message == "" {
		message = "provider returned an unspecified error"
	}
	if strings.EqualFold(strings.TrimSpace(providerError.Code), "empty_audio") || message == "Synthesis produced no audio." {
		tts.stateMu.Lock()
		isActive := tts.connection == connection && contextID != "" && contextID == tts.contextID
		isEmptyClose := isActive && tts.textClosed && tts.closeInFlight && !tts.flushInFlight && len(tts.pendingText) == 0
		isEmptyFlush := isActive && tts.flushInFlight && !tts.closeInFlight
		tts.stateMu.Unlock()
		if isEmptyClose {
			tts.handleContextClosed(connection, contextID)
			return
		}
		if isEmptyFlush {
			tts.handleFlushCompleted(connection, contextID)
			return
		}
	}
	tts.failContext(connection, contextID, internal_type.TTSInvalidInput, fmt.Errorf("60db-tts: %s", message))
}

func (tts *sixtyDBTTS) failContext(connection *websocket.Conn, contextID string, errorType internal_type.TTSErrorType, failure error) {
	tts.stateMu.Lock()
	if tts.connection != connection || contextID == "" || contextID != tts.contextID {
		tts.stateMu.Unlock()
		return
	}
	tts.retired[contextID] = struct{}{}
	tts.contextID = ""
	tts.flushInFlight = false
	tts.closeInFlight = false
	tts.discardPendingTextLocked()
	ready := tts.contextReady
	tts.contextReady = nil
	tts.stateMu.Unlock()
	if ready != nil {
		ready <- failure
	}
	tts.publishError(contextID, errorType, failure)
}

func (tts *sixtyDBTTS) publishError(contextID string, errorType internal_type.TTSErrorType, failure error) {
	tts.stateMu.Lock()
	if tts.closed {
		tts.stateMu.Unlock()
		return
	}
	tts.callbacks.Add(1)
	tts.stateMu.Unlock()
	go func() {
		defer tts.callbacks.Done()
		if err := tts.onPacket(internal_type.TextToSpeechErrorPacket{ContextID: contextID, Error: failure, Type: errorType}); err != nil {
			tts.logger.Errorf("60db-tts: publish synthesis error: %v", err)
		}
	}()
}

func (tts *sixtyDBTTS) writeMessage(ctx context.Context, connection *websocket.Conn, contextID string, input sixtydb_internal.TextToSpeechInput) (bool, error) {
	writeCanceled := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		tts.stateMu.Lock()
		if tts.connection == connection {
			tts.connection = nil
			tts.retired[contextID] = struct{}{}
			if tts.contextID == contextID {
				tts.contextID = ""
			}
		}
		tts.stateMu.Unlock()
		tts.closeConnection(connection)
		close(writeCanceled)
	})
	writeErr := connection.WriteJSON(input)
	if !stop() {
		<-writeCanceled
	}
	if callErr := ctx.Err(); callErr != nil {
		return false, callErr
	}
	if sessionErr := tts.ctx.Err(); sessionErr != nil {
		return false, sessionErr
	}
	tts.stateMu.Lock()
	active := tts.connection == connection && tts.contextID == contextID
	tts.stateMu.Unlock()
	if !active {
		return false, nil
	}
	if writeErr != nil {
		tts.closeConnection(connection)
		return true, fmt.Errorf("60db-tts: send message: %w", writeErr)
	}
	return true, nil
}

func (tts *sixtyDBTTS) Transform(ctx context.Context, packet internal_type.Packet) error {
	if callErr := ctx.Err(); callErr != nil {
		return callErr
	}
	if sessionErr := tts.ctx.Err(); sessionErr != nil {
		return sessionErr
	}
	switch input := packet.(type) {
	case internal_type.TurnChangePacket:
		return nil
	case internal_type.TextToSpeechInterruptPacket:
		return tts.interrupt(input.ContextID)
	case internal_type.TextToSpeechTextPacket:
		tts.writeMu.Lock()
		defer tts.writeMu.Unlock()
		return tts.transformText(ctx, input)
	case internal_type.TextToSpeechDonePacket:
		tts.writeMu.Lock()
		defer tts.writeMu.Unlock()
		return tts.transformDone(ctx, input.ContextID)
	default:
		return fmt.Errorf("60db-tts: unsupported input type %T", packet)
	}
}

func (tts *sixtyDBTTS) interrupt(contextID string) error {
	tts.stateMu.Lock()
	if contextID == "" || contextID != tts.contextID {
		tts.stateMu.Unlock()
		return nil
	}
	connection := tts.connection
	tts.connection = nil
	tts.retired[contextID] = struct{}{}
	tts.contextID = ""
	tts.textClosed = true
	tts.flushInFlight = false
	tts.closeInFlight = false
	tts.discardPendingTextLocked()
	ready := tts.contextReady
	tts.contextReady = nil
	tts.stateMu.Unlock()
	if ready != nil {
		ready <- errSixtyDBContextRetired
	}
	tts.closeConnection(connection)
	return tts.onPacket(internal_type.ObservabilityEventRecordPacket{
		ContextID: contextID,
		Scope:     internal_type.ObservabilityRecordScopeAssistantMessage,
		Record: observability.RecordEvent{
			Component:  observability.ComponentTTS,
			Event:      observability.TTSInterrupted,
			Attributes: observability.Attributes{sixtyDBAttributeType: "interrupted"},
			OccurredAt: time.Now(),
		},
	})
}

func (tts *sixtyDBTTS) transformText(ctx context.Context, input internal_type.TextToSpeechTextPacket) error {
	if input.ContextID == "" || input.Text == "" {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	connection, ready, createContext, err := tts.prepareTextContext(ctx, input.ContextID)
	if err != nil || connection == nil {
		return err
	}
	if createContext {
		active, createErr := tts.createProviderContext(ctx, connection, input.ContextID, ready)
		if createErr != nil || !active {
			return createErr
		}
	}
	tts.stateMu.Lock()
	if tts.connection != connection || tts.contextID != input.ContextID || tts.textClosed {
		tts.stateMu.Unlock()
		return nil
	}
	if tts.flushInFlight {
		writeCtx, cancelWrite := context.WithCancel(tts.ctx)
		tts.pendingText = append(tts.pendingText, pendingTextWrite{
			text:        input.Text,
			writeCtx:    writeCtx,
			cancelWrite: cancelWrite,
			stopBridge:  context.AfterFunc(ctx, cancelWrite),
			callerDone:  ctx.Done(),
		})
		tts.stateMu.Unlock()
		if err := ctx.Err(); err != nil {
			return err
		}
		return tts.publishSpeaking(connection, input)
	}
	tts.stateMu.Unlock()
	if err := tts.flushText(ctx, connection, input.ContextID, input.Text); err != nil {
		return err
	}
	return tts.publishSpeaking(connection, input)
}

func (tts *sixtyDBTTS) flushText(ctx context.Context, connection *websocket.Conn, contextID, text string) error {
	active, writeErr := tts.writeMessage(ctx, connection, contextID, sixtydb_internal.TextToSpeechInput{
		SendText: &sixtydb_internal.SendText{ContextID: contextID, Text: text},
	})
	if writeErr != nil {
		return tts.handleWriteError(ctx, connection, contextID, writeErr)
	}
	if !active {
		return nil
	}
	tts.stateMu.Lock()
	if tts.connection != connection || tts.contextID != contextID {
		tts.stateMu.Unlock()
		return nil
	}
	tts.flushInFlight = true
	tts.stateMu.Unlock()
	_, writeErr = tts.writeMessage(ctx, connection, contextID, sixtydb_internal.TextToSpeechInput{
		FlushContext: &sixtydb_internal.Context{ContextID: contextID},
	})
	if writeErr != nil {
		return tts.handleWriteError(ctx, connection, contextID, writeErr)
	}
	return nil
}

func (tts *sixtyDBTTS) prepareTextContext(ctx context.Context, contextID string) (*websocket.Conn, chan error, bool, error) {
	tts.stateMu.Lock()
	_, retired := tts.retired[contextID]
	if retired || (contextID == tts.contextID && tts.textClosed) {
		tts.stateMu.Unlock()
		return nil, nil, false, nil
	}
	var replacedConnection *websocket.Conn
	var replacedReady chan error
	if tts.contextID != "" && tts.contextID != contextID {
		tts.retired[tts.contextID] = struct{}{}
		replacedConnection = tts.connection
		tts.connection = nil
		tts.contextID = ""
		replacedReady = tts.contextReady
		tts.contextReady = nil
	}
	createContext := tts.contextID == ""
	if createContext {
		tts.contextID = contextID
		tts.contextReady = make(chan error, 1)
		tts.textClosed = false
		tts.flushInFlight = false
		tts.closeInFlight = false
		tts.discardPendingTextLocked()
		tts.ttsStartedAt = time.Now()
	}
	ready := tts.contextReady
	tts.stateMu.Unlock()
	if replacedReady != nil {
		replacedReady <- errSixtyDBContextRetired
	}
	tts.closeConnection(replacedConnection)

	errorType, connectErr := tts.connect(ctx)
	if connectErr != nil {
		canceled := ctx.Err() != nil || tts.ctx.Err() != nil
		tts.stateMu.Lock()
		active := tts.contextID == contextID && tts.contextReady == ready
		connection := tts.connection
		if active {
			tts.connection = nil
			tts.retired[contextID] = struct{}{}
			tts.contextID = ""
			tts.contextReady = nil
		}
		tts.stateMu.Unlock()
		if active && connection != nil {
			tts.closeConnection(connection)
		}
		if active && !canceled {
			tts.publishError(contextID, errorType, connectErr)
		}
		if canceled {
			return nil, nil, false, connectErr
		}
		return nil, nil, false, nil
	}

	tts.stateMu.Lock()
	connection := tts.connection
	_, retired = tts.retired[contextID]
	active := connection != nil && tts.contextID == contextID && tts.contextReady == ready && !retired
	tts.stateMu.Unlock()
	if !active {
		return nil, nil, false, nil
	}
	return connection, ready, createContext, nil
}

func (tts *sixtyDBTTS) createProviderContext(ctx context.Context, connection *websocket.Conn, contextID string, ready chan error) (bool, error) {
	active, writeErr := tts.writeMessage(ctx, connection, contextID, sixtydb_internal.TextToSpeechInput{
		CreateContext: &sixtydb_internal.CreateContext{
			ContextID: contextID,
			VoiceID:   tts.voiceID,
			Audio: sixtydb_internal.AudioConfig{
				Encoding:   "LINEAR16",
				SampleRate: 16000,
			},
			Speed:      tts.speed,
			Stability:  tts.stability,
			Similarity: tts.similarity,
		},
	})
	if writeErr != nil || !active {
		return active, writeErr
	}
	timer := time.NewTimer(sixtyDBContextCreationTimeout)
	defer timer.Stop()
	select {
	case readyErr := <-ready:
		return readyErr == nil, nil
	case <-timer.C:
		tts.stateMu.Lock()
		active := tts.connection == connection && tts.contextID == contextID
		callerErr := ctx.Err()
		sessionErr := tts.ctx.Err()
		if callerErr != nil || sessionErr != nil {
			if active {
				tts.connection = nil
				tts.retired[contextID] = struct{}{}
				tts.contextID = ""
				tts.contextReady = nil
			}
			tts.stateMu.Unlock()
			if active {
				tts.closeConnection(connection)
			}
			if callerErr != nil {
				return false, callerErr
			}
			return false, sessionErr
		}
		acknowledged := active && tts.contextReady == nil
		pending := active && tts.contextReady == ready
		if pending {
			tts.connection = nil
			tts.retired[contextID] = struct{}{}
			tts.contextID = ""
			tts.contextReady = nil
		}
		tts.stateMu.Unlock()
		if acknowledged {
			return true, nil
		}
		if pending {
			failure := fmt.Errorf("60db-tts: context creation timed out")
			tts.closeConnection(connection)
			tts.publishError(contextID, internal_type.TTSNetworkTimeout, failure)
		}
		return false, nil
	case <-ctx.Done():
		failure := ctx.Err()
		tts.stateMu.Lock()
		active := tts.connection == connection && tts.contextID == contextID
		if active {
			tts.connection = nil
			tts.retired[contextID] = struct{}{}
			tts.contextID = ""
			tts.contextReady = nil
		}
		tts.stateMu.Unlock()
		if active {
			tts.closeConnection(connection)
		}
		return false, failure
	case <-tts.ctx.Done():
		failure := tts.ctx.Err()
		tts.stateMu.Lock()
		active := tts.connection == connection && tts.contextID == contextID
		if active {
			tts.connection = nil
			tts.retired[contextID] = struct{}{}
			tts.contextID = ""
			tts.contextReady = nil
		}
		tts.stateMu.Unlock()
		if active {
			tts.closeConnection(connection)
		}
		return false, failure
	}
}

func (tts *sixtyDBTTS) handleWriteError(ctx context.Context, connection *websocket.Conn, contextID string, writeErr error) error {
	if ctx.Err() != nil || tts.ctx.Err() != nil {
		return writeErr
	}
	tts.failContext(connection, contextID, internal_type.TTSNetworkTimeout, writeErr)
	tts.stateMu.Lock()
	if tts.connection == connection {
		tts.connection = nil
	}
	tts.stateMu.Unlock()
	tts.closeConnection(connection)
	return nil
}

func (tts *sixtyDBTTS) publishSpeaking(connection *websocket.Conn, input internal_type.TextToSpeechTextPacket) error {
	tts.stateMu.Lock()
	active := tts.connection == connection && tts.contextID == input.ContextID
	tts.stateMu.Unlock()
	if !active {
		return nil
	}
	return tts.onPacket(internal_type.ObservabilityEventRecordPacket{
		ContextID: input.ContextID,
		Scope:     internal_type.ObservabilityRecordScopeAssistantMessage,
		Record: observability.RecordEvent{
			Component:  observability.ComponentTTS,
			Event:      observability.TTSSpeaking,
			Attributes: observability.Attributes{sixtyDBAttributeType: "speaking", "text": input.Text},
			OccurredAt: time.Now(),
		},
	})
}

func (tts *sixtyDBTTS) transformDone(ctx context.Context, contextID string) error {
	tts.stateMu.Lock()
	if contextID == "" || contextID != tts.contextID || tts.textClosed {
		tts.stateMu.Unlock()
		return nil
	}
	connection := tts.connection
	if connection == nil {
		tts.stateMu.Unlock()
		return nil
	}
	tts.textClosed = true
	flushInFlight := tts.flushInFlight
	tts.stateMu.Unlock()
	if flushInFlight {
		return nil
	}
	return tts.closeProviderContext(ctx, connection, contextID)
}

func (tts *sixtyDBTTS) closeProviderContext(ctx context.Context, connection *websocket.Conn, contextID string) error {
	tts.stateMu.Lock()
	if tts.connection != connection || tts.contextID != contextID || tts.closeInFlight {
		tts.stateMu.Unlock()
		return nil
	}
	tts.closeInFlight = true
	tts.stateMu.Unlock()
	_, writeErr := tts.writeMessage(ctx, connection, contextID, sixtydb_internal.TextToSpeechInput{
		CloseContext: &sixtydb_internal.Context{ContextID: contextID},
	})
	if writeErr != nil {
		return tts.handleWriteError(ctx, connection, contextID, writeErr)
	}
	return nil
}

func (tts *sixtyDBTTS) Close(context.Context) error {
	tts.ctxCancel()
	tts.writeMu.Lock()
	tts.stateMu.Lock()
	if tts.closed {
		tts.stateMu.Unlock()
		tts.writeMu.Unlock()
		tts.readers.Wait()
		tts.callbacks.Wait()
		return nil
	}
	tts.closed = true
	connection := tts.connection
	tts.connection = nil
	if tts.contextID != "" {
		tts.retired[tts.contextID] = struct{}{}
	}
	tts.contextID = ""
	tts.flushInFlight = false
	tts.closeInFlight = false
	tts.discardPendingTextLocked()
	ready := tts.contextReady
	tts.contextReady = nil
	connectedAt := tts.ttsConnectedAt
	tts.ttsConnectedAt = time.Time{}
	tts.stateMu.Unlock()
	if ready != nil {
		ready <- errSixtyDBContextRetired
	}
	if connection != nil {
		tts.closeConnection(connection)
	}
	tts.writeMu.Unlock()
	tts.readers.Wait()
	tts.callbacks.Wait()

	packets := make([]internal_type.Packet, 0, 3)
	if !connectedAt.IsZero() {
		duration := time.Since(connectedAt)
		packets = append(packets,
			internal_type.ObservabilityMetricRecordPacket{
				Scope:  internal_type.ObservabilityRecordScopeConversation,
				Record: observability.NewMetricTTSDuration(duration, observability.Attributes{"provider": tts.Name()}),
			},
			internal_type.ObservabilityUsageRecordPacket{
				Scope:  internal_type.ObservabilityRecordScopeConversation,
				Record: observability.NewTTSDurationUsageRecord(tts.Name(), duration, observability.Attributes{}),
			},
		)
	}
	packets = append(packets, internal_type.ObservabilityEventRecordPacket{
		Scope: internal_type.ObservabilityRecordScopeConversation,
		Record: observability.RecordEvent{
			Component:  observability.ComponentTTS,
			Event:      observability.TTSClosed,
			Attributes: observability.Attributes{sixtyDBAttributeType: "closed", "provider": tts.Name()},
			OccurredAt: time.Now(),
		},
	})
	return tts.onPacket(packets...)
}
