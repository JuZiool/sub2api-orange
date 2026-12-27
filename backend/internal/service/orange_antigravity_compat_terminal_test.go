package service

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const (
	orangeAGText  = `data: {"response":{"candidates":[{"content":{"parts":[{"text":"partial"}]}}],"usageMetadata":{"promptTokenCount":10,"cachedContentTokenCount":2,"candidatesTokenCount":1}}}` + "\n\n"
	orangeAGTool  = `data: {"response":{"candidates":[{"content":{"parts":[{"functionCall":{"id":"call_1","name":"test","args":{"key":1}}}]}}]}}` + "\n\n"
	orangeAGStop  = `data: {"response":{"candidates":[{"finishReason":"STOP"}]}}` + "\n\n"
	orangeAGMax   = `data: {"response":{"candidates":[{"finishReason":"MAX_TOKENS"}]}}` + "\n\n"
	orangeAGUsage = `data: {"response":{"usageMetadata":{"candidatesTokenCount":14,"thoughtsTokenCount":3}}}` + "\n\n"
)

func orangeAGCompatRequest(t *testing.T, protocol antigravityCompatProtocol, stream bool, body io.ReadCloser) (*gin.Context, string, *ForwardResult, error) {
	t.Helper()
	svc := newAntigravityCompatService(config.GatewayConfig{MaxLineSize: defaultMaxLineSize}, nil)
	path := "/v1/responses"
	if protocol == antigravityCompatChatCompletions {
		path = "/v1/chat/completions"
	}
	c, recorder := newAntigravityCompatContext(http.MethodPost, path, nil)
	call := &antigravityCompatUpstreamCall{
		request: antigravityCompatRequest{
			protocol: protocol, clientStream: stream, includeUsage: true,
			originalModel: "gemini-3.1-pro", startTime: time.Now(),
		}, billingModel: "gemini-3.1-pro",
	}
	resp := antigravityCompatSuccessResponse()
	resp.Body = body
	result, err := svc.consumeAntigravityCompatResponse(c.Request.Context(), c, newAntigravityCompatAccount(AccountTypeOAuth), call, resp)
	return c, recorder.Body.String(), result, err
}

func TestOrangeAntigravityCompatTerminal(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, input, chat, reason string
	}{
		{"text", orangeAGText + orangeAGStop, "stop", ""},
		{"tool", orangeAGTool + orangeAGStop, "tool_calls", ""},
		{"limit", orangeAGText + orangeAGMax, "length", "max_output_tokens"},
		{"tool limit", orangeAGTool + orangeAGMax, "length", "max_output_tokens"},
		{"same frame limit", `data: {"candidates":[{"content":{"parts":[{"functionCall":{"name":"test","args":{}}}]},"finishReason":"MAX_TOKENS"}]}` + "\n\n", "length", "max_output_tokens"},
		{"limit without text", orangeAGMax, "length", "max_output_tokens"},
		{"blocked prompt", `data: {"response":{"promptFeedback":{"blockReason":"SAFETY"}}}` + "\n\n", "content_filter", "content_filter"},
		{"filtered tool", orangeAGTool + `data: {"response":{"candidates":[{"finishReason":"SAFETY"}]}}` + "\n\n", "content_filter", "content_filter"},
	} {
		for _, protocol := range []antigravityCompatProtocol{antigravityCompatResponses, antigravityCompatChatCompletions} {
			for _, stream := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%v/stream=%v", tc.name, protocol, stream), func(t *testing.T) {
					input := tc.input + orangeAGUsage + orangeAGStop + "data: [DONE]\n\n"
					_, body, result, err := orangeAGCompatRequest(t, protocol, stream, io.NopCloser(strings.NewReader(input)))
					require.NoError(t, err, body)
					require.NotNil(t, result)
					require.Equal(t, 17, result.Usage.OutputTokens)
					if strings.HasPrefix(input, orangeAGText) {
						require.Equal(t, 8, result.Usage.InputTokens)
						require.Equal(t, 2, result.Usage.CacheReadInputTokens)
					}
					if protocol == antigravityCompatChatCompletions {
						require.Equal(t, 1, strings.Count(body, `"finish_reason":"`+tc.chat+`"`), body)
						require.Contains(t, body, `"completion_tokens":17`)
						if stream {
							require.Equal(t, 1, strings.Count(body, "data: [DONE]"))
						}
					} else {
						payload := gjson.Parse(body)
						toolCase := strings.Contains(tc.input, `"functionCall"`)
						if stream {
							var terminals, toolItemsDone int
							for _, line := range strings.Split(body, "\n") {
								if data, ok := extractOpenAISSEDataLine(line); ok {
									frame := gjson.Parse(data)
									switch frame.Get("type").String() {
									case "response.completed", "response.incomplete":
										terminals++
										payload = frame.Get("response")
									case "response.output_item.done":
										if frame.Get("item.type").String() == "function_call" {
											toolItemsDone++
										}
									}
								}
							}
							require.Equal(t, 1, terminals, body)
							wantDone := 0
							if toolCase && tc.reason == "" {
								wantDone = 1
							}
							require.Equal(t, wantDone, strings.Count(body, "event: response.function_call_arguments.done"), body)
							require.Equal(t, wantDone, toolItemsDone, body)
						}
						want := "completed"
						if tc.reason != "" {
							want = "incomplete"
						}
						require.Equal(t, want, payload.Get("status").String(), body)
						if toolCase && tc.reason != "" {
							require.Equal(t, "incomplete", payload.Get(`output.#(type=="function_call").status`).String(), body)
						}
						require.Equal(t, tc.reason, payload.Get("incomplete_details.reason").String())
						require.Equal(t, int64(17), payload.Get("usage.output_tokens").Int(), body)
					}
				})
			}
		}
	}
}

