package apicompat

import "strings"

// 即使上游报告 completed，明确的截断或过滤也优先于工具调用。
func orangeChatFinishReason(resp *ResponsesResponse, hasToolCalls bool, fallback string) string {
	if resp == nil {
		return fallback
	}
	if reason := resp.IncompleteDetails.ChatFinishReason(); reason != "" {
		return reason
	}
	if status := strings.TrimSpace(resp.Status); hasToolCalls && (status == "" || status == "completed") {
		return "tool_calls"
	}
	return fallback
}

// ChatFinishReason 只返回明确的 Chat 截断或过滤原因。空值由调用方结合终态判断。
func (details *ResponsesIncompleteDetails) ChatFinishReason() string {
	if details != nil {
		switch strings.TrimSpace(details.Reason) {
		case "max_output_tokens":
			return "length"
		case "content_filter":
			return "content_filter"
		}
	}
	return ""
}
