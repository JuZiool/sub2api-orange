package repository

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/klauspost/compress/zstd"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func orangeReq(t testing.TB, address string, data []byte) *http.Request {
	t.Helper()
	req, err := http.NewRequest("POST", address, bytes.NewReader(data))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer local-test")
	return req
}

func orangeFixture(req *http.Request, code string) *orangePolicyStore {
	policy := service.OrangeCompressionPolicy{AccountID: 1, Version: 1, Endpoint: "responses", Mode: code,
		Target: service.OrangeCompressionTarget(req.URL), CredentialRevision: service.OrangeCredentialRevision("", "local-test", "")}
	policy.Results.Codec(code).Enabled = true
	return &orangePolicyStore{refreshed: time.Now(), policies: map[orangePolicyKey]service.OrangeCompressionPolicy{{1, "responses"}: policy}, pending: map[orangePolicyKey]int64{}}
}

func orangeRead(data []byte, code string) ([]byte, error) {
	switch code {
	case "gzip":
		r, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		plain, readErr := io.ReadAll(r)
		closeErr := r.Close()
		if readErr != nil {
			return nil, readErr
		}
		return plain, closeErr
	case "zstd":
		dec, err := zstd.NewReader(nil)
		if err != nil {
			return nil, err
		}
		defer dec.Close()
		return dec.DecodeAll(data, nil)
	}
	return data, nil
}

func TestOrangeCompressionBoundaries(t *testing.T) {
	data := bytes.Repeat([]byte("abcd"), 4096)
	for _, code := range []string{"gzip", "zstd"} {
		req := orangeReq(t, "https://example.test/v1/responses", data)
		req.Header["content-length"] = []string{"16384"}
		wire, reason, duration := orangeEncodeRequest(req, code, false, false)
		require.Equal(t, "compressed", reason)
		require.NotNil(t, duration)
		require.NotSame(t, req, wire)
		require.NotContains(t, wire.Header, "content-length")
		require.Empty(t, req.Header.Get("Content-Encoding"))
		replay, err := wire.GetBody()
		require.NoError(t, err)
		encoded, err := io.ReadAll(replay)
		require.NoError(t, err)
		require.Equal(t, wire.ContentLength, int64(len(encoded)))
		decoded, err := orangeRead(encoded, code)
		require.NoError(t, err)
		require.Equal(t, data, decoded)
		plain, err := req.GetBody()
		require.NoError(t, err)
		original, err := io.ReadAll(plain)
		require.NoError(t, err)
		require.Equal(t, data, original)
		require.NoError(t, wire.Body.Close())
	}
	for name, change := range map[string]func(*http.Request){
		"signature":  func(r *http.Request) { r.Header.Set("Signature", "abc") },
		"chunked":    func(r *http.Request) { r.Header["transfer-encoding"] = []string{"chunked"} },
		"trailer":    func(r *http.Request) { r.Header.Set("Trailer", "Digest") },
		"unreadable": func(r *http.Request) { r.GetBody = func() (io.ReadCloser, error) { return nil, io.ErrClosedPipe } },
		"already":    func(r *http.Request) { r.Header["content-encoding"] = []string{"gzip"} },
		"stream":     func(r *http.Request) { r.GetBody = nil },
		"binary":     func(r *http.Request) { r.Header.Set("Content-Type", "multipart/form-data") },
		"length":     func(r *http.Request) { r.ContentLength++ },
		"small":      func(r *http.Request) { r.ContentLength-- },
		"large":      func(r *http.Request) { r.ContentLength = 64<<20 + 1 },
	} {
		t.Run(name, func(t *testing.T) {
			req := orangeReq(t, "https://example.test/v1/responses", data)
			change(req)
			wire, _, _ := orangeEncodeRequest(req, "zstd", false, false)
			require.Same(t, req, wire)
			raw, err := io.ReadAll(req.Body)
			require.NoError(t, err)
			require.Equal(t, data, raw)
		})
	}
	req := orangeReq(t, "https://example.test/v1/responses", data)
	orangeEncodingCPU.Add(8)
	_, reason, _ := orangeEncodeRequest(req, "gzip", false, false)
	orangeEncodingCPU.Add(-8)
	require.Equal(t, "busy", reason)
	_, err := rand.Read(data)
	require.NoError(t, err)
	for _, code := range []string{"gzip", "zstd"} {
		got, why, _ := orangeEncodeRequest(req, code, false, false)
		require.Same(t, req, got)
		require.Equal(t, "not_smaller", why)
	}
	require.Zero(t, orangeEncodingReserved.Load())
}

