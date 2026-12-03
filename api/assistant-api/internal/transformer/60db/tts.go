// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package internal_transformer_sixtydb

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/hajimehoshi/go-mp3"

	internal_audio "github.com/rapidaai/api/assistant-api/internal/audio"
	resampler_soxr "github.com/rapidaai/api/assistant-api/internal/audio/resampler/soxr"
	"github.com/rapidaai/api/assistant-api/internal/observability"
	sixtydb_internal "github.com/rapidaai/api/assistant-api/internal/transformer/60db/internal"
	internal_type "github.com/rapidaai/api/assistant-api/internal/type"
	"github.com/rapidaai/pkg/commons"
	"github.com/rapidaai/pkg/utils"
	"github.com/rapidaai/protos"
)

type sixtyDBTTS struct {
	*sixtyDBOption

	ctx       context.Context
	ctxCancel context.CancelFunc

	emissionMu      sync.Mutex
	stateMu         sync.Mutex
	workers         sync.WaitGroup
	synthesisCancel context.CancelFunc
	textClosed      bool
	contextID       string
	ttsConnectedAt  time.Time
	ttsStartedAt    time.Time
	textBuffer      strings.Builder

	logger   commons.Logger
	onPacket func(...internal_type.Packet) error
}

func NewSixtyDBTextToSpeech(
	ctx context.Context,
	logger commons.Logger,
	credential *protos.VaultCredential,
	onPacket func(...internal_type.Packet) error,
	options utils.Option,
) (internal_type.TextToSpeechTransformer, error) {
	providerOptions, err := newSixtyDBOption(credential, options)
	if err != nil {
		return nil, err
	}
	if onPacket == nil {
		return nil, fmt.Errorf("60db-tts: packet callback is required")
	}

	providerCtx, contextCancel := context.WithCancel(ctx)
	return &sixtyDBTTS{
		sixtyDBOption: providerOptions,
		ctx:           providerCtx,
		ctxCancel:     contextCancel,
		logger:        logger,
		onPacket:      onPacket,
	}, nil
}

func (*sixtyDBTTS) Name() string {
	return "60db-tts"
}

