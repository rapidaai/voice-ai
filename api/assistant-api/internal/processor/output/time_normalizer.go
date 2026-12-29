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
	"unicode"

	internal_type "github.com/rapidaai/api/assistant-api/internal/type"
	"github.com/rapidaai/pkg/commons"
)

type timeProcessor struct {
	logger   commons.Logger
	re       *regexp.Regexp
	question *regexp.Regexp
}

func NewTimeProcessor(logger commons.Logger) internal_type.TextProcessor {
	return &timeProcessor{
		logger: logger,
		// The optional group is an AM or PM that the text already has.
		re: regexp.MustCompile(`(\d{1,2}:\d{2})([\s\p{Zs}]*(?i:[ap]\.?[\s\p{Zs}]?m)\b)?`),
		// What follows an "am" that is a verb, as in "at 00:15 am I late?". The point
		// of a decimal or of a short form such as "Dr." does not end the question.
		question: regexp.MustCompile(`^[\s\p{Zs}]+I\b(?:[^.!?]|\.\d|\b(?:Dr|Mr|Mrs|Ms|Prof|St|vs)\.)*\?`),
	}
}

func (tn *timeProcessor) Process(s string) string {
	var spoken strings.Builder
	last := 0
	for _, loc := range tn.re.FindAllStringSubmatchIndex(s, -1) {
		clock, suffix := s[loc[2]:loc[3]], s[loc[3]:loc[1]]
		spoken.WriteString(s[last:loc[0]])
		spoken.WriteString(tn.speak(clock, suffix, s[loc[1]:]))
		last = loc[1]
	}
	spoken.WriteString(s[last:])
	return spoken.String()
}

// speak returns a clock and the AM or PM behind it as they are said. The text
// after them tells whether an "am" is the verb.
func (tn *timeProcessor) speak(clock, suffix, after string) string {
	t, err := time.Parse("15:04", clock)
	if err != nil {
		tn.logger.Warn("Failed to parse time", "error", err, "time", clock)
		return clock + suffix
	}
	spoken := t.Format("3:04 PM")
	if suffix == "" {
		return spoken
	}
	if t.Hour() > 0 && t.Hour() <= 12 {
		return clock + suffix
	}
	// The verb is a separate word in lower case. The space may be a non-breaking one.
	word := strings.TrimLeftFunc(suffix, unicode.IsSpace)
	if word == "am" && word != suffix && (t.Hour() > 12 || tn.question.MatchString(after)) {
		return spoken + suffix
	}
	if strings.ContainsAny(suffix, "pP") == (t.Hour() > 12) {
		// The marker agrees with the clock, such as 15:30 PM.
		return spoken
	}
	return clock + suffix
}
