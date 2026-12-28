package repository

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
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
		path       string
		pass, gzip bool
	}{
		{"/v1/responses", false, false}, {"/responses", true, true},
		{"/v1/chat/completions", false, true}, {"/v1/messages", false, true},
	} {
		t.Run(tc.path, func(t *testing.T) {
			chat := tc.path == "/v1/chat/completions"
			wire := make(chan int64, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				wire <- r.ContentLength
				time.Sleep(18 * time.Millisecond)
				w.Header().Set("Content-Type", "text/event-stream")
				w.WriteHeader(http.StatusOK)
				w.(http.Flusher).Flush()
				time.Sleep(20 * time.Millisecond)
				if chat {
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
				Extra:       map[string]any{"openai_passthrough": tc.pass, "openai_responses_supported": !chat}}
			path := tc.path
			prompt := strings.Repeat("a", 40000)
			body := fmt.Sprintf(`{"model":"gpt-5.2","stream":true,"input":[{"role":"user","content":"%s"}]}`, prompt)
			if chat || path == "/v1/messages" {
				body = strings.Replace(body, "input", "messages", 1)
			}
			// Orange 特有：经真实的限流与预读回填，再走原转发链路和本机中转。
			r := gin.New()
			var result *service.OpenAIForwardResult
			r.POST(path, middleware.RequestBodyLimit(1<<20), middleware.RejectConflictingRequestFields(), func(c *gin.Context) {
				require.IsType(t, &httputil.PrereadBody{}, c.Request.Body)
				data, readErr := httputil.ReadRequestBodyWithPrealloc(c.Request)
				require.NoError(t, readErr)
				require.Equal(t, body, string(data))
				defer service.OrangeTrackForward(c, account.ID, true)()
				switch path {
				case "/v1/chat/completions":
					result, err = svc.ForwardAsChatCompletions(c.Request.Context(), c, account, data, "", "")
				case "/v1/messages":
					result, err = svc.ForwardAsAnthropic(c.Request.Context(), c, account, data, "", "")
				default:
					result, err = svc.Forward(c.Request.Context(), c, account, data)
				}
				require.NoError(t, err)
				service.OrangeFinishForward(c, result)
			})
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
			if tc.pass {
				var compressed bytes.Buffer
				zw := gzip.NewWriter(&compressed)
				_, err = io.WriteString(zw, body)
				require.NoError(t, err)
				require.NoError(t, zw.Close())
				req = httptest.NewRequest(http.MethodPost, path, &compressed)
				req.Header.Set("Content-Encoding", "gzip")
			}
			req.Header.Set("Content-Type", "application/json")
			r.ServeHTTP(httptest.NewRecorder(), req)
			require.NotNil(t, result)
			d := result.OrangeFirstToken
			require.NotNil(t, d)
			require.NotNil(t, d.InboundReadMS)
			require.NotNil(t, d.PreForwardMS)
			require.LessOrEqual(t, *d.InboundReadMS, *d.PreForwardMS)
			require.NotNil(t, d.IncludesRetry)
			require.False(t, *d.IncludesRetry)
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
