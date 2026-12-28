// Orange 特有：用虚拟时钟验证读体与排队各自只计一次。
package service

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type orangeTimedBody struct {
	delay  time.Duration
	closed bool
}

func (b *orangeTimedBody) Read(p []byte) (int, error) {
	time.Sleep(b.delay)
	return copy(p, "ab"), io.EOF
}

func (b *orangeTimedBody) Close() error {
	b.closed = true
	return nil
}

func TestOrangeFirstTokenIngressClock(t *testing.T) {
	for _, tc := range []struct {
		name                        string
		read, queue, gateway, total int
		retry                       bool
	}{
		{"normal", 720, 200, 240, 4000, false},
		{"upload", 1220, 200, 240, 4500, false},
		{"queue", 720, 700, 740, 4500, false},
		{"same account retry", 720, 200, 740, 4500, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				const ms = time.Millisecond
				r := gin.New()
				body := &orangeTimedBody{delay: time.Duration(tc.read) * ms}
				r.POST("/v1/responses", func(c *gin.Context) {
					c.Request.Body = OrangeObserveIngress(c, c.Request.Body)
					data, err := io.ReadAll(c.Request.Body)
					require.NoError(t, err)
					require.Equal(t, "ab", string(data))
					require.NoError(t, c.Request.Body.Close())
					if tc.retry {
						release := OrangeTrackForward(c, 77102, true)
						orangeFirstTokenStart(c, time.Now())
						time.Sleep(500 * ms)
						release()
					}
					time.Sleep(time.Duration(tc.queue) * ms)
					defer OrangeTrackForward(c, 77102, true)()
					orangeFirstTokenStart(c, time.Now())
					upstream := orangeTraceUpstream(c, httptest.NewRequest(http.MethodPost, "/", nil))
					trace := httptrace.ContextClientTrace(upstream.Context())
					time.Sleep(40 * ms)
					trace.GetConn("local")
					time.Sleep(16 * ms)
					trace.GotConn(httptrace.GotConnInfo{})
					time.Sleep(84 * ms)
					trace.WroteRequest(httptrace.WroteRequestInfo{})
					time.Sleep(2900 * ms)
					OrangeObserveHeaders(upstream, &http.Response{StatusCode: 200, Request: upstream})
					time.Sleep(40 * ms)
					f := int(time.Since(orangeForward(c).start).Milliseconds())
					result := &OpenAIForwardResult{Stream: true, FirstTokenMs: &f}
					OrangeFinishForward(c, result)
					d := result.OrangeFirstToken
					require.NotNil(t, d)
					require.Equal(t, 3080, d.FirstTokenMS)
					require.Equal(t, &tc.retry, d.IncludesRetry)
					require.Equal(t, &tc.read, d.InboundReadMS)
					require.NotNil(t, d.PreForwardMS)
					require.Equal(t, tc.total, *d.PreForwardMS+d.FirstTokenMS)
					require.Equal(t, tc.gateway, *d.PreForwardMS-*d.InboundReadMS+*d.PrepareMS)
					require.Equal(t, []int{16, 84, 2900, 40}, []int{*d.ConnectionMS, *d.WriteMS, *d.HeadersMS, *d.OutputMS})
				})
				req := httptest.NewRequest(http.MethodPost, "/v1/responses", body)
				req.ContentLength = 2
				r.ServeHTTP(httptest.NewRecorder(), req)
				require.True(t, body.closed)
			})
		})
	}
}

func TestOrangeFirstTokenIngressRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		timing := &orangeIngressTiming{start: time.Now()}
		body := &orangeIngressBody{ReadCloser: io.NopCloser(strings.NewReader("ab")), timing: timing, expected: -1}
		p := make([]byte, 1)
		_, err := body.Read(p)
		require.NoError(t, err)
		d := &OrangeFirstTokenDetail{}
		timing.apply(d, time.Now(), false)
		require.Nil(t, d.InboundReadMS)
		time.Sleep(500 * time.Millisecond)
		_, err = io.ReadAll(body)
		require.NoError(t, err)
		timing.apply(d, time.Now(), false)
		require.Zero(t, *d.InboundReadMS)
		require.Equal(t, 500, *d.PreForwardMS)
	})

	for _, length := range []int64{2, 3} {
		timing := &orangeIngressTiming{start: time.Now()}
		raw := io.NopCloser(strings.NewReader("ab"))
		if length == 2 {
			raw = http.MaxBytesReader(httptest.NewRecorder(), raw, 1)
		}
		body := &orangeIngressBody{ReadCloser: raw, timing: timing, expected: length}
		_, err := io.ReadAll(body)
		if length == 2 {
			require.ErrorAs(t, err, new(*http.MaxBytesError))
		} else {
			require.NoError(t, err)
		}
		d := &OrangeFirstTokenDetail{}
		timing.apply(d, time.Now(), false)
		require.NotNil(t, d.PreForwardMS)
		require.Nil(t, d.InboundReadMS)
	}
}

func TestOrangeFirstTokenIngressRetryFlags(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		attempts, connections, writes int
		retry                         bool
	}{
		{1, 1, 1, false}, {2, 1, 1, true}, {1, 2, 1, true}, {1, 1, 2, true},
	} {
		state := &orangeForwardState{
			start: now, attempts: tc.attempts,
			ingress: &orangeIngressTiming{start: now, complete: now},
			trace:   &orangeHTTPTrace{headers: now, connections: tc.connections, writes: tc.writes},
		}
		d := state.snapshot(0)
		require.Equal(t, &tc.retry, d.IncludesRetry)
		require.Zero(t, *d.PreForwardMS)
		require.Zero(t, *d.InboundReadMS)
	}
}

func TestOrangeFirstTokenIngressRoutes(t *testing.T) {
	for _, tc := range []struct {
		method, path    string
		cached, observe bool
	}{
		{"POST", "/v1/messages", false, true},
		{"POST", "/chat/completions", false, true},
		{"POST", "/responses", false, true},
		{"POST", "/backend-api/codex/responses/*subpath", false, true},
		{"POST", "/v1/files", false, false},
		{"GET", "/v1/responses", false, false},
		{"POST", "/v1/responses", true, false},
	} {
		r := gin.New()
		r.Handle(tc.method, tc.path, func(c *gin.Context) {
			if tc.cached {
				c.Request.Body = httputil.NewPrereadBody([]byte("ab"))
			}
			limited := http.MaxBytesReader(c.Writer, c.Request.Body, 2)
			got := OrangeObserveIngress(c, limited)
			require.Equal(t, tc.observe, got != limited)
			require.Same(t, got, OrangeObserveIngress(c, got))
		})
		req := httptest.NewRequest(tc.method, strings.Replace(tc.path, "*subpath", "compact", 1), strings.NewReader("ab"))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code)
	}
}
