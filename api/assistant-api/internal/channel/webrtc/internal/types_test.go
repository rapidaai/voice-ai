// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package webrtc_internal

import (
	"testing"
	"time"
)

func TestOutputAudioQueueSupportsFiveMinuteBurst(t *testing.T) {
	if duration := time.Duration(OutputAudioQueueMaxFrames) * OutputPaceDuration; duration < 5*time.Minute {
		t.Fatalf("output audio queue duration = %s, want at least %s", duration, 5*time.Minute)
	}
}

func TestAddOutputAudioDroppedFramesIgnoresNegativeCount(t *testing.T) {
	state := &SessionState{}
	if total := state.AddOutputAudioDroppedFrames(-1); total != 0 {
		t.Fatalf("dropped frame total = %d, want 0", total)
	}
	if total := state.AddOutputAudioDroppedFrames(2); total != 2 {
		t.Fatalf("dropped frame total = %d, want 2", total)
	}
}
