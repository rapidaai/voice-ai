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
	"net/url"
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

type sixtyDBCloudTTS struct {
	*SixtyDBOption

	stateMu   sync.Mutex
	writeMu   sync.Mutex
	ctx       context.Context
	ctxCancel context.CancelFunc
	closed    bool
	retired   map[string]struct{}

	connection     *websocket.Conn
	contextID      string
	contextCreated chan error
	flushCompleted chan struct{}
	contextClosed  chan struct{}
	ttsConnectedAt time.Time
	ttsStartedAt   time.Time

	dialer   *websocket.Dialer
	logger   commons.Logger
	onPacket func(...internal_type.Packet) error
}

func newSixtyDBCloudTTS(
	ctx context.Context,
	logger commons.Logger,
	providerOptions *SixtyDBOption,
	onPacket func(...internal_type.Packet) error,
) (internal_type.TextToSpeechTransformer, error) {
	providerCtx, contextCancel := context.WithCancel(ctx)
	dialer := *websocket.DefaultDialer
	return &sixtyDBCloudTTS{
		SixtyDBOption: providerOptions,
		ctx:           providerCtx,
		ctxCancel:     contextCancel,
		retired:       make(map[string]struct{}),
		dialer:        &dialer,
		logger:        logger,
		onPacket:      onPacket,
	}, nil
}

func (*sixtyDBCloudTTS) Name() string {
	return "60db-tts"
}

func (tts *sixtyDBCloudTTS) Initialize() error {
	tts.writeMu.Lock()
	defer tts.writeMu.Unlock()
	return tts.connect(tts.ctx)
}

