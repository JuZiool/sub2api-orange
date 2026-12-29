// Orange 特有：只包装当前请求的客户端，账号之间共享连接池，不共享压缩策略。
package repository

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/klauspost/compress/zstd"
)

func orangeEndpoint(req *http.Request) string {
	if req == nil || req.Method != http.MethodPost || req.URL == nil {
		return ""
	}
	path := strings.TrimSuffix(req.URL.EscapedPath(), "/")
	switch {
	case strings.HasSuffix(path, "/responses"):
		return "responses"
	case strings.HasSuffix(path, "/chat/completions"):
		return "chat"
	case strings.HasSuffix(path, "/messages"):
		return "messages"
	}
	return ""
}

func orangeRequestToken(h http.Header) string {
	var token string
	for k, v := range h {
		if len(v) != 1 {
			continue
		}
		if strings.EqualFold(k, "x-api-key") {
			return v[0]
		}
		if strings.EqualFold(k, "authorization") && len(v[0]) > 7 && strings.EqualFold(v[0][:7], "bearer ") {
			token = v[0][7:]
		}
	}
	return token
}

type orangeEncodingTransport struct {
	base         http.RoundTripper
	store        *orangePolicyStore
	policy       service.OrangeCompressionPolicy
	code, reason string
	probe        bool
}

