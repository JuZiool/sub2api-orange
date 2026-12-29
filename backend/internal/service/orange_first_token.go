// Orange 特有：复用本次转发的首字时钟，传输层只观测，不改请求内容和调度。
package service

import (
	"context"
	"net/http"
	"net/http/httptrace"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// OrangeFirstTokenDetail 仅保留耗时、计数和白名单枚举。nil 表示该阶段未观测到。
type OrangeFirstTokenDetail struct {
	FirstTokenMS        int    `json:"first_token_ms"`
	PreForwardMS        *int   `json:"pre_forward_ms,omitempty"`
	InboundReadMS       *int   `json:"inbound_read_ms,omitempty"`
	IncludesRetry       *bool  `json:"includes_retry,omitempty"`
	PrepareMS           *int   `json:"prepare_ms"`
	ConnectionMS        *int   `json:"connection_ms"`
	WriteMS             *int   `json:"write_ms"`
	HeadersMS           *int   `json:"headers_ms"`
	OutputMS            *int   `json:"output_ms"`
	RequestBytes        *int64 `json:"request_bytes"`
	SentBytes           *int64 `json:"sent_bytes"`
	RequestEncoding     string `json:"request_encoding"`
	ResponseEncoding    string `json:"response_encoding"`
	Protocol            string `json:"protocol"`
	Reused              *bool  `json:"reused"`
	OtherInFlight       int    `json:"other_in_flight"`
	Switches            int    `json:"switches"`
	Attempts            int    `json:"attempts"`
	CompressionUS       *int64 `json:"compression_us"`
	CompressionReason   string `json:"compression_reason"`
	CompressionVerified *bool  `json:"compression_verified"`
}

const orangeForwardKey = "orange.first_token.forward"

type orangeForwardState struct {
	accountID                 int64
	repeated                  bool
	switches, other, attempts int
	start                     time.Time
	ingress                   *orangeIngressTiming
	trace                     *orangeHTTPTrace
}

var orangeActive = struct {
	sync.Mutex
	counts map[int64]int
}{counts: make(map[int64]int)}

func orangeForward(c *gin.Context) *orangeForwardState {
	if c == nil {
		return nil
	}
	v, _ := c.Get(orangeForwardKey)
	state, _ := v.(*orangeForwardState)
	return state
}

// OrangeTrackForward 统计本实例 OpenAI HTTP 转发中的其他请求，排除本次，不查询 Redis。
// 同账号重试不算换号，跨组换号也不依赖调度器可能被重置的局部计数。
func OrangeTrackForward(c *gin.Context, accountID int64, stream bool) func() {
	if c == nil || accountID <= 0 {
		return func() {}
	}
	orangeActive.Lock()
	other := orangeActive.counts[accountID]
	orangeActive.counts[accountID]++
	orangeActive.Unlock()
	if stream {
		state := &orangeForwardState{accountID: accountID, other: other}
		state.ingress = orangeIngressForRequest(c)
		if prev := orangeForward(c); prev != nil {
			state.switches = prev.switches
			state.repeated = true
			if prev.accountID != accountID {
				state.switches++
			}
		}
		c.Set(orangeForwardKey, state)
	}
	return func() {
		orangeActive.Lock()
		defer orangeActive.Unlock()
		orangeActive.counts[accountID]--
		if orangeActive.counts[accountID] == 0 {
			delete(orangeActive.counts, accountID)
		}
	}
}

func orangeFirstTokenStart(c *gin.Context, start time.Time) {
	if state := orangeForward(c); state != nil {
		state.start = start
	}
}

type orangeTraceKey struct{}

// httptrace 回调可能跨 goroutine 执行，不能捕获 gin.Context 或请求体。
type orangeHTTPTrace struct {
	mu                       sync.Mutex
	get, got, wrote, headers time.Time
	connections              int
	writes                   int
	unverified               bool
	detail                   OrangeFirstTokenDetail
}

func orangeRequestBytes(req *http.Request) *int64 {
	n := req.ContentLength
	if n < 0 || (n == 0 && req.Body != nil && req.Body != http.NoBody) {
		return nil
	}
	return &n
}

func orangeTraceUpstream(c *gin.Context, req *http.Request) *http.Request {
	state := orangeForward(c)
	if state == nil || state.start.IsZero() || req == nil {
		return req
	}
	t := &orangeHTTPTrace{}
	state.trace = t
	state.attempts++
	t.detail.RequestBytes = orangeRequestBytes(req)
	t.unverified = state.repeated || orangeEncoding(req.Header.Get("Content-Encoding")) != "identity"
	trace := &httptrace.ClientTrace{
		GetConn: func(string) {
			t.mu.Lock()
			defer t.mu.Unlock()
			t.connections++
			t.get, t.got, t.wrote = time.Now(), time.Time{}, time.Time{}
			t.detail.Reused = nil
		},
		GotConn: func(info httptrace.GotConnInfo) {
			t.mu.Lock()
			defer t.mu.Unlock()
			t.got = time.Now()
			reused := info.Reused
			t.detail.Reused = &reused
		},
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			t.mu.Lock()
			defer t.mu.Unlock()
			t.writes++
			if info.Err != nil {
				t.unverified = true
				return
			}
			t.wrote = time.Now()
		},
	}
	ctx := context.WithValue(req.Context(), orangeTraceKey{}, t)
	return req.WithContext(httptrace.WithClientTrace(ctx, trace))
}

