// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package internal_transformer_sixtydb

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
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

type sixtyDBKaakTTS struct {
	*SixtyDBOption

	stateMu   sync.Mutex
	writeMu   sync.Mutex
	ctx       context.Context
	ctxCancel context.CancelFunc
	closed    bool
	retired   map[string]struct{}

	connection        *websocket.Conn
	providerContextID string
	turnContextID     string
	contextCreated    chan error
	flushCompleted    chan struct{}
	flushTurnID       string
	ttsConnectedAt    time.Time
	ttsStartedAt      time.Time

	dialer   *websocket.Dialer
	logger   commons.Logger
	onPacket func(...internal_type.Packet) error
}

// newSixtyDBKaakTTS creates a WebSocket 60dB transformer.
func newSixtyDBKaakTTS(
	ctx context.Context,
	logger commons.Logger,
	providerOptions *SixtyDBOption,
	onPacket func(...internal_type.Packet) error,
) (internal_type.TextToSpeechTransformer, error) {
	if onPacket == nil {
		return nil, fmt.Errorf("60db-tts: packet callback is required")
	}

	providerCtx, contextCancel := context.WithCancel(ctx)
	dialer := *websocket.DefaultDialer
	return &sixtyDBKaakTTS{
		SixtyDBOption: providerOptions,
		ctx:           providerCtx,
		ctxCancel:     contextCancel,
		retired:       make(map[string]struct{}),
		dialer:        &dialer,
		logger:        logger,
		onPacket:      onPacket,
	}, nil
}

func (*sixtyDBKaakTTS) Name() string {
	return "60db-tts"
}

func (tts *sixtyDBKaakTTS) Initialize() error {
	tts.writeMu.Lock()
	defer tts.writeMu.Unlock()
	return tts.connect(tts.ctx)
}