func (tts *sixtyDBTTS) Initialize() error {
	start := time.Now()
	tts.stateMu.Lock()
	if err := tts.ctx.Err(); err != nil {
		tts.stateMu.Unlock()
		return err
	}
	if tts.ttsConnectedAt.IsZero() {
		tts.ttsConnectedAt = time.Now()
	}
	tts.stateMu.Unlock()

	return tts.onPacket(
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

func (tts *sixtyDBTTS) Transform(ctx context.Context, packet internal_type.Packet) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	tts.emissionMu.Lock()
	tts.stateMu.Lock()
	if err := tts.ctx.Err(); err != nil {
		tts.stateMu.Unlock()
		tts.emissionMu.Unlock()
		return err
	}

	switch input := packet.(type) {
	case internal_type.TurnChangePacket:
		tts.stateMu.Unlock()
		tts.emissionMu.Unlock()
		return nil
	case internal_type.TextToSpeechInterruptPacket:
		if input.ContextID == "" || input.ContextID != tts.contextID || (tts.textClosed && tts.synthesisCancel == nil) {
			tts.stateMu.Unlock()
			tts.emissionMu.Unlock()
			return nil
		}
		if tts.synthesisCancel != nil {
			tts.synthesisCancel()
			tts.synthesisCancel = nil
		}
		tts.textClosed = true
		tts.textBuffer.Reset()
		tts.stateMu.Unlock()
		tts.emissionMu.Unlock()
		return tts.onPacket(internal_type.ObservabilityEventRecordPacket{
			ContextID: input.ContextID,
			Scope:     internal_type.ObservabilityRecordScopeAssistantMessage,
			Record: observability.RecordEvent{
				Component:  observability.ComponentTTS,
				Event:      observability.TTSInterrupted,
				Attributes: observability.Attributes{"type": "interrupted"},
				OccurredAt: time.Now(),
			},
		})
	case internal_type.TextToSpeechTextPacket:
		if input.ContextID == "" || input.Text == "" || (input.ContextID == tts.contextID && tts.textClosed) {
			tts.stateMu.Unlock()
			tts.emissionMu.Unlock()
			return nil
		}
		if input.ContextID != tts.contextID {
			if tts.synthesisCancel != nil {
				tts.synthesisCancel()
				tts.synthesisCancel = nil
			}
			tts.contextID = input.ContextID
			tts.textClosed = false
			tts.textBuffer.Reset()
			tts.ttsStartedAt = time.Now()
		}
		tts.textBuffer.WriteString(input.Text)
		tts.stateMu.Unlock()
		tts.emissionMu.Unlock()
		return tts.onPacket(internal_type.ObservabilityEventRecordPacket{
			ContextID: input.ContextID,
			Scope:     internal_type.ObservabilityRecordScopeAssistantMessage,
			Record: observability.RecordEvent{
				Component:  observability.ComponentTTS,
				Event:      observability.TTSSpeaking,
				Attributes: observability.Attributes{"type": "speaking", "text": input.Text},
				OccurredAt: time.Now(),
			},
		})
	case internal_type.TextToSpeechDonePacket:
		if input.ContextID != tts.contextID || tts.textClosed || tts.textBuffer.Len() == 0 {
			tts.stateMu.Unlock()
			tts.emissionMu.Unlock()
			return nil
		}
		requestCtx, cancel := context.WithCancel(ctx)
		stopSession := context.AfterFunc(tts.ctx, cancel)
		tts.synthesisCancel = cancel
		tts.textClosed = true
		text := tts.textBuffer.String()
		tts.textBuffer.Reset()
		startedAt := tts.ttsStartedAt
		tts.workers.Go(func() {
			defer cancel()
			defer stopSession()
			tts.streamHTTPTTS(requestCtx, input.ContextID, text, startedAt)
		})
		tts.stateMu.Unlock()
		tts.emissionMu.Unlock()
		return nil
	default:
		tts.stateMu.Unlock()
		tts.emissionMu.Unlock()
		return fmt.Errorf("60db-tts: unsupported input type %T", packet)
	}
}

func (tts *sixtyDBTTS) streamHTTPTTS(ctx context.Context, contextID, text string, startedAt time.Time) {
	var synthesisError error
	errorType := internal_type.TTSNetworkTimeout
	defer func() {
		tts.emissionMu.Lock()
		defer tts.emissionMu.Unlock()
		tts.stateMu.Lock()
		if tts.contextID != contextID {
			tts.stateMu.Unlock()
			return
		}
		tts.synthesisCancel = nil
		if ctx.Err() != nil || tts.ctx.Err() != nil {
			tts.stateMu.Unlock()
			return
		}
		tts.stateMu.Unlock()

		if synthesisError != nil {
			tts.onPacket(internal_type.TextToSpeechErrorPacket{ContextID: contextID, Error: synthesisError, Type: errorType})
			return
		}
		tts.onPacket(
			internal_type.TextToSpeechEndPacket{ContextID: contextID},
			internal_type.ObservabilityEventRecordPacket{
				ContextID: contextID,
				Scope:     internal_type.ObservabilityRecordScopeAssistantMessage,
				Record: observability.RecordEvent{
					Component:  observability.ComponentTTS,
					Event:      observability.TTSCompleted,
					Attributes: observability.Attributes{"type": "completed"},
					OccurredAt: time.Now(),
				},
			},
		)
	}()

	if utf8.RuneCountInString(text) > 5000 {
		errorType = internal_type.TTSInvalidInput
		synthesisError = fmt.Errorf("60db-tts: text exceeds 5000 characters")
		return
	}

	body, err := json.Marshal(sixtydb_internal.TextToSpeechStreamRequest{
		Text:       text,
		VoiceID:    tts.voiceID,
		Enhance:    tts.enhance,
		Speed:      tts.speed,
		WPM:        tts.wpm,
		Stability:  tts.stability,
		Similarity: tts.similarity,
	})
	if err != nil {
		errorType = internal_type.TTSInvalidInput
		synthesisError = fmt.Errorf("60db-tts: encode request: %w", err)
		return
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, defaultEndpoint, bytes.NewReader(body))
	if err != nil {
		errorType = internal_type.TTSInvalidInput
		synthesisError = fmt.Errorf("60db-tts: create request: %w", err)
		return
	}
	request.Header.Set("Authorization", "Bearer "+tts.key)
	request.Header.Set("Content-Type", "application/json")

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		if ctx.Err() == nil {
			synthesisError = fmt.Errorf("60db-tts: send request: %w", err)
		}
		return
	}
	canceled := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		_ = response.Body.Close()
		close(canceled)
	})
	defer func() {
		if !stop() {
			<-canceled
			return
		}
		_ = response.Body.Close()
	}()

	if response.StatusCode != http.StatusOK {
		switch response.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			errorType = internal_type.TTSAuthentication
		case http.StatusTooManyRequests:
			errorType = internal_type.TTSRateLimit
		default:
			errorType = internal_type.TTSUnknownError
		}
		synthesisError = fmt.Errorf("60db-tts: unexpected status code: %d", response.StatusCode)
		return
	}

	mp3Reader, mp3Writer := io.Pipe()
	decodeResult := make(chan error, 1)
	go func() {
		decodeResult <- tts.decodeAudio(ctx, contextID, startedAt, mp3Reader)
		_ = mp3Reader.Close()
	}()

	streamError := tts.readStream(ctx, response.Body, mp3Writer)
	_ = mp3Writer.CloseWithError(streamError)
	decodeError := <-decodeResult
	if ctx.Err() != nil || tts.ctx.Err() != nil {
		return
	}
	if decodeError != nil && errors.Is(streamError, io.ErrClosedPipe) {
		errorType = internal_type.TTSUnknownError
		synthesisError = fmt.Errorf("60db-tts: decode MP3 stream: %w", decodeError)
		return
	}
	if streamError != nil {
		errorType = internal_type.TTSUnknownError
		synthesisError = streamError
		return
	}
	if decodeError != nil {
		errorType = internal_type.TTSUnknownError
		synthesisError = fmt.Errorf("60db-tts: decode MP3 stream: %w", decodeError)
	}
}

