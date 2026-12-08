// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package internal_transformer_sixtydb

import (
	"fmt"
	"net/url"
	"strings"

	internal_options "github.com/rapidaai/api/assistant-api/internal/options"
	"github.com/rapidaai/pkg/utils"
	"github.com/rapidaai/protos"
)

const (
	defaultEndpoint   = "wss://api.60db.ai/ws/tts"
	defaultSpeed      = 1.0
	defaultStability  = 50.0
	defaultSimilarity = 75.0
)

const (
	optionStability  = "speak.stability"
	optionSimilarity = "speak.similarity"
)

// SixtyDBOption contains validated 60dB synthesis configuration.
type SixtyDBOption struct {
	key        string
	endpoint   string
	voiceID    string
	speed      float64
	stability  float64
	similarity float64
}

// NewSixtyDBOption validates credentials and synthesis options.
func NewSixtyDBOption(credential *protos.VaultCredential, options utils.Option) (*SixtyDBOption, error) {
	if credential == nil || credential.GetValue() == nil {
		return nil, fmt.Errorf("60db-tts: vault credential is required")
	}

	credentialValues := credential.GetValue().AsMap()
	apiKey, ok := credentialValues["api_key"].(string)
	apiKey = strings.TrimSpace(apiKey)
	if !ok || apiKey == "" {
		return nil, fmt.Errorf("60db-tts: api_key is required in credentials")
	}

	voiceID, err := options.GetString(internal_options.SpeakOptionVoiceID)
	if err != nil || strings.TrimSpace(voiceID) == "" {
		return nil, fmt.Errorf("60db-tts: %s is required", internal_options.SpeakOptionVoiceID)
	}

	result := &SixtyDBOption{
		key:        apiKey,
		endpoint:   defaultEndpoint,
		voiceID:    strings.TrimSpace(voiceID),
		speed:      defaultSpeed,
		stability:  defaultStability,
		similarity: defaultSimilarity,
	}
	if endpointValue, exists := credentialValues["endpoint"]; exists {
		endpoint, valid := endpointValue.(string)
		if !valid {
			return nil, fmt.Errorf("60db-tts: endpoint must be a WebSocket URL")
		}
		endpoint = strings.TrimSpace(endpoint)
		if endpoint != "" {
			parsedEndpoint, parseErr := url.Parse(endpoint)
			if parseErr != nil {
				return nil, fmt.Errorf("60db-tts: endpoint must be a WebSocket URL: %w", parseErr)
			}
			if parsedEndpoint.Scheme != "ws" && parsedEndpoint.Scheme != "wss" {
				return nil, fmt.Errorf("60db-tts: endpoint must use ws or wss")
			}
			if parsedEndpoint.Host == "" {
				return nil, fmt.Errorf("60db-tts: endpoint must include a host")
			}
			result.endpoint = endpoint
		}
	}

	if _, exists := options[internal_options.SpeakOptionSpeed]; exists {
		speed, err := options.GetFloat64(internal_options.SpeakOptionSpeed)
		if err != nil {
			return nil, fmt.Errorf("60db-tts: %s must be a number: %w", internal_options.SpeakOptionSpeed, err)
		}
		result.speed = speed
	}
	if !(result.speed >= 0.5 && result.speed <= 2) {
		return nil, fmt.Errorf("60db-tts: %s must be between 0.5 and 2", internal_options.SpeakOptionSpeed)
	}

	if _, exists := options[optionStability]; exists {
		stability, err := options.GetFloat64(optionStability)
		if err != nil {
			return nil, fmt.Errorf("60db-tts: %s must be a number: %w", optionStability, err)
		}
		result.stability = stability
	}
	if !(result.stability >= 0 && result.stability <= 100) {
		return nil, fmt.Errorf("60db-tts: %s must be between 0 and 100", optionStability)
	}

	if _, exists := options[optionSimilarity]; exists {
		similarity, err := options.GetFloat64(optionSimilarity)
		if err != nil {
			return nil, fmt.Errorf("60db-tts: %s must be a number: %w", optionSimilarity, err)
		}
		result.similarity = similarity
	}
	if !(result.similarity >= 0 && result.similarity <= 100) {
		return nil, fmt.Errorf("60db-tts: %s must be between 0 and 100", optionSimilarity)
	}

	return result, nil
}