func TestOrangeAntigravityCompatTerminalMissing(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct{ name, input string }{
		{"partial", orangeAGText},
		{"tool", orangeAGTool + orangeAGUsage},
		{"done", orangeAGText + "data: [DONE]\n\n"},
		{"stop after done", orangeAGText + "data: [DONE]\n\n" + orangeAGStop},
		{"unknown", orangeAGText + `data: {"candidates":[{"finishReason":"OTHER"}]}` + "\n\n"},
		{"unspecified", orangeAGText + `data: {"candidates":[{"finishReason":"FINISH_REASON_UNSPECIFIED"}]}` + "\n\n"},
		{"empty", orangeAGText + `data: {"candidates":[{"finishReason":"  "}]}` + "\n\n"},
		{"error", orangeAGText + `data: {"error":{"code":500,"message":"private detail"}}` + "\n\n" + orangeAGStop},
	} {
		for _, protocol := range []antigravityCompatProtocol{antigravityCompatResponses, antigravityCompatChatCompletions} {
			for _, stream := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%v/stream=%v", tc.name, protocol, stream), func(t *testing.T) {
					c, body, result, err := orangeAGCompatRequest(t, protocol, stream, io.NopCloser(strings.NewReader(tc.input)))
					require.Error(t, err, body)
					var failover *UpstreamFailoverError
					require.NotErrorAs(t, err, &failover)
					require.True(t, IsResponseCommitted(c))
					require.NotNil(t, result)
					require.Positive(t, result.Usage.OutputTokens)
					require.NotContains(t, body, "private detail")
					require.NotContains(t, body, `"finish_reason":"`)
					require.NotContains(t, body, "response.completed")
					require.NotContains(t, body, "[DONE]")
					require.Equal(t, 1, strings.Count(body, `"error":{`), body)
					if stream {
						if protocol == antigravityCompatResponses {
							require.Equal(t, 1, strings.Count(body, "event: error"))
							if tc.name == "tool" {
								require.NotContains(t, body, "event: response.function_call_arguments.done")
								require.NotContains(t, body, "event: response.output_item.done")
							}
						}
						if tc.name == "partial" {
							require.Contains(t, body, "stream_incomplete")
						}
					} else {
						require.Equal(t, http.StatusBadGateway, c.Writer.Status())
					}
				})
			}
		}
	}
}

