// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.
package internal_output_processors

import (
	"regexp"
	"strings"
	"time"

	internal_type "github.com/rapidaai/api/assistant-api/internal/type"
	"github.com/rapidaai/pkg/commons"
)

type timeProcessor struct {
	logger commons.Logger
	re     *regexp.Regexp
}

func NewTimeProcessor(logger commons.Logger) internal_type.TextProcessor {
	return &timeProcessor{
		logger: logger,
		// The optional groups are an AM or PM that the text already has, and a question
		// that shows it is the verb, as in "at 00:15 am I late?".
		re: regexp.MustCompile(`(\d{1,2}:\d{2})(?:([\s\p{Zs}]*(?i:[ap]\.?[\s\p{Zs}]?m)\b)(\s+I\b[^.!?]*\?)?)?`),
	}
}

func (tn *timeProcessor) Process(s string) string {
	return tn.re.ReplaceAllStringFunc(s, func(match string) string {
		groups := tn.re.FindStringSubmatch(match)
		clock, suffix, subject := groups[1], groups[2], groups[3]
		t, err := time.Parse("15:04", clock)
		if err != nil {
			tn.logger.Warn("Failed to parse time", "error", err, "time", match)
			return match
		}
		spoken := t.Format("3:04 PM")
		marker := strings.ToLower(strings.TrimSpace(suffix))
		is24Hour := t.Hour() > 12 || t.Hour() == 0
		isVerb := strings.HasSuffix(suffix, " am") && (t.Hour() > 12 || subject != "")
		switch {
		case suffix == "":
			return spoken
		case is24Hour && isVerb:
			return spoken + suffix + tn.Process(subject)
		case is24Hour && (marker[0] == 'p') == (t.Hour() > 12):
			// The marker agrees with the clock, such as 15:30 PM.
			return spoken + tn.Process(subject)
		default:
			return clock + suffix + tn.Process(subject)
		}
	})
}
