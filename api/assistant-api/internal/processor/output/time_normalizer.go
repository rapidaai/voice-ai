// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.
package internal_output_processors

import (
	"regexp"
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
		if tn.re.FindStringSubmatch(match)[2] != "" {
			return match
		}
		t, err := time.Parse("15:04", match)
		if err != nil {
			tn.logger.Warn("Failed to parse time", "error", err, "time", match)
			return match
		}
		return t.Format("3:04 PM")
	})
}
