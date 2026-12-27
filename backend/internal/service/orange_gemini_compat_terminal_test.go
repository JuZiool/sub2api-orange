//go:build unit

package service

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOrangeGeminiCompatTerminal(t *testing.T) {
	const text = `{"candidates":[{"content":{"parts":[{"text":"partial"}]}}]}`
	const tool = `{"candidates":[{"content":{"parts":[{"functionCall":{"name":"lookup","args":{"id":2}}}]}}]}`
	const usage = `{"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":5,"totalTokenCount":15}}`
	const stop = `{"candidates":[{"finishReason":"STOP"}]}`
	const limit = `{"candidates":[{"finishReason":"MAX_TOKENS"}]}`
	tests := []struct {
		name   string
		frames []string
		finish string
	}{
		{"eof", []string{text, usage}, ""},
		{"tool_eof", []string{tool, usage}, ""},
		{"tool_then_text_eof", []string{tool, text, usage}, ""},
		{"invalid", []string{text, usage, `{"candidates":[{"finishReason":"FINISH_REASON_UNSPECIFIED"}]}`}, ""},
		{"error", []string{text, usage, `{"error":{"code":503,"message":"private detail"}}`}, ""},
		{"stop", []string{text, stop, stop, usage}, "stop"},
		{"tool", []string{tool, stop, usage}, "tool_calls"},
		{"two_tools", []string{tool, text, tool, stop, usage}, "tool_calls"},
		{"limit", []string{text, limit, usage}, "length"},
		{"tool_limit", []string{tool, limit, usage}, "length"},
		{"blocked", []string{`{"promptFeedback":{"blockReason":"SAFETY"}}`, usage}, "content_filter"},
		{"tool_filter", []string{tool, `{"candidates":[{"finishReason":"SAFETY"}]}`, usage}, "content_filter"},
	}
	for _, tc := range tests {
		for _, stream := range []bool{true, false} {
			for _, responses := range []bool{true, false} {
				mode := "chat"
				if responses {
					mode = "responses"
				}
				if stream {
					mode += "_stream"
				} else {
					mode += "_buffered"
				}
				t.Run(tc.name+"/"+mode, func(t *testing.T) {
					var sse strings.Builder
					for _, frame := range tc.frames {
						if !stream {
							frame = `{"response":` + frame + "}"
						}
						sse.WriteString("data: " + frame + "\n\n")
					}
					if tc.name != "eof" {
						sse.WriteString("data: [DONE]\n\n")
					}
					stub := &geminiCompatHTTPUpstreamStub{response: &http.Response{
						StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}},
						Body: io.NopCloser(strings.NewReader(sse.String())),
					}}
					cache := &geminiResponsesStateMemoryCache{}
					svc := newGemini5MDTestService(stub, cache)
					account := newGemini5MDTestAccount()
					if !stream {
						account.Type = AccountTypeOAuth
						account.Credentials = map[string]any{"access_token": "test-token", "project_id": "test-project"}
						svc.tokenProvider = &GeminiTokenProvider{}
					}
					path := "/v1/chat/completions"
					payload := `{"model":"gemini-2.5-flash","messages":[{"role":"user","content":"hi"}]`
					if responses {
						path = "/v1/responses"
						payload = `{"model":"gemini-2.5-flash","input":"hi"`
					}
					if stream {
						payload += `,"stream":true`
					}
					body := []byte(payload + "}")
					c, rec := newAntigravityCompatContext(http.MethodPost, path, body)
					SetOpenAIHTTPResponseOwner(c, 101, 202)
					var result *ForwardResult
					var err error
					if responses {
						result, err = svc.ForwardAsResponses(context.Background(), c, account, body)
					} else {
						result, err = svc.ForwardAsChatCompletions(context.Background(), c, account, body)
					}
					got := rec.Body.String()
					if responses && stream {
						done := 0
						if tc.finish == "tool_calls" {
							done = 1
							if tc.name == "two_tools" {
								done = 2
							}
						}
						require.Equal(t, done, strings.Count(got, "event: response.function_call_arguments.done"), got)
						if done == 0 && strings.HasPrefix(tc.name, "tool") {
							require.NotContains(t, got, "event: response.output_item.done")
						}
					}
					if tc.finish == "" {
						require.Error(t, err, got)
						require.Zero(t, cache.setCalls)
						require.NotContains(t, got, "private detail")
						require.NotContains(t, got, "[DONE]")
						require.NotContains(t, got, `"finish_reason":"`)
						require.NotContains(t, got, "response.completed")
						if stream {
							require.True(t, IsResponseCommitted(c))
							require.NotNil(t, result)
							require.Equal(t, 5, result.Usage.OutputTokens)
							if responses {
								require.Equal(t, 1, strings.Count(got, "event: response.failed"))
								var id string
								var sequence int64 = -1
								for _, line := range strings.Split(got, "\n") {
									if raw, ok := strings.CutPrefix(line, "data: "); ok {
										seq := gjson.Get(raw, "sequence_number").Int()
										require.Greater(t, seq, sequence)
										sequence = seq
										if v := gjson.Get(raw, "response.id").String(); v != "" {
											if id == "" {
												id = v
											}
											require.Equal(t, id, v)
										}
									}
								}
								require.NotEmpty(t, id)
							} else {
								require.Equal(t, 1, strings.Count(got, `"error":{`))
							}
						} else {
							require.Equal(t, http.StatusBadGateway, rec.Code)
							require.NotNil(t, result)
							require.Equal(t, 5, result.Usage.OutputTokens)
						}
						return
					}
					require.NoError(t, err, got)
					require.NotNil(t, result)
					require.Equal(t, 5, result.Usage.OutputTokens)
					if responses {
						status := "completed"
						if tc.finish == "length" || tc.finish == "content_filter" {
							status = "incomplete"
							reason := tc.finish
							if reason == "length" {
								reason = "max_output_tokens"
							}
							require.Contains(t, got, `"reason":"`+reason+`"`)
						}
						if stream {
							require.Equal(t, 1, strings.Count(got, "event: response."+status))
						}
						require.Contains(t, got, `"status":"`+status+`"`)
						require.Equal(t, 1, cache.setCalls)
					} else {
						require.Equal(t, 1, strings.Count(got, `"finish_reason":"`+tc.finish+`"`), got)
						if stream {
							require.Equal(t, 1, strings.Count(got, "[DONE]"))
						}
					}
				})
			}
		}
	}
}

