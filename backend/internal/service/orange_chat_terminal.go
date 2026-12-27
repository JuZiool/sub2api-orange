package service

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// Orange 特有：取消及不明原因的中止同样可能携带计量。只在终态有汇总时覆盖已去重的搜索次数。
func orangeChatTerminalSearchCount(grok bool, prior int, payload []byte) int {
	if grok {
		if n, ok := grokSearchCountFromUsage(gjson.GetBytes(payload, "response.usage")); ok {
			return n
		}
	}
	return prior
}

func orangeChatInterruptedResult(c *gin.Context, account *Account, resp *http.Response, usage OpenAIUsage,
	payload []byte, model, billingModel, upstreamModel string, start time.Time) *OpenAIForwardResult {
	result := &OpenAIForwardResult{
		RequestID: resp.Header.Get("x-request-id"), UpstreamHeaders: resp.Header, Usage: usage,
		Model: model, BillingModel: billingModel, UpstreamModel: upstreamModel, Duration: time.Since(start),
		UpstreamResponseModel:         observedUpstreamResponseModel(c),
		UpstreamResponseModelConflict: observedUpstreamResponseModelConflict(c),
		UpstreamResponseServiceTier:   observedUpstreamResponseServiceTier(c),
	}
	if account != nil && account.IsGrok() {
		result.SearchCount = countGrokNativeSearchCallsFromJSONBytes(payload)
	}
	return result
}

// orangeChatTerminalError 只标识转换层新判定的异常终止，不改变上游原有错误的计费规则。
type orangeChatTerminalError struct{ message string }

func (e *orangeChatTerminalError) Error() string { return e.message }

func orangeChatPreserveBillingMetadata(err error) bool {
	var terminalErr *orangeChatTerminalError
	return err == nil || errors.As(err, &terminalErr)
}

// orangeChatTerminal 仅检查 Chat 出口的 Responses 终止事件。failed 交还网关原有的
// 上游错误流程；取消和没有明确原因的未完成单独报错，不切号、不回放工具调用。
func orangeChatTerminal(c *gin.Context, eventType string, response *apicompat.ResponsesResponse, disconnected bool) (failed bool, err error) {
	eventType = strings.TrimSpace(eventType)
	if eventType == "" {
		return false, nil
	}
	status := ""
	if response != nil {
		status = strings.TrimSpace(response.Status)
	}
	var message string
	switch {
	case eventType == "error" || eventType == "response.failed" || status == "failed":
		return true, nil
	case eventType == "response.cancelled" || eventType == "response.canceled" || status == "cancelled" || status == "canceled":
		message = "Upstream response was cancelled"
	case response == nil:
		message = "Upstream stream ended without a terminal response event"
	case (eventType == "response.incomplete" || status == "incomplete") && response.IncompleteDetails.ChatFinishReason() == "":
		message = "Upstream response was incomplete without a recognized reason"
	default:
		return false, nil
	}
	// 原始终止帧可能含有完整回答、推理或工具参数。只记录和回写固定的错误分类。
	setOpsUpstreamError(c, http.StatusBadGateway, message, "")
	if !disconnected {
		writeChatCompletionsError(c, http.StatusBadGateway, "upstream_error", message)
	}
	return false, &orangeChatTerminalError{message: message}
}
