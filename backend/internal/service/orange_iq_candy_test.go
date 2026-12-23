package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
)

func TestOrangeCandyFinalAnswer(t *testing.T) {
	for verdict, answers := range map[string][]string{
		OrangeIQVerdictCorrect: {
			"最终答案：\n21颗糖。", "二十一个", "答案：２１．０",
			"21", "21个。", "二十一颗糖果", "２１ 个", "**最终答案：21**", "答案是 21 个糖果。", "21.0", "021.000",
			"21 candies", "The answer is 21.", "经过计算，最少需要21颗糖果。", "9+12=21\n最终答案：**21**", "最终答案：\\boxed{21}",
		},
		OrangeIQVerdictIncorrect: {
			"十九颗", "二十三", "三十一颗糖果", "十个", "八", "零",
			"-21", "−21", "－２１", "22", "二十二个", "121", "210", "21.5", "21.00000000000000001",
			"不是21，最终答案：22", "21不对，最终答案是22", "推理中用到了21。\n结论：20颗。",
		},
		OrangeIQVerdictUnknown: {
			"21}", "\\boxed{21", "二 十 一", "二十一或二十二", "21个，或者22个",
			"", "21或22", "答案是21或22", "21/22", "推理中提到21，但没有作答。", "2个1", "2 1", "2*1", "不是21", "21个不够",
			"最终答案：21\n最终答案：22", "答案：21，或22", "答案：21，但不确定", "21\n22", "- 21", "21%", "21+0",
		},
	} {
		for _, answer := range answers {
			got := orangeJudgeFixedCandy(answer)
			if got.Verdict != verdict || (verdict == OrangeIQVerdictCorrect && got.Extracted != "21") {
				t.Errorf("%q: got %+v, want %s", answer, got, verdict)
			}
		}
	}
}

func TestOrangeCandyScope(t *testing.T) {
	for _, tc := range []struct {
		prompt, expected, mode string
		want                   bool
	}{
		{orangeCandyPrompt, "21", "integer", true},
		{strings.ReplaceAll(orangeCandyPrompt, "\n", "\r\n"), "21", "integer", true},
		{orangeCandyPrompt, "21", "text", false},
		{orangeCandyPrompt, "22", "integer", false},
		{"自定义题", "21", "integer", false},
		{strings.Replace(orangeCandyPrompt, "7 | 9", "8 | 9", 1), "21", "integer", false},
	} {
		if orangeIsFixedCandy(OrangeIQTestInput{Prompt: tc.prompt, ExpectedAnswer: tc.expected, MatchMode: tc.mode}) != tc.want {
			t.Errorf("unexpected preset match for %+v", tc)
		}
	}
}

type orangeCandyTestRepo struct{ AccountRepository }

func (orangeCandyTestRepo) GetByID(context.Context, int64) (*Account, error) {
	return &Account{ID: 1, Status: StatusActive, Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "dummy", "base_url": "https://example.invalid"}}, nil
}

type orangeCandyTestHTTP struct {
	body   string
	status int
}

func (s orangeCandyTestHTTP) Do(*http.Request, string, int64, int) (*http.Response, error) {
	return &http.Response{StatusCode: s.status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(s.body))}, nil
}
func (s orangeCandyTestHTTP) DoWithTLS(req *http.Request, p string, a int64, c int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return s.Do(req, p, a, c)
}

func TestOrangeCandyProbe(t *testing.T) {
	const done = `{"type":"response.completed","response":{"status":"completed","incomplete_details":null}}`
	const truncated = `{"type":"response.completed","response":{"status":"completed","incomplete_details":{"reason":"max_output_tokens"}}}`
	for _, tc := range []struct {
		name, prompt, answer, event string
		status                      int
		verdict, code               string
	}{
		{"ok", orangeCandyPrompt, "21个。", done, 200, "correct", ""},
		{"done alias", orangeCandyPrompt, "21", `{"type":"response.done","response":{"status":"completed"}}`, 200, "correct", ""},
		{"wrong", orangeCandyPrompt, "22", done, 200, "incorrect", ""},
		{"explicit wrong", orangeCandyPrompt, "不是21，最终答案：22", done, 200, "incorrect", ""},
		{"multiple", orangeCandyPrompt, "21或22", done, 200, "unknown", ""},
		{"truncated", orangeCandyPrompt, "21", truncated, 200, "unknown", "truncated"},
		{"no status", orangeCandyPrompt, "21", `{"type":"response.completed","response":{}}`, 200, "unknown", "incomplete_response"},
		{"empty", orangeCandyPrompt, "", done, 200, "unknown", "empty_answer"},
		{"blank", orangeCandyPrompt, "   ", done, 200, "unknown", "empty_answer"},
		{"empty truncated", orangeCandyPrompt, "", truncated, 200, "unknown", "truncated"},
		{"empty without status", orangeCandyPrompt, "", `{"type":"response.completed","response":{}}`, 200, "unknown", "incomplete_response"},
		{"refusal", orangeCandyPrompt, "", `{"type":"response.completed","response":{"status":"completed","output":[{"content":[{"type":"refusal"}]}]}}`, 200, "unknown", "refused"},
		{"unavailable", orangeCandyPrompt, "", done, 503, "unknown", "upstream_error"},
		{"custom unchanged", "自定义题", "21或22", truncated, 200, "correct", "answer_detected_in_incomplete_response"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := fmt.Sprintf("data: {\"type\":\"response.output_text.delta\",\"delta\":%q}\n\ndata: %s\n\n", tc.answer, tc.event)
			tests := &AccountTestService{accountRepo: orangeCandyTestRepo{}, httpUpstream: orangeCandyTestHTTP{body, tc.status}, cfg: &config.Config{}}
			result, err := RunOrangeIQTest(context.Background(), tests, &ConcurrencyService{}, OrangeIQTestInput{AccountID: 1, Model: "gpt-6.3-astra", ReasoningEffort: "low", Prompt: tc.prompt, ExpectedAnswer: "21", MatchMode: "integer", AppendAnswerOnly: true, slotAlreadyHeld: true})
			if err != nil {
				t.Fatal(err)
			}
			if result.Verdict != tc.verdict || result.ErrorCode != tc.code || result.AttemptCount != 1 || (tc.code == "" && !result.CompletionVerified) {
				t.Fatalf("got %+v, want %s / %s", result, tc.verdict, tc.code)
			}
		})
	}
}
