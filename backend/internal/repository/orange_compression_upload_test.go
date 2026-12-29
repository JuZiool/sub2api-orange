package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func orangeStreamFixture(req *http.Request, code string) *httpUpstreamService {
	st := orangeFixture(req, code)
	k := orangePolicyKey{1, "responses"}
	p := st.policies[k]
	p.Results.Codec(code).Stream = true
	st.policies[k] = p
	return &httpUpstreamService{cfg: &config.Config{}, orangePolicies: st}
}

func TestOrangeStreamUploadHTTP(t *testing.T) {
	data := orangeBase64JSON(strings.Repeat("stream me", 16000), 3<<20)
	for _, code := range []string{"zstd", "gzip"} {
		for _, proto := range []int{1, 2} {
			t.Run(fmt.Sprintf("%s/http%d", code, proto), func(t *testing.T) {
				var sent atomic.Int64
				var calls atomic.Int32
				rest, feed := io.Pipe()
				defer feed.Close()
				srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					calls.Add(1)
					if r.ProtoMajor != proto || r.ContentLength != -1 || r.Header.Get("Content-Length") != "" || r.Header.Get("Content-Encoding") != code {
						t.Errorf("unexpected protocol or framing: %s, length %d", r.Proto, r.ContentLength)
					}
					if (strings.Join(r.TransferEncoding, ",") == "chunked") != (proto == 1) {
						t.Errorf("unexpected transfer encoding: %v", r.TransferEncoding)
					}
					// 只有中转收到首块后才允许压缩器读取剩余原文；先压完整包会超时。
					first := make([]byte, 4096)
					if _, err := io.ReadFull(r.Body, first); err != nil {
						t.Error(err)
						return
					}
					go func() {
						_, _ = feed.Write(data[orangeStreamPrefix:])
						_ = feed.Close()
					}()
					tail, err := io.ReadAll(r.Body)
					encoded := append(first, tail...)
					decoded, decodeErr := orangeRead(encoded, code)
					if err != nil || decodeErr != nil || !bytes.Equal(decoded, data) {
						t.Errorf("upload mismatch: %v / %v", err, decodeErr)
					}
					sent.Store(int64(len(encoded)))
				}))
				if proto == 2 {
					srv.EnableHTTP2 = true
					srv.StartTLS()
				} else {
					srv.Start()
				}
				defer srv.Close()
				ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
				defer cancel()
				req := orangeReq(t, srv.URL+"/v1/responses", data).WithContext(ctx)
				req.Header["content-length"] = []string{fmt.Sprint(len(data))}
				req.GetBody = func() (io.ReadCloser, error) {
					return &prefixedReadCloser{Reader: io.MultiReader(bytes.NewReader(data[:orangeStreamPrefix]), rest), Closer: rest}, nil
				}
				up := orangeStreamFixture(req, code)
				resp, err := up.orangeRequestClient(srv.Client(), req, 1, "").Do(req)
				require.NoError(t, err)
				require.NoError(t, resp.Body.Close())
				require.EqualValues(t, 1, calls.Load())
				require.Less(t, sent.Load(), req.ContentLength)
				require.EqualValues(t, -1, resp.Request.ContentLength)
				require.Nil(t, resp.Request.Body)
				require.Nil(t, resp.Request.GetBody)
				n := service.OrangeUploadedBytes(resp.Request)
				require.NotNil(t, n)
				require.Equal(t, sent.Load(), *n)
				require.Empty(t, req.Header.Get("Content-Encoding"))
				orangeCheckReleased(t)
			})
		}
	}
}

func TestOrangeStreamUploadFallback(t *testing.T) {
	data := make([]byte, orangeLargeRequest)
	_, _ = rand.NewChaCha8([32]byte{42}).Read(data[:orangeStreamPrefix])
	for _, code := range []string{"zstd", "gzip"} {
		req := orangeReq(t, "https://example.test/responses", data)
		wire, why, elapsed := orangeEncodeRequest(req, code, false, true)
		require.Equal(t, "compressed", why)
		require.NotNil(t, elapsed)
		require.Positive(t, wire.ContentLength, "prefix has no savings")
		encoded, err := io.ReadAll(wire.Body)
		require.NoError(t, err)
		require.NoError(t, wire.Body.Close())
		plain, err := orangeRead(encoded, code)
		require.NoError(t, err)
		require.Equal(t, data, plain)
	}
	_, _ = rand.NewChaCha8([32]byte{99}).Read(data[orangeStreamPrefix:])
	for _, code := range []string{"zstd", "gzip"} {
		req := orangeReq(t, "https://example.test/responses", data)
		wire, why, _ := orangeEncodeRequest(req, code, false, true)
		require.Same(t, req, wire)
		require.Equal(t, "not_smaller", why)
	}
	orangeCheckReleased(t)
}

