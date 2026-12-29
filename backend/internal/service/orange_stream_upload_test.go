package service

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOrangeStreamUploadMetrics(t *testing.T) {
	for _, state := range []string{"sent", "early", "short", "failed", "retry"} {
		t.Run(state, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			OrangeTrackForward(c, 42099, true)()
			orangeFirstTokenStart(c, time.Now())
			raw := httptest.NewRequest(http.MethodPost, "/responses", strings.NewReader(strings.Repeat("a", 1000)))
			req := orangeTraceUpstream(c, raw)
			OrangeRecordCompression(req, "compressed", nil)
			var completed atomic.Int64
			wire := req.Clone(WithOrangeUpload(req.Context(), &completed))
			wire.ContentLength = -1
			wire.Header.Set("Content-Encoding", "zstd")
			trace := httptrace.ContextClientTrace(wire.Context())
			trace.GetConn("local")
			trace.GotConn(httptrace.GotConnInfo{})
			if state != "short" {
				completed.Store(173)
			}
			if state == "failed" {
				trace.WroteRequest(httptrace.WroteRequestInfo{Err: io.ErrClosedPipe})
			} else if state != "early" {
				trace.WroteRequest(httptrace.WroteRequestInfo{})
			}
			if state == "retry" {
				trace.WroteRequest(httptrace.WroteRequestInfo{})
			}
			OrangeObserveHeaders(req, &http.Response{Request: wire, StatusCode: 200, ProtoMajor: 2})
			d := orangeForward(c).snapshot(1000)
			require.NotNil(t, d)
			require.Equal(t, state == "sent", *d.CompressionVerified)
			require.Nil(t, d.CompressionUS)
			if state == "sent" {
				require.EqualValues(t, 173, *d.SentBytes)
				require.EqualValues(t, 1000, *d.RequestBytes)
			} else {
				require.Nil(t, d.SentBytes)
			}
		})
	}
}
