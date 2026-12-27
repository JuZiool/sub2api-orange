//go:build unit

package service

import (
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOrangeSignedHistorySurvivesTargetChange(t *testing.T) {
	var req apicompat.ChatCompletionsRequest
	require.NoError(t, json.Unmarshal([]byte(orangeChatHistoryBody), &req))
	req.Messages[1].ReasoningDetails = json.RawMessage("[" + thinkingDetailJSON + "]")
	req.MaxTokens = new(8)
	before, err := json.Marshal(req)
	require.NoError(t, err)

	const model = "claude-opus-5-5"
	signed, err := orangeChatHistoryWithOptions(&req, orangeDropChatReasoning(nil, model, APIProtocolAnthropic), apicompat.ChatCompletionsToResponsesOptions{
		MinOutputTokens:         32,
		ReplayAnthropicThinking: chatReplaysAnthropicThinking(model),
	})
	require.NoError(t, err)
	require.Equal(t, 32, *signed.MaxOutputTokens)
	require.NotContains(t, string(signed.Input), "PRIVATE-")
	items := gjson.ParseBytes(signed.Input).Array()
	require.Len(t, items, 7)
	require.Equal(t, "reasoning", items[1].Get("type").String())
	require.Equal(t, gjson.Get(thinkingDetailJSON, "data").String(), items[1].Get("encrypted_content").String())
	require.Equal(t, "function_call", items[2].Get("type").String())
	require.Equal(t, "call_1", items[2].Get("call_id").String())
	require.Equal(t, "function_call_output", items[3].Get("type").String())
	require.Equal(t, "call_1", items[3].Get("call_id").String())

	// 同一份历史重试到要求推理回传的目标时，保留原始文本，不发送 Claude 签名。
	retry, err := orangeChatHistoryToResponses(nil, &req, orangeDropChatReasoning(nil, "deepseek-v4-pro", APIProtocolAnthropic))
	require.NoError(t, err)
	require.Contains(t, string(retry.Input), "PRIVATE-A")
	require.NotContains(t, string(retry.Input), "encrypted_content")
	after, err := json.Marshal(req)
	require.NoError(t, err)
	require.Equal(t, before, after)
}