// connect requires writeMu so initialization and synthesis share one connection owner.
func (tts *sixtyDBCloudTTS) connect(ctx context.Context) error {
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

	endpoint, err := url.Parse(tts.endpoint)
	if err != nil {
		return fmt.Errorf("60db-tts: parse WebSocket endpoint: %w", err)
	}
	query := endpoint.Query()
	query.Set("apiKey", tts.key)
	endpoint.RawQuery = query.Encode()

	start := time.Now()
	connection, response, err := tts.dialer.DialContext(ctx, endpoint.String(), nil)
	if response != nil && response.Body != nil {
		_ = response.Body.Close()
	}
	if err != nil {
		if response != nil {
			return fmt.Errorf("60db-tts: connect: HTTP %s: %w", response.Status, err)
		}
		return fmt.Errorf("60db-tts: connect: %w", err)
	}

	for {
		var output sixtydb_internal.TextToSpeechOutput
		if err := connection.ReadJSON(&output); err != nil {
			_ = connection.Close()
			return fmt.Errorf("60db-tts: authenticate: %w", err)
		}
		if output.Error != nil {
			_ = connection.Close()
			return fmt.Errorf("60db-tts: authenticate: %s", output.Error.Message)
		}
		if output.ConnectionEstablished == nil {
			continue
		}
		if output.ConnectionEstablished.Service != "" && output.ConnectionEstablished.Service != "tts" {
			_ = connection.Close()
			return fmt.Errorf("60db-tts: unexpected service %q", output.ConnectionEstablished.Service)
		}
		break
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

func (tts *sixtyDBCloudTTS) readLoop(connection *websocket.Conn) {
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
			contextID := tts.contextID
			contextCreated := tts.contextCreated
			flushCompleted := tts.flushCompleted
			contextClosed := tts.contextClosed
			tts.connection = nil
			tts.contextID = ""
			tts.contextCreated = nil
			tts.flushCompleted = nil
			tts.contextClosed = nil
			tts.stateMu.Unlock()
			_ = connection.Close()
			if contextCreated != nil {
				contextCreated <- readErr
			}
			if flushCompleted != nil {
				close(flushCompleted)
			}
			if contextClosed != nil {
				close(contextClosed)
			}
			if contextID != "" {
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
			var ready chan error
			if output.ContextCreated.ContextID == tts.contextID {
				ready = tts.contextCreated
				tts.contextCreated = nil
			}
			tts.stateMu.Unlock()
			if ready != nil {
				ready <- nil
			}

		case output.AudioChunk != nil:
			contextID := output.AudioChunk.ContextID
			tts.stateMu.Lock()
			startedAt := tts.ttsStartedAt
			current := contextID == tts.contextID
			if current {
				tts.ttsStartedAt = time.Time{}
			}
			tts.stateMu.Unlock()
			if contextID == "" || !current {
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
			var ready chan struct{}
			if output.FlushCompleted.ContextID == tts.contextID {
				ready = tts.flushCompleted
				tts.flushCompleted = nil
			}
			tts.stateMu.Unlock()
			if ready != nil {
				close(ready)
			}

		case output.ContextClosed != nil:
			contextID := output.ContextClosed.ContextID
			tts.stateMu.Lock()
			var ready chan struct{}
			current := contextID == tts.contextID
			if current {
				ready = tts.contextClosed
				tts.contextClosed = nil
				tts.contextID = ""
				tts.retired[contextID] = struct{}{}
			}
			tts.stateMu.Unlock()
			if current {
				tts.onPacket(
					internal_type.TextToSpeechEndPacket{ContextID: contextID},
					internal_type.ObservabilityEventRecordPacket{
						ContextID: contextID,
						Scope:     internal_type.ObservabilityRecordScopeAssistantMessage,
						Record: observability.RecordEvent{
							Component: observability.ComponentTTS, Event: observability.TTSCompleted,
							Attributes: observability.Attributes{sixtyDBAttributeType: "completed"}, OccurredAt: time.Now(),
						},
					},
				)
			}
			if ready != nil {
				close(ready)
			}

		case output.Warning != nil:
			tts.stateMu.Lock()
			contextID := output.Warning.ContextID
			if contextID == "" {
				contextID = tts.contextID
			}
			var ready chan struct{}
			if contextID == tts.contextID {
				ready = tts.flushCompleted
				tts.flushCompleted = nil
			}
			tts.stateMu.Unlock()
			if contextID == "" || ready == nil {
				tts.logger.Debugf("60db-tts: provider warning for inactive context: context_id=%s code=%v message=%s", contextID, output.Warning.Code, output.Warning.Message)
				continue
			}
			failure := fmt.Errorf("60db-tts: %s", output.Warning.Message)
			close(ready)
			tts.onPacket(internal_type.TextToSpeechErrorPacket{ContextID: contextID, Error: failure, Type: internal_type.TTSInvalidInput})

		case output.Error != nil:
			tts.stateMu.Lock()
			contextID := output.Error.ContextID
			if contextID == "" {
				contextID = tts.contextID
			}
			if contextID == "" || contextID != tts.contextID {
				tts.stateMu.Unlock()
				tts.logger.Debugf("60db-tts: provider error for inactive context: context_id=%s code=%v message=%s", contextID, output.Error.Code, output.Error.Message)
				continue
			}
			if output.Error.Message == "Synthesis produced no audio." {
				ready := tts.flushCompleted
				tts.flushCompleted = nil
				tts.stateMu.Unlock()
				if ready != nil {
					close(ready)
				}
				tts.logger.Debugf("60db-tts: provider completed without audio: code=%v", output.Error.Code)
				continue
			}
			contextCreated := tts.contextCreated
			flushCompleted := tts.flushCompleted
			contextClosed := tts.contextClosed
			tts.contextCreated = nil
			tts.flushCompleted = nil
			tts.contextClosed = nil
			tts.stateMu.Unlock()
			failure := fmt.Errorf("60db-tts: %s", output.Error.Message)
			if contextCreated != nil {
				contextCreated <- failure
			}
			if flushCompleted != nil {
				close(flushCompleted)
			}
			if contextClosed != nil {
				close(contextClosed)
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

func (tts *sixtyDBCloudTTS) Transform(ctx context.Context, packet internal_type.Packet) error {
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
		tts.writeMu.Lock()
		tts.stateMu.Lock()
		if input.ContextID == tts.contextID {
			tts.stateMu.Unlock()
			tts.writeMu.Unlock()
			return nil
		}
		hadContext := tts.contextID != ""
		if hadContext {
			tts.retired[tts.contextID] = struct{}{}
		}
		if input.PreviousContextID != "" {
			tts.retired[input.PreviousContextID] = struct{}{}
		}
		connection := tts.connection
		contextCreated := tts.contextCreated
		flushCompleted := tts.flushCompleted
		contextClosed := tts.contextClosed
		if hadContext {
			tts.connection = nil
			tts.contextID = ""
			tts.contextCreated = nil
			tts.flushCompleted = nil
			tts.contextClosed = nil
		}
		tts.stateMu.Unlock()
		if hadContext && connection != nil {
			_ = connection.Close()
			if contextCreated != nil {
				contextCreated <- context.Canceled
			}
			if flushCompleted != nil {
				close(flushCompleted)
			}
			if contextClosed != nil {
				close(contextClosed)
			}
		}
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
			if _, retired := tts.retired[input.ContextID]; retired || (tts.contextID != "" && tts.contextID != input.ContextID) {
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
			connection := tts.connection
			contextID := tts.contextID
			contextCreated := tts.contextCreated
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
			if contextID == "" {
				ready := make(chan error, 1)
				tts.stateMu.Lock()
				tts.contextID = input.ContextID
				tts.contextCreated = ready
				tts.stateMu.Unlock()
				err := connection.WriteJSON(sixtydb_internal.TextToSpeechInput{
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
				})
				tts.writeMu.Unlock()
				if err != nil {
					tts.stateMu.Lock()
					if tts.contextCreated == ready {
						tts.contextID = ""
						tts.contextCreated = nil
					}
					tts.stateMu.Unlock()
					return tts.onPacket(internal_type.TextToSpeechErrorPacket{ContextID: input.ContextID, Error: fmt.Errorf("60db-tts: create context: %w", err), Type: internal_type.TTSNetworkTimeout})
				}
				select {
				case readyErr := <-ready:
					if readyErr != nil {
						return nil
					}
					continue
				case <-ctx.Done():
					return ctx.Err()
				case <-tts.ctx.Done():
					return tts.ctx.Err()
				}
			}
			if contextCreated != nil {
				tts.writeMu.Unlock()
				select {
				case readyErr := <-contextCreated:
					if readyErr != nil {
						return nil
					}
					continue
				case <-ctx.Done():
					return ctx.Err()
				case <-tts.ctx.Done():
					return tts.ctx.Err()
				}
			}

			ready := make(chan struct{})
			tts.stateMu.Lock()
			tts.flushCompleted = ready
			tts.ttsStartedAt = time.Now()
			tts.stateMu.Unlock()
			err := connection.WriteJSON(sixtydb_internal.TextToSpeechInput{
				SendText: &sixtydb_internal.SendText{ContextID: input.ContextID, Text: input.Text},
			})
			if err == nil {
				err = connection.WriteJSON(sixtydb_internal.TextToSpeechInput{
					FlushContext: &sixtydb_internal.Context{ContextID: input.ContextID},
				})
			}
			tts.writeMu.Unlock()
			if err != nil {
				tts.stateMu.Lock()
				if tts.flushCompleted == ready {
					tts.flushCompleted = nil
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
			case <-ready:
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
		tts.writeMu.Lock()
		tts.stateMu.Lock()
		if input.ContextID != tts.contextID || tts.connection == nil {
			tts.stateMu.Unlock()
			tts.writeMu.Unlock()
			return nil
		}
		connection := tts.connection
		ready := make(chan struct{})
		tts.contextClosed = ready
		tts.stateMu.Unlock()
		err := connection.WriteJSON(sixtydb_internal.TextToSpeechInput{
			CloseContext: &sixtydb_internal.Context{ContextID: input.ContextID},
		})
		tts.writeMu.Unlock()
		if err != nil {
			tts.stateMu.Lock()
			if tts.contextClosed == ready {
				tts.contextClosed = nil
			}
			tts.stateMu.Unlock()
			return tts.onPacket(internal_type.TextToSpeechErrorPacket{ContextID: input.ContextID, Error: fmt.Errorf("60db-tts: close completed text: %w", err), Type: internal_type.TTSNetworkTimeout})
		}
		select {
		case <-ready:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		case <-tts.ctx.Done():
			return tts.ctx.Err()
		}

	case internal_type.TextToSpeechInterruptPacket:
		if input.ContextID == "" {
			return nil
		}
		tts.writeMu.Lock()
		tts.stateMu.Lock()
		if input.ContextID != tts.contextID {
			tts.stateMu.Unlock()
			tts.writeMu.Unlock()
			return nil
		}
		tts.retired[input.ContextID] = struct{}{}
		connection := tts.connection
		contextCreated := tts.contextCreated
		flushCompleted := tts.flushCompleted
		contextClosed := tts.contextClosed
		tts.connection = nil
		tts.contextID = ""
		tts.contextCreated = nil
		tts.flushCompleted = nil
		tts.contextClosed = nil
		tts.stateMu.Unlock()
		if connection != nil {
			_ = connection.Close()
		}
		tts.writeMu.Unlock()
		if contextCreated != nil {
			contextCreated <- context.Canceled
		}
		if flushCompleted != nil {
			close(flushCompleted)
		}
		if contextClosed != nil {
			close(contextClosed)
		}
		return tts.onPacket(internal_type.ObservabilityEventRecordPacket{
			ContextID: input.ContextID,
			Scope:     internal_type.ObservabilityRecordScopeAssistantMessage,
			Record: observability.RecordEvent{
				Component: observability.ComponentTTS, Event: observability.TTSInterrupted,
				Attributes: observability.Attributes{sixtyDBAttributeType: "interrupted"}, OccurredAt: time.Now(),
			},
		})

	default:
		return fmt.Errorf("60db-tts: unsupported input type %T", packet)
	}
}

func (tts *sixtyDBCloudTTS) Close(context.Context) error {
	tts.writeMu.Lock()
	tts.stateMu.Lock()
	if tts.closed {
		tts.stateMu.Unlock()
		tts.writeMu.Unlock()
		return nil
	}
	tts.closed = true
	connection := tts.connection
	contextID := tts.contextID
	contextCreated := tts.contextCreated
	flushCompleted := tts.flushCompleted
	contextClosed := tts.contextClosed
	connectedAt := tts.ttsConnectedAt
	tts.connection = nil
	tts.contextID = ""
	tts.contextCreated = nil
	tts.flushCompleted = nil
	tts.contextClosed = nil
	tts.ttsConnectedAt = time.Time{}
	tts.stateMu.Unlock()
	if connection != nil {
		if contextID != "" {
			if err := connection.WriteJSON(sixtydb_internal.TextToSpeechInput{
				CloseContext: &sixtydb_internal.Context{ContextID: contextID},
			}); err != nil {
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
	if contextClosed != nil {
		close(contextClosed)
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
