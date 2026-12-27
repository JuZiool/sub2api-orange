package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/antigravity"
	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// Orange 特有：只在 Antigravity 的 Chat / Responses 入口跟踪上游终态。
// 原生 Messages 继续使用自身的工具优先级和流结束约定。
type orangeAntigravityCompatTerminal struct {
	stop    string
	failure error
	usage   *ClaudeUsage
	delta   *apicompat.AnthropicStreamEvent
	stopped bool
}

func (t *orangeAntigravityCompatTerminal) done() bool {
	return t != nil && (t.stop != "" || t.failure != nil)
}

// [DONE] 只结束读取，不代替首候选的 finishReason。
func orangeAntigravityDoneLine(line string) bool {
	payload, ok := extractOpenAISSEDataLine(line)
	return ok && strings.TrimSpace(payload) == "[DONE]"
}

// observe 在用量累计之后、转换之前执行。首个终态之后仅继续记账，避免重复输出。
func (t *orangeAntigravityCompatTerminal) observe(raw []byte, usage *ClaudeUsage) (skip bool) {
	if t == nil {
		return false
	}
	t.usage = usage
	if t.done() {
		return true
	}
	if !geminiPayloadMayCarrySignal(raw) || !gjson.ValidBytes(raw) {
		return false
	}
	if sig, ok := detectGeminiResponseSignal(raw); ok {
		switch sig.Kind {
		case geminiSignalError:
			t.failure = errors.New("upstream returned an error event")
			return true
		case geminiSignalContentFilter, geminiSignalPromptBlocked:
			t.stop = "refusal"
			return false
		}
	}
	inner, _ := unwrapGeminiResponse(raw)
	switch strings.ToUpper(strings.TrimSpace(gjson.GetBytes(inner, "candidates.0.finishReason").String())) {
	case "", "FINISH_REASON_UNSPECIFIED":
		return false
	case "STOP":
		t.stop = "end_turn"
	case "MAX_TOKENS":
		t.stop = "max_tokens"
	case "MALFORMED_FUNCTION_CALL":
		t.failure = antigravity.ErrMalformedFunctionCall
	default:
		t.failure = errors.New("upstream returned an invalid finish reason")
	}
	return t.failure != nil
}

func (t *orangeAntigravityCompatTerminal) explicitStop(event *apicompat.AnthropicStreamEvent) bool {
	return event.Type == "message_delta" && (t.stop == "refusal" || t.stop == "max_tokens")
}

func (s *antigravityCompatStreamSession) orangeProcessAntigravityLine(line string) []byte {
	payload, ok := extractOpenAISSEDataLine(line)
	if ok && s.orangeTerminal.observe([]byte(payload), s.cumulativeUsage) {
		return nil
	}
	// 中间帧的未指定枚举不能让共用处理器提前发出 message_stop。
	if ok && !s.orangeTerminal.done() && strings.Contains(payload, `"finishReason"`) {
		path := "candidates.0.finishReason"
		if gjson.Get(payload, "response").IsObject() {
			path = "response." + path
		}
		if cleaned, err := sjson.Delete(payload, path); err == nil {
			line = "data: " + cleaned
		}
	}
	return s.processor.ProcessLine(line)
}

// 先改正同帧工具调用覆盖 MAX_TOKENS 的问题，只暂存两个终止事件，
// 让后续独立 usageMetadata 帧仍可进入同一个客户端用量块。
func (s *antigravityCompatStreamSession) orangeEmitAntigravityEvent(event apicompat.AnthropicStreamEvent) {
	t := &s.orangeTerminal
	switch event.Type {
	case "message_delta":
		if event.Delta != nil && t.explicitStop(&event) {
			event.Delta.StopReason = t.stop
		}
		t.delta = &event
	case "message_stop":
		t.stopped = true
	case "error":
		t.failure = errors.New("upstream conversion failed")
	default:
		s.emitOrBuffer(event)
	}
}

func orangeAntigravityCompatUsage(u *ClaudeUsage) *apicompat.AnthropicUsage {
	return &apicompat.AnthropicUsage{
		InputTokens: u.InputTokens, OutputTokens: u.OutputTokens,
		CacheCreationInputTokens: u.CacheCreationInputTokens, CacheReadInputTokens: u.CacheReadInputTokens,
	}
}

func (s *antigravityCompatStreamSession) orangePartialUsage() *antigravityStreamResult {
	if !s.hasMeaningfulData() || !s.cumulativeUsage.hasObservedTokens() {
		return nil
	}
	*s.usage = *s.cumulativeUsage
	return s.result(s.writer.Disconnected())
}

func (svc *AntigravityGatewayService) orangeFinishAntigravityStream(s *antigravityCompatStreamSession) (*antigravityStreamResult, error) {
	if s.writer.Disconnected() || (s.c.Request != nil && errors.Is(s.c.Request.Context().Err(), context.Canceled)) {
		return s.collectResult(true), nil
	}
	t := &s.orangeTerminal
	if t.stop != "" && t.failure == nil && t.stopped && t.delta != nil {
		if s.cumulativeUsage != nil {
			t.delta.Usage = orangeAntigravityCompatUsage(s.cumulativeUsage)
		}
		s.emitOrBuffer(*t.delta)
		s.emitOrBuffer(apicompat.AnthropicStreamEvent{Type: "message_stop"})
		if s.hasMeaningfulData() {
			return s.finish()
		}
	}
	if !s.hasMeaningfulData() {
		if t.failure != nil && !s.preContentKeepaliveSent {
			return nil, svc.mapAntigravityCompatCollectionError(s.c, t.failure)
		}
		return handleAntigravityCompatEmptyStream(s.c, s)
	}
	// 缺真实终态时不调用 processor.Finish / adapter.Finalize，防止半截工具被标为可执行。
	code, err := "stream_incomplete", t.failure
	if err == nil {
		err = errors.New("upstream stream ended without a terminal event")
	} else {
		code = "upstream_error"
	}
	MarkOpsStreamError(s.c, code, err.Error(), http.StatusBadGateway)
	writeAntigravityCompatStreamError(s.c, s.adapter, s.writer, code)
	return s.orangePartialUsage(), err
}

func orangeAntigravityHasPartialUsage(result *antigravityStreamResult, err error) bool {
	var failover *UpstreamFailoverError
	return result != nil && result.usage.hasObservedTokens() &&
		!errors.As(err, &failover) && !IsAntigravityCompatCommittedNoContent(err)
}

// 聚合时 lastWithParts 可能早于最后一个终止帧和用量帧，独立恢复两者。
func (s *AntigravityGatewayService) orangeCollectAntigravityCompat(c *gin.Context, resp *http.Response, start time.Time, model string) ([]byte, *antigravityStreamResult, error) {
	var t orangeAntigravityCompatTerminal
	body, result, err := s.collectClaudeStreamResponseObserved(c, resp, start, model, &t)
	if err != nil {
		partial := &antigravityStreamResult{usage: t.usage}
		if orangeAntigravityHasPartialUsage(partial, err) && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			return nil, partial, err
		}
		return nil, nil, err
	}
	if t.failure != nil {
		return nil, result, t.failure
	}
	if t.stop == "" {
		return nil, result, errors.New("upstream stream ended without a terminal event")
	}
	if t.stop != "end_turn" {
		body, err = sjson.SetBytes(body, "stop_reason", t.stop)
		if err != nil {
			return nil, result, err
		}
	}
	if t.usage != nil {
		body, err = sjson.SetBytes(body, "usage", orangeAntigravityCompatUsage(t.usage))
	}
	return body, result, err
}
