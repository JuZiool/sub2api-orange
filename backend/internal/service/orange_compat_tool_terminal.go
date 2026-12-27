package service

import "github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"

// Orange 特有：Gemini 和 Antigravity 的工具块可以先于上游终态结束。
// 只延后工具的两个 done 事件，正文和参数增量照常下发。仅正常完成才允许执行工具。
type orangeCompatToolTerminal struct {
	pending []apicompat.ResponsesStreamEvent
}

func (t *orangeCompatToolTerminal) filter(events []apicompat.ResponsesStreamEvent) []apicompat.ResponsesStreamEvent {
	out := events[:0]
	for _, event := range events {
		switch {
		case event.Type == "response.function_call_arguments.done",
			event.Type == "response.output_item.done" && event.Item != nil && event.Item.Type == "function_call":
			t.pending = append(t.pending, event)
			continue
		case event.Type == "response.completed":
			// 转换器的终态事件在本批最后，按实际发送顺序补齐序号。
			for i, done := range t.pending {
				done.SequenceNumber = event.SequenceNumber - len(t.pending) + i
				out = append(out, done)
			}
			t.pending = nil
		case event.Type == "response.incomplete":
			orangeMarkIncompleteTools(event.Response)
		}
		event.SequenceNumber -= len(t.pending)
		out = append(out, event)
	}
	return out
}

func orangeMarkIncompleteTools(response *apicompat.ResponsesResponse) *apicompat.ResponsesResponse {
	if response != nil && response.Status == "incomplete" {
		for i := range response.Output {
			if response.Output[i].Type == "function_call" {
				response.Output[i].Status = "incomplete"
			}
		}
	}
	return response
}
