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

// groupedNumber matches a number with separators, such as 10,000 or 1,00,000.50.
var groupedNumber = regexp.MustCompile(`^[^,]*\d(?:,\d{2,3})*,\d{3}(?:[^\d,]|$)`)

type numberToWordProcessor struct {
	logger commons.Logger
	re     *regexp.Regexp
}

func NewNumberToWordProcessor(logger commons.Logger) internal_type.TextProcessor {
	return &numberToWordProcessor{
		logger: logger,
		// A longer value is matched as a whole, so that its digits are not read as
		// separate numbers.
		re: regexp.MustCompile(
			`\d{4}[-.]\d{2}[-.]\d{2}\b|` + // 2026-12-27, 2026.12.27
				`\d{2}[-/]\d{2}[-/]\d{4}\b|` + // 27/12/2026, 27-12-2026
				`\w*\d(?:[.,:]\d+)+\w*|\.\d+|` + // 3.5, 3,5, 10,000, 3:30, .05 or the list 1,2,3
				`\b\d{1,2}\b`,
		),
	}
}

func (nwn *numberToWordProcessor) Process(s string) string {
	return nwn.re.ReplaceAllStringFunc(s, func(match string) string {
		items := strings.Split(match, ",")
		// One comma may be a decimal (3,5). More of them are a grouped number or a list (1,2,3).
		if len(items) == 2 || groupedNumber.MatchString(match) {
			return match
		}
		for i, item := range items {
			// Anything but a short number, such as 3.5, 3mm or 2026-12-27, is left as it is.
			if num, err := strconv.Atoi(item); err == nil && len(item) <= 2 {
				items[i] = nwn.numberToWord(num)
			}
		}
		return strings.Join(items, ",")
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
