//go:build unit

package service

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/stretchr/testify/require"
)

// 只模拟传输层完成的计数，不调用真实上游或数据库。
type orangeStreamProbeStub struct {
	HTTPUpstream
	policy OrangeCompressionPolicy
	adjust func(*http.Response)
	calls  []OrangeCompressionProbe
	locked bool
}

func (s *orangeStreamProbeStub) OrangeCompressionStore() OrangeCompressionStore { return s }

func (s *orangeStreamProbeStub) CompressionStats(context.Context, int64, int) ([]OrangeTrafficRow, error) {
	panic("unexpected stats call")
}

func (s *orangeStreamProbeStub) LoadPolicy(context.Context, int64, string) (OrangeCompressionPolicy, error) {
	return s.policy, nil
}

func (s *orangeStreamProbeStub) SavePolicy(_ context.Context, p OrangeCompressionPolicy) error {
	if p.Version != s.policy.Version {
		return ErrOrangeCompressionConflict
	}
	s.policy = p
	s.policy.Version++
	return nil
}

func (s *orangeStreamProbeStub) ClaimProbe(context.Context, int64) (func(), error) {
	if s.locked {
		return nil, ErrOrangeCompressionBusy
	}
	s.locked = true
	return func() { s.locked = false }, nil
}

func (s *orangeStreamProbeStub) DoWithTLS(req *http.Request, _ string, _ int64, _ int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	defer req.Body.Close()
	probe := OrangeProbeFromRequest(req)
	s.calls = append(s.calls, *probe)
	if probe.Encoding != "identity" {
		req.Header.Set("Content-Encoding", probe.Encoding)
	}
	if probe.Stream {
		var sent atomic.Int64
		sent.Store(112)
		req = req.WithContext(WithOrangeUpload(req.Context(), &sent))
		req.ContentLength = -1
	}
	resp := &http.Response{Request: req, StatusCode: 200,
		Body: io.NopCloser(strings.NewReader(`data: {"type":"response.output_text.delta","delta":"ok"}`))}
	if s.adjust != nil {
		s.adjust(resp)
	}
	return resp, nil
}

func orangeStreamControlFixture(t *testing.T) (*AccountTestService, *orangeStreamProbeStub, OrangeCompressionInput) {
	t.Helper()
	up := &orangeStreamProbeStub{}
	repo := &accountTestLoggingRepo{account: &Account{
		ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key": "test", "base_url": "https://example.invalid",
			"model_mapping": map[string]any{"text": "gpt-5.5", "paint": "gpt-image-2"},
		},
	}}
	s := &AccountTestService{accountRepo: repo, cfg: &config.Config{}, httpUpstream: up}
	in := OrangeCompressionInput{Endpoint: "responses", Mode: "auto", Model: "text"}
	report, err := s.OrangeCompression(t.Context(), 1, "apply", in)
	require.NoError(t, err)
	require.Equal(t, "zstd", report.Policy.ActiveCoding)
	in.Version, in.Mode = report.Policy.Version, "stream"
	return s, up, in
}

func TestOrangeCompressionStreamDirect(t *testing.T) {
	for _, code := range []string{"zstd", "gzip"} {
		t.Run(code, func(t *testing.T) {
			s, up, in := orangeStreamControlFixture(t)
			if code == "gzip" {
				up.policy.Results.Zstd.PausedUntil = time.Now().Add(time.Hour).Unix()
			}
			in.Model = ""
			up.locked = true // 应用策略不能占用探测锁或发起测试。
			before := up.policy.Results
			want := before
			want.Codec(code).Stream = true
			report, err := s.OrangeCompression(t.Context(), 1, "apply", in)
			require.NoError(t, err)
			require.Empty(t, report.Attempts)
			require.Equal(t, code, report.Policy.ActiveCoding)
			require.Equal(t, "auto", report.Policy.Mode)
			require.Equal(t, want, report.Policy.Results)
			require.Equal(t, want, up.policy.Results)
			require.Equal(t, in.Version+1, report.Policy.Version)
			_, err = s.OrangeCompression(t.Context(), 1, "apply", in)
			require.ErrorIs(t, err, ErrOrangeCompressionConflict)
			in.Mode, in.Version = "buffered", report.Policy.Version
			disabled, err := s.OrangeCompression(t.Context(), 1, "apply", in)
			require.NoError(t, err)
			require.Equal(t, before, disabled.Policy.Results)
			require.True(t, up.locked)
			require.Empty(t, up.calls)
		})
	}
}