func (tts *sixtyDBTTS) readStream(ctx context.Context, reader io.Reader, writer io.Writer) error {
	decoder := json.NewDecoder(reader)
	for {
		var event sixtydb_internal.TextToSpeechStreamEvent
		if err := decoder.Decode(&event); err != nil {
			if errors.Is(err, io.EOF) {
				return fmt.Errorf("60db-tts: stream ended before complete event")
			}
			return fmt.Errorf("60db-tts: decode NDJSON response: %w", err)
		}
		if err := ctx.Err(); err != nil {
			return err
		}

		switch event.Type {
		case "chunk":
			audio, err := base64.StdEncoding.DecodeString(event.Result.AudioContent)
			if err != nil {
				return fmt.Errorf("60db-tts: decode audio chunk: %w", err)
			}
			if len(audio) == 0 {
				continue
			}
			if _, err := writer.Write(audio); err != nil {
				return fmt.Errorf("60db-tts: write MP3 stream: %w", err)
			}
		case "complete":
			return nil
		case "error":
			message := strings.TrimSpace(event.Message)
			if message == "" {
				message = "provider returned an unspecified error"
			}
			return fmt.Errorf("60db-tts: %s", message)
		}
	}
}

func (tts *sixtyDBTTS) decodeAudio(ctx context.Context, contextID string, startedAt time.Time, reader io.Reader) error {
	decoded, err := mp3.NewDecoder(reader)
	if err != nil {
		return err
	}
	sampleRate, err := utils.IntToUint32(decoded.SampleRate())
	if err != nil {
		return fmt.Errorf("60db-tts: invalid MP3 sample rate: %w", err)
	}
	resampler := resampler_soxr.New(
		resampler_soxr.WithLogger(tts.logger),
		resampler_soxr.WithHighQuality(),
	)
	defer resampler.Close()

	firstAudio := true
	writer, err := resampler.NewWriter(
		&protos.AudioConfig{SampleRate: sampleRate, AudioFormat: protos.AudioConfig_LINEAR16, Channels: 1},
		internal_audio.RAPIDA_INTERNAL_AUDIO_CONFIG,
		func(output []byte) error {
			if len(output) == 0 {
				return nil
			}
			tts.emissionMu.Lock()
			defer tts.emissionMu.Unlock()
			if err := ctx.Err(); err != nil {
				return err
			}

			packets := make([]internal_type.Packet, 0, 2)
			if firstAudio {
				firstAudio = false
				packets = append(packets, internal_type.ObservabilityMetricRecordPacket{
					ContextID: contextID,
					Scope:     internal_type.ObservabilityRecordScopeAssistantMessage,
					Record:    observability.NewMetricTTSLatencyMs(time.Since(startedAt), observability.Attributes{"provider": tts.Name()}),
				})
			}
			packets = append(packets, internal_type.TextToSpeechAudioPacket{ContextID: contextID, AudioChunk: bytes.Clone(output)})
			return tts.onPacket(packets...)
		},
	)
	if err != nil {
		return err
	}
	defer writer.Close()

	buffer := make([]byte, 32*1024)
	pending := make([]byte, 0, len(buffer)+3)
	for {
		count, readErr := decoded.Read(buffer)
		if count > 0 {
			pending = append(pending, buffer[:count]...)
			complete := len(pending) - len(pending)%4
			if complete > 0 {
				mono := make([]byte, complete/2)
				for source, target := 0, 0; source < complete; source, target = source+4, target+2 {
					left := int16(binary.LittleEndian.Uint16(pending[source : source+2]))    // #nosec G115 -- PCM16 parsing preserves signed sample bits.
					right := int16(binary.LittleEndian.Uint16(pending[source+2 : source+4])) // #nosec G115 -- PCM16 parsing preserves signed sample bits.
					average := int16((int32(left) + int32(right)) / 2)                       // #nosec G115 -- The average of two int16 samples remains in int16 range.
					binary.LittleEndian.PutUint16(mono[target:target+2], uint16(average))    // #nosec G115 -- PCM16 encoding preserves signed sample bits.
				}
				if err := writer.Write(mono); err != nil {
					return err
				}
				remaining := copy(pending, pending[complete:])
				pending = pending[:remaining]
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				if len(pending) != 0 {
					return fmt.Errorf("60db-tts: decoded MP3 contains an incomplete stereo frame")
				}
				return writer.Flush()
			}
			return readErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
}

func (tts *sixtyDBTTS) Close(context.Context) error {
	tts.emissionMu.Lock()
	tts.ctxCancel()
	tts.stateMu.Lock()
	if tts.synthesisCancel != nil {
		tts.synthesisCancel()
		tts.synthesisCancel = nil
	}
	tts.textClosed = true
	tts.textBuffer.Reset()
	connectedAt := tts.ttsConnectedAt
	tts.ttsConnectedAt = time.Time{}
	tts.stateMu.Unlock()
	tts.emissionMu.Unlock()
	tts.workers.Wait()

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
			Attributes: observability.Attributes{"type": "closed", "provider": tts.Name()},
			OccurredAt: time.Now(),
		},
	})
	return tts.onPacket(packets...)
}