func TestOrangeStreamUploadInterrupted(t *testing.T) {
	data := bytes.Repeat([]byte("x"), orangeLargeRequest+1)
	for _, code := range []string{"gzip", "zstd"} {
		for _, mode := range []string{"cancel", "blocked-source", "short", "long", "early-200", "transport-error"} {
			t.Run(code+"/"+mode, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
				defer cancel()
				req := orangeReq(t, "https://example.test/responses", data).WithContext(ctx)
				switch mode {
				case "short":
					req.ContentLength++
				case "long":
					req.ContentLength--
				case "blocked-source":
					r, w := io.Pipe()
					defer w.Close()
					req.GetBody = func() (io.ReadCloser, error) {
						return &prefixedReadCloser{Reader: io.MultiReader(bytes.NewReader(data[:orangeStreamPrefix]), r), Closer: r}, nil
					}
				}
				wire, why, elapsed := orangeEncodeRequest(req, code, false, true)
				require.Equal(t, "compressed", why)
				require.Nil(t, elapsed)
				require.EqualValues(t, -1, wire.ContentLength)
				require.Nil(t, wire.GetBody)
				require.NotNil(t, req.GetBody)
				switch mode {
				case "cancel":
					cancel() // 不读管道的首块，模拟网络背压。
				case "blocked-source":
					_, err := wire.Body.Read(make([]byte, 1<<16))
					require.NoError(t, err)
					cancel()
				case "early-200":
					resp := &http.Response{Request: wire, StatusCode: 200, Body: http.NoBody}
					orangeFinishUpload(wire, resp, nil)
					require.NoError(t, resp.Body.Close())
				case "transport-error":
					orangeFinishUpload(wire, nil, io.ErrClosedPipe)
				default:
					_, err := io.Copy(io.Discard, wire.Body)
					require.ErrorIs(t, err, io.ErrUnexpectedEOF)
				}
				orangeCheckReleased(t)
				require.Nil(t, service.OrangeUploadedBytes(wire))
				require.NoError(t, wire.Body.Close())
			})
		}
	}
}

func TestOrangeStreamRejection(t *testing.T) {
	data := bytes.Repeat([]byte("z"), orangeLargeRequest)
	for _, tc := range []struct {
		status        int
		message, want string
	}{
		{411, "length required", "buffered"}, {501, "unsupported", "buffered"},
		{400, "Chunked transfer encoding not supported", "buffered"}, {415, "unsupported media type", "buffered"},
		{400, "model not found", "stream"}, {429, "slow down", "stream"},
		{415, "unsupported content encoding", "off"},
	} {
		t.Run(tc.message, func(t *testing.T) {
			req := orangeReq(t, "https://example.test/responses", data)
			up := orangeStreamFixture(req, "zstd")
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			st := up.orangePolicies
			st.db = db
			if tc.want != "stream" {
				mock.ExpectExec("UPDATE orange_upstream_compression").WillReturnResult(sqlmock.NewResult(0, 1))
			}
			calls := 0
			client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				require.EqualValues(t, -1, r.ContentLength)
				// 不消费首块，验证异常响应也能释放压缩器。
				return &http.Response{StatusCode: tc.status, Request: r, Body: io.NopCloser(strings.NewReader(tc.message)), ContentLength: int64(len(tc.message))}, nil
			})}
			resp, err := up.orangeRequestClient(client, req, 1, "").Do(req)
			require.NoError(t, err)
			msg, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			require.NoError(t, resp.Body.Close())
			require.Equal(t, tc.message, string(msg))
			require.Equal(t, 1, calls)
			key := orangePolicyKey{1, "responses"}
			if tc.want != "stream" {
				require.Eventually(t, func() bool { p, _ := st.policy(key); return p.Version == 2 }, 2*time.Second, time.Millisecond)
			}
			p, _ := st.policy(key)
			require.Equal(t, tc.want == "stream", p.Results.Zstd.Stream)
			require.Equal(t, tc.want == "off", p.Results.Zstd.Rejected)
			require.Equal(t, tc.want != "off", p.Coding(time.Now()) == "zstd")
			require.NoError(t, mock.ExpectationsWereMet())
			orangeCheckReleased(t)
			if tc.want == "buffered" {
				// 仅下一次独立请求改定长，普通压缩仍生效。
				next := orangeReq(t, req.URL.String(), data)
				client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
					defer r.Body.Close()
					calls++
					require.Equal(t, "zstd", r.Header.Get("Content-Encoding"))
					require.Positive(t, r.ContentLength)
					n, err := io.Copy(io.Discard, r.Body)
					require.NoError(t, err)
					require.Equal(t, r.ContentLength, n)
					return &http.Response{StatusCode: 200, Request: r, Body: http.NoBody}, nil
				})
				resp, err = up.orangeRequestClient(client, next, 1, "").Do(next)
				require.NoError(t, err)
				require.NoError(t, resp.Body.Close())
				require.Equal(t, 2, calls)
				orangeCheckReleased(t)
			}
		})
	}
}