func TestOrangeCompressionStrictSizeLimit(t *testing.T) {
	const n = upstreamGzipMinBodyBytes
	out := &orangeOutput{limit: orangeOutputLimit(n, false), ctx: context.Background()}
	defer out.release()
	written, err := out.Write(make([]byte, n-1))
	require.NoError(t, err)
	require.Equal(t, n-1, written)
	_, err = out.Write([]byte{1})
	require.ErrorIs(t, err, io.ErrShortBuffer)
	require.Equal(t, int64(n-1), out.size)
	require.Greater(t, orangeOutputLimit(n, true), int64(n))
	require.LessOrEqual(t, orangeOutputLimit(upstreamGzipMaxBodyBytes, false)+orangeChunk, orangeMemoryBudget(0))
}

func TestOrangeCompressionSmallSavings(t *testing.T) {
	// 用大段低重复率数据模拟仅少量可压缩的请求体。
	data := make([]byte, 64<<10)
	_, err := rand.Read(data[4096:])
	require.NoError(t, err)
	for _, code := range []string{"gzip", "zstd"} {
		t.Run(code, func(t *testing.T) {
			req := orangeReq(t, "https://example.test/responses", data)
			wire, reason, _ := orangeEncodeRequest(req, code, false, false)
			require.Equal(t, "compressed", reason)
			require.Less(t, wire.ContentLength, req.ContentLength)
			require.Greater(t, wire.ContentLength, req.ContentLength*9/10)
			encoded, err := io.ReadAll(wire.Body)
			require.NoError(t, err)
			require.NoError(t, wire.Body.Close())
			decoded, err := orangeRead(encoded, code)
			require.NoError(t, err)
			require.Equal(t, data, decoded)
		})
	}
	require.Zero(t, orangeEncodingReserved.Load())
}

func TestOrangeCompressionTransport(t *testing.T) {
	payload := bytes.Repeat([]byte("Orange"), 6000)
	for _, tls := range []bool{true, false} {
		t.Run(fmt.Sprintf("tls=%v", tls), func(t *testing.T) {
			received := make(chan string, 10)
			relay := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				code := r.Header.Get("Content-Encoding")
				encoded, _ := io.ReadAll(r.Body)
				decoded, err := orangeRead(encoded, code)
				if err != nil || !bytes.Equal(decoded, payload) {
					t.Error("unexpected wire data")
				}
				received <- code
				w.WriteHeader(200)
			}))
			if tls {
				relay.StartTLS()
			} else {
				relay.Start()
			}
			defer relay.Close()
			s, send := lifecycleClient(t, relay, tls)
			req := orangeReq(t, relay.URL+"/v1/responses", payload)
			s.orangePolicies = orangeFixture(req, "zstd")
			s.cfg = &config.Config{}
			s.cfg.Gateway.ResponseHeaderTimeout = -1 // 与 lifecycleClient 的默认池参数一致，保留测试证书。
			s.cfg.Gateway.UpstreamGzipRequestHosts = []string{req.URL.Hostname()}
			for _, tc := range []struct{ mode, code, token string }{
				{"zstd", "zstd", "local-test"}, {"off", "", "local-test"}, {"inherit", "gzip", "local-test"}, {"gzip", "gzip", "local-test"}, {"zstd", "", "changed"},
			} {
				k := orangePolicyKey{1, "responses"}
				p := s.orangePolicies.policies[k]
				p.Mode = tc.mode
				p.Results.Gzip.Enabled = true
				s.orangePolicies.policies[k] = p
				request := orangeReq(t, req.URL.String(), payload)
				request.Header.Set("Authorization", "Bearer "+tc.token)
				resp, err := send(request)
				require.NoError(t, err)
				require.NoError(t, resp.Body.Close())
				require.Equal(t, tc.code, <-received)
			}
		})
	}
}

