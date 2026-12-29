// Copyright (c) 2023-2025 RapidaAI
// Author: Prashant Srivastav <prashant@rapida.ai>
//
// Licensed under GPL-2.0 with Rapida Additional Terms.
// See LICENSE.md or contact sales@rapida.ai for commercial usage.
package internal_output_processors

import (
	"regexp"
	"strconv"
	"strings"

	internal_type "github.com/rapidaai/api/assistant-api/internal/type"
	"github.com/rapidaai/pkg/commons"
)

type numberToWordProcessor struct {
	logger commons.Logger
	re     *regexp.Regexp
}

func NewNumberToWordProcessor(logger commons.Logger) internal_type.TextProcessor {
	return &numberToWordProcessor{
		logger: logger,
		// Only the last alternative is spoken as words. The others take a longer
		// value as a whole, so that its digits are not read as separate numbers.
		re: regexp.MustCompile(
			`\d{4}[-.]\d{2}[-.]\d{2}\b|` + // 2026-12-27, 2026.12.27
				`\d{2}[-/]\d{2}[-/]\d{4}\b|` + // 27/12/2026, 27-12-2026
				`\d{1,3}(?:,\d{2,3})*,\d{3}\b(?:\.\d+)?|` + // 10,000 and 1,00,000.50
				`\d*(?:[.:]\d+)+|` + // 3.5, .05, 3:30
				`\b\d{1,2}\b`,
		),
	}
}

func (nwn *numberToWordProcessor) Process(s string) string {
	return nwn.re.ReplaceAllStringFunc(s, func(match string) string {
		if strings.ContainsAny(match, ".,:-/") {
			return match
		}
		num, err := strconv.Atoi(match)
		if err != nil {
			nwn.logger.Warn("Failed to parse number", "error", err, "number", match)
			return match
		}
		return nwn.numberToWord(num)
	})
}

func (nwn *numberToWordProcessor) numberToWord(num int) string {
	if num < 0 || num > 99 {
		return strconv.Itoa(num)
	}

	units := []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine"}
	teens := []string{"ten", "eleven", "twelve", "thirteen", "fourteen", "fifteen", "sixteen", "seventeen", "eighteen", "nineteen"}
	tens := []string{"", "", "twenty", "thirty", "forty", "fifty", "sixty", "seventy", "eighty", "ninety"}

	if num < 10 {
		return units[num]
	} else if num < 20 {
		// #nosec G602, num is checked to be between 10 and 19.
		return teens[num-10]
	} else {
		ten := num / 10
		unit := num % 10
		if unit == 0 {
			return tens[ten]
		}
		return tens[ten] + "-" + units[unit]
	}
}
