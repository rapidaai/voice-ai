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

type sixtyDBTTS struct {
	*SixtyDBOption

	stateMu    sync.Mutex
	writeMu    sync.Mutex
	emissionMu sync.Mutex
	ctx        context.Context
	ctxCancel  context.CancelFunc
	readers    sync.WaitGroup
	closed     bool
	retired    map[string]struct{}

	connection     *websocket.Conn
	contextID      string
	contextReady   chan error
	textClosed     bool
	ttsConnectedAt time.Time
	ttsStartedAt   time.Time

	dialer   *websocket.Dialer
	logger   commons.Logger
	onPacket func(...internal_type.Packet) error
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
	for {
		var output sixtydb_internal.TextToSpeechOutput
		if err := connection.ReadJSON(&output); err != nil {
			tts.closeConnection(connection)
			return internal_type.TTSNetworkTimeout, fmt.Errorf("60db-tts: authenticate: %w", err)
		}
		if output.Error != nil {
			tts.closeConnection(connection)
			return internal_type.TTSAuthentication, fmt.Errorf("60db-tts: authenticate: %s", strings.TrimSpace(output.Error.Message))
		}
		if output.ConnectionEstablished == nil {
			continue
		}
		if output.ConnectionEstablished.Service != "" && output.ConnectionEstablished.Service != "tts" {
			tts.closeConnection(connection)
			return internal_type.TTSUnknownError, fmt.Errorf("60db-tts: unexpected service %q", output.ConnectionEstablished.Service)
		}
		break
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
			tts.emissionMu.Lock()
			tts.stateMu.Lock()
			if tts.connection != connection {
				tts.stateMu.Unlock()
				tts.emissionMu.Unlock()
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
			tts.stateMu.Unlock()
			if ready != nil {
				ready <- err
			}
			if contextID != "" && tts.ctx.Err() == nil {
				failure := fmt.Errorf("60db-tts: connection lost: %w", err)
				if publishErr := tts.onPacket(internal_type.TextToSpeechErrorPacket{
					ContextID: contextID,
					Error:     failure,
					Type:      internal_type.TTSNetworkTimeout,
				}); publishErr != nil {
					tts.logger.Errorf("60db-tts: publish synthesis error: %v", publishErr)
				}
			}
			tts.emissionMu.Unlock()
			return
		}

		if output.ContextCreated != nil {
			tts.stateMu.Lock()
			if tts.connection == connection && tts.contextID == output.ContextCreated.ContextID && tts.contextReady != nil {
				tts.contextReady <- nil
				tts.contextReady = nil
			}
			tts.stateMu.Unlock()
			continue
		}

		tts.emissionMu.Lock()
		contextID := ""
		errorType := internal_type.TTSUnknownError
		var failure error
		isCompletion := false
		isInterruption := false
		switch {
		case output.AudioChunk != nil:
			contextID = output.AudioChunk.ContextID
			tts.stateMu.Lock()
			_, retired := tts.retired[contextID]
			if tts.connection != connection || contextID == "" || contextID != tts.contextID || retired {
				tts.stateMu.Unlock()
				tts.emissionMu.Unlock()
				continue
			}
			startedAt := tts.ttsStartedAt
			tts.ttsStartedAt = time.Time{}
			tts.stateMu.Unlock()

			audio, err := base64.StdEncoding.DecodeString(output.AudioChunk.AudioContent)
			if err != nil {
				errorType = internal_type.TTSInvalidInput
				failure = fmt.Errorf("60db-tts: decode audio chunk: %w", err)
				break
			}
			if len(audio) == 0 {
				tts.emissionMu.Unlock()
				continue
			}
			packets := make([]internal_type.Packet, 0, 2)
			if !startedAt.IsZero() {
				packets = append(packets, internal_type.ObservabilityMetricRecordPacket{
					ContextID: contextID,
					Scope:     internal_type.ObservabilityRecordScopeAssistantMessage,
					Record:    observability.NewMetricTTSLatencyMs(time.Since(startedAt), observability.Attributes{"provider": tts.Name()}),
				})
			}
			packets = append(packets, internal_type.TextToSpeechAudioPacket{ContextID: contextID, AudioChunk: audio})
			if err := tts.onPacket(packets...); err != nil {
				failure = fmt.Errorf("60db-tts: publish audio: %w", err)
			}
		case output.FlushCompleted != nil:
			contextID = output.FlushCompleted.ContextID
			isCompletion = true
		case output.Warning != nil && output.Warning.Code == "synthesis_interrupted":
			contextID = output.Warning.ContextID
			isInterruption = true
		case output.Error != nil:
			contextID = output.Error.ContextID
			if contextID == "" {
				tts.stateMu.Lock()
				contextID = tts.contextID
				tts.stateMu.Unlock()
			}
			message := strings.TrimSpace(output.Error.Message)
			if message == "" {
				message = "provider returned an unspecified error"
			}
			isEmptyAudio := strings.EqualFold(strings.TrimSpace(output.Error.Code), "empty_audio") ||
				strings.EqualFold(message, "Synthesis produced no audio.")
			if isEmptyAudio {
				tts.stateMu.Lock()
				isCompletion = tts.connection == connection && contextID != "" &&
					contextID == tts.contextID && tts.textClosed
				tts.stateMu.Unlock()
			}
			if isCompletion {
				tts.logger.Debugf("60db-tts: treating empty audio error as final flush completion for context %s", contextID)
				break
			}
			errorType = internal_type.TTSInvalidInput
			failure = fmt.Errorf("60db-tts: %s", message)
		case output.ContextAborted != nil:
			contextID = output.ContextAborted.ContextID
			failure = fmt.Errorf("60db-tts: context aborted")
		default:
			tts.emissionMu.Unlock()
			continue
		}

		if isCompletion {
			tts.stateMu.Lock()
			_, retired := tts.retired[contextID]
			active := tts.connection == connection && contextID != "" &&
				contextID == tts.contextID && !retired && tts.textClosed
			if active {
				tts.retired[contextID] = struct{}{}
				tts.contextID = ""
			}
			tts.stateMu.Unlock()
			if active {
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
			tts.emissionMu.Unlock()
			continue
		}

		if isInterruption {
			tts.stateMu.Lock()
			active := tts.connection == connection && contextID != "" && contextID == tts.contextID
			if active {
				tts.retired[contextID] = struct{}{}
				tts.contextID = ""
			}
			tts.stateMu.Unlock()
			if active {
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
			tts.emissionMu.Unlock()
			continue
		}

		if failure != nil {
			tts.stateMu.Lock()
			active := tts.connection == connection && contextID != "" && contextID == tts.contextID
			var ready chan error
			if active {
				tts.retired[contextID] = struct{}{}
				tts.contextID = ""
				ready = tts.contextReady
				tts.contextReady = nil
			}
			tts.stateMu.Unlock()
			if ready != nil {
				ready <- failure
			}
			if active {
				if err := tts.onPacket(internal_type.TextToSpeechErrorPacket{
					ContextID: contextID,
					Error:     failure,
					Type:      errorType,
				}); err != nil {
					tts.logger.Errorf("60db-tts: publish synthesis error: %v", err)
				}
			}
		}
		tts.emissionMu.Unlock()
	}
}

func (tts *sixtyDBTTS) Transform(ctx context.Context, packet internal_type.Packet) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := tts.ctx.Err(); err != nil {
		return err
	}

	if input, ok := packet.(internal_type.TextToSpeechInterruptPacket); ok {
		tts.emissionMu.Lock()
		defer tts.emissionMu.Unlock()
		tts.stateMu.Lock()
		if input.ContextID == "" || input.ContextID != tts.contextID {
			tts.stateMu.Unlock()
			return nil
		}
		connection := tts.connection
		tts.connection = nil
		tts.retired[input.ContextID] = struct{}{}
		tts.contextID = ""
		tts.textClosed = true
		ready := tts.contextReady
		tts.contextReady = nil
		tts.stateMu.Unlock()
		if ready != nil {
			ready <- errSixtyDBContextRetired
		}
		tts.closeConnection(connection)
		return tts.onPacket(internal_type.ObservabilityEventRecordPacket{
			ContextID: input.ContextID,
			Scope:     internal_type.ObservabilityRecordScopeAssistantMessage,
			Record: observability.RecordEvent{
				Component:  observability.ComponentTTS,
				Event:      observability.TTSInterrupted,
				Attributes: observability.Attributes{sixtyDBAttributeType: "interrupted"},
				OccurredAt: time.Now(),
			},
		})
	}

	tts.writeMu.Lock()
	defer tts.writeMu.Unlock()

	var connection *websocket.Conn
	var ready chan error
	var message sixtydb_internal.TextToSpeechInput
	contextID := packet.ContextId()
	isCreating := false
	isText := false

	switch input := packet.(type) {
	case internal_type.TurnChangePacket:
		return nil
	case internal_type.TextToSpeechTextPacket:
		if input.ContextID == "" || input.Text == "" {
			return nil
		}
		tts.emissionMu.Lock()
		tts.stateMu.Lock()
		_, retired := tts.retired[input.ContextID]
		if retired || (input.ContextID == tts.contextID && tts.textClosed) {
			tts.stateMu.Unlock()
			tts.emissionMu.Unlock()
			return nil
		}
		var replacedConnection *websocket.Conn
		var replacedReady chan error
		if tts.contextID != "" && tts.contextID != input.ContextID {
			tts.retired[tts.contextID] = struct{}{}
			replacedConnection = tts.connection
			tts.connection = nil
			tts.contextID = ""
			replacedReady = tts.contextReady
			tts.contextReady = nil
		}
		isCreating = tts.contextID == ""
		if isCreating {
			tts.contextID = input.ContextID
			tts.contextReady = make(chan error, 1)
			tts.textClosed = false
			tts.ttsStartedAt = time.Now()
		}
		ready = tts.contextReady
		tts.stateMu.Unlock()
		tts.emissionMu.Unlock()
		if replacedReady != nil {
			replacedReady <- errSixtyDBContextRetired
		}
		tts.closeConnection(replacedConnection)

		errorType, connectErr := tts.connect(ctx)
		if connectErr != nil {
			canceled := ctx.Err() != nil || tts.ctx.Err() != nil
			tts.emissionMu.Lock()
			tts.stateMu.Lock()
			active := tts.contextID == input.ContextID && tts.contextReady == ready
			connection = tts.connection
			if active {
				tts.connection = nil
				tts.retired[input.ContextID] = struct{}{}
				tts.contextID = ""
				tts.contextReady = nil
			}
			tts.stateMu.Unlock()
			if active && connection != nil {
				tts.closeConnection(connection)
			}
			if active && !canceled {
				if err := tts.onPacket(internal_type.TextToSpeechErrorPacket{
					ContextID: input.ContextID,
					Error:     connectErr,
					Type:      errorType,
				}); err != nil {
					tts.logger.Errorf("60db-tts: publish synthesis error: %v", err)
				}
			}
			tts.emissionMu.Unlock()
			if canceled {
				return connectErr
			}
			return nil
		}

		tts.stateMu.Lock()
		connection = tts.connection
		_, retired = tts.retired[input.ContextID]
		active := connection != nil && tts.contextID == input.ContextID &&
			tts.contextReady == ready && !retired
		tts.stateMu.Unlock()
		if !active {
			return nil
		}
		if isCreating {
			message = sixtydb_internal.TextToSpeechInput{
				CreateContext: &sixtydb_internal.CreateContext{
					ContextID: input.ContextID,
					VoiceID:   tts.voiceID,
					Audio: sixtydb_internal.AudioConfig{
						Encoding:   "LINEAR16",
						SampleRate: 16000,
					},
					Speed:      tts.speed,
					Stability:  tts.stability,
					Similarity: tts.similarity,
				},
			}
		} else {
			message = sixtydb_internal.TextToSpeechInput{
				SendText: &sixtydb_internal.SendText{ContextID: input.ContextID, Text: input.Text},
			}
			isText = true
		}
	case internal_type.TextToSpeechDonePacket:
		tts.emissionMu.Lock()
		tts.stateMu.Lock()
		if input.ContextID == "" || input.ContextID != tts.contextID ||
			tts.connection == nil || tts.textClosed {
			tts.stateMu.Unlock()
			tts.emissionMu.Unlock()
			return nil
		}
		connection = tts.connection
		tts.textClosed = true
		tts.stateMu.Unlock()
		tts.emissionMu.Unlock()
		message = sixtydb_internal.TextToSpeechInput{
			FlushContext: &sixtydb_internal.Context{ContextID: input.ContextID},
		}
	default:
		return fmt.Errorf("60db-tts: unsupported input type %T", packet)
	}

	for {
		writeCanceled := make(chan struct{})
		stopWriteCancellation := context.AfterFunc(ctx, func() {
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
		writeErr := connection.WriteJSON(message)
		if !stopWriteCancellation() {
			<-writeCanceled
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := tts.ctx.Err(); err != nil {
			return err
		}

		tts.stateMu.Lock()
		active := tts.connection == connection && tts.contextID == contextID
		tts.stateMu.Unlock()
		if !active {
			return nil
		}
		if writeErr != nil {
			failure := fmt.Errorf("60db-tts: send message: %w", writeErr)
			tts.emissionMu.Lock()
			tts.stateMu.Lock()
			active = tts.connection == connection && tts.contextID == contextID
			var failedReady chan error
			if active {
				tts.connection = nil
				tts.retired[contextID] = struct{}{}
				tts.contextID = ""
				failedReady = tts.contextReady
				tts.contextReady = nil
			}
			tts.stateMu.Unlock()
			if failedReady != nil {
				failedReady <- failure
			}
			tts.closeConnection(connection)
			if active {
				if err := tts.onPacket(internal_type.TextToSpeechErrorPacket{
					ContextID: contextID,
					Error:     failure,
					Type:      internal_type.TTSNetworkTimeout,
				}); err != nil {
					tts.logger.Errorf("60db-tts: publish synthesis error: %v", err)
				}
			}
			tts.emissionMu.Unlock()
			return nil
		}

		if isCreating {
			timer := time.NewTimer(sixtyDBContextCreationTimeout)
			select {
			case readyErr := <-ready:
				timer.Stop()
				if readyErr != nil {
					return nil
				}
			case <-timer.C:
				tts.emissionMu.Lock()
				tts.stateMu.Lock()
				active = tts.connection == connection && tts.contextID == contextID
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
					tts.emissionMu.Unlock()
					if callerErr != nil {
						return callerErr
					}
					return sessionErr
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
					tts.emissionMu.Unlock()
					break
				}
				if pending {
					failure := fmt.Errorf("60db-tts: context creation timed out")
					tts.closeConnection(connection)
					if err := tts.onPacket(internal_type.TextToSpeechErrorPacket{
						ContextID: contextID,
						Error:     failure,
						Type:      internal_type.TTSNetworkTimeout,
					}); err != nil {
						tts.logger.Errorf("60db-tts: publish synthesis error: %v", err)
					}
				}
				tts.emissionMu.Unlock()
				return nil
			case <-ctx.Done():
				timer.Stop()
				failure := ctx.Err()
				tts.emissionMu.Lock()
				tts.stateMu.Lock()
				active = tts.connection == connection && tts.contextID == contextID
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
				tts.emissionMu.Unlock()
				return failure
			case <-tts.ctx.Done():
				timer.Stop()
				failure := tts.ctx.Err()
				tts.emissionMu.Lock()
				tts.stateMu.Lock()
				active = tts.connection == connection && tts.contextID == contextID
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
				tts.emissionMu.Unlock()
				return failure
			}

			tts.stateMu.Lock()
			active = tts.connection == connection && tts.contextID == contextID && !tts.textClosed
			tts.stateMu.Unlock()
			if !active {
				return nil
			}
			input := packet.(internal_type.TextToSpeechTextPacket)
			message = sixtydb_internal.TextToSpeechInput{
				SendText: &sixtydb_internal.SendText{ContextID: contextID, Text: input.Text},
			}
			isCreating = false
			isText = true
			continue
		}

		if isText {
			input := packet.(internal_type.TextToSpeechTextPacket)
			tts.emissionMu.Lock()
			tts.stateMu.Lock()
			active = tts.connection == connection && tts.contextID == contextID
			tts.stateMu.Unlock()
			if active {
				if err := tts.onPacket(internal_type.ObservabilityEventRecordPacket{
					ContextID: contextID,
					Scope:     internal_type.ObservabilityRecordScopeAssistantMessage,
					Record: observability.RecordEvent{
						Component:  observability.ComponentTTS,
						Event:      observability.TTSSpeaking,
						Attributes: observability.Attributes{sixtyDBAttributeType: "speaking", "text": input.Text},
						OccurredAt: time.Now(),
					},
				}); err != nil {
					tts.emissionMu.Unlock()
					return err
				}
			}
			tts.emissionMu.Unlock()
		}
		return nil
	}
}

func (tts *sixtyDBTTS) Close(context.Context) error {
	tts.ctxCancel()
	tts.writeMu.Lock()
	tts.emissionMu.Lock()
	tts.stateMu.Lock()
	if tts.closed {
		tts.stateMu.Unlock()
		tts.emissionMu.Unlock()
		tts.writeMu.Unlock()
		tts.readers.Wait()
		return nil
	}
	tts.closed = true
	connection := tts.connection
	tts.connection = nil
	if tts.contextID != "" {
		tts.retired[tts.contextID] = struct{}{}
	}
	tts.contextID = ""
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
	tts.emissionMu.Unlock()
	tts.writeMu.Unlock()
	tts.readers.Wait()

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