func TestOrangeCompressionRejection(t *testing.T) {
	for _, status := range []int{400, 415, 429, 500} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Header.Get("Content-Encoding") != "zstd" {
					t.Error("expected zstd")
				}
				if status == 415 {
					w.Header().Set("Accept-Encoding", "gzip, identity")
				}
				w.WriteHeader(status)
				fmt.Fprint(w, "original response")
			}))
			defer srv.Close()
			req := orangeReq(t, srv.URL+"/responses", bytes.Repeat([]byte("a"), 25100))
			st := orangeFixture(req, "zstd")
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer func() { _ = db.Close() }()
			st.db = db
			if status == 415 {
				mock.ExpectExec("UPDATE orange_upstream_compression").WillReturnResult(sqlmock.NewResult(0, 1))
			}
			up := &httpUpstreamService{cfg: &config.Config{}, orangePolicies: st}
			client := up.orangeRequestClient(srv.Client(), req, 1, "")
			resp, err := client.Do(req)
			require.NoError(t, err)
			raw, err := io.ReadAll(resp.Body)
			require.NoError(t, resp.Body.Close())
			require.NoError(t, err)
			require.Equal(t, "original response", string(raw))
			require.Equal(t, int32(1), calls.Load())
			p, _ := st.policy(orangePolicyKey{1, "responses"})
			require.Equal(t, status == 415, p.Results.Zstd.Rejected)
			if status == 415 {
				require.Eventually(t, func() bool { p, _ := st.policy(orangePolicyKey{1, "responses"}); return p.Version == 2 }, time.Second, time.Millisecond)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestOrangeCompressionRedirectAndCancel(t *testing.T) {
	var hits atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("Content-Encoding") != "" {
			t.Error("redirect must use original body")
		}
		w.WriteHeader(200)
	}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/responses", http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	req := orangeReq(t, srv.URL+"/responses", bytes.Repeat([]byte("a"), 30000))
	up := &httpUpstreamService{cfg: &config.Config{}, orangePolicies: orangeFixture(req, "zstd")}
	client := up.orangeRequestClient(srv.Client(), req, 1, "")
	resp, err := client.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Equal(t, int32(1), hits.Load())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = client.Do(req.WithContext(ctx))
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, int32(1), hits.Load())
}

func TestOrangeCompressionLockAndPolicyCAS(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer func() { require.NoError(t, rdb.Close()) }()
	st := &orangePolicyStore{db: db, redis: rdb, policies: map[orangePolicyKey]service.OrangeCompressionPolicy{}}
	ctx := context.Background()
	release, err := st.ClaimProbe(ctx, 9)
	require.NoError(t, err)
	_, err = st.ClaimProbe(ctx, 9)
	require.ErrorIs(t, err, service.ErrOrangeCompressionBusy)
	mr.FastForward(91 * time.Second)
	next, err := st.ClaimProbe(ctx, 9)
	require.NoError(t, err)
	release()
	_, err = st.ClaimProbe(ctx, 9)
	require.ErrorIs(t, err, service.ErrOrangeCompressionBusy)
	next()
	p := service.OrangeCompressionPolicy{AccountID: 9, Endpoint: "chat", Target: "a", Mode: "auto"}
	mock.ExpectExec("INSERT INTO orange_upstream_compression").WillReturnResult(sqlmock.NewResult(1, 1))
	require.NoError(t, st.SavePolicy(ctx, p))
	mock.ExpectExec("INSERT INTO orange_upstream_compression").WillReturnResult(sqlmock.NewResult(0, 0))
	require.ErrorIs(t, st.SavePolicy(ctx, p), service.ErrOrangeCompressionConflict)
	require.NoError(t, mock.ExpectationsWereMet())
}

type orangeAccountStub struct {
	service.AccountRepository
	account *service.Account
}

func (a orangeAccountStub) GetByID(context.Context, int64) (*service.Account, error) {
	return a.account, nil
}

type orangeProbeStub struct {
	service.HTTPUpstream
	p service.OrangeCompressionPolicy
}

func (a *orangeProbeStub) OrangeCompressionStore() service.OrangeCompressionStore { return a }
func (a *orangeProbeStub) LoadPolicy(context.Context, int64, string) (service.OrangeCompressionPolicy, error) {
	return a.p, nil
}
func (a *orangeProbeStub) SavePolicy(_ context.Context, p service.OrangeCompressionPolicy) error {
	a.p = p
	a.p.Version++
	return nil
}
func (a *orangeProbeStub) ClaimProbe(context.Context, int64) (func(), error) { return func() {}, nil }
func (a *orangeProbeStub) CompressionStats(context.Context, int64, int) ([]service.OrangeTrafficRow, error) {
	return nil, nil
}

func TestOrangeCompressionApplyWithoutProbe(t *testing.T) {
	for _, tc := range []struct{ endpoint, platform, mode, codec string }{
		{"responses", "openai", "auto", "zstd"},
		{"chat", "openai", "zstd", "zstd"},
		{"messages", "anthropic", "gzip", "gzip"},
	} {
		t.Run(tc.endpoint, func(t *testing.T) {
			cfg := &config.Config{}
			cfg.Security.URLAllowlist.AllowInsecureHTTP = true
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.WriteHeader(http.StatusBadRequest)
			}))
			defer srv.Close()
			a := &service.Account{ID: 1, Type: "apikey", Platform: tc.platform, Credentials: map[string]any{"base_url": srv.URL, "api_key": "local-test"}}
			up := &orangeProbeStub{HTTPUpstream: NewHTTPUpstream(cfg)}
			svc := service.NewAccountTestService(orangeAccountStub{account: a}, nil, nil, nil, nil, up, cfg, nil)
			ctx := context.Background()
			in := service.OrangeCompressionInput{Endpoint: tc.endpoint, Mode: tc.mode}
			result, err := svc.OrangeCompression(ctx, 1, "apply", in)
			require.NoError(t, err)
			require.Empty(t, result.Attempts)
			require.Equal(t, tc.codec, result.Policy.Coding(time.Now()))
			in.Version = result.Policy.Version
			saved, err := svc.OrangeCompression(ctx, 1, "read", in)
			require.NoError(t, err)
			require.Equal(t, result.Policy, saved.Policy)
			state := saved.Policy.Results.Codec(tc.codec)
			require.True(t, state.Enabled)
			require.Empty(t, state.Result)
			require.Zero(t, state.TestedAt)
			_, err = svc.OrangeCompression(ctx, 1, "test", in)
			require.ErrorIs(t, err, service.ErrOrangeCompressionInput)
			require.Zero(t, calls.Load())
		})
	}
}