func TestOrangeGeminiCompatTerminalReadError(t *testing.T) {
	body := []byte(`{"model":"gemini-3-flash-preview","stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	svc, c, rec := newGeminiAbortingStreamService(t, "/v1/chat/completions", body, geminiAbortUsageChunk, false)
	result, err := svc.ForwardAsChatCompletions(context.Background(), c, geminiVertexAPIKeyTestAccount(""), body)
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	require.NotNil(t, result)
	require.Equal(t, 2, result.Usage.OutputTokens)
	require.Equal(t, 1, strings.Count(rec.Body.String(), `"error":{`))
	require.NotContains(t, rec.Body.String(), "[DONE]")
	require.True(t, IsResponseCommitted(c))

	svc, c, rec = newGeminiAbortingStreamService(t, "/v1/chat/completions", body, geminiAbortTextChunk+geminiAbortFinalChunk, false)
	result, err = svc.ForwardAsChatCompletions(context.Background(), c, geminiVertexAPIKeyTestAccount(""), body)
	require.NoError(t, err)
	require.Equal(t, 5, result.Usage.OutputTokens)
	require.Equal(t, 1, strings.Count(rec.Body.String(), `"finish_reason":"stop"`))
	require.NotContains(t, rec.Body.String(), "stream_read_error")
}

func TestOrangeGeminiBufferedTerminalReadError(t *testing.T) {
	for _, valid := range []bool{true, false} {
		input := geminiAbortUsageChunk
		if valid {
			input += geminiAbortFinalChunk
		}
		var terminal orangeGeminiCompatTerminal
		reader := &antigravityCompatErrorReader{data: []byte(input), err: io.ErrUnexpectedEOF}
		collected, usage, _, err := collectGeminiSSEFrames(nil, reader, false, nil, &terminal)
		if valid {
			require.NoError(t, err)
			require.Equal(t, "end_turn", terminal.stop)
			require.Equal(t, "drawing world", extractGeminiParts(collected)[0]["text"])
			require.Equal(t, 5, usage.OutputTokens)
		} else {
			require.ErrorIs(t, err, io.ErrUnexpectedEOF)
			require.Equal(t, 2, usage.OutputTokens)
		}
	}
}
