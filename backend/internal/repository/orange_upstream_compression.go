// Orange 特有：只包装当前请求的客户端，账号之间共享连接池，不共享压缩策略。
package repository

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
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
	base          http.RoundTripper
	store         *orangePolicyStore
	policy        service.OrangeCompressionPolicy
	code, reason  string
	probe, stream bool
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
		t.stream = probe.Stream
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
		default:
			t.stream = policy.Results.Codec(t.code).Stream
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
	wire, reason, elapsed := orangeEncodeRequest(req, t.code, t.probe, t.stream)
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
	if wire != req {
		orangeFinishUpload(wire, resp, err)
	}
	if err == nil && resp != nil && wire != req && !t.probe {
		t.observeRejection(resp, wire.ContentLength < 0)
	}
	return resp, err
}

func (t *orangeEncodingTransport) observeRejection(resp *http.Response, streamed bool) {
	switch resp.StatusCode {
	case http.StatusLengthRequired, http.StatusNotImplemented:
		if streamed {
			t.store.disableStream(t.policy, t.code)
		}
		return
	case http.StatusBadRequest, http.StatusUnsupportedMediaType:
	default:
		return
	}
	explicit := service.OrangeEncodingRejected(resp, t.code, nil)
	var lengthRejected bool
	if !explicit && resp.Body != nil && resp.ContentLength > 0 && resp.ContentLength <= 8192 && resp.Header.Get("Content-Encoding") == "" {
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8192))
		resp.Body = &prefixedReadCloser{Reader: io.MultiReader(bytes.NewReader(body), resp.Body), Closer: resp.Body}
		explicit = err == nil && service.OrangeEncodingRejected(resp, t.code, body)
		lengthRejected = streamed && err == nil && orangeLengthRejected(body)
	}
	if explicit {
		t.store.reject(t.policy, t.code, true)
	} else if streamed && (lengthRejected || resp.StatusCode == http.StatusUnsupportedMediaType) {
		t.store.disableStream(t.policy, t.code)
	} else if resp.StatusCode == http.StatusUnsupportedMediaType {
		t.store.reject(t.policy, t.code, false)
	}
}

func orangeEncodeRequest(req *http.Request, code string, probe, stream bool) (*http.Request, string, *int64) {
	n := req.ContentLength
	if (code != "zstd" && code != "gzip") || req.Method != http.MethodPost || req.Body == nil || req.GetBody == nil || n <= 0 || len(req.Trailer) != 0 || len(req.TransferEncoding) != 0 ||
		(req.Host != "" && !strings.EqualFold(req.Host, req.URL.Host)) || !compressibleUpstreamJSON(req.Header) {
		return req, "ineligible", nil
	}
	for k := range req.Header {
		if strings.EqualFold(k, "repr-digest") || strings.EqualFold(k, "transfer-encoding") || strings.EqualFold(k, "trailer") {
			return req, "ineligible", nil
		}
	}
	if (!probe && n < upstreamGzipMinBodyBytes) || n > upstreamGzipMaxBodyBytes {
		return req, "size", nil
	}
	start := time.Now()
	wire, err := orangeCompressBody(req, code, probe, stream && (probe || n >= orangeLargeRequest))
	elapsed := time.Since(start).Microseconds()
	switch {
	case errors.Is(err, errOrangeSource):
		return req, "ineligible", nil
	case errors.Is(err, errOrangeBusy):
		return req, "busy", nil
	case errors.Is(err, io.ErrShortBuffer):
		return req, "not_smaller", &elapsed
	case err != nil:
		return req, "error", &elapsed
	}
	for k := range wire.Header {
		if strings.EqualFold(k, "content-length") || strings.EqualFold(k, "content-encoding") {
			delete(wire.Header, k)
		}
	}
	wire.Header.Set("Content-Encoding", code)
	_ = req.Body.Close()
	if wire.ContentLength < 0 {
		// 与上传重叠，不能把管道背压计入网关准备阶段的压缩耗时。
		return wire, "compressed", nil
	}
	return wire, "compressed", &elapsed
}