func (s *httpUpstreamService) orangeRequestClient(client *http.Client, req *http.Request, id int64, proxy string) *http.Client {
	endpoint := orangeEndpoint(req)
	if endpoint == "" || client == nil {
		return s.httpClientWithGzip(client)
	}
	probe := service.OrangeProbeFromRequest(req)
	t := &orangeEncodingTransport{store: s.orangePolicies, base: client.Transport}
	if probe != nil {
		t.probe = true
		t.code = probe.Encoding
		t.policy.Target = service.OrangeCompressionTarget(req.URL)
	} else {
		if s.orangePolicies == nil {
			return s.httpClientWithGzip(client)
		}
		policy, stale := s.orangePolicies.policy(orangePolicyKey{id, endpoint})
		if policy.Mode == "" || policy.Mode == "inherit" {
			return s.httpClientWithGzip(client)
		}
		t.policy = policy
		t.code = policy.Coding(time.Now())
		switch {
		case stale || policy.Target != service.OrangeCompressionTarget(req.URL) || s.cfg == nil ||
			service.OrangeCredentialRevision(s.cfg.JWT.Secret, orangeRequestToken(req.Header), proxy) != policy.CredentialRevision:
			t.code, t.reason = "identity", "stale"
		case policy.Mode == "off":
			t.reason = "off"
		case t.code == "identity":
			t.reason = "paused"
		}
	}
	clone := *client
	if t.base == nil {
		t.base = http.DefaultTransport
	}
	clone.Transport = t
	if t.probe {
		clone.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	return &clone
}

func (t *orangeEncodingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Response != nil || (t.code != "identity" && service.OrangeCompressionTarget(req.URL) != t.policy.Target) {
		return t.base.RoundTrip(req)
	}
	if t.code == "identity" {
		service.OrangeRecordCompression(req, t.reason, nil)
		return t.base.RoundTrip(req)
	}
	wire, reason, elapsed := orangeEncodeRequest(req, t.code, t.probe)
	service.OrangeRecordCompression(req, reason, elapsed)
	if err := req.Context().Err(); err != nil {
		if wire.Body != nil {
			_ = wire.Body.Close()
		}
		return nil, err
	}
	if wire == req && t.probe {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, errors.New("compression probe not sent")
	}
	resp, err := t.base.RoundTrip(wire)
	if err == nil && resp != nil && wire != req && !t.probe && (resp.StatusCode == 400 || resp.StatusCode == 415) {
		explicit := service.OrangeEncodingRejected(resp, t.code, nil)
		if !explicit && resp.Body != nil && resp.ContentLength > 0 && resp.ContentLength <= 8192 && resp.Header.Get("Content-Encoding") == "" {
			body, readErr := io.ReadAll(io.LimitReader(resp.Body, 8192))
			resp.Body = &prefixedReadCloser{Reader: io.MultiReader(bytes.NewReader(body), resp.Body), Closer: resp.Body}
			explicit = readErr == nil && service.OrangeEncodingRejected(resp, t.code, body)
		}
		if explicit || resp.StatusCode == 415 {
			t.store.reject(t.policy, t.code, explicit)
		}
	}
	return resp, err
}

var orangeEncodingSlots = make(chan struct{}, 2)
var orangeEncodingReserved atomic.Int64

const orangeChunk = 32 << 10

// 允许一份 64 MiB 请求的编码输出和复制缓冲区同时占用预算。
const orangeBufferBudget = upstreamGzipMaxBodyBytes + orangeChunk

func orangeOutputLimit(n int64, probe bool) int64 {
	// 业务请求至少省 1 字节。探针用短文本验证解码能力，允许编码开销。
	if probe {
		return n + 4096
	}
	return n - 1
}

type orangeOutput struct {
	data []byte
	ctx  context.Context
}

func (o *orangeOutput) Write(b []byte) (int, error) {
	if err := o.ctx.Err(); err != nil {
		return 0, err
	}
	if len(b) > cap(o.data)-len(o.data) {
		return 0, io.ErrShortBuffer
	}
	o.data = append(o.data, b...)
	return len(b), nil
}

func orangeEncodeRequest(req *http.Request, code string, probe bool) (*http.Request, string, *int64) {
	n := req.ContentLength
	if req.Method != http.MethodPost || req.Body == nil || req.GetBody == nil || n <= 0 || len(req.Trailer) != 0 || len(req.TransferEncoding) != 0 ||
		(req.Host != "" && !strings.EqualFold(req.Host, req.URL.Host)) || !compressibleUpstreamJSON(req.Header) {
		return req, "ineligible", nil
	}
	for k := range req.Header {
		if strings.EqualFold(k, "repr-digest") {
			return req, "ineligible", nil
		}
	}
	if (!probe && n < upstreamGzipMinBodyBytes) || n > upstreamGzipMaxBodyBytes {
		return req, "size", nil
	}
	maxOutput := orangeOutputLimit(n, probe)
	reserve := maxOutput + orangeChunk
	select {
	case orangeEncodingSlots <- struct{}{}:
	default:
		return req, "busy", nil
	}
	defer func() { <-orangeEncodingSlots }()
	if orangeEncodingReserved.Add(reserve) > orangeBufferBudget {
		orangeEncodingReserved.Add(-reserve)
		return req, "busy", nil
	}
	defer orangeEncodingReserved.Add(-reserve)
	src, err := req.GetBody()
	if err != nil || src == nil {
		return req, "ineligible", nil
	}
	defer func() { _ = src.Close() }()
	start := time.Now()
	out := &orangeOutput{data: make([]byte, 0, maxOutput), ctx: req.Context()}
	var writer io.WriteCloser
	switch code {
	case "zstd":
		writer, err = zstd.NewWriter(out,
			zstd.WithEncoderLevel(zstd.SpeedFastest),
			zstd.WithEncoderConcurrency(1),
			zstd.WithWindowSize(1<<20),
			zstd.WithLowerEncoderMem(true),
			// Orange 特有：让最快档也尝试压缩缺少重复片段的 Base64 字面量。
			zstd.WithAllLitEntropyCompression(true),
		)
	case "gzip":
		writer, err = gzip.NewWriterLevel(out, gzip.BestSpeed)
	default:
		return req, "ineligible", nil
	}
	if err != nil {
		return req, "error", nil
	}
	copied, copyErr := io.CopyBuffer(writer, io.LimitReader(src, n+1), make([]byte, orangeChunk))
	closeErr := writer.Close()
	elapsed := time.Since(start).Microseconds()
	if errors.Is(copyErr, io.ErrShortBuffer) || errors.Is(closeErr, io.ErrShortBuffer) {
		return req, "not_smaller", &elapsed
	}
	if copyErr != nil || closeErr != nil || copied != n || len(out.data) == 0 {
		return req, "error", &elapsed
	}
	wire := req.Clone(req.Context())
	for k := range wire.Header {
		if strings.EqualFold(k, "content-length") || strings.EqualFold(k, "content-encoding") {
			delete(wire.Header, k)
		}
	}
	wire.Header.Set("Content-Encoding", code)
	wire.ContentLength = int64(len(out.data))
	encoded := out.data
	// 避免小压缩结果在整个 SSE 响应期间持有大块预分配空间。
	if len(encoded)*2 < cap(encoded) {
		extra := int64(len(encoded))
		if orangeEncodingReserved.Add(extra) <= orangeBufferBudget {
			encoded = bytes.Clone(encoded)
		}
		orangeEncodingReserved.Add(-extra)
	}
	wire.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(encoded)), nil }
	wire.Body, _ = wire.GetBody()
	_ = req.Body.Close()
	return wire, "compressed", &elapsed
}
