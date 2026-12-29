package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/pkg/claude"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/gin-gonic/gin"
)

const (
	OrangeIQTestPromptLimit   = 8192
	orangeIQTestAnswerLimit   = 1000
	orangeIQTestRunTimeout    = 120 * time.Second
	orangeIQTestMaxConcurrent = 5
	OrangeIQJudgmentVersion   = "orange-iq-answer-v1"
	orangeIQAnswerSuffix      = "\n\n只输出最终答案，不要解释。"
)

var orangeIQTestSlots = make(chan struct{}, orangeIQTestMaxConcurrent)

type OrangeIQTestInput struct {
	AccountID        int64
	GroupID          int64
	Model            string
	ReasoningEffort  string
	Prompt           string
	ExpectedAnswer   string
	MatchMode        string
	AppendAnswerOnly bool
	slotAlreadyHeld  bool
}

type OrangeIQModel struct {
	ID               string   `json:"id"`
	DisplayName      string   `json:"display_name"`
	ReasoningEfforts []string `json:"reasoning_efforts"`
}

type OrangeIQCapabilities struct {
	AccountID   int64           `json:"account_id"`
	AccountName string          `json:"account_name"`
	Platform    string          `json:"platform"`
	Supported   bool            `json:"supported"`
	Reason      string          `json:"reason,omitempty"`
	ModelSource string          `json:"model_source"`
	Models      []OrangeIQModel `json:"models"`
}

type OrangeIQTestResult struct {
	GroupID            int64     `json:"group_id"`
	GroupName          string    `json:"group_name"`
	GroupPlatform      string    `json:"group_platform"`
	AccountID          int64     `json:"account_id"`
	AccountName        string    `json:"account_name"`
	AccountType        string    `json:"account_type"`
	AccountPlatform    string    `json:"account_platform"`
	Platform           string    `json:"platform"`
	RequestedModel     string    `json:"requested_model"`
	SentModel          string    `json:"sent_model,omitempty"`
	ReportedModel      string    `json:"reported_model,omitempty"`
	RequestedEffort    string    `json:"requested_reasoning_effort,omitempty"`
	SentEffort         string    `json:"sent_reasoning_effort,omitempty"`
	MatchMode          string    `json:"match_mode"`
	AppendAnswerOnly   bool      `json:"append_answer_only"`
	JudgmentVersion    string    `json:"judgment_version"`
	AttemptCount       int       `json:"attempt_count"`
	Status             string    `json:"status"`
	AnswerText         string    `json:"answer_text,omitempty"`
	ExtractedAnswer    string    `json:"extracted_answer,omitempty"`
	ExpectedAnswer     string    `json:"expected_answer"`
	Verdict            string    `json:"verdict"`
	JudgmentReason     string    `json:"judgment_reason,omitempty"`
	MatchedBy          string    `json:"matched_by,omitempty"`
	CompletionVerified bool      `json:"completion_verified"`
	ErrorCode          string    `json:"error_code,omitempty"`
	ErrorMessage       string    `json:"error_message,omitempty"`
	StartedAt          time.Time `json:"started_at"`
	FinishedAt         time.Time `json:"finished_at"`
	LatencyMS          int64     `json:"latency_ms"`
	firstRequestAt     time.Time // 不含 TestAccountConnection 内的账号查询和请求准备。
}

