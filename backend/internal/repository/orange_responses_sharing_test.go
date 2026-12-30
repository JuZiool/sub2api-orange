//go:build unit

package repository

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const orangeSharingTestSSE = "event: response.output_text.delta\n" +
	`data: {"type":"response.output_text.delta","delta":"shared","output_index":0}` + "\n\n" +
	"event: response.completed\n" +
	`data: {"type":"response.completed","response":{"id":"resp_orange_sharing","status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"shared"}]}],"usage":{"input_tokens":5,"output_tokens":2}}}` + "\n\n"

type orangeSharingUpstream struct {
	service.HTTPUpstream
	check func(*http.Request)
}

func (u *orangeSharingUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	u.check(req)
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}},
		Body: io.NopCloser(strings.NewReader(orangeSharingTestSSE))}, nil
}

func TestOrangeResponsesSharingWireParity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	// 5 MiB 超过边压边传阈值；删除无工具的 parallel_tool_calls 使出站体与基准不同。
	input := strings.Repeat("orange-context-", (5<<20)/len("orange-context-"))
	base := []byte(`{"model":"gpt-5.4","stream":true,"parallel_tool_calls":true,"input":"` + input + `"}`)
	want := bytes.Replace(base, []byte(`"parallel_tool_calls":true,`), nil, 1)
	for _, shared := range []bool{false, true} {
		t.Run(fmt.Sprintf("share=%t", shared), func(t *testing.T) {
			read := func(body io.ReadCloser) []byte {
				t.Helper()
				data, err := io.ReadAll(body)
				require.NoError(t, body.Close())
				require.NoError(t, err)
				return data
			}
			replay := func(req *http.Request) []byte {
				t.Helper()
				require.NotNil(t, req.GetBody)
				r, err := req.GetBody()
				require.NoError(t, err)
				return read(r)
			}
			calls := 0
			upstream := &orangeSharingUpstream{check: func(req *http.Request) {
				calls++
				_, writerTo := req.Body.(io.WriterTo)
				require.Equal(t, !shared, writerTo)
				require.Equal(t, int64(len(want)), req.ContentLength)
				require.True(t, bytes.Equal(read(req.Body), want))
				require.True(t, bytes.Equal(replay(req), want))
				for _, code := range []string{"gzip", "zstd"} {
					for _, stream := range []bool{false, true} {
						wire, reason, _ := orangeEncodeRequest(req, code, false, stream)
						require.Equal(t, "compressed", reason, "%s stream=%t", code, stream)
						require.Equal(t, code, wire.Header.Get("Content-Encoding"))
						encoded := read(wire.Body)
						if stream {
							require.Equal(t, int64(-1), wire.ContentLength)
							require.Nil(t, wire.GetBody)
						} else {
							require.Equal(t, int64(len(encoded)), wire.ContentLength)
							require.True(t, bytes.Equal(replay(wire), encoded))
						}
						decoded, err := orangeRead(encoded, code)
						require.NoError(t, err)
						require.True(t, bytes.Equal(decoded, want), "%s stream=%t", code, stream)
					}
				}
				require.True(t, bytes.Equal(replay(req), want), "compression must not replace the raw replay")
			}}
			cfg := &config.Config{}
			cfg.Gateway.ResponsesBodySharing = shared
			account := &service.Account{
				ID: 11, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Concurrency: 1,
				Credentials: map[string]any{"api_key": "sk-test-only", "base_url": "https://upstream.example/v1"},
				Extra:       map[string]any{"openai_responses_mode": "auto", "openai_responses_supported": true},
			}
			svc := service.NewOpenAIGatewayService(
				nil, nil, nil, nil, nil, nil, nil, cfg, nil, nil, nil, nil, nil, upstream,
				nil, nil, nil, nil, nil, nil, nil, nil,
			)
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(base))
			c.Request.Header.Set("Content-Type", "application/json")
			ctx := service.OrangeWithResponsesBase(c.Request.Context(), cfg, account, true, base)
			result, err := svc.Forward(ctx, c, account, base)
			require.NoError(t, err)
			require.Equal(t, 1, calls)
			require.NotNil(t, result)
			require.True(t, result.Stream)
			require.NotNil(t, result.FirstTokenMs)
			require.Equal(t, 5, result.Usage.InputTokens)
			require.Equal(t, 2, result.Usage.OutputTokens)
			require.Contains(t, rec.Body.String(), "response.completed")
		})
	}
}
