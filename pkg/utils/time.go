// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.

package utils

import "time"

const (
	ntpUnixEpochOffset      = 2208988800
	ntpFractionUnits        = 1 << 32
	compactNTPSecondsMask   = 0xFFFF
	compactNTPFractionShift = 16
	nanosecondsPerSecond    = 1_000_000_000
)

// TimeToCompactNTP converts a time to the 16.16 compact NTP representation.
// Times before the NTP epoch return zero.
func TimeToCompactNTP(t time.Time) uint32 {
	unixSeconds := t.Unix()
	if unixSeconds < -ntpUnixEpochOffset {
		return 0
	}
	seconds, err := Int64ToUint64(unixSeconds)
	if err != nil {
		seconds, err = Int64ToUint64(unixSeconds + ntpUnixEpochOffset)
	} else {
		seconds += ntpUnixEpochOffset
	}
	if err != nil {
		return 0
	}
	nanoseconds, err := IntToUint64(t.Nanosecond())
	if err != nil {
		return 0
	}
	fraction := nanoseconds * ntpFractionUnits / nanosecondsPerSecond
	compactSeconds, err := Uint64ToUint32(seconds & compactNTPSecondsMask)
	if err != nil {
		return 0
	}
	compactFraction, err := Uint64ToUint32(fraction >> compactNTPFractionShift)
	if err != nil {
		return 0
	}
	return compactSeconds<<compactNTPFractionShift | compactFraction
}