// GetOrangeIQTestCapabilities reports only ordinary text-account paths supported by this feature.
func GetOrangeIQTestCapabilities(ctx context.Context, tests *AccountTestService, accountID int64) (*OrangeIQCapabilities, error) {
	if tests == nil || tests.accountRepo == nil || accountID <= 0 {
		return nil, errors.New("account test service unavailable")
	}
	account, err := tests.accountRepo.GetByID(ctx, accountID)
	if err != nil {
		return nil, err
	}
	caps := &OrangeIQCapabilities{AccountID: account.ID, AccountName: account.Name, Platform: account.Platform, ModelSource: "local_fallback", Models: []OrangeIQModel{}}
	if reason := orangeIQAccountUnavailable(account, time.Now()); reason != "" {
		caps.Reason = reason
		return caps, nil
	}
	caps.Supported = true
	switch {
	case account.IsOpenAI() && (account.Type == AccountTypeOAuth || account.Type == AccountTypeAPIKey) && !account.IsOpenAIPersonalAccessToken() && !account.IsOpenAIAgentIdentity():
		models := append([]openai.Model(nil), openai.DefaultModels...)
		useMapping := !account.IsOpenAIPassthroughEnabled() || account.IsOpenAIPassthroughModelFilterEnabled()
		if mapping := account.GetModelMapping(); useMapping && len(mapping) > 0 {
			models = make([]openai.Model, 0, len(mapping))
			for id := range mapping {
				models = append(models, openai.Model{ID: id, DisplayName: id})
			}
		}
		seen := make(map[string]struct{}, len(models))
		for _, model := range models {
			id := strings.TrimSpace(model.ID)
			mapped := orangeAccountTestModel(account, id)
			if id == "" || strings.Contains(id, "*") || IsGPTImageGenerationModel(mapped) || !account.IsModelSupported(id) {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			name := strings.TrimSpace(model.DisplayName)
			if name == "" {
				name = id
			}
			caps.Models = append(caps.Models, OrangeIQModel{ID: id, DisplayName: name, ReasoningEfforts: orangeIQOpenAIEfforts(mapped)})
		}
	case account.Platform == PlatformAnthropic && (account.Type == AccountTypeOAuth || account.Type == AccountTypeAPIKey):
		seen := make(map[string]struct{})
		for _, model := range claude.DefaultModels {
			id := strings.TrimSpace(model.ID)
			seen[id] = struct{}{}
			caps.Models = append(caps.Models, OrangeIQModel{ID: id, DisplayName: model.DisplayName, ReasoningEfforts: claude.EffortLevelsForModel(account.GetMappedModel(id))})
		}
		for id := range account.GetModelMapping() {
			id = strings.TrimSpace(id)
			if id == "" || strings.Contains(id, "*") {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			caps.Models = append(caps.Models, OrangeIQModel{ID: id, DisplayName: id, ReasoningEfforts: claude.EffortLevelsForModel(account.GetMappedModel(id))})
		}
		caps.ModelSource = "local_catalog"
	default:
		caps.Supported = false
		caps.Reason = "unsupported_account_type"
	}
	return caps, nil
}

func orangeIQOpenAIEfforts(model string) []string {
	levels := make([]string, 0, len(orangeIQEffortLevels))
	for _, effort := range orangeIQEffortLevels {
		if _, err := OrangeIQNormalizeEffort(PlatformOpenAI, model, effort); err == nil {
			levels = append(levels, effort)
		}
	}
	return levels
}

func orangeIQAccountUnavailable(account *Account, now time.Time) string {
	if account == nil {
		return "account_not_found"
	}
	if account.Status != StatusActive {
		return "account_not_active"
	}
	if account.ExpiresAt != nil && !account.ExpiresAt.After(now) {
		return "account_expired"
	}
	if account.IsSyntheticUITest() || account.ParentAccountID != nil || account.IsCredentialShadow() {
		return "unsupported_account_type"
	}
	if account.IsOpenAI() {
		if account.Type != AccountTypeOAuth && account.Type != AccountTypeAPIKey {
			return "unsupported_account_type"
		}
		if account.IsOpenAIPersonalAccessToken() || account.IsOpenAIAgentIdentity() {
			return "unsupported_account_type"
		}
		return ""
	}
	if account.Platform == PlatformAnthropic && (account.Type == AccountTypeOAuth || account.Type == AccountTypeAPIKey) {
		return ""
	}
	return "unsupported_account_type"
}

// RunOrangeIQTest executes one fixed account request. It does not use scheduler selection or retry another account.
func RunOrangeIQTest(parent context.Context, tests *AccountTestService, concurrency *ConcurrencyService, input OrangeIQTestInput) (*OrangeIQTestResult, error) {
	normalized, err := orangeIQNormalizeInput(input)
	if err != nil {
		return nil, err
	}
	if tests == nil || tests.accountRepo == nil || tests.httpUpstream == nil || concurrency == nil {
		return nil, errors.New("iq test service unavailable")
	}
	ctx, cancel := context.WithTimeout(parent, orangeIQTestRunTimeout)
	defer cancel()
	account, err := tests.accountRepo.GetByID(ctx, normalized.AccountID)
	if err != nil {
		return nil, errors.New("account not found")
	}
	if reason := orangeIQAccountUnavailable(account, time.Now()); reason != "" {
		return nil, fmt.Errorf("account cannot be tested: %s", reason)
	}
	if !account.IsModelSupported(normalized.Model) {
		return nil, errors.New("model is not supported by this account")
	}
	upstreamModel := orangeAccountTestModel(account, normalized.Model)
	if account.IsOpenAI() && IsGPTImageGenerationModel(upstreamModel) {
		return nil, errors.New("IQ test requires a text model")
	}
	effort, err := OrangeIQNormalizeEffort(account.Platform, upstreamModel, normalized.ReasoningEffort)
	if err != nil {
		return nil, err
	}
	select {
	case orangeIQTestSlots <- struct{}{}:
		defer func() { <-orangeIQTestSlots }()
	default:
		return nil, errors.New("iq test capacity is busy")
	}
	if !normalized.slotAlreadyHeld {
		slot, err := concurrency.AcquireAccountSlot(ctx, account.ID, account.Concurrency)
		if err != nil {
			return nil, errors.New("account concurrency slot unavailable")
		}
		if slot == nil || !slot.Acquired {
			return nil, errors.New("account is at its concurrency limit")
		}
		if slot.ReleaseFunc != nil {
			defer slot.ReleaseFunc()
		}
	}

	observation := &orangeIQUpstreamObservation{cancel: cancel}
	probe := orangeIQNewProbe(tests, orangeIQObservingUpstream{delegate: tests.httpUpstream, observation: observation})
	writer := &orangeIQTestRecorder{ResponseRecorder: httptest.NewRecorder(), cancel: cancel}
	ginCtx, _ := gin.CreateTestContext(writer)
	ginCtx.Request = (&http.Request{Header: make(http.Header)}).WithContext(ctx)
	ginCtx.Set(accountTestBackgroundKey, true)
	orangeIQSetEffort(ginCtx, effort)

	prompt := normalized.Prompt
	if normalized.AppendAnswerOnly {
		prompt = strings.TrimRight(prompt, "\n") + orangeIQAnswerSuffix
	}
	started := time.Now()
	testErr := probe.TestAccountConnection(ginCtx, account.ID, normalized.Model, prompt, AccountTestModeDefault)
	finished := time.Now()
	answer, eventError, eventComplete := orangeIQParseTestEvents(writer.Body.Bytes())
	requestBody, responseBody, upstreamStatus, overflow, attemptCount, firstRequestAt := observation.snapshot()
	sentModel, sentEffort := orangeIQRequestModelAndEffort(requestBody)
	// Orange 特有：仅内置糖果题使用严格判分，保留自定义题的兼容规则。
	fixedCandy := orangeIsFixedCandy(normalized)
	completion := orangeIQVerifyCompletion(responseBody, account.Platform, fixedCandy)
	result := &OrangeIQTestResult{
		AccountID: account.ID, AccountName: account.Name, Platform: account.Platform,
		RequestedModel: normalized.Model, SentModel: sentModel, ReportedModel: completion.reportedModel,
		RequestedEffort: normalized.ReasoningEffort, SentEffort: sentEffort,
		MatchMode: normalized.MatchMode, AppendAnswerOnly: normalized.AppendAnswerOnly,
		JudgmentVersion: OrangeIQJudgmentVersion, AttemptCount: attemptCount,
		Status: "failed", AnswerText: answer, ExpectedAnswer: normalized.ExpectedAnswer,
		Verdict: OrangeIQVerdictUnknown, StartedAt: started, FinishedAt: finished,
		LatencyMS:      finished.Sub(started).Milliseconds(),
		firstRequestAt: firstRequestAt,
	}
	if writer.overflow || overflow {
		result.ErrorCode, result.ErrorMessage = "output_too_large", "上游回答超过 2 MiB，已停止读取。"
		return result, nil
	}
	if parent.Err() != nil {
		result.Status, result.ErrorCode, result.ErrorMessage = "cancelled", "cancelled", "本次请求已取消。"
		return result, nil
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		result.ErrorCode, result.ErrorMessage = "timeout", "上游请求超时。"
		return result, nil
	}
	if upstreamStatus != http.StatusOK {
		result.ErrorCode, result.ErrorMessage = orangeIQStatusError(upstreamStatus)
		return result, nil
	}
	// Orange 特有：账号测试将无文本视为失败。判题仍按原始响应区分拒答、截断和空回答。
	noText := strings.TrimSpace(answer) == "" && eventError == testErrString(testErr) &&
		(eventError == "Responses test finished without text output" || eventError == "Chat Completions test finished without text output")
	if !noText && (testErr != nil || eventError != "") {
		result.ErrorCode, result.ErrorMessage = orangeIQExecutionError(testErr, eventError)
		return result, nil
	}
	if completion.refused || orangeIQLooksLikeRefusal(answer) {
		result.ErrorCode, result.ErrorMessage = "refused", "模型拒绝回答，无法判题。"
		return result, nil
	}
	var judgment OrangeIQJudgment
	if fixedCandy {
		result.JudgmentVersion = "orange-candy-21-v1"
		if eventComplete && completion.complete {
			judgment = orangeJudgeFixedCandy(answer)
		}
	} else {
		judgment = JudgeOrangeIQAnswer(answer, normalized.ExpectedAnswer, normalized.MatchMode)
		if orangeIQApplyDetectedAnswer(result, judgment, eventComplete, completion.complete) {
			return result, nil
		}
	}
	if (!eventComplete && !noText) || !completion.complete {
		result.ErrorCode, result.ErrorMessage = "incomplete_response", "未观察到可靠的上游完整结束标记，无法判题。"
		if completion.truncated {
			result.ErrorCode, result.ErrorMessage = "truncated", "上游输出达到长度限制，无法判题。"
		}
		return result, nil
	}
	if strings.TrimSpace(answer) == "" {
		result.ErrorCode, result.ErrorMessage = "empty_answer", "上游返回空回答。"
		return result, nil
	}
	result.Status = "completed"
	result.Verdict = judgment.Verdict
	result.ExtractedAnswer = judgment.Extracted
	result.JudgmentReason = judgment.Reason
	result.MatchedBy = judgment.MatchedBy
	result.CompletionVerified = true
	return result, nil
}

func orangeIQApplyDetectedAnswer(result *OrangeIQTestResult, judgment OrangeIQJudgment, eventComplete, upstreamComplete bool) bool {
	if result == nil || judgment.Verdict != OrangeIQVerdictCorrect {
		return false
	}
	result.Status = "completed"
	result.Verdict = judgment.Verdict
	result.ExtractedAnswer = judgment.Extracted
	result.JudgmentReason = judgment.Reason
	result.MatchedBy = judgment.MatchedBy
	result.CompletionVerified = eventComplete && upstreamComplete
	if !result.CompletionVerified {
		result.ErrorCode = "answer_detected_in_incomplete_response"
		result.ErrorMessage = "检测到标准答案；上游回答虽未完整结束，本次仍按要求计为正确。"
	}
	return true
}

func orangeIQNormalizeInput(input OrangeIQTestInput) (OrangeIQTestInput, error) {
	input.Model = strings.TrimSpace(input.Model)
	input.Prompt = strings.TrimSpace(input.Prompt)
	input.ExpectedAnswer = strings.TrimSpace(input.ExpectedAnswer)
	input.MatchMode = strings.TrimSpace(input.MatchMode)
	if (input.AccountID <= 0 && input.GroupID <= 0) || (input.AccountID > 0 && input.GroupID > 0) || input.Model == "" || len(input.Model) > 200 || input.Prompt == "" || input.ExpectedAnswer == "" {
		return input, errors.New("group or account target, model, prompt and expected answer are required")
	}
	if !utf8.ValidString(input.Prompt) || utf8.RuneCountInString(input.Prompt)+boolRuneCount(input.AppendAnswerOnly, orangeIQAnswerSuffix) > OrangeIQTestPromptLimit {
		return input, errors.New("prompt exceeds the 8192 character limit")
	}
	if !utf8.ValidString(input.ExpectedAnswer) || utf8.RuneCountInString(input.ExpectedAnswer) > orangeIQTestAnswerLimit {
		return input, errors.New("expected answer exceeds the 1000 character limit")
	}
	if input.MatchMode == "" {
		input.MatchMode = "integer"
	}
	if input.MatchMode != "integer" && input.MatchMode != "text" {
		return input, errors.New("unsupported match mode")
	}
	return input, nil
}

func boolRuneCount(enabled bool, value string) int {
	if !enabled {
		return 0
	}
	return utf8.RuneCountInString(value)
}

func orangeIQNewProbe(source *AccountTestService, upstream HTTPUpstream) *AccountTestService {
	probe := NewAccountTestService(
		orangeIQReadOnlyAccountRepository{AccountRepository: source.accountRepo},
		source.geminiTokenProvider,
		source.claudeTokenProvider,
		source.grokTokenProvider,
		source.antigravityGatewayService,
		upstream,
		source.cfg,
		source.tlsFPProfileService,
	)
	probe.SetSettingService(source.settingService)
	probe.SetPluginManager(source.pluginManager)
	probe.SetOpenAIGatewayService(source.openaiGatewayService)
	return probe
}

type orangeIQTestRecorder struct {
	*httptest.ResponseRecorder
	cancel   context.CancelFunc
	overflow bool
}

func (w *orangeIQTestRecorder) Write(data []byte) (int, error) {
	if w.overflow {
		return 0, errOrangeIQOutputLimit
	}
	if w.Body.Len()+len(data) > orangeIQCaptureLimit {
		w.overflow = true
		if w.cancel != nil {
			w.cancel()
		}
		return 0, errOrangeIQOutputLimit
	}
	return w.ResponseRecorder.Write(data)
}

func (w *orangeIQTestRecorder) WriteString(value string) (int, error) {
	return w.Write([]byte(value))
}

func orangeIQParseTestEvents(raw []byte) (answer, errorMessage string, complete bool) {
	var text strings.Builder
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		var event TestEvent
		if json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(line, "data:"))), &event) != nil {
			continue
		}
		switch event.Type {
		case "content":
			_, _ = text.WriteString(event.Text)
		case "error":
			errorMessage = event.Error
		case "test_complete":
			complete = event.Success
		}
	}
	return text.String(), errorMessage, complete
}

