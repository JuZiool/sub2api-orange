package service

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// Orange 特有：异常终止时优先采用上游汇总，包括明确的零。无汇总时，缓冲读取器
// 可能已从前面的事件补齐空 output，只计明确完成的搜索，并沿用流式去重规则。
func orangeChatTerminalSearchCount(prior int, seen map[string]struct{}, payload []byte, response *apicompat.ResponsesResponse) int {
	for _, path := range []string{"response.usage", "usage"} {
		if n, ok := grokSearchCountFromUsage(gjson.GetBytes(payload, path)); ok {
			return n
		}
	}
	if response == nil || len(response.Output) == 0 {
		return prior
	}
	var completed []apicompat.ResponsesOutput
	for _, item := range response.Output {
		if item.Status == "completed" && item.Type != "message" && item.Type != "reasoning" {
			completed = append(completed, apicompat.ResponsesOutput{Type: item.Type, ID: item.ID, CallID: item.CallID, Name: item.Name})
		}
	}
	if len(completed) == 0 {
		return prior
	}
	body, err := json.Marshal(gin.H{"output": completed})
	if err != nil {
		return prior
	}
	return prior + countGrokNativeSearchCallsInSSEDataDedup(body, seen)
}

func orangeChatInterruptedResult(c *gin.Context, account *Account, resp *http.Response, usage OpenAIUsage,
	payload []byte, response *apicompat.ResponsesResponse, model, billingModel, upstreamModel string,
	start time.Time, imageCounter *openAIImageOutputCounter) *OpenAIForwardResult {
	result := &OpenAIForwardResult{
		RequestID: resp.Header.Get("x-request-id"), UpstreamHeaders: resp.Header, Usage: usage,
		Model: model, BillingModel: billingModel, UpstreamModel: upstreamModel, Duration: time.Since(start),
		UpstreamResponseModel:         observedUpstreamResponseModel(c),
		UpstreamResponseModelConflict: observedUpstreamResponseModelConflict(c),
		UpstreamResponseServiceTier:   observedUpstreamResponseServiceTier(c),
	}
	// Orange 特有：异常终止也保留上游已完成的图片，未产图时不改变结果。
	applyOpenAIImageOutputsToResult(result, imageCounter)
	if account != nil && account.IsGrok() {
		result.SearchCount = orangeChatTerminalSearchCount(0, make(map[string]struct{}), payload, response)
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