func TestOrangeCompressionStreamDirectGuards(t *testing.T) {
	s, up, in := orangeStreamControlFixture(t)
	in.Model = ""
	for _, mode := range []string{"off", "inherit", "zstd"} {
		up.policy.Mode = mode
		up.policy.Results.Zstd.Rejected = true
		_, err := s.OrangeCompression(t.Context(), 1, "apply", in)
		require.ErrorIs(t, err, ErrOrangeCompressionInput)
	}
	up.policy.Results.Zstd.Rejected = false
	up.policy.Results.Zstd.PausedUntil = time.Now().Add(time.Hour).Unix()
	_, err := s.OrangeCompression(t.Context(), 1, "apply", in)
	require.ErrorIs(t, err, ErrOrangeCompressionInput)
	up.policy.Mode = "auto"
	s.accountRepo.(*accountTestLoggingRepo).account.Credentials["api_key"] = "changed"
	_, err = s.OrangeCompression(t.Context(), 1, "apply", in)
	require.ErrorIs(t, err, ErrOrangeCompressionInput)
	require.Equal(t, in.Version, up.policy.Version)
	require.Empty(t, up.calls)
}

func TestOrangeCompressionStreamProbeAndDisable(t *testing.T) {
	s, up, in := orangeStreamControlFixture(t)
	// 自动模式下 Zstd 暂停时应验证实际选择的 Gzip，不重发原文或切换算法。
	up.policy.Results.Zstd.PausedUntil = time.Now().Add(time.Hour).Unix()
	up.policy.Results.Zstd.Stream = true
	report, err := s.OrangeCompression(t.Context(), 1, "test", in)
	require.NoError(t, err)
	require.False(t, up.locked)
	require.Len(t, up.calls, 1)
	require.True(t, up.calls[0].Stream)
	require.Equal(t, "gzip", up.calls[0].Encoding)
	require.Len(t, report.Attempts, 1)
	require.Equal(t, "passed", report.Attempts[0].Result)
	require.EqualValues(t, 112, report.Attempts[0].Sent)
	require.True(t, report.Policy.Results.Gzip.Stream)
	require.True(t, report.Policy.Results.Zstd.Stream)
	require.Empty(t, up.policy.ActiveCoding)
	require.Equal(t, "gzip", report.Policy.ActiveCoding)
	require.Empty(t, report.Policy.Results.Gzip.Result)
	require.Zero(t, report.Policy.Results.Gzip.TestedAt)
	read, err := s.OrangeCompression(t.Context(), 1, "read", in)
	require.NoError(t, err)
	require.Equal(t, report.Policy, read.Policy)
	in.Version, in.Mode = read.Policy.Version, "buffered"
	disabled, err := s.OrangeCompression(t.Context(), 1, "apply", in)
	require.NoError(t, err)
	require.False(t, disabled.Policy.Results.Gzip.Stream)
	require.False(t, disabled.Policy.Results.Zstd.Stream)
	require.Equal(t, "auto", disabled.Policy.Mode)
	require.Equal(t, "gzip", disabled.Policy.ActiveCoding)
	require.Len(t, up.calls, 1)
}

