package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// Exercise the real Chat entry point, including SSE aggregation for JSON clients.
func orangeForwardChatTerminal(t *testing.T, stream bool, prompt, frames string) (*httptest.ResponseRecorder, *OpenAIForwardResult, error) {
	t.Helper()
	body := fmt.Sprintf(`{"model":"gpt-5.5","messages":[{"role":"user","content":%q}],"stream":%t}`, prompt, stream)
	return orangeForwardChatTerminalBody(t, body, frames)
}

func orangeForwardChatTerminalBody(t *testing.T, body, frames string) (*httptest.ResponseRecorder, *OpenAIForwardResult, error) {
	t.Helper()
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	upstream := &httpUpstreamRecorder{resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": {"text/event-stream"}},
		Body:       io.NopCloser(strings.NewReader(frames)),
	}}
	svc := &OpenAIGatewayService{httpUpstream: upstream}
	account := &Account{
		ID: 1, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Concurrency: 1,
		Credentials: map[string]any{"access_token": "test", "chatgpt_account_id": "test"},
	}
	result, err := svc.ForwardAsChatCompletions(context.Background(), c, account, []byte(body), "", "gpt-5.5")
	return rec, result, err
}

const orangeChatToolFrames = `data: {"type":"response.output_item.added","output_index":0,"item":{"type":"function_call","name":"lookup","call_id":"call_1"}}

data: {"type":"response.function_call_arguments.delta","output_index":0,"delta":"{"}

`

func TestOrangeChatTerminalReasons(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		event, status, reason, want string
	}{
		{"completed", "completed", "max_output_tokens", "length"},
		{"completed", "completed", "content_filter", "content_filter"},
		{"done", "completed", "max_output_tokens", "length"},
		{"done", "", "content_filter", "content_filter"},
		{"incomplete", "incomplete", "max_output_tokens", "length"},
		{"incomplete", "completed", "content_filter", "content_filter"},
		{"done", "", "unknown", "stop"},
	} {
		for _, tool := range []bool{false, true} {
			frames, output, want := "", "[]", tc.want
			if tool {
				frames = orangeChatToolFrames
				output = `[{"type":"function_call","call_id":"call_1","name":"lookup","arguments":"{}"}]`
				if tc.want == "stop" {
					want = "tool_calls"
					frames = strings.Replace(frames, `"delta":"{"`, `"delta":"{}"`, 1)
				}
			}
			frames += fmt.Sprintf("event: response.%s\n", tc.event) + fmt.Sprintf(
				`data: {"response":{"status":%q,"incomplete_details":{"reason":%q},"output":%s,"usage":{"input_tokens":7,"output_tokens":3}}}`,
				tc.status, tc.reason, output) + "\n\ndata: [DONE]\n\n"
			for _, stream := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/tool=%t/stream=%t", tc.event, tc.reason, tool, stream), func(t *testing.T) {
					rec, result, err := orangeForwardChatTerminal(t, stream, "hello", frames)
					require.NoError(t, err)
					require.NotNil(t, result)
					require.Equal(t, 3, result.Usage.OutputTokens)
					wire := rec.Body.String()
					if stream {
						require.Equal(t, 1, strings.Count(wire, `"finish_reason":"`))
						require.Contains(t, wire, `"finish_reason":"`+want+`"`)
						require.Equal(t, 1, strings.Count(wire, "data: [DONE]"))
						require.Equal(t, 1, strings.Count(wire, `"completion_tokens":3`))
					} else {
						require.Equal(t, want, gjson.Get(wire, "choices.0.finish_reason").String())
						require.EqualValues(t, 3, gjson.Get(wire, "usage.completion_tokens").Int())
					}
				})
			}
		}
	}
}

func TestOrangeChatTerminalErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, event, response string
		status                int
	}{
		{"missing reason", "response.incomplete", `"status":"incomplete"`, 502},
		{"empty reason", "response.done", `"status":"incomplete","incomplete_details":{}`, 502},
		{"unknown reason", "response.incomplete", `"status":"completed","incomplete_details":{"reason":"private_marker"}`, 502},
		{"absent status", "response.incomplete", `"id":"resp_1"`, 502},
		{"cancelled event", "response.cancelled", `"status":"completed"`, 502},
		{"canceled event", "response.canceled", `"status":"completed"`, 502},
		{"cancelled status", "response.done", `"status":"cancelled","incomplete_details":{"reason":"max_output_tokens"}`, 502},
		{"canceled status", "response.completed", `"status":"canceled"`, 502},
		{"failed event", "response.failed", `"status":"completed","error":{"message":"input exceeds the context window"}`, 400},
		{"failed status", "response.done", `"status":"failed","error":{"message":"input exceeds the context window"}`, 400},
		{"error event", "error", `"status":"completed","error":{"message":"input exceeds the context window"}`, 400},
	} {
		terminal := fmt.Sprintf(`data: {"type":%q,"response":{%s,"usage":{"input_tokens":7,"output_tokens":3}}}`, tc.event, tc.response) + "\n\n"
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stream=%t", tc.name, stream), func(t *testing.T) {
				rec, result, err := orangeForwardChatTerminal(t, stream, "hello", terminal)
				require.Error(t, err)
				require.NotErrorAs(t, err, new(*UpstreamFailoverError))
				require.Equal(t, tc.status, rec.Code)
				require.True(t, gjson.Get(rec.Body.String(), "error.message").Exists())
				require.NotContains(t, rec.Body.String(), "private_marker")
				if tc.status == 502 {
					require.NotNil(t, result)
					require.Equal(t, 3, result.Usage.OutputTokens)
				}
			})
		}
		t.Run(tc.name+"/partial tool", func(t *testing.T) {
			rec, result, err := orangeForwardChatTerminal(t, true, "hello", orangeChatToolFrames+terminal)
			require.Error(t, err)
			require.NotErrorAs(t, err, new(*UpstreamFailoverError))
			require.NotNil(t, result)
			require.Equal(t, 3, result.Usage.OutputTokens)
			require.Equal(t, http.StatusOK, rec.Code)
			wire := rec.Body.String()
			require.Contains(t, wire, `"tool_calls":[`)
			require.Equal(t, 1, strings.Count(wire, `data: {"error":`))
			require.NotContains(t, wire, `"finish_reason":"`)
			require.NotContains(t, wire, "[DONE]")
		})
	}
}

func TestOrangeChatTerminalBillingMetadata(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, stream := range []bool{false, true} {
		body := fmt.Sprintf(`{"model":"gpt-5.5","messages":[{"role":"user","content":"hello"}],"stream":%t,"service_tier":"priority","reasoning_effort":"high"}`, stream)
		for _, status := range []string{"incomplete", "cancelled"} {
			t.Run(fmt.Sprintf("%s/stream=%t", status, stream), func(t *testing.T) {
				frame := fmt.Sprintf(`data: {"type":"response.%s","response":{"status":%q,"model":"gpt-5.5-actual","service_tier":"default","usage":{"input_tokens":7,"output_tokens":3}}}`, status, status) + "\n\n"
				rec, result, err := orangeForwardChatTerminalBody(t, body, frame)
				require.ErrorAs(t, err, new(*orangeChatTerminalError))
				require.NotErrorAs(t, err, new(*UpstreamFailoverError))
				require.Equal(t, http.StatusBadGateway, rec.Code)
				require.NotContains(t, rec.Body.String(), `"choices"`)
				require.NotNil(t, result)
				require.Equal(t, 7, result.Usage.InputTokens)
				require.Equal(t, 3, result.Usage.OutputTokens)
				require.Equal(t, "gpt-5.5-actual", result.UpstreamResponseModel)
				require.Equal(t, "default", result.UpstreamResponseServiceTier)
				require.NotNil(t, result.ServiceTier)
				require.Equal(t, "priority", *result.ServiceTier)
				require.NotNil(t, result.ReasoningEffort)
				require.Equal(t, "high", *result.ReasoningEffort)
			})
		}
	}
}

func TestOrangeChatTerminalOriginalFailureKeepsBillingBehavior(t *testing.T) {
	gin.SetMode(gin.TestMode)
	body := `{"model":"gpt-5.5","messages":[{"role":"user","content":"hello"}],"stream":true,"service_tier":"priority","reasoning_effort":"high"}`
	frame := `data: {"type":"response.failed","response":{"status":"failed","error":{"message":"input exceeds the context window"},"usage":{"input_tokens":7,"output_tokens":3}}}` + "\n\n"
	rec, result, err := orangeForwardChatTerminalBody(t, body, frame)
	require.Error(t, err)
	require.NotErrorAs(t, err, new(*orangeChatTerminalError))
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.NotNil(t, result)
	require.Nil(t, result.ServiceTier)
	require.Nil(t, result.ReasoningEffort)
}

func TestOrangeChatTerminalBufferedGrokBilling(t *testing.T) {
	gin.SetMode(gin.TestMode)
	frames := `data: {"type":"response.created","response":{"model":"grok-4.3"}}

data: {"type":"response.incomplete","response":{"status":"incomplete","model":"grok-4.7","output":[{"type":"web_search_call","id":"ws_1"}],"usage":{"input_tokens":7,"output_tokens":3,"server_side_tool_usage_details":{"web_search_calls":2,"x_search_calls":1}}}}

`
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(frames))}
	svc := &OpenAIGatewayService{}
	account := &Account{ID: 1, Platform: PlatformGrok, Type: AccountTypeOAuth}
	result, err := svc.handleChatBufferedStreamingResponse(resp, c, account, "grok", "grok-4.7", "grok-4.7", time.Now())
	require.ErrorAs(t, err, new(*orangeChatTerminalError))
	require.Equal(t, http.StatusBadGateway, rec.Code)
	require.NotContains(t, rec.Body.String(), `"choices"`)
	require.NotNil(t, result)
	require.Equal(t, "grok-4.7", result.UpstreamResponseModel)
	require.True(t, result.UpstreamResponseModelConflict)
	require.Equal(t, 3, result.Usage.OutputTokens)
	require.Equal(t, 3, result.SearchCount)

	// 取消事件可能只在末帧给出搜索汇总，不能再叠加前面的工具增量。
	c, _ = gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	resp.Body = io.NopCloser(strings.NewReader(strings.ReplaceAll(frames, "incomplete", "cancelled")))
	result, err = svc.handleChatStreamingResponse(resp, c, account, "grok", "grok-4.7", "grok-4.7", time.Now(), 0)
	require.ErrorAs(t, err, new(*orangeChatTerminalError))
	require.NotNil(t, result)
	require.Equal(t, 3, result.SearchCount)
}

