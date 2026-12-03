// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package sixtydb_internal

type TextToSpeechStreamRequest struct {
	Text       string  `json:"text"`
	VoiceID    string  `json:"voice_id"`
	Enhance    bool    `json:"enhance"`
	Speed      float64 `json:"speed"`
	WPM        *int    `json:"wpm,omitempty"`
	Stability  int     `json:"stability"`
	Similarity int     `json:"similarity"`
}

type TextToSpeechStreamEvent struct {
	Type   string `json:"type"`
	Result struct {
		AudioContent string `json:"audioContent"`
	} `json:"result"`
	Message string `json:"message"`
}
