//go:build unit

package service

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"strings"
	"syscall"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/stretchr/testify/require"
)

const orangeResponsesForwardTruncationRejected = `{"error":{"code":"unsupported_parameter","message":"Unsupported parameter: truncation","param":"truncation","type":"invalid_request_error"}}`

const orangeResponsesForwardSSE = "event: response.output_text.delta\n" +
	`data: {"type":"response.output_text.delta","delta":"shared","output_index":0}` + "\n\n" +
	"event: response.completed\n" +
	`data: {"type":"response.completed","response":{"id":"resp_orange_share","model":"gpt-5.1","status":"completed","service_tier":"default","output":[{"type":"message","content":[{"type":"output_text","text":"shared"}]}],"usage":{"input_tokens":5,"output_tokens":3}}}` + "\n\n"

type orangeResponsesForwardUpstream struct {
	HTTPUpstream
	send func(*http.Request) (*http.Response, error)
}

func (u *orangeResponsesForwardUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	return u.send(req)
}

func TestOrangeResponsesForwardSharing(t *testing.T) {
	input := strings.Repeat("orange-context-", 40<<10) + "end"
	original := []byte(`{"model":"gpt-5.1","stream":true,"parallel_tool_calls":true,"truncation":"auto","service_tier":"priority","input":"` + input + `"}`)
	first := bytes.Replace(original, []byte(`"parallel_tool_calls":true,`), nil, 1)
	retried := bytes.Replace(first, []byte(`"truncation":"auto",`), nil, 1)
	require.Greater(t, len(retried), orangeResponsesMinBody)

	for _, tc := range []struct {
		name        string
		passthrough bool
		second      []byte
	}{
		{"field_rewrite", false, retried},
		{"passthrough_field_rewrite", true, retried},
		{"transport_reset", false, first},
		{"stream_reset_before_output", false, first},
	} {
		for _, enabled := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/share=%t", tc.name, enabled), func(t *testing.T) {
				calls := 0
				upstream := &orangeResponsesForwardUpstream{send: func(req *http.Request) (*http.Response, error) {
					calls++
					require.LessOrEqual(t, calls, 2)
					_, shared := req.Body.(*orangeResponsesReader)
					require.Equal(t, enabled, shared, "attempt %d", calls)
					want := first
					if calls == 2 {
						want = tc.second
					}
					require.Equal(t, int64(len(want)), req.ContentLength)
					check := func(r io.ReadCloser) {
						data, err := io.ReadAll(r)
						require.NoError(t, r.Close())
						require.NoError(t, err)
						require.True(t, bytes.Equal(data, want), "attempt %d", calls)
					}
					check(req.Body)
					require.NotNil(t, req.GetBody)
					replay, err := req.GetBody()
					require.NoError(t, err)
					check(replay)
					if calls == 2 {
						return openAIResetRetryStreamResponse("ok", io.NopCloser(strings.NewReader(orangeResponsesForwardSSE))), nil
					}
					switch tc.name {
					case "transport_reset":
						return nil, syscall.ECONNRESET
					case "stream_reset_before_output":
						return openAIResetRetryStreamResponse("reset", &openAIStreamReadThenErrorCloser{
							reader: strings.NewReader(""), err: syscall.ECONNRESET,
						}), nil
					default:
						return newOpenAIRejectedFieldTestResponse(http.StatusBadRequest, orangeResponsesForwardTruncationRejected), nil
					}
				}}
				cfg := &config.Config{}
				cfg.Gateway.ResponsesBodySharing = enabled
				svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream}
				account := newOpenAIRejectedFieldTestAccount()
				account.Extra["openai_passthrough"] = tc.passthrough
				c := newOpenAIRejectedFieldTestContext(original)
				ctx := OrangeWithResponsesBase(c.Request.Context(), cfg, account, true, original)
				result, err := svc.Forward(ctx, c, account, original)
				require.NoError(t, err)
				require.Equal(t, 2, calls)
				require.NotNil(t, result)
				require.True(t, result.Stream)
				require.Equal(t, "gpt-5.1", result.Model)
				// 出站请求与上游返回故意使用不同档位，防止计费时二者互相覆盖。
				require.NotNil(t, result.ServiceTier)
				require.Equal(t, "priority", *result.ServiceTier)
				require.Equal(t, "default", result.UpstreamResponseServiceTier)
				require.Equal(t, 5, result.Usage.InputTokens)
				require.Equal(t, 3, result.Usage.OutputTokens)
				require.NotNil(t, result.FirstTokenMs)
			})
		}
	}
}

func TestOrangeResponsesSharedPatchBudget(t *testing.T) {
	// max_tokens 会触发真实的补丁改写。共享释放连续副本，但失败时仍可能需要还原。
	body := []byte(`{"model":"gpt-5.1","stream":true,"max_tokens":1024,"input":"` + strings.Repeat("x", orangeResponsesMinBody) + `"}`)
	const limit = 2 << 20
	budget := httputil.NewBodyMemoryBudget(limit)
	ctx, release := httputil.WithRequestBodyMemoryBudget(t.Context(), budget)
	defer release()
	probe, releaseProbe := httputil.WithRequestBodyMemoryBudget(t.Context(), budget)
	defer releaseProbe()
	cfg := &config.Config{}
	cfg.Gateway.ResponsesBodySharing = true
	account := newOpenAIRejectedFieldTestAccount()
	c := newOpenAIRejectedFieldTestContext(body)
	ctx = OrangeWithResponsesBase(ctx, cfg, account, true, body)
	svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: &orangeResponsesForwardUpstream{send: func(req *http.Request) (*http.Response, error) {
		require.IsType(t, &orangeResponsesReader{}, req.Body)
		require.ErrorIs(t, httputil.ReserveRequestBodyMemory(probe, limit), httputil.ErrRequestBodyMemoryBudget)
		require.NoError(t, req.Body.Close())
		return openAIResetRetryStreamResponse("ok", io.NopCloser(strings.NewReader(orangeResponsesForwardSSE))), nil
	}}}
	_, err := svc.Forward(ctx, c, account, body)
	require.NoError(t, err)
	require.NoError(t, httputil.ReserveRequestBodyMemory(probe, limit), "budget must be returned at end of Forward")
}