func TestOrangeChatTerminalInterruptedGrokSearches(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const done = `{"type":"web_search_call","status":"completed","id":"ws_1"}`
	const start = `data: {"type":"response.output_item.done","output_index":0,"item":` + done + "}" + "\n\n"
	for _, tc := range []struct {
		name, event, output, summary string
		want                         int
	}{
		{"recovered output", "cancelled", "[]", "", 1},
		{"same search", "incomplete", "[" + done + "]", "", 1},
		{"unfinished tool", "done", "[" + done + `,{"type":"web_search_call","status":"in_progress","id":"ws_2"}]`, "", 1},
		{"top level total", "cancelled", "[]", `,"usage":{"server_side_tool_usage_details":{"x_search_calls":2}}`, 2},
		{"reported zero", "incomplete", "[]", `,"usage":{"server_side_tool_usage_details":{"web_search_calls":0}}`, 0},
	} {
		frames := start + fmt.Sprintf(`data: {"type":"response.%s","response":{"status":"cancelled","output":%s,"usage":{"input_tokens":7,"output_tokens":3}}%s}`, tc.event, tc.output, tc.summary) + "\n\n"
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stream=%t", tc.name, stream), func(t *testing.T) {
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
				resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(frames))}
				svc := &OpenAIGatewayService{}
				account := &Account{ID: 1, Platform: PlatformGrok, Type: AccountTypeOAuth}
				var result *OpenAIForwardResult
				var err error
				if stream {
					result, err = svc.handleChatStreamingResponse(resp, c, account, "grok", "grok-4.7", "grok-4.7", time.Now(), 0)
				} else {
					result, err = svc.handleChatBufferedStreamingResponse(resp, c, account, "grok", "grok-4.7", "grok-4.7", time.Now())
				}
				require.ErrorAs(t, err, new(*orangeChatTerminalError))
				require.NotNil(t, result)
				require.Equal(t, 3, result.Usage.OutputTokens)
				require.Equal(t, tc.want, result.SearchCount)
			})
		}
	}
}

func TestOrangeChatTerminalTopLevelError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	terminal := `data: {"type":"error","error":{"message":"input exceeds the context window"},"response":{"status":"completed"}}` + "\n\n"
	for _, stream := range []bool{false, true} {
		rec, _, err := orangeForwardChatTerminal(t, stream, "hello", terminal)
		require.Error(t, err)
		require.NotErrorAs(t, err, new(*UpstreamFailoverError))
		require.Equal(t, http.StatusBadRequest, rec.Code)
		require.Contains(t, rec.Body.String(), "input exceeds the context window")
	}
}

func TestOrangeChatTerminalMissingResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, stream := range []bool{false, true} {
		rec, _, err := orangeForwardChatTerminal(t, stream, "hello", "data: {\"type\":\"response.done\"}\n\ndata: [DONE]\n\n")
		require.Error(t, err)
		require.Equal(t, http.StatusBadGateway, rec.Code)
		require.NotContains(t, rec.Body.String(), "finish_reason")
	}
}

func TestOrangeChatTerminalEmptyLargeRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	prompt := strings.Repeat("x", openAISilentRefusalMinRequestBodyBytes)
	terminal := `data: {"type":"response.completed","response":{"status":"completed"}}` + "\n\n"
	rec, result, err := orangeForwardChatTerminal(t, true, prompt, terminal)
	var failover *UpstreamFailoverError
	require.ErrorAs(t, err, &failover)
	require.True(t, IsOpenAISilentRefusalErrorBody(failover.ResponseBody))
	require.Nil(t, result)
	require.Empty(t, rec.Body.String())
	terminal = `data: {"type":"response.completed","response":{"status":"completed","incomplete_details":{"reason":"max_output_tokens"}}}` + "\n\n"
	rec, _, err = orangeForwardChatTerminal(t, true, prompt, terminal)
	require.NoError(t, err)
	require.Contains(t, rec.Body.String(), `"finish_reason":"length"`)
}
