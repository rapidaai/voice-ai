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
		// The optional last group is an AM or PM that the text already has.
		re: regexp.MustCompile(`(?i)(\d{1,2}:\d{2})([\s\p{Zs}]*[ap]\.?[\s\p{Zs}]?m\b)?`),
	}
}

func (tn *timeProcessor) Process(s string) string {
	return tn.re.ReplaceAllStringFunc(s, func(match string) string {
		groups := tn.re.FindStringSubmatch(match)
		clock, suffix := groups[1], groups[2]
		t, err := time.Parse("15:04", clock)
		if err != nil {
			tn.logger.Warn("Failed to parse time", "error", err, "time", match)
			return match
		}
		spoken := t.Format("3:04 PM")
		marker := strings.ToLower(strings.TrimSpace(suffix))
		switch {
		case suffix == "":
			return spoken
		case t.Hour() > 12 && marker[0] == 'p', t.Hour() == 0 && marker[0] == 'a':
			// A 24-hour time with a matching marker, such as 15:30 PM.
			return spoken
		case t.Hour() > 12 && strings.HasSuffix(suffix, " am"):
			// The verb, as in "at 15:30 am I late".
			return spoken + suffix
		default:
			return match
		}
	})
}