func orangeIQStatusError(status int) (string, string) {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return "authentication_failed", "上游认证失败。"
	case http.StatusTooManyRequests:
		return "rate_limited", "上游请求频率或额度受限。"
	case 0:
		return "request_failed", "未能建立上游请求。"
	default:
		return "upstream_error", fmt.Sprintf("上游返回 HTTP %d。", status)
	}
}

func orangeIQExecutionError(testErr error, eventMessage string) (string, string) {
	if errors.Is(testErr, context.DeadlineExceeded) {
		return "timeout", "上游请求超时。"
	}
	if errors.Is(testErr, context.Canceled) {
		return "cancelled", "本次请求已取消。"
	}
	message := strings.ToLower(testErrString(testErr) + " " + eventMessage)
	switch {
	case strings.Contains(message, "refus") || strings.Contains(message, "拒绝"):
		return "refused", "模型拒绝回答，无法判题。"
	case strings.Contains(message, "timeout") || strings.Contains(message, "deadline"):
		return "timeout", "上游请求超时。"
	default:
		return "request_failed", "上游请求执行失败，无法判题。"
	}
}

func testErrString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func orangeIQLooksLikeRefusal(answer string) bool {
	lower := strings.ToLower(strings.TrimSpace(answer))
	for _, marker := range []string{"i cannot help", "i can't help", "i cannot answer", "i'm unable to", "我无法回答", "我不能回答", "无法协助", "不能协助"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

var _ io.Writer = (*orangeIQTestRecorder)(nil)
