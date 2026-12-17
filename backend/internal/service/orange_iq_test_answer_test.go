package service

import (
	"strings"
	"testing"
)

func TestJudgeOrangeIQAnswer(t *testing.T) {
	tests := []struct {
		name, answer, wantVerdict, wantExtracted string
	}{
		{"integer", "21", OrangeIQVerdictCorrect, "21"},
		{"full width", "２１", OrangeIQVerdictCorrect, "21"},
		{"label with unit", "答案：21颗", OrangeIQVerdictCorrect, "21"},
		{"chinese candy", "二十一颗糖果", OrangeIQVerdictCorrect, "21"},
		{"verbose answer before truncation", "**最少需要取出21颗**\n### 21颗一定够\n### 20颗不能保证", OrangeIQVerdictCorrect, "21"},
		{"expected value in reasoning", "推理中提到21，但最后没有作答。", OrangeIQVerdictCorrect, "21"},
		{"expected mention among candidates", "21或22", OrangeIQVerdictCorrect, "21"},
		{"explicit wrong without expected", "最终答案：22", OrangeIQVerdictIncorrect, "22"},
		{"larger adjacent value", "121颗", OrangeIQVerdictIncorrect, "121"},
		{"smaller adjacent value", "210颗", OrangeIQVerdictIncorrect, "210"},
		{"decimal is not an integer mention", "21.5", OrangeIQVerdictUnknown, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := JudgeOrangeIQAnswer(tt.answer, "21", "integer")
			if got.Verdict != tt.wantVerdict || got.Extracted != tt.wantExtracted {
				t.Fatalf("got verdict=%q extracted=%q; want verdict=%q extracted=%q", got.Verdict, got.Extracted, tt.wantVerdict, tt.wantExtracted)
			}
		})
	}
}

func TestJudgeOrangeIQTextIsExact(t *testing.T) {
	if got := JudgeOrangeIQAnswer(" answer\r\n", "answer", "text"); got.Verdict != OrangeIQVerdictCorrect {
		t.Fatalf("expected exact text match, got %+v", got)
	}
	if got := JudgeOrangeIQAnswer("Answer", "answer", "text"); got.Verdict != OrangeIQVerdictIncorrect {
		t.Fatalf("expected case-sensitive mismatch, got %+v", got)
	}
}

func TestOrangeIQDetectedAnswerPassesWhenUpstreamTruncated(t *testing.T) {
	answer := "**最少需要取出21颗**\n### 21颗一定够\n### 20颗不能保证"
	judgment := JudgeOrangeIQAnswer(answer, "21", "integer")
	result := &OrangeIQTestResult{Status: "failed", Verdict: OrangeIQVerdictUnknown}
	if !orangeIQApplyDetectedAnswer(result, judgment, true, false) {
		t.Fatalf("expected detected answer to be accepted: %+v", judgment)
	}
	if result.Status != "completed" || result.Verdict != OrangeIQVerdictCorrect || result.CompletionVerified {
		t.Fatalf("unexpected truncated-result state: %+v", result)
	}
	if result.ErrorCode != "answer_detected_in_incomplete_response" {
		t.Fatalf("expected incomplete-response warning, got %+v", result)
	}
}

