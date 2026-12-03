// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package internal_transformer_sixtydb

import (
	"fmt"
	"math"
	"strings"

	internal_options "github.com/rapidaai/api/assistant-api/internal/options"
	"github.com/rapidaai/pkg/utils"
	"github.com/rapidaai/protos"
)

const (
	defaultEndpoint   = "wss://api.60db.ai/ws/tts"
	defaultSpeed      = 1.0
	defaultStability  = 50
	defaultSimilarity = 75
)

const (
	optionStability  = "speak.stability"
	optionSimilarity = "speak.similarity"
)

// SixtyDBOption contains validated 60dB synthesis configuration.
type SixtyDBOption struct {
	key        string
	voiceID    string
	speed      float64
	stability  int
	similarity int
}

// NewSixtyDBOption validates credentials and synthesis options.
func NewSixtyDBOption(credential *protos.VaultCredential, options utils.Option) (*SixtyDBOption, error) {
	if credential == nil || credential.GetValue() == nil {
		return nil, fmt.Errorf("60db-tts: vault credential is required")
	}

	apiKey, ok := credential.GetValue().AsMap()["api_key"].(string)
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
		voiceID:    strings.TrimSpace(voiceID),
		speed:      defaultSpeed,
		stability:  defaultStability,
		similarity: defaultSimilarity,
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

	result.stability, err = sixtyDBPercentageOption(options, optionStability, defaultStability)
	if err != nil {
		return nil, err
	}
	result.similarity, err = sixtyDBPercentageOption(options, optionSimilarity, defaultSimilarity)
	if err != nil {
		return nil, err
	}

	return result, nil
}

func sixtyDBPercentageOption(options utils.Option, key string, defaultValue int) (int, error) {
	value := defaultValue
	if _, exists := options[key]; exists {
		parsed, err := options.GetFloat64(key)
		if err != nil {
			return 0, fmt.Errorf("60db-tts: %s must be a number: %w", key, err)
		}
		if math.Trunc(parsed) != parsed {
			return 0, fmt.Errorf("60db-tts: %s must be a whole number", key)
		}
		value = int(parsed)
	}
	if value < 0 || value > 100 {
		return 0, fmt.Errorf("60db-tts: %s must be between 0 and 100", key)
	}
	return value, nil
}
