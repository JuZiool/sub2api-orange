package apicompat

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOrangeChatTerminalFinishReason(t *testing.T) {
	for _, tc := range []struct {
		name, status, reason, wantText, wantTool string
	}{
		{"normal", "completed", "", "stop", "tool_calls"},
		{"absent status", "", "unknown", "stop", "tool_calls"},
		{"blank status", " ", "", "stop", "tool_calls"},
		{"padded status", " completed ", "", "stop", "tool_calls"},
		{"cancelled with tool", "cancelled", "", "stop", "stop"},
		{"unknown incomplete", "incomplete", "unknown", "stop", "stop"},
		{"missing status with filter", "", " content_filter ", "content_filter", "content_filter"},
		{"unknown reason", "completed", "unknown", "stop", "tool_calls"},
		{"completed at limit", "completed", "max_output_tokens", "length", "length"},
		{"completed with filter", "completed", "content_filter", "content_filter", "content_filter"},
		{"incomplete at limit", "incomplete", "max_output_tokens", "length", "length"},
		{"incomplete with filter", "incomplete", "content_filter", "content_filter", "content_filter"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := &ResponsesResponse{Status: tc.status, Usage: &ResponsesUsage{InputTokens: 7, OutputTokens: 3}}
			if tc.reason != "" {
				resp.IncompleteDetails = &ResponsesIncompleteDetails{Reason: tc.reason}
			}
			for _, withTool := range []bool{false, true} {
				state := NewResponsesEventToChatState()
				state.IncludeUsage = true
				want := tc.wantText
				if withTool {
					want = tc.wantTool
					resp.Output = []ResponsesOutput{{Type: "function_call", Name: "lookup", CallID: "call_1"}}
					ResponsesEventToChatChunks(&ResponsesStreamEvent{
						Type: "response.output_item.added", Item: &resp.Output[0],
					}, state)
				}
				chat := ResponsesToChatCompletions(resp, "gpt-5.5")
				require.Equal(t, want, chat.Choices[0].FinishReason)
				chunks := ResponsesEventToChatChunks(&ResponsesStreamEvent{Type: "response.done", Response: resp}, state)
				require.Len(t, chunks, 2)
				require.Equal(t, want, *chunks[0].Choices[0].FinishReason)
				require.Equal(t, chat.Usage, chunks[1].Usage)
				require.Empty(t, FinalizeResponsesChatStream(state))
			}
		})
	}
}
