package repository

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// 所有网络流量均定向到本机模拟中转，经过真实的 gzip 与解压前计时入口。
type orangeTestRelay struct {
	service.HTTPUpstream
	dest   *url.URL
	client *http.Client
}

func (r *orangeTestRelay) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.URL.Scheme, req.URL.Host = r.dest.Scheme, r.dest.Host
	return doUpstreamRequest(r.client, req)
}

func TestOrangeFirstTokenRelay(t *testing.T) {
	for _, tc := range []struct {
		name             string
		pass, chat, gzip bool
	}{
		{"responses", false, false, false}, {"passthrough", true, false, true}, {"chat", false, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wire := make(chan int64, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				wire <- r.ContentLength
				time.Sleep(18 * time.Millisecond)
				w.Header().Set("Content-Type", "text/event-stream")
				w.WriteHeader(http.StatusOK)
				w.(http.Flusher).Flush()
				time.Sleep(20 * time.Millisecond)
				if tc.chat {
					_, _ = fmt.Fprint(w, "data: {\"id\":\"chatcmpl-1\",\"model\":\"gpt-5.2\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"hello\"}}]}\n\ndata: [DONE]\n\n")
					return
				}
				_, _ = fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"hello\"}\n\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_1\",\"model\":\"gpt-5.2\",\"status\":\"completed\",\"usage\":{\"input_tokens\":4,\"output_tokens\":1}}}\n\n")
			}))
			defer srv.Close()
			dest, err := url.Parse(srv.URL)
			require.NoError(t, err)
			cfg := &config.Config{}
			if tc.gzip {
				cfg.Gateway.UpstreamGzipRequestHosts = []string{dest.Hostname()}
			}
			up := &httpUpstreamService{cfg: cfg}
			relay := &orangeTestRelay{dest: dest, client: up.httpClientWithGzip(srv.Client())}
			svc := service.NewOpenAIGatewayService(nil, nil, nil, nil, nil, nil, nil, cfg, nil, nil, nil, nil, nil, relay, nil, nil, nil, nil, nil, nil, nil, nil)
			account := &service.Account{ID: 7432, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Concurrency: 1,
				Credentials: map[string]any{"api_key": "local-test", "base_url": "https://relay.example.test"},
				Extra:       map[string]any{"openai_passthrough": tc.pass, "openai_responses_supported": !tc.chat}}
			path := "/v1/responses"
			prompt := strings.Repeat("a", 40000)
			body := fmt.Sprintf(`{"model":"gpt-5.2","stream":true,"input":[{"role":"user","content":"%s"}]}`, prompt)
			if tc.chat {
				path = "/v1/chat/completions"
				body = strings.Replace(body, "input", "messages", 1)
			}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
			c.Request.Header.Set("Content-Type", "application/json")
			defer service.OrangeTrackForward(c, account.ID, true)()
			var result *service.OpenAIForwardResult
			if tc.chat {
				result, err = svc.ForwardAsChatCompletions(context.Background(), c, account, []byte(body), "", "")
			} else {
				result, err = svc.Forward(context.Background(), c, account, []byte(body))
			}
			require.NoError(t, err)
			service.OrangeFinishForward(c, result)
			d := result.OrangeFirstToken
			require.NotNil(t, d)
			require.NotNil(t, d.CompressionVerified)
			require.True(t, *d.CompressionVerified)
			require.NotNil(t, d.SentBytes)
			require.Equal(t, <-wire, *d.SentBytes)
			require.Equal(t, "HTTP/1.1", d.Protocol)
			require.Equal(t, "identity", d.ResponseEncoding)
			if tc.gzip {
				require.Equal(t, "gzip", d.RequestEncoding)
				require.Less(t, *d.SentBytes, *d.RequestBytes)
			} else {
				require.Equal(t, "identity", d.RequestEncoding)
				require.Equal(t, *d.SentBytes, *d.RequestBytes)
			}
			require.NotNil(t, d.HeadersMS)
			require.GreaterOrEqual(t, *d.HeadersMS, 10)
			require.GreaterOrEqual(t, *d.OutputMS, 10)
			require.Equal(t, *result.FirstTokenMs, *d.PrepareMS+*d.ConnectionMS+*d.WriteMS+*d.HeadersMS+*d.OutputMS)
		})
	}
}