// connect requires writeMu so initialization and synthesis share one connection owner.
func (tts *sixtyDBKaakTTS) connect(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := tts.ctx.Err(); err != nil {
		return err
	}
	tts.stateMu.Lock()
	if tts.connection != nil {
		tts.stateMu.Unlock()
		return nil
	}
	tts.stateMu.Unlock()

	start := time.Now()
	connection, response, err := tts.dialer.DialContext(ctx, tts.endpoint, http.Header{"X-API-Key": []string{tts.key}})
	if response != nil && response.Body != nil {
		_ = response.Body.Close()
	}
	if err != nil {
		if response != nil {
			return fmt.Errorf("60db-tts: connect: HTTP %s: %w", response.Status, err)
		}
		return fmt.Errorf("60db-tts: connect: %w", err)
	}
	if err := tts.ctx.Err(); err != nil {
		_ = connection.Close()
		return err
	}

	tts.stateMu.Lock()
	if tts.closed {
		tts.stateMu.Unlock()
		_ = connection.Close()
		return context.Canceled
	}
	tts.connection = connection
	if tts.ttsConnectedAt.IsZero() {
		tts.ttsConnectedAt = time.Now()
	}
	tts.stateMu.Unlock()
	utils.Go(tts.ctx, func() { tts.readLoop(connection) })

	tts.onPacket(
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
	return nil
}

func (tts *sixtyDBKaakTTS) readLoop(connection *websocket.Conn) {
	for {
		if tts.ctx.Err() != nil {
			return
		}
		_, message, readErr := connection.ReadMessage()
		if readErr != nil {
			if tts.ctx.Err() != nil {
				return
			}
			tts.stateMu.Lock()
			if tts.connection != connection {
				tts.stateMu.Unlock()
				return
			}
			contextCreated := tts.contextCreated
			flushCompleted := tts.flushCompleted
			contextID := tts.flushTurnID
			_, retired := tts.retired[contextID]
			tts.connection = nil
			tts.providerContextID = ""
			tts.contextCreated = nil
			tts.flushCompleted = nil
			tts.flushTurnID = ""
			tts.stateMu.Unlock()
			_ = connection.Close()
			if contextCreated != nil {
				contextCreated <- readErr
			}
			if flushCompleted != nil {
				close(flushCompleted)
			}
			if contextID != "" && !retired {
				tts.onPacket(internal_type.TextToSpeechErrorPacket{
					ContextID: contextID,
					Error:     fmt.Errorf("60db-tts: connection lost: %w", readErr),
					Type:      internal_type.TTSNetworkTimeout,
				})
			}
			return
		}

		var output sixtydb_internal.TextToSpeechOutput
		if err := json.Unmarshal(message, &output); err != nil {
			tts.logger.Warnf("60db-tts: ignoring invalid provider response: %v", err)
			continue
		}

		switch {
		case output.ContextCreated != nil:
			tts.stateMu.Lock()
			var contextCreated chan error
			if output.ContextCreated.ContextID == tts.providerContextID && tts.contextCreated != nil {
				contextCreated = tts.contextCreated
				tts.contextCreated = nil
			}
			tts.stateMu.Unlock()
			if contextCreated != nil {
				select {
				case contextCreated <- nil:
				default:
				}
			}
		case output.AudioChunk != nil:
			tts.stateMu.Lock()
			contextID := tts.flushTurnID
			_, retired := tts.retired[contextID]
			startedAt := tts.ttsStartedAt
			if contextID != "" && !retired {
				tts.ttsStartedAt = time.Time{}
			}
			tts.stateMu.Unlock()
			if contextID == "" || retired {
				continue
			}
			audio, err := base64.StdEncoding.DecodeString(output.AudioChunk.AudioContent)
			if err != nil {
				tts.onPacket(internal_type.TextToSpeechErrorPacket{
					ContextID: contextID,
					Error:     fmt.Errorf("60db-tts: decode audio chunk: %w", err),
					Type:      internal_type.TTSInvalidInput,
				})
				continue
			}
			if len(audio) == 0 {
				continue
			}
			if !startedAt.IsZero() {
				tts.onPacket(internal_type.ObservabilityMetricRecordPacket{
					ContextID: contextID,
					Scope:     internal_type.ObservabilityRecordScopeAssistantMessage,
					Record:    observability.NewMetricTTSLatencyMs(time.Since(startedAt), observability.Attributes{"provider": tts.Name()}),
				})
			}
			tts.onPacket(internal_type.TextToSpeechAudioPacket{ContextID: contextID, AudioChunk: audio})
		case output.FlushCompleted != nil:
			tts.stateMu.Lock()
			ready := tts.flushCompleted
			tts.flushCompleted = nil
			tts.flushTurnID = ""
			tts.stateMu.Unlock()
			if ready != nil {
				close(ready)
			}
		case output.ContextAborted != nil:
			tts.stateMu.Lock()
			contextID := tts.flushTurnID
			_, retired := tts.retired[contextID]
			ready := tts.flushCompleted
			tts.flushCompleted = nil
			tts.flushTurnID = ""
			tts.stateMu.Unlock()
			if ready != nil {
				close(ready)
			}
			if retired {
				tts.logger.Debugf("60db-tts: context aborted for retired context: context_id=%s", contextID)
			}
		case output.Warning != nil:
			tts.stateMu.Lock()
			contextID := tts.flushTurnID
			_, retired := tts.retired[contextID]
			ready := tts.flushCompleted
			if contextID != "" && !retired {
				tts.flushCompleted = nil
				tts.flushTurnID = ""
			}
			tts.stateMu.Unlock()
			if contextID == "" || retired {
				tts.logger.Debugf("60db-tts: provider warning: code=%v message=%s", output.Warning.Code, output.Warning.Message)
				continue
			}
			if ready != nil {
				close(ready)
			}
			tts.onPacket(internal_type.TextToSpeechErrorPacket{
				ContextID: contextID,
				Error:     fmt.Errorf("60db-tts: %s", output.Warning.Message),
				Type:      internal_type.TTSInvalidInput,
			})
		case output.Error != nil:
			tts.stateMu.Lock()
			contextID := tts.flushTurnID
			contextCreated := tts.contextCreated
			if contextID == "" {
				contextID = tts.turnContextID
			}
			_, retired := tts.retired[contextID]
			if retired {
				tts.stateMu.Unlock()
				tts.logger.Debugf("60db-tts: provider error for retired context: context_id=%s code=%v message=%s", contextID, output.Error.Code, output.Error.Message)
				continue
			}
			flushCompleted := tts.flushCompleted
			if contextCreated != nil {
				tts.providerContextID = ""
				tts.contextCreated = nil
			}
			tts.flushCompleted = nil
			tts.flushTurnID = ""
			tts.stateMu.Unlock()
			if output.Error.Message == "Synthesis produced no audio." {
				if flushCompleted != nil {
					close(flushCompleted)
				}
				tts.logger.Debugf("60db-tts: provider completed without audio: code=%v", output.Error.Code)
				continue
			}
			failure := fmt.Errorf("60db-tts: %s", output.Error.Message)
			if contextCreated != nil {
				contextCreated <- failure
			}
			if flushCompleted != nil {
				close(flushCompleted)
			}
			tts.onPacket(internal_type.TextToSpeechErrorPacket{ContextID: contextID, Error: failure, Type: internal_type.TTSInvalidInput})
		case output.Ping != nil:
			tts.writeMu.Lock()
			tts.stateMu.Lock()
			current := tts.connection == connection
			tts.stateMu.Unlock()
			if current {
				if err := connection.WriteJSON(sixtydb_internal.TextToSpeechInput{Pong: output.Ping}); err != nil {
					tts.logger.Warnf("60db-tts: send pong: %v", err)
				}
			}
			tts.writeMu.Unlock()
		}
	}
}

func (tts *sixtyDBKaakTTS) Transform(ctx context.Context, packet internal_type.Packet) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := tts.ctx.Err(); err != nil {
		return err
	}

	switch input := packet.(type) {
	case internal_type.TurnChangePacket:
		if input.ContextID == "" {
			return nil
		}
		tts.stateMu.Lock()
		if tts.turnContextID != "" && tts.turnContextID != input.ContextID {
			tts.retired[tts.turnContextID] = struct{}{}
		}
		if input.PreviousContextID != "" {
			tts.retired[input.PreviousContextID] = struct{}{}
		}
		tts.turnContextID = input.ContextID
		if tts.connection != nil {
			tts.stateMu.Unlock()
			return nil
		}
		tts.stateMu.Unlock()
		tts.writeMu.Lock()
		err := tts.connect(ctx)
		tts.writeMu.Unlock()
		if err == nil || ctx.Err() != nil || tts.ctx.Err() != nil {
			return err
		}
		return tts.onPacket(internal_type.TextToSpeechErrorPacket{ContextID: input.ContextID, Error: err, Type: internal_type.TTSNetworkTimeout})

	case internal_type.TextToSpeechTextPacket:
		if input.ContextID == "" || input.Text == "" {
			return nil
		}
		for {
			tts.writeMu.Lock()
			tts.stateMu.Lock()
			if _, retired := tts.retired[input.ContextID]; retired || (tts.turnContextID != "" && tts.turnContextID != input.ContextID) {
				tts.stateMu.Unlock()
				tts.writeMu.Unlock()
				return nil
			}
			if tts.flushCompleted != nil {
				flushCompleted := tts.flushCompleted
				tts.stateMu.Unlock()
				tts.writeMu.Unlock()
				select {
				case <-flushCompleted:
					continue
				case <-ctx.Done():
					return ctx.Err()
				case <-tts.ctx.Done():
					return tts.ctx.Err()
				}
			}
			if tts.turnContextID == "" {
				tts.turnContextID = input.ContextID
			}
			connection := tts.connection
			tts.stateMu.Unlock()
			if connection == nil {
				if err := tts.connect(ctx); err != nil {
					tts.writeMu.Unlock()
					if ctx.Err() != nil || tts.ctx.Err() != nil {
						return err
					}
					return tts.onPacket(internal_type.TextToSpeechErrorPacket{ContextID: input.ContextID, Error: err, Type: internal_type.TTSNetworkTimeout})
				}
				tts.stateMu.Lock()
				connection = tts.connection
				tts.stateMu.Unlock()
			}

			tts.stateMu.Lock()
			providerContextID := tts.providerContextID
			contextCreated := tts.contextCreated
			tts.stateMu.Unlock()
			if providerContextID == "" {
				contextCreated = make(chan error, 1)
				tts.stateMu.Lock()
				tts.providerContextID = input.ContextID
				tts.contextCreated = contextCreated
				tts.stateMu.Unlock()
				if err := connection.WriteJSON(sixtydb_internal.TextToSpeechInput{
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
				}); err != nil {
					tts.stateMu.Lock()
					if tts.contextCreated == contextCreated {
						tts.providerContextID = ""
						tts.contextCreated = nil
					}
					tts.stateMu.Unlock()
					tts.writeMu.Unlock()
					return tts.onPacket(internal_type.TextToSpeechErrorPacket{ContextID: input.ContextID, Error: fmt.Errorf("60db-tts: create context: %w", err), Type: internal_type.TTSNetworkTimeout})
				}
			}
			if contextCreated != nil {
				tts.writeMu.Unlock()
				select {
				case err := <-contextCreated:
					if err != nil {
						return nil
					}
					continue
				case <-ctx.Done():
					return ctx.Err()
				case <-tts.ctx.Done():
					return tts.ctx.Err()
				}
			}

			flushCompleted := make(chan struct{})
			tts.stateMu.Lock()
			tts.flushCompleted = flushCompleted
			tts.flushTurnID = input.ContextID
			tts.ttsStartedAt = time.Now()
			tts.stateMu.Unlock()
			err := connection.WriteJSON(sixtydb_internal.TextToSpeechInput{SendText: &sixtydb_internal.SendText{Text: input.Text}})
			if err == nil {
				err = connection.WriteJSON(sixtydb_internal.TextToSpeechInput{FlushContext: &sixtydb_internal.Context{}})
			}
			tts.writeMu.Unlock()
			if err != nil {
				tts.stateMu.Lock()
				if tts.flushCompleted == flushCompleted {
					tts.flushCompleted = nil
					tts.flushTurnID = ""
				}
				tts.stateMu.Unlock()
				return tts.onPacket(internal_type.TextToSpeechErrorPacket{ContextID: input.ContextID, Error: fmt.Errorf("60db-tts: synthesize text: %w", err), Type: internal_type.TTSNetworkTimeout})
			}
			tts.onPacket(internal_type.ObservabilityEventRecordPacket{
				ContextID: input.ContextID,
				Scope:     internal_type.ObservabilityRecordScopeAssistantMessage,
				Record: observability.RecordEvent{
					Component: observability.ComponentTTS, Event: observability.TTSSpeaking,
					Attributes: observability.Attributes{sixtyDBAttributeType: "speaking", "text": input.Text}, OccurredAt: time.Now(),
				},
			})
			select {
			case <-flushCompleted:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			case <-tts.ctx.Done():
				return tts.ctx.Err()
			}
		}

	case internal_type.TextToSpeechDonePacket:
		if input.ContextID == "" {
			return nil
		}
		tts.stateMu.Lock()
		if _, retired := tts.retired[input.ContextID]; retired || (tts.turnContextID != "" && tts.turnContextID != input.ContextID) {
			tts.stateMu.Unlock()
			return nil
		}
		tts.retired[input.ContextID] = struct{}{}
		if tts.turnContextID == input.ContextID {
			tts.turnContextID = ""
		}
		tts.stateMu.Unlock()
		return tts.onPacket(
			internal_type.TextToSpeechEndPacket{ContextID: input.ContextID},
			internal_type.ObservabilityEventRecordPacket{
				ContextID: input.ContextID, Scope: internal_type.ObservabilityRecordScopeAssistantMessage,
				Record: observability.RecordEvent{
					Component: observability.ComponentTTS, Event: observability.TTSCompleted,
					Attributes: observability.Attributes{sixtyDBAttributeType: "completed"}, OccurredAt: time.Now(),
				},
			},
		)

	case internal_type.TextToSpeechInterruptPacket:
		if input.ContextID == "" {
			return nil
		}
		tts.writeMu.Lock()
		tts.stateMu.Lock()
		if input.ContextID != tts.turnContextID && input.ContextID != tts.flushTurnID {
			tts.stateMu.Unlock()
			tts.writeMu.Unlock()
			return nil
		}
		tts.retired[input.ContextID] = struct{}{}
		if tts.turnContextID == input.ContextID {
			tts.turnContextID = ""
		}
		connection := tts.connection
		providerContextID := tts.providerContextID
		ready := tts.flushCompleted
		if ready == nil && connection != nil && providerContextID != "" {
			ready = make(chan struct{})
			tts.flushCompleted = ready
			tts.flushTurnID = input.ContextID
		}
		tts.stateMu.Unlock()
		if connection != nil && providerContextID != "" {
			if err := connection.WriteJSON(sixtydb_internal.TextToSpeechInput{AbortContext: &sixtydb_internal.Context{}}); err != nil {
				tts.stateMu.Lock()
				if tts.flushCompleted == ready {
					tts.flushCompleted = nil
					tts.flushTurnID = ""
				}
				tts.stateMu.Unlock()
				tts.writeMu.Unlock()
				return tts.onPacket(internal_type.TextToSpeechErrorPacket{ContextID: input.ContextID, Error: fmt.Errorf("60db-tts: abort context: %w", err), Type: internal_type.TTSNetworkTimeout})
			}
		}
		tts.writeMu.Unlock()
		if ready != nil {
			select {
			case <-ready:
			case <-ctx.Done():
				return ctx.Err()
			case <-tts.ctx.Done():
				return tts.ctx.Err()
			}
		}
		return tts.onPacket(internal_type.ObservabilityEventRecordPacket{
			ContextID: input.ContextID, Scope: internal_type.ObservabilityRecordScopeAssistantMessage,
			Record: observability.RecordEvent{
				Component: observability.ComponentTTS, Event: observability.TTSInterrupted,
				Attributes: observability.Attributes{sixtyDBAttributeType: "interrupted"}, OccurredAt: time.Now(),
			},
		})

	default:
		return fmt.Errorf("60db-tts: unsupported input type %T", packet)
	}
}

