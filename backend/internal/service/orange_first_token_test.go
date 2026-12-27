package service

import (
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOrangeFirstTokenStages(t *testing.T) {
	start := time.Now()
	at := func(ms int) time.Time { return start.Add(time.Duration(ms) * time.Millisecond) }
	trace := &orangeHTTPTrace{get: at(80), got: at(290), wrote: at(6610), headers: at(7850)}
	state := &orangeForwardState{trace: trace, start: start, attempts: 1}
	detail := state.snapshot(12380)
	require.Equal(t, []int{80, 210, 6320, 1240, 4530}, []int{*detail.PrepareMS, *detail.ConnectionMS, *detail.WriteMS, *detail.HeadersMS, *detail.OutputMS})
	trace.got = time.Time{}
	detail = state.snapshot(12380)
	require.Nil(t, detail.ConnectionMS)
	require.Nil(t, detail.WriteMS)
	require.Equal(t, 1240, *detail.HeadersMS)
	require.Nil(t, state.snapshot(1))
	trace.wrote = at(9000)
	require.Nil(t, state.snapshot(12380).HeadersMS)
	trace.got, trace.wrote = at(500), at(100)
	require.Nil(t, state.snapshot(12380).HeadersMS)
	trace.headers = time.Time{}
	require.Nil(t, state.snapshot(12380))
}

func TestOrangeFirstTokenScopeAndRetry(t *testing.T) {
	a, _ := gin.CreateTestContext(httptest.NewRecorder())
	b, _ := gin.CreateTestContext(httptest.NewRecorder())
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	require.Same(t, req, orangeTraceUpstream(a, req))
	release := OrangeTrackForward(b, 80121, false)
	require.Nil(t, orangeForward(b))
	OrangeTrackForward(a, 80121, true)()
	require.Equal(t, 1, orangeForward(a).other)
	release()
	OrangeTrackForward(a, 80121, true)()
	require.Zero(t, orangeForward(a).other)
	OrangeTrackForward(a, 80122, true)()
	orangeFirstTokenStart(a, time.Now())
	_ = orangeTraceUpstream(a, req)
	upstream := orangeTraceUpstream(a, req)
	trace := httptrace.ContextClientTrace(upstream.Context())
	trace.GetConn("private")
	trace.GotConn(httptrace.GotConnInfo{Reused: true})
	trace.WroteRequest(httptrace.WroteRequestInfo{})
	OrangeObserveHeaders(upstream, &http.Response{Request: upstream, Uncompressed: true, ProtoMajor: 2})
	ms := 1000
	result := &OpenAIForwardResult{Stream: true, FirstTokenMs: &ms, OpenAIWSMode: true}
	OrangeFinishForward(a, result)
	require.Nil(t, result.OrangeFirstToken)
	result.OpenAIWSMode = false
	OrangeFinishForward(a, result)
	d := result.OrangeFirstToken
	require.NotNil(t, d)
	require.Equal(t, 1, d.Switches)
	require.Equal(t, 2, d.Attempts)
	require.True(t, *d.Reused)
	require.Equal(t, "HTTP/2", d.Protocol)
	require.Equal(t, "gzip", d.ResponseEncoding)
	require.Equal(t, "other", orangeEncoding("private-value"))
}
