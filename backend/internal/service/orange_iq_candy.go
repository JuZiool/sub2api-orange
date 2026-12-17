package service

import (
	"regexp"
	"strconv"
	"strings"
)

// 与 DowngradeTestSettingsView.vue 的内置题一致。旧配置只保存题干，没有预设 ID。
const orangeCandyPrompt = `在一个黑色的袋子里放有三种口味的糖果，每种糖果有两种不同的形状（圆形和五角星形，不同的形状靠手感可以分辨）。现已知不同口味的糖和不同形状的数量统计如下表。参赛者需要在活动前决定摸出的糖果数量，那么，最少取出多少个糖果才能保证手中同时拥有不同形状的苹果味和桃子味的糖？（同时手中有圆形苹果味匹配五角星桃子味糖果，或者有圆形桃子味匹配五角星苹果味糖果都满足要求）

| 形状 | 苹果味 | 桃子味 | 西瓜味 |
| --- | ---: | ---: | ---: |
| 圆形 | 7 | 9 | 8 |
| 五角星形 | 7 | 6 | 4`

func orangeIsFixedCandy(input OrangeIQTestInput) bool {
	return input.MatchMode == "integer" && input.ExpectedAnswer == "21" &&
		normalizeIQText(input.Prompt) == orangeCandyPrompt
}

var (
	orangeCandyDigit = map[rune]int{'零': 0, '一': 1, '二': 2, '三': 3, '四': 4, '五': 5, '六': 6, '七': 7, '八': 8, '九': 9}
	// 只在完整句子内匹配。不能删除数字之间的单位或格式符，否则 2个1 会变成 21。
	orangeCandyNumber     = regexp.MustCompile(`(?i)^[\s*_"'“”«»\x60]*([+-]?[0-9]+(?:\.[0-9]+)?|[一二三四五六七八九]?十[一二三四五六七八九]?|[零一二三四五六七八九])[\s*_"'“”«»\x60]*(?:[颗个粒枚]\s*)?(?:糖果|糖|candies)?(?:即可)?[\s*_"'“”«»\x60。.!！]*$`)
	orangeCandyBox        = regexp.MustCompile(`^\\boxed\{([^{}]+)\}$`)
	orangeCandyLabelBreak = regexp.MustCompile(`([:：])\s*\n\s*`)
	orangeCandyConclusion = regexp.MustCompile(`(?i)^(?:(?:所以|因此|故|综上所述|综上)\s*)?(?:(?:(?:最终)?(?:答案|结果)|结论)\s*(?:为|是)?|(?:最少|至少)(?:需要|要|需)?(?:取出|抽取|摸出|取|抽|摸)?|(?:the\s+)?(?:final\s+)?answer(?:\s+is)?|at\s+least)\s*[:：]?\s*`)
	orangeCandyBoundary   = regexp.MustCompile(`[\r\n，,。！!；;]+`)
	orangeCandyWidth      = strings.NewReplacer("－", "-", "−", "-", "＋", "+", "．", ".", "　", " ")
)

func orangeCandyValue(text string) (string, bool) {
	text = strings.TrimSpace(text)
	if box := orangeCandyBox.FindStringSubmatch(text); box != nil {
		text = box[1]
	}
	m := orangeCandyNumber.FindStringSubmatch(text)
	if m == nil {
		return "", false
	}
	// 题目共 41 颗，覆盖一位和两位中文数词，明确的中文错答也能判错。
	if m[1][0] >= 0x80 {
		n := 0
		for _, r := range m[1] {
			if r == '十' {
				n = max(n, 1) * 10
			} else {
				n += orangeCandyDigit[r]
			}
		}
		return strconv.Itoa(n), true
	}
	// 用十进制字符串精确比较，避免浮点舍入把非常接近 21 的错误答案判为正确。
	whole, fraction, _ := strings.Cut(strings.TrimPrefix(m[1], "+"), ".")
	digits := strings.TrimLeft(strings.TrimPrefix(whole, "-"), "0")
	if digits == "" {
		digits = "0"
	}
	if strings.HasPrefix(whole, "-") {
		digits = "-" + digits
	}
	if fraction = strings.TrimRight(fraction, "0"); fraction != "" {
		digits += "." + fraction
	}
	return digits, true
}

func orangeJudgeFixedCandy(answer string) OrangeIQJudgment {
	unknown := OrangeIQJudgment{Verdict: OrangeIQVerdictUnknown, Reason: "ambiguous_answer"}
	answer = orangeCandyWidth.Replace(normalizeIQDigits(strings.TrimSpace(answer)))
	value, ok := orangeCandyValue(answer)
	if !ok {
		// 带推理的回答只接受末尾有明确标记的结论。遇到多个矛盾结论时不猜测。
		answer = orangeCandyLabelBreak.ReplaceAllString(answer, "$1")
		for _, part := range orangeCandyBoundary.Split(answer, -1) {
			part = strings.Trim(part, " \t*_\x60\"“”")
			if part == "" {
				continue
			}
			label := orangeCandyConclusion.FindString(part)
			if label == "" {
				ok = false
				continue
			}
			candidate, valid := orangeCandyValue(part[len(label):])
			if !valid || (value != "" && value != candidate) {
				return unknown
			}
			value, ok = candidate, true
		}
	}
	if !ok {
		return unknown
	}
	judgment := OrangeIQJudgment{Verdict: OrangeIQVerdictIncorrect, Extracted: value, MatchedBy: "candy_final_answer", Reason: "integer_mismatch"}
	if value == "21" {
		judgment.Verdict = OrangeIQVerdictCorrect
		judgment.Reason = "integer_match"
	}
	return judgment
}