func (tts *sixtyDBKaakTTS) Close(context.Context) error {
	tts.writeMu.Lock()
	tts.stateMu.Lock()
	if tts.closed {
		tts.stateMu.Unlock()
		tts.writeMu.Unlock()
		return nil
	}
	tts.closed = true
	connection := tts.connection
	providerContextID := tts.providerContextID
	contextCreated := tts.contextCreated
	flushCompleted := tts.flushCompleted
	connectedAt := tts.ttsConnectedAt
	tts.connection = nil
	tts.providerContextID = ""
	tts.turnContextID = ""
	tts.contextCreated = nil
	tts.flushCompleted = nil
	tts.flushTurnID = ""
	tts.ttsConnectedAt = time.Time{}
	tts.stateMu.Unlock()
	if connection != nil {
		if providerContextID != "" {
			if err := connection.WriteJSON(sixtydb_internal.TextToSpeechInput{CloseContext: &sixtydb_internal.Context{}}); err != nil {
				tts.logger.Debugf("60db-tts: close context: %v", err)
			}
		}
		_ = connection.Close()
	}
	tts.writeMu.Unlock()
	tts.ctxCancel()
	if contextCreated != nil {
		contextCreated <- context.Canceled
	}
	if flushCompleted != nil {
		close(flushCompleted)
	}

	if !connectedAt.IsZero() {
		duration := time.Since(connectedAt)
		tts.onPacket(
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
	tts.onPacket(internal_type.ObservabilityEventRecordPacket{
		Scope: internal_type.ObservabilityRecordScopeConversation,
		Record: observability.RecordEvent{
			Component: observability.ComponentTTS, Event: observability.TTSClosed,
			Attributes: observability.Attributes{sixtyDBAttributeType: "closed", "provider": tts.Name()}, OccurredAt: time.Now(),
		},
	})
	return nil
}
