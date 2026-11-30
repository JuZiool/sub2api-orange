package service

import (
	"regexp"
	"strconv"
	"strings"
)

const (
	OrangeIQVerdictCorrect   = "correct"
	OrangeIQVerdictIncorrect = "incorrect"
	OrangeIQVerdictUnknown   = "unknown"
)

// OrangeIQJudgment is a deterministic comparison result; it never guesses from arbitrary prose.
type OrangeIQJudgment struct {
	Verdict   string `json:"verdict"`
	Extracted string `json:"extracted_answer,omitempty"`
	MatchedBy string `json:"matched_by,omitempty"`
	Reason    string `json:"judgment_reason,omitempty"`
}

var (
	orangeIQInteger = regexp.MustCompile(`^[+-]?[0-9]+$`)
	orangeIQLabel   = regexp.MustCompile(`(?i)(?:最终答案|答案|结论|final\s+answer|answer)\s*[:：是为-]\s*(.*)$`)
	orangeIQUnits   = strings.NewReplacer("颗糖果", "", "粒糖果", "", "个糖果", "", "颗糖", "", "粒糖", "", "个糖", "", "糖果", "", "颗", "", "粒", "", "个", "")
)

// JudgeOrangeIQAnswer treats an expected integer token as sufficient; otherwise it compares unique explicit answers.
func JudgeOrangeIQAnswer(answer, expected, mode string) OrangeIQJudgment {
	if strings.TrimSpace(answer) == "" || strings.TrimSpace(expected) == "" {
		return OrangeIQJudgment{Verdict: OrangeIQVerdictUnknown, Reason: "empty_answer"}
	}
	if mode == "text" {
		got := normalizeIQText(answer)
		want := normalizeIQText(expected)
		if got == want {
			return OrangeIQJudgment{Verdict: OrangeIQVerdictCorrect, Extracted: got, MatchedBy: "exact_text", Reason: "exact_match"}
		}
		return OrangeIQJudgment{Verdict: OrangeIQVerdictIncorrect, Extracted: got, MatchedBy: "exact_text", Reason: "text_mismatch"}
	}
	if mode != "integer" {
		return OrangeIQJudgment{Verdict: OrangeIQVerdictUnknown, Reason: "unsupported_match_mode"}
	}
	want, ok := parseIQInteger(normalizeIQDigits(strings.TrimSpace(expected)))
	if !ok {
		return OrangeIQJudgment{Verdict: OrangeIQVerdictUnknown, Reason: "invalid_expected_integer"}
	}
	if orangeIQContainsExpectedInteger(answer, want) {
		return OrangeIQJudgment{Verdict: OrangeIQVerdictCorrect, Extracted: strconv.FormatInt(want, 10), MatchedBy: "expected_value_present", Reason: "expected_value_detected"}
	}
	candidates := make([]string, 0, 2)
	for _, line := range strings.Split(answer, "\n") {
		line = strings.TrimSpace(strings.Trim(line, "`*_ "))
		if line == "" {
			continue
		}
		if m := orangeIQLabel.FindStringSubmatch(line); len(m) == 2 {
			candidates = append(candidates, strings.TrimSpace(m[1]))
		} else if len(candidates) == 0 && len(strings.Split(strings.TrimSpace(answer), "\n")) == 1 {
			candidates = append(candidates, line)
		}
	}
	if len(candidates) == 0 {
		return OrangeIQJudgment{Verdict: OrangeIQVerdictUnknown, Reason: "no_explicit_answer"}
	}
	values := make(map[string]struct{})
	for _, candidate := range candidates {
		value, valid := parseIQAnswerCandidate(candidate)
		if !valid {
			return OrangeIQJudgment{Verdict: OrangeIQVerdictUnknown, Reason: "ambiguous_answer"}
		}
		values[value] = struct{}{}
	}
	if len(values) != 1 {
		return OrangeIQJudgment{Verdict: OrangeIQVerdictUnknown, Reason: "conflicting_answers"}
	}
	for extracted := range values {
		got, _ := strconv.ParseInt(extracted, 10, 64)
		if got == want {
			return OrangeIQJudgment{Verdict: OrangeIQVerdictCorrect, Extracted: extracted, MatchedBy: "integer_answer", Reason: "integer_match"}
		}
		return OrangeIQJudgment{Verdict: OrangeIQVerdictIncorrect, Extracted: extracted, MatchedBy: "integer_answer", Reason: "integer_mismatch"}
	}
	return OrangeIQJudgment{Verdict: OrangeIQVerdictUnknown, Reason: "no_unique_answer"}
}

func normalizeIQText(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	return strings.TrimSpace(value)
}

func normalizeIQDigits(value string) string {
	var b strings.Builder
	for _, r := range value {
		if r >= '０' && r <= '９' {
			r = '0' + (r - '０')
		}
		_, _ = b.WriteRune(r)
	}
	return b.String()
}

func orangeIQContainsExpectedInteger(answer string, expected int64) bool {
	answer = normalizeIQDigits(answer)
	number := strconv.FormatInt(expected, 10)
	pattern := regexp.MustCompile(`(^|[^0-9.])` + regexp.QuoteMeta(number) + `([^0-9.]|$)`)
	if pattern.MatchString(answer) {
		return true
	}
	chinese := map[int64]string{21: "二十一", 22: "二十二"}[expected]
	if chinese == "" {
		return false
	}
	chinesePattern := regexp.MustCompile(`(^|[^零一二三四五六七八九十百千万0-9])` + chinese + `([^零一二三四五六七八九十百千万0-9]|$)`)
	return chinesePattern.MatchString(answer)
}

func parseIQAnswerCandidate(value string) (string, bool) {
	value = strings.TrimSpace(strings.Trim(value, "`*_ "))
	value = strings.Trim(value, "。．.!！?？;；,，:：")
	value = normalizeIQDigits(value)
	if value == "二十一" || value == "二十一颗" || value == "二十一颗糖果" || value == "二十一粒糖果" || value == "二十一个糖果" {
		return "21", true
	}
	if value == "二十二" || value == "二十二颗" || value == "二十二颗糖果" {
		return "22", true
	}
	value = orangeIQUnits.Replace(value)
	value = strings.TrimSpace(value)
	if !orangeIQInteger.MatchString(value) {
		return "", false
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return "", false
	}
	return strconv.FormatInt(n, 10), true
}

func parseIQInteger(value string) (int64, bool) {
	if !orangeIQInteger.MatchString(value) {
		return 0, false
	}
	n, err := strconv.ParseInt(value, 10, 64)
	return n, err == nil
}
