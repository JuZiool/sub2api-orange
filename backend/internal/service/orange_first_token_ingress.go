// Orange 特有：在鉴权和请求预读前启动观测，保留原有转发首字起点。
package service

import (
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/gin-gonic/gin"
)

const orangeIngressKey = "orange.first_token.ingress"

// 入口状态独立于账号尝试，只保留读体计时，不持有原始请求体。
type orangeIngressTiming struct {
	start    time.Time
	mu       sync.Mutex
	read     time.Duration
	complete time.Time
}

type orangeIngressBody struct {
	io.ReadCloser
	timing             *orangeIngressTiming
	expected, received int64
	done               bool
}

func orangeIngressForRequest(c *gin.Context) *orangeIngressTiming {
	v, _ := c.Get(orangeIngressKey)
	timing, _ := v.(*orangeIngressTiming)
	return timing
}

// OrangeObserveIngress 只包裹已限流的原始流。此时尚未解析 stream，最终仅随有首字的 HTTP 流式快照保存。
func OrangeObserveIngress(c *gin.Context, limited io.ReadCloser) io.ReadCloser {
	req := c.Request
	if req == nil || req.Method != http.MethodPost || req.Body == nil || req.Body == http.NoBody {
		return limited
	}
	switch c.FullPath() {
	case "/v1/messages", "/v1/chat/completions", "/chat/completions",
		"/v1/responses", "/v1/responses/*subpath", "/responses", "/responses/*subpath",
		"/backend-api/codex/responses", "/backend-api/codex/responses/*subpath":
	default:
		return limited
	}
	if _, cached := req.Body.(*httputil.PrereadBody); cached || orangeIngressForRequest(c) != nil {
		return limited
	}
	timing := &orangeIngressTiming{start: time.Now()}
	c.Set(orangeIngressKey, timing)
	return &orangeIngressBody{ReadCloser: limited, timing: timing, expected: req.ContentLength}
}

// Read 只累计原始流各次 Read 内的时间。解压、回填和两次读取间的处理均留在网关处理。
func (b *orangeIngressBody) Read(p []byte) (int, error) {
	start := time.Now()
	n, err := b.ReadCloser.Read(p)
	end := time.Now()
	t := b.timing
	t.mu.Lock()
	defer t.mu.Unlock()
	if !b.done {
		t.read += end.Sub(start)
		b.received += int64(n)
		if err != nil {
			b.done = true
			if err == io.EOF && b.received > 0 && (b.expected < 0 || b.received == b.expected) {
				t.complete = end
			}
		}
	}
	return n, err
}

// apply 使用最后一次转发的真实起点。读体未完成时仍保留可信的转发前耗时。
func (t *orangeIngressTiming) apply(d *OrangeFirstTokenDetail, forward time.Time, retry bool) {
	if t == nil || t.start.IsZero() || forward.Before(t.start) {
		return
	}
	before := forward.Sub(t.start)
	pre := int(before.Milliseconds())
	d.PreForwardMS, d.IncludesRetry = &pre, &retry
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.complete.IsZero() || t.complete.After(forward) || t.read < 0 || t.read > before {
		return
	}
	read := int(t.read.Milliseconds())
	d.InboundReadMS = &read
}