func orangeEncoding(header string) string {
	switch enc := strings.ToLower(strings.TrimSpace(header)); enc {
	case "", "identity":
		return "identity"
	case "gzip", "zstd", "br", "deflate":
		return enc
	default:
		return "other"
	}
}

// OrangeRecordCompression 单列准备阶段内的编码耗时，不重复累加首字耗时。
func OrangeRecordCompression(req *http.Request, reason string, us *int64) {
	t, _ := req.Context().Value(orangeTraceKey{}).(*orangeHTTPTrace)
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.detail.CompressionReason = reason
	t.detail.CompressionUS = us
	if reason == "error" || reason == "ineligible" {
		t.unverified = true
	}
}

// OrangeObserveHeaders 在解压可能阻塞前调用。取最终传输请求，包含按域名启用的 gzip。
func OrangeObserveHeaders(req *http.Request, resp *http.Response) {
	if req == nil || resp == nil {
		return
	}
	t, _ := req.Context().Value(orangeTraceKey{}).(*orangeHTTPTrace)
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.headers = time.Now()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || resp.Request == nil || resp.Request.Response != nil {
		t.unverified = true
	}
	if sent := resp.Request; sent != nil {
		t.detail.SentBytes = orangeRequestBytes(sent)
		if sent.ContentLength < 0 && t.writes == 1 && !t.wrote.IsZero() {
			t.detail.SentBytes = OrangeUploadedBytes(sent)
		}
		t.detail.RequestEncoding = orangeEncoding(sent.Header.Get("Content-Encoding"))
	}
	t.detail.ResponseEncoding = orangeEncoding(resp.Header.Get("Content-Encoding"))
	if resp.Uncompressed {
		t.detail.ResponseEncoding = "gzip"
	}
	switch resp.ProtoMajor {
	case 1:
		t.detail.Protocol = "HTTP/1.1"
		if resp.ProtoMinor == 0 {
			t.detail.Protocol = "HTTP/1.0"
		}
	case 2:
		t.detail.Protocol = "HTTP/2"
	case 3:
		t.detail.Protocol = "HTTP/3"
	}
}

// OrangeFinishForward 将快照交给已有异步用量链路。仅对齐本次转发的 first_token_ms。
func OrangeFinishForward(c *gin.Context, result *OpenAIForwardResult) {
	if result == nil || !result.Stream || result.OpenAIWSMode || result.FirstTokenMs == nil {
		return
	}
	state := orangeForward(c)
	if state == nil || state.trace == nil {
		return
	}
	result.OrangeFirstToken = state.snapshot(*result.FirstTokenMs)
}

func (s *orangeForwardState) snapshot(total int) *OrangeFirstTokenDetail {
	t := s.trace
	t.mu.Lock()
	defer t.mu.Unlock()
	if total < 0 || t.headers.IsZero() || t.headers.Before(s.start) || t.headers.Sub(s.start).Milliseconds() > int64(total) {
		return nil
	}
	d := t.detail
	d.FirstTokenMS, d.OtherInFlight, d.Switches, d.Attempts = total, s.other, s.switches, s.attempts
	if t.connections > 1 {
		d.Attempts += t.connections - 1
	}
	s.ingress.apply(&d, s.start, s.repeated || d.Attempts > 1 || t.writes > 1)
	verified := !t.unverified && t.writes == 1 && t.connections == 1 && d.Attempts == 1 && d.Switches == 0 && !t.wrote.IsZero() && !t.wrote.After(t.headers) &&
		d.RequestBytes != nil && d.SentBytes != nil && *d.RequestBytes > 0 && *d.SentBytes > 0 && *d.SentBytes <= *d.RequestBytes &&
		(d.RequestEncoding == "gzip" || d.RequestEncoding == "zstd" || (d.RequestEncoding == "identity" && *d.RequestBytes == *d.SentBytes))
	d.CompressionVerified = &verified
	// 先将累计时刻取整，再作差。缺失或逆序的相邻时刻不估算，余量由 UI 单列。
	delta := func(a, b time.Time) *int {
		if a.Before(s.start) || b.Before(a) || b.After(t.headers) {
			return nil
		}
		ms := int(b.Sub(s.start).Milliseconds() - a.Sub(s.start).Milliseconds())
		return &ms
	}
	d.PrepareMS = delta(s.start, t.get)
	d.ConnectionMS = delta(t.get, t.got)
	d.WriteMS = delta(t.got, t.wrote)
	d.HeadersMS = delta(t.wrote, t.headers)
	// 非标准传输若乱序回调，避免重复计算重叠区间。只保留可确认的头后耗时。
	var prev time.Time
	for _, stamp := range [...]time.Time{t.get, t.got, t.wrote} {
		if stamp.IsZero() {
			continue
		}
		if stamp.Before(prev) {
			d.PrepareMS, d.ConnectionMS, d.WriteMS, d.HeadersMS = nil, nil, nil, nil
			break
		}
		prev = stamp
	}
	output := total - int(t.headers.Sub(s.start).Milliseconds())
	d.OutputMS = &output
	return &d
}
