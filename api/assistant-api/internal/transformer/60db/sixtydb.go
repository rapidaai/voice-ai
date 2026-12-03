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
	defaultEndpoint   = "https://api.60db.ai/tts-stream"
	defaultSpeed      = 1.0
	defaultStability  = 50
	defaultSimilarity = 75
)

const (
	optionWPM        = "speak.wpm"
	optionStability  = "speak.stability"
	optionSimilarity = "speak.similarity"
	optionEnhance    = "speak.enhance"
)

type sixtyDBOption struct {
	key        string
	voiceID    string
	speed      float64
	wpm        *int
	stability  int
	similarity int
	enhance    bool
}

func newSixtyDBOption(credential *protos.VaultCredential, options utils.Option) (*sixtyDBOption, error) {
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

	result := &sixtyDBOption{
		key:        apiKey,
		voiceID:    strings.TrimSpace(voiceID),
		speed:      defaultSpeed,
		stability:  defaultStability,
		similarity: defaultSimilarity,
		enhance:    true,
	}

	if _, exists := options[internal_options.SpeakOptionSpeed]; exists {
		speed, err := options.GetFloat64(internal_options.SpeakOptionSpeed)
		if err != nil {
			return nil, fmt.Errorf("60db-tts: %s must be a number: %w", internal_options.SpeakOptionSpeed, err)
		}
		result.speed = speed
	}
	if result.speed < 0.5 || result.speed > 2 {
		return nil, fmt.Errorf("60db-tts: %s must be between 0.5 and 2", internal_options.SpeakOptionSpeed)
	}

	if _, exists := options[optionWPM]; exists {
		wpm, err := options.GetFloat64(optionWPM)
		if err != nil {
			return nil, fmt.Errorf("60db-tts: %s must be a number: %w", optionWPM, err)
		}
		if math.Trunc(wpm) != wpm {
			return nil, fmt.Errorf("60db-tts: %s must be a whole number", optionWPM)
		}
		value := int(wpm)
		if value < 60 || value > 300 {
			return nil, fmt.Errorf("60db-tts: %s must be between 60 and 300", optionWPM)
		}
		result.wpm = &value
	}

	if _, exists := options[optionStability]; exists {
		stability, err := options.GetFloat64(optionStability)
		if err != nil {
			return nil, fmt.Errorf("60db-tts: %s must be a number: %w", optionStability, err)
		}
		if math.Trunc(stability) != stability {
			return nil, fmt.Errorf("60db-tts: %s must be a whole number", optionStability)
		}
		result.stability = int(stability)
	}
	if result.stability < 0 || result.stability > 100 {
		return nil, fmt.Errorf("60db-tts: %s must be between 0 and 100", optionStability)
	}

	if _, exists := options[optionSimilarity]; exists {
		similarity, err := options.GetFloat64(optionSimilarity)
		if err != nil {
			return nil, fmt.Errorf("60db-tts: %s must be a number: %w", optionSimilarity, err)
		}
		if math.Trunc(similarity) != similarity {
			return nil, fmt.Errorf("60db-tts: %s must be a whole number", optionSimilarity)
		}
		result.similarity = int(similarity)
	}
	if result.similarity < 0 || result.similarity > 100 {
		return nil, fmt.Errorf("60db-tts: %s must be between 0 and 100", optionSimilarity)
	}

	if _, exists := options[optionEnhance]; exists {
		enhance, err := options.GetBool(optionEnhance)
		if err != nil {
			return nil, fmt.Errorf("60db-tts: %s must be a boolean: %w", optionEnhance, err)
		}
		result.enhance = enhance
	}

	return result, nil
}