func TestOrangeStreamProbeHTTP(t *testing.T) {
	for _, code := range []string{"zstd", "gzip"} {
		t.Run(code, func(t *testing.T) {
			var calls, received atomic.Int64
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				encoded, err := io.ReadAll(r.Body)
				decoded, decodeErr := orangeRead(encoded, code)
				if err != nil || decodeErr != nil || !json.Valid(decoded) || r.ContentLength != -1 || r.Header.Get("Content-Encoding") != code {
					t.Error("invalid probe")
				}
				received.Store(int64(len(encoded)))
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprint(w, "data: {\"type\":\"response.output_text.delta\",\"delta\":\"ok\"}\n\n")
			}))
			defer srv.Close()
			cfg := &config.Config{}
			cfg.Security.URLAllowlist.AllowInsecureHTTP = true
			a := &service.Account{ID: 1, Type: "apikey", Platform: "openai", Credentials: map[string]any{"base_url": srv.URL, "api_key": "local-test"}}
			up := &orangeProbeStub{HTTPUpstream: NewHTTPUpstream(cfg)}
			svc := service.NewAccountTestService(orangeAccountStub{account: a}, nil, nil, nil, nil, up, cfg, nil)
			in := service.OrangeCompressionInput{Endpoint: "responses", Mode: code}
			report, err := svc.OrangeCompression(t.Context(), 1, "apply", in)
			require.NoError(t, err)
			require.False(t, report.Policy.Results.Codec(code).Stream)
			require.Zero(t, calls.Load())
			in.Mode, in.Version = "stream", report.Policy.Version
			report, err = svc.OrangeCompression(t.Context(), 1, "apply", in)
			require.NoError(t, err)
			require.True(t, report.Policy.Results.Codec(code).Stream)
			require.Empty(t, report.Policy.Results.Codec(code).Result)
			require.Empty(t, report.Attempts)
			in.Mode, in.Version = "buffered", report.Policy.Version
			report, err = svc.OrangeCompression(t.Context(), 1, "apply", in)
			require.NoError(t, err)
			require.False(t, report.Policy.Results.Codec(code).Stream)
			require.Zero(t, calls.Load())
			in.Mode, in.Version, in.Model = "stream", report.Policy.Version, "gpt-5.2"
			report, err = svc.OrangeCompression(t.Context(), 1, "test", in)
			require.NoError(t, err)
			require.Len(t, report.Attempts, 1)
			require.Equal(t, "passed", report.Attempts[0].Result)
			require.Equal(t, received.Load(), report.Attempts[0].Sent)
			require.True(t, report.Policy.Results.Codec(code).Stream)
			in.Mode, in.Version = "buffered", report.Policy.Version
			report, err = svc.OrangeCompression(t.Context(), 1, "apply", in)
			require.NoError(t, err)
			require.False(t, report.Policy.Results.Codec(code).Stream)
			require.Equal(t, code, report.Policy.ActiveCoding)
			require.EqualValues(t, 1, calls.Load())
			orangeCheckReleased(t)
		})
	}
}

// 使用相同的接收端消费完整请求，另计第一次读到压缩正文的时间，不计真实网络。
func BenchmarkOrangeUploadReadiness(b *testing.B) {
	data := orangeBase64JSON(strings.Repeat("example repeated system prompt and message ", 14200), 36_240_000)
	for _, stream := range []bool{false, true} {
		b.Run(fmt.Sprintf("stream=%v", stream), func(b *testing.B) {
			req := orangeReq(b, "https://example.test/v1/responses", data)
			var first time.Duration
			var sent int64
			buf := make([]byte, 32<<10)
			b.SetBytes(req.ContentLength)
			for b.Loop() {
				start := time.Now()
				wire, why, _ := orangeEncodeRequest(req, "zstd", false, stream)
				if why != "compressed" || (wire.ContentLength < 0) != stream {
					b.Fatal(why)
				}
				n, err := wire.Body.Read(buf)
				first += time.Since(start)
				if err != nil || n == 0 {
					b.Fatal("empty first read", err)
				}
				sent, err = io.Copy(io.Discard, wire.Body)
				sent += int64(n)
				_ = wire.Body.Close()
				if err != nil {
					b.Fatal(err)
				}
			}
			b.ReportMetric(float64(first.Microseconds())/float64(b.N), "first-read-us/op")
			b.ReportMetric(float64(sent), "sent-B/op")
		})
	}
}