func TestOrangeIQVerifyCompletionRequiresProviderTerminal(t *testing.T) {
	tests := []struct {
		name, platform, body string
		complete, truncated  bool
	}{
		{"chat stop", PlatformOpenAI, "data: {\"choices\":[{\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", true, false},
		{"chat stop crlf", PlatformOpenAI, "data: {\"choices\":[{\"finish_reason\":\"stop\"}]}\r\n\r\ndata: [DONE]\r\n\r\n", true, false},
		{"chat eof is incomplete", PlatformOpenAI, "data: {\"choices\":[{\"delta\":{\"content\":\"21\"}}]}\n\n", false, false},
		{"chat length", PlatformOpenAI, "data: {\"choices\":[{\"finish_reason\":\"length\"}]}\n\ndata: [DONE]\n\n", false, true},
		{"responses completed", PlatformOpenAI, "event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\"}}\n\n", true, false},
		{"responses incomplete", PlatformOpenAI, "event: response.incomplete\ndata: {\"type\":\"response.incomplete\",\"response\":{\"status\":\"incomplete\"}}\n\n", false, true},
		{"anthropic stop", PlatformAnthropic, "event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"}}\n\nevent: message_stop\ndata: {\"type\":\"message_stop\"}\n\n", true, false},
		{"anthropic eof", PlatformAnthropic, "event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"}}\n\n", false, false},
		{"anthropic max tokens", PlatformAnthropic, "event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"max_tokens\"}}\n\nevent: message_stop\ndata: {\"type\":\"message_stop\"}\n\n", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := orangeIQVerifyCompletion([]byte(tt.body), tt.platform, false)
			if got.complete != tt.complete || got.truncated != tt.truncated {
				t.Fatalf("got %+v; want complete=%v truncated=%v", got, tt.complete, tt.truncated)
			}
		})
	}
}

func TestOrangeIQNormalizeInputCharacterLimits(t *testing.T) {
	input := OrangeIQTestInput{AccountID: 1, Model: "model", Prompt: strings.Repeat("a", OrangeIQTestPromptLimit), ExpectedAnswer: "21", MatchMode: "integer"}
	if _, err := orangeIQNormalizeInput(input); err != nil {
		t.Fatalf("expected prompt at the limit to pass: %v", err)
	}
	input.AppendAnswerOnly = true
	if _, err := orangeIQNormalizeInput(input); err == nil {
		t.Fatal("expected the appended suffix to count toward the prompt limit")
	}
}

func TestOrangeIQNormalizeAcceptsGroupTargetOnly(t *testing.T) {
	input := OrangeIQTestInput{GroupID: 7, Model: "model", Prompt: "prompt", ExpectedAnswer: "21", MatchMode: "integer"}
	if _, err := orangeIQNormalizeInput(input); err != nil {
		t.Fatalf("expected group target to pass: %v", err)
	}
	input.AccountID = 3
	if _, err := orangeIQNormalizeInput(input); err == nil {
		t.Fatal("expected account_id and group_id together to be rejected")
	}
	input.GroupID = 0
	if _, err := orangeIQNormalizeInput(input); err != nil {
		t.Fatalf("expected account-only internal execution to remain valid: %v", err)
	}
	input.AccountID = 0
	if _, err := orangeIQNormalizeInput(input); err == nil {
		t.Fatal("expected request without an account or group target to be rejected")
	}
}

func TestOrangeIQGlobalCapacityAllowsFiveRequests(t *testing.T) {
	if orangeIQTestMaxConcurrent != 5 || cap(orangeIQTestSlots) != 5 {
		t.Fatalf("expected IQ test global capacity 5, configured max=%d channel capacity=%d", orangeIQTestMaxConcurrent, cap(orangeIQTestSlots))
	}
}

func TestOrangeIQNormalizeEffortIsModelAware(t *testing.T) {
	if got, err := OrangeIQNormalizeEffort(PlatformOpenAI, "gpt-5.4", "low"); err != nil || got != "low" {
		t.Fatalf("expected supported low effort, got %q, %v", got, err)
	}
	if _, err := OrangeIQNormalizeEffort(PlatformOpenAI, "gpt-5.4", "max"); err == nil {
		t.Fatal("expected max effort to be rejected for an unrecognized model family")
	}
	if got, err := OrangeIQNormalizeEffort(PlatformOpenAI, "gpt-5.6", "max"); err != nil || got != "max" {
		t.Fatalf("expected max effort for gpt-5.6, got %q, %v", got, err)
	}
	if _, err := OrangeIQNormalizeEffort(PlatformOpenAI, "gpt-5.4", "none"); err == nil {
		t.Fatal("omitting effort must not be represented as none")
	}
}
