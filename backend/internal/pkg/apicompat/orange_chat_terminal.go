package apicompat

import "strings"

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