func TestOrangeCompressionStreamFailuresKeepBufferedPolicy(t *testing.T) {
	for name, adjust := range map[string]func(*http.Response){
		"length required": func(r *http.Response) { r.StatusCode = 411 },
		"length known":    func(r *http.Response) { r.Request.ContentLength = 112 },
		"length header":   func(r *http.Response) { r.Request.Header.Set("Content-Length", "112") },
		"wrong target":    func(r *http.Response) { r.Request.URL.Path = "/v1/chat/completions" },
		"incomplete": func(r *http.Response) {
			r.Request = r.Request.WithContext(WithOrangeUpload(r.Request.Context(), &atomic.Int64{}))
		},
		"no output":            func(r *http.Response) { r.Body = http.NoBody },
		"mismatched algorithm": func(r *http.Response) { r.Request.Header.Set("Content-Encoding", "gzip") },
	} {
		t.Run(name, func(t *testing.T) {
			s, up, in := orangeStreamControlFixture(t)
			up.policy.Results.Zstd.Result = "passed"
			want := up.policy.Results
			up.policy.Results.Zstd.Stream = true
			up.adjust = adjust
			report, err := s.OrangeCompression(t.Context(), 1, "test", in)
			require.NoError(t, err)
			require.Len(t, up.calls, 1)
			require.NotEqual(t, "passed", report.Attempts[0].Result)
			require.Equal(t, want, up.policy.Results)
			require.Equal(t, "zstd", report.Policy.ActiveCoding)
		})
	}
}

func TestOrangeCompressionStreamAuthorization(t *testing.T) {
	s, up, in := orangeStreamControlFixture(t)
	for _, tc := range []struct{ action, mode, model string }{
		{"apply", "invalid", in.Model}, {"test", "buffered", in.Model}, {"test", "stream", ""}, {"test", "stream", "paint"},
	} {
		bad := in
		bad.Model, bad.Mode = tc.model, tc.mode
		_, err := s.OrangeCompression(t.Context(), 1, tc.action, bad)
		require.ErrorIs(t, err, ErrOrangeCompressionInput)
	}
	up.policy.Mode = "off"
	_, err := s.OrangeCompression(t.Context(), 1, "test", in)
	require.ErrorIs(t, err, ErrOrangeCompressionInput)
	require.Empty(t, up.calls)
	up.policy.Mode = "auto"
	up.adjust = func(*http.Response) { up.policy.Version++ }
	_, err = s.OrangeCompression(t.Context(), 1, "test", in)
	require.ErrorIs(t, err, ErrOrangeCompressionConflict)
	require.False(t, up.policy.Results.Zstd.Stream)
	in.Version = up.policy.Version
	up.adjust = func(*http.Response) { s.accountRepo.(*accountTestLoggingRepo).account.Credentials["api_key"] = "new" }
	_, err = s.OrangeCompression(t.Context(), 1, "test", in)
	require.ErrorIs(t, err, ErrOrangeCompressionConflict)
	require.False(t, up.policy.Results.Zstd.Stream)
	require.False(t, up.locked)
	up.policy.Results.Zstd.Stream = true
	stale, err := s.OrangeCompression(t.Context(), 1, "read", in)
	require.NoError(t, err)
	require.True(t, stale.Policy.Stale)
	require.Equal(t, "identity", stale.Policy.ActiveCoding)
	require.False(t, stale.Policy.Results.Zstd.Stream)
	_, err = s.OrangeCompression(t.Context(), 1, "test", in)
	require.ErrorIs(t, err, ErrOrangeCompressionInput)
	require.Len(t, up.calls, 2)
}

func TestOrangeCompressionStreamCancellation(t *testing.T) {
	s, up, in := orangeStreamControlFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	up.adjust = func(*http.Response) { cancel() }
	_, err := s.OrangeCompression(ctx, 1, "test", in)
	require.ErrorIs(t, err, context.Canceled)
	require.False(t, up.locked)
	require.Equal(t, in.Version, up.policy.Version)
	require.False(t, up.policy.Results.Zstd.Stream)
	require.Len(t, up.calls, 1)
}

func TestOrangeCompressionStreamNeverGrantedByOrdinaryProbe(t *testing.T) {
	s, up, in := orangeStreamControlFixture(t)
	in.Mode = "auto"
	report, err := s.OrangeCompression(t.Context(), 1, "test", in)
	require.NoError(t, err)
	require.Len(t, up.calls, 2)
	require.False(t, up.calls[0].Stream)
	require.False(t, up.calls[1].Stream)
	require.Equal(t, "passed", report.Policy.Results.Zstd.Result)
	require.False(t, report.Policy.Results.Zstd.Stream)
	for _, mode := range []string{"gzip", "inherit", "off"} {
		p := report.Policy
		p.Results.Zstd.Stream = true
		require.NoError(t, p.apply(mode, time.Now()))
		require.False(t, p.Results.Zstd.Stream)
	}
}