func TestOrangeCompressionProbeFlow(t *testing.T) {
	for _, tc := range []struct {
		endpoint, platform, stream string
		reject                     bool
	}{
		{"responses", "openai", `{"type":"response.output_text.delta","delta":"ok"}`, false},
		{"chat", "openai", `{"choices":[{"delta":{"content":"ok"}}]}`, true},
		{"messages", "anthropic", `{"type":"content_block_delta","delta":{"type":"text_delta","text":"ok"}}`, false},
	} {
		t.Run(tc.endpoint, func(t *testing.T) {
			var count atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				pos := count.Add(1)
				code := r.Header.Get("Content-Encoding")
				if code != []string{"", "zstd", "gzip"}[pos-1] {
					t.Error("unexpected algorithm", code)
				}
				raw, _ := io.ReadAll(r.Body)
				decoded, err := orangeRead(raw, code)
				if err != nil || !json.Valid(decoded) {
					t.Error("invalid JSON")
				}
				if code == "zstd" && tc.reject {
					w.Header().Set("Accept-Encoding", "gzip, identity")
					w.WriteHeader(415)
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprintf(w, "data: %s\n\n", tc.stream)
			}))
			defer srv.Close()
			cfg := &config.Config{}
			cfg.Security.URLAllowlist.AllowInsecureHTTP = true
			a := &service.Account{ID: 1, Type: "apikey", Platform: tc.platform, Credentials: map[string]any{"base_url": srv.URL, "api_key": "local-test"}}
			up := &orangeProbeStub{HTTPUpstream: NewHTTPUpstream(cfg)}
			svc := service.NewAccountTestService(orangeAccountStub{account: a}, nil, nil, nil, nil, up, cfg, nil)
			input := service.OrangeCompressionInput{Endpoint: tc.endpoint, Model: "gpt-5.2", Mode: "auto"}
			if tc.platform == "anthropic" {
				input.Model = "claude-sonnet-4-5"
			}
			ctx := context.Background()
			result, err := svc.OrangeCompression(ctx, 1, "test", input)
			require.NoError(t, err)
			require.Equal(t, "inherit", result.Policy.Mode)
			require.Equal(t, "identity", result.Policy.Coding(time.Now()))
			require.NotEmpty(t, result.Attempts)
			require.Equal(t, "passed", result.Attempts[len(result.Attempts)-1].Result, "%+v", result.Attempts)
			expected := int32(2)
			code := "zstd"
			if tc.reject {
				expected = 3
				code = "gzip"
			}
			require.Equal(t, expected, count.Load())
			_, err = svc.OrangeCompression(ctx, 1, "apply", input)
			require.ErrorIs(t, err, service.ErrOrangeCompressionConflict)
			input.Version = result.Policy.Version
			result, err = svc.OrangeCompression(ctx, 1, "apply", input)
			require.NoError(t, err)
			require.Equal(t, code, result.Policy.Coding(time.Now()))
			detail, _ := json.Marshal(result)
			require.NotContains(t, string(detail), "local-test")
			require.NotContains(t, string(detail), srv.URL)
			a.Credentials["api_key"] = "rotated"
			result, err = svc.OrangeCompression(ctx, 1, "read", input)
			require.NoError(t, err)
			require.True(t, result.Policy.Stale)
			require.Equal(t, "identity", result.Policy.Coding(time.Now()))
		})
	}
}

func BenchmarkOrangeCompression(b *testing.B) {
	data := []byte(strings.Repeat("a sample turn of a conversation with tool calls\n", 42000))
	for _, code := range []string{"zstd", "gzip"} {
		b.Run(code, func(b *testing.B) {
			req := orangeReq(b, "https://example.test/responses", data)
			b.SetBytes(int64(len(data)))
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				wire, why, _ := orangeEncodeRequest(req, code, false, false)
				if why != "compressed" {
					b.Fatal(why)
				}
				_ = wire.Body.Close()
			}
		})
	}
}
