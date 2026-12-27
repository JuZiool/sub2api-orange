package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// Orange 特有：仅在 Gemini 的 OpenAI 兼容入口跟踪真实终态。
// 内容、结束原因和用量可能分别位于三帧，不能用最后一个有正文的对象判断成功。
type orangeGeminiCompatTerminal struct {
	stop    string
	failure *anthropicCompatStreamFailure
	tools   orangeCompatToolTerminal
}

// 已确认终态后仅保留尾部用量，重复内容不再下发或存入历史。
func (t *orangeGeminiCompatTerminal) consume(raw []byte, counters *geminiUsageCounters, usage **ClaudeUsage) bool {
	if t.stop != "" || t.failure != nil {
		if u := counters.observe(raw); u != nil {
			*usage = u
		}
		return true
	}
	t.observe(raw)
	return false
}

func (t *orangeGeminiCompatTerminal) acceptTailError(err error) bool {
	return err != nil && t != nil && t.stop != "" && !errors.Is(err, context.Canceled)
}

// 聚合失败时只结算确实收到的用量，不触发重复转发，也不把未交付的图片计为成功。
func (s *GeminiMessagesCompatService) orangeGeminiCollectionFailed(c *gin.Context, protocol geminiOpenAIProtocol,
	account *Account, resp *http.Response, id, model, mapped string, start time.Time, effort *string,
	usage *ClaudeUsage, readErr error) (*ForwardResult, error) {
	if errors.Is(readErr, context.Canceled) || (c.Request != nil && c.Request.Context().Err() != nil) {
		return nil, context.Canceled
	}
	err := s.writeGeminiOpenAIError(c, protocol, http.StatusBadGateway, "upstream_error", "Failed to read upstream stream")
	if !usage.hasObservedTokens() {
		return nil, err
	}
	return &ForwardResult{
		RequestID: id, UpstreamHeaders: resp.Header, Usage: *usage, Model: model, UpstreamModel: mapped,
		Duration: time.Since(start), ReasoningEffort: effort, UpstreamPriceMultiplier: VertexUpstreamPriceMultiplier(account, mapped, ""),
	}, err
}

func (t *orangeGeminiCompatTerminal) observe(raw []byte) {
	if t.stop != "" || t.failure != nil || !geminiPayloadMayCarrySignal(raw) || !gjson.ValidBytes(raw) {
		return
	}
	if signal, ok := detectGeminiResponseSignal(raw); ok {
		switch signal.Kind {
		case geminiSignalError:
			// 不把供应商错误信封内的请求内容发给客户端。
			t.failure = &anthropicCompatStreamFailure{
				err:     errors.New("Gemini returned an upstream error event"),
				errType: "upstream_error", message: "Gemini returned an upstream error event",
			}
			return
		case geminiSignalContentFilter, geminiSignalPromptBlocked:
			t.stop = "refusal"
			return
		}
	}
	reason := strings.ToUpper(strings.TrimSpace(geminiPrimaryCandidate(raw).Get("finishReason").String()))
	switch reason {
	case "", "FINISH_REASON_UNSPECIFIED":
		return
	case "STOP", "MAX_TOKENS":
		t.stop = mapGeminiFinishReasonToClaudeStopReason(reason)
	default:
		t.failure = &anthropicCompatStreamFailure{
			err:     fmt.Errorf("Gemini returned an incomplete response (%s)", truncateString(reason, 64)),
			errType: "stream_incomplete", message: "Gemini returned an incomplete response",
		}
	}
}

func (t *orangeGeminiCompatTerminal) stopReason(tool bool) string {
	if t.stop == "end_turn" && tool {
		return "tool_use"
	}
	return t.stop
}

// 缺少终止信号与达到上限使用不同的协议结果。已有正常终态后的 EOF 不再发送错误。
func (t *orangeGeminiCompatTerminal) incomplete() *anthropicCompatStreamFailure {
	if t.failure != nil {
		return t.failure
	}
	if t.stop != "" {
		return nil
	}
	return &anthropicCompatStreamFailure{
		err:     errors.New("stream usage incomplete: missing Gemini terminal event"),
		errType: "stream_incomplete", message: "Upstream stream ended without a terminal event",
	}
}

func (t *orangeGeminiCompatTerminal) abort(c *gin.Context, state *apicompat.AnthropicEventToResponsesState, restorer *apicompat.ResponsesClientToolStreamRestorer, result *geminiStreamResult, readErr error) (*geminiStreamResult, error) {
	if errors.Is(readErr, context.Canceled) || (c.Request != nil && c.Request.Context().Err() != nil) {
		if result.usage.hasObservedTokens() {
			result.clientDisconnect = true
			return result, nil
		}
		if readErr == nil {
			readErr = c.Request.Context().Err()
		}
		return nil, readErr
	}
	failure := t.incomplete()
	if readErr != nil {
		failure = &anthropicCompatStreamFailure{err: fmt.Errorf("stream read error: %w", readErr), errType: "stream_read_error", message: "Upstream stream disconnected"}
	}
	if restorer == nil {
		writeAnthropicCompatCCStreamFailure(c, failure)
	} else {
		writeAnthropicCompatResponsesStreamFailure(c, state, restorer, failure)
	}
	if !result.usage.hasObservedTokens() {
		return nil, failure.err
	}
	return result, failure.err
}

// 聚合器保留最后一个有正文的对象，真实终止帧中的原因优先于其中的工具调用。
func (t *orangeGeminiCompatTerminal) apply(response *apicompat.ResponsesResponse) {
	var reason string
	switch t.stop {
	case "max_tokens":
		reason = "max_output_tokens"
	case "refusal":
		reason = "content_filter"
	default:
		return
	}
	response.Status = "incomplete"
	response.IncompleteDetails = &apicompat.ResponsesIncompleteDetails{Reason: reason}
	orangeMarkIncompleteTools(response)
}
