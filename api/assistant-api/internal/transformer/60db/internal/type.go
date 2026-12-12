// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

// Package sixtydb_internal defines the 60dB WebSocket wire contract.
package sixtydb_internal

import "encoding/json"

// TextToSpeechInput is one client-to-provider WebSocket message.
type TextToSpeechInput struct {
	CreateContext *CreateContext  `json:"create_context,omitempty"`
	SendText      *SendText       `json:"send_text,omitempty"`
	FlushContext  *Context        `json:"flush_context,omitempty"`
	AbortContext  *Context        `json:"abort_context,omitempty"`
	CloseContext  *Context        `json:"close_context,omitempty"`
	Pong          json.RawMessage `json:"pong,omitempty"`
}

// CreateContext configures a provider synthesis context.
type CreateContext struct {
	ContextID  string      `json:"context_id,omitempty"`
	VoiceID    string      `json:"voice_id"`
	Audio      AudioConfig `json:"audio_config"`
	Speed      float64     `json:"speed"`
	Stability  float64     `json:"stability"`
	Similarity float64     `json:"similarity"`
}

// AudioConfig configures the provider output audio.
type AudioConfig struct {
	Encoding   string `json:"audio_encoding"`
	SampleRate int    `json:"sample_rate_hertz"`
}

// SendText appends text to a provider context.
type SendText struct {
	ContextID string `json:"context_id,omitempty"`
	Text      string `json:"text"`
}

// Context identifies a provider context operation.
type Context struct {
	ContextID string `json:"context_id,omitempty"`
}

// TextToSpeechOutput is one provider-to-client WebSocket message.
type TextToSpeechOutput struct {
	Connecting            bool                   `json:"connecting"`
	ConnectionEstablished *ConnectionEstablished `json:"connection_established"`
	ContextCreated        *ContextCreated        `json:"context_created"`
	AudioChunk            *AudioChunk            `json:"audio_chunk"`
	FlushCompleted        *Context               `json:"flush_completed"`
	ContextClosed         *Context               `json:"context_closed"`
	Warning               *ProviderMessage       `json:"warning"`
	ContextAborted        *Context               `json:"context_aborted"`
	Error                 *ProviderMessage       `json:"error"`
	Ping                  json.RawMessage        `json:"ping"`
}

// ConnectionEstablished confirms successful provider authentication.
type ConnectionEstablished struct {
	Service string `json:"service"`
}

// ContextCreated confirms that a provider context is ready.
type ContextCreated struct {
	ContextID string `json:"context_id"`
	SessionID string `json:"session_id"`
}

// AudioChunk carries base64-encoded provider audio.
type AudioChunk struct {
	ContextID    string `json:"context_id"`
	AudioContent string `json:"audioContent"`
}

// ProviderMessage carries a provider warning or error.
type ProviderMessage struct {
	ContextID string `json:"context_id"`
	Code      any    `json:"code"`
	Message   string `json:"message"`
}
