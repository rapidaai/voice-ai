// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package utils

import (
	"testing"
	"time"
)

func TestTimeToCompactNTP(t *testing.T) {
	beforeUnixEpoch := time.Unix(-1, 0)
	want := uint32((ntpUnixEpochOffset-1)&compactNTPSecondsMask) << compactNTPFractionShift
	if compact := TimeToCompactNTP(beforeUnixEpoch); compact != want {
		t.Fatalf("TimeToCompactNTP(%s) = %d, want %d", beforeUnixEpoch, compact, want)
	}

	halfSecond := time.Unix(0, int64(500*time.Millisecond))
	want = uint32(ntpUnixEpochOffset&compactNTPSecondsMask)<<compactNTPFractionShift | 0x8000
	if compact := TimeToCompactNTP(halfSecond); compact != want {
		t.Fatalf("TimeToCompactNTP(%s) = %d, want %d", halfSecond, compact, want)
	}
}

func TestTimeToCompactNTPRejectsTimeBeforeNTPEpoch(t *testing.T) {
	beforeNTPEpoch := time.Date(1899, time.December, 31, 23, 59, 59, 0, time.UTC)
	if compact := TimeToCompactNTP(beforeNTPEpoch); compact != 0 {
		t.Fatalf("TimeToCompactNTP(%s) = %d, want 0", beforeNTPEpoch, compact)
	}
}