func TestOrangeAntigravityCompatTerminalReadError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, valid := range []bool{false, true} {
		input := orangeAGText
		if valid {
			input += orangeAGMax
		}
		input += orangeAGUsage
		for _, stream := range []bool{false, true} {
			c, body, result, err := orangeAGCompatRequest(t, antigravityCompatChatCompletions, stream, &antigravityCompatErrorReader{data: []byte(input), err: io.ErrUnexpectedEOF})
			require.NotNil(t, result)
			require.Equal(t, 17, result.Usage.OutputTokens)
			if valid {
				require.NoError(t, err)
				require.Contains(t, body, `"finish_reason":"length"`)
				require.NotContains(t, body, "stream_read_error")
			} else if stream {
				require.ErrorIs(t, err, io.ErrUnexpectedEOF)
				require.Contains(t, body, "stream_read_error")
			} else {
				require.Error(t, err)
				require.Equal(t, http.StatusBadGateway, c.Writer.Status())
			}
		}
	}
}

// 末帧后上游保持连接。兜底关闭管道只为测试失败时能退出，不能当成正常 EOF。
func orangeAGPendingBody(t *testing.T, input string) io.ReadCloser {
	t.Helper()
	reader, writer := io.Pipe()
	go func() { _, _ = io.WriteString(writer, input) }()
	fallback := time.AfterFunc(5*time.Second, func() { _ = writer.Close() })
	t.Cleanup(func() {
		stopped := fallback.Stop()
		_ = reader.Close()
		_ = writer.Close()
		require.True(t, stopped, "still waiting for EOF after the terminal frame")
	})
	return reader
}

func TestOrangeAntigravityCompatTerminalDoneWithoutEOF(t *testing.T) {
	for _, stream := range []bool{false, true} {
		t.Run(fmt.Sprintf("stream=%v", stream), func(t *testing.T) {
			reader := orangeAGPendingBody(t, orangeAGText+orangeAGMax+orangeAGUsage+"data: [DONE]\n\n")
			_, body, result, err := orangeAGCompatRequest(t, antigravityCompatChatCompletions, stream, reader)
			require.NoError(t, err)
			require.NotNil(t, result)
			require.Equal(t, 17, result.Usage.OutputTokens)
			require.Equal(t, 1, strings.Count(body, `"finish_reason":"length"`))
		})
	}
}

func TestOrangeAntigravityCompatTerminalTimeoutAfterStop(t *testing.T) {
	svc := newAntigravityCompatService(config.GatewayConfig{MaxLineSize: defaultMaxLineSize, StreamDataIntervalTimeout: 1}, nil)
	c, rec := newAntigravityCompatContext(http.MethodPost, "/v1/chat/completions", nil)
	resp := antigravityCompatSuccessResponse()
	resp.Body = orangeAGPendingBody(t, orangeAGText+orangeAGStop+orangeAGUsage)
	result, err := svc.handleChatCompletionsNonStreamingFromAntigravity(c, resp, time.Now(), "gemini-3.1-pro")
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, 17, result.usage.OutputTokens)
	require.Equal(t, "stop", gjson.Get(rec.Body.String(), "choices.0.finish_reason").String())
}

func TestOrangeAntigravityCompatTerminalBeforeContentDeadline(t *testing.T) {
	for _, tc := range []struct{ name, input, reason string }{
		{"limit", orangeAGMax, "max_output_tokens"},
		{"blocked", "data: {\"promptFeedback\":{\"blockReason\":\"SAFETY\"}}\n\n", "content_filter"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := newAntigravityCompatService(config.GatewayConfig{MaxLineSize: defaultMaxLineSize}, nil)
			c, rec := newAntigravityCompatContext(http.MethodPost, "/v1/responses", nil)
			resp := antigravityCompatSuccessResponse()
			resp.Body = orangeAGPendingBody(t, tc.input+orangeAGUsage)
			result, err := svc.handleAntigravityCompatStreamWithKeepaliveInterval(c, resp, time.Now(),
				"gemini-3.1-pro", newAntigravityResponsesStreamAdapter("gemini-3.1-pro"), "test", time.Second, 200*time.Millisecond)
			require.NoError(t, err)
			require.NotNil(t, result)
			require.Equal(t, 17, result.usage.OutputTokens)
			require.Contains(t, rec.Body.String(), `"reason":"`+tc.reason+`"`)
			require.NotContains(t, rec.Body.String(), "event: error")
		})
	}
}
