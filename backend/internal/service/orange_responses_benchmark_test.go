//go:build unit

package service

import (
	"fmt"
	"io"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
)

// 只在单独的预热请求上强制 GC；不能把采样停顿计入首字耗时。
type orangeResponsesBenchUpstream struct {
	HTTPUpstream
	probe  func()
	shared bool
}

type orangeResponsesFirstRead struct {
	io.ReadCloser
	probe func()
}

func (r *orangeResponsesFirstRead) Read(p []byte) (int, error) {
	if r.probe != nil {
		r.probe()
		r.probe = nil
	}
	return r.ReadCloser.Read(p)
}

func (u *orangeResponsesBenchUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	_, u.shared = req.Body.(*orangeResponsesReader)
	n, err := io.Copy(io.Discard, req.Body)
	_ = req.Body.Close()
	if err != nil || n != req.ContentLength {
		return nil, fmt.Errorf("upload: %d/%d bytes: %v", n, req.ContentLength, err)
	}
	resp := openAIResetRetryStreamResponse("bench", &orangeResponsesFirstRead{io.NopCloser(strings.NewReader(openAIResetRetryCompletedStream)), u.probe})
	resp.Request = req
	return resp, nil
}

func orangeLiveHeap() int64 {
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	return int64(stats.HeapAlloc)
}

// 在相同输入与本地 SSE 响应上对照实际 Forward；不读外部会话或调用模型。
func BenchmarkOrangeResponsesSharing(b *testing.B) {
	for _, size := range []int{1, 5, 10, 20} {
		for _, passthrough := range []bool{false, true} {
			for _, enabled := range []bool{false, true} {
				b.Run(fmt.Sprintf("%dMiB/pass=%t/share=%t", size, passthrough, enabled), func(b *testing.B) {
					cfg := &config.Config{}
					cfg.Gateway.ResponsesBodySharing = enabled
					u := &orangeResponsesBenchUpstream{}
					s := &OpenAIGatewayService{cfg: cfg, httpUpstream: u}
					account := newOpenAIRejectedFieldTestAccount()
					account.Extra["openai_passthrough"] = passthrough
					body := []byte(`{"model":"gpt-5.5","stream":true,"parallel_tool_calls":true,"input":[{"role":"user","content":"` + strings.Repeat("abcd1234", size<<17) + `"}]}`)
					run := func() int {
						c := newOpenAIRejectedFieldTestContext(body)
						ctx := OrangeWithResponsesBase(c.Request.Context(), cfg, account, true, body)
						result, err := s.Forward(ctx, c, account, body)
						if err != nil || result == nil || result.FirstTokenMs == nil || u.shared != enabled {
							b.Fatalf("forward: %v, shared=%v, result=%+v", err, u.shared, result)
						}
						return *result.FirstTokenMs
					}
					run()
					before := orangeLiveHeap()
					var retained int64
					u.probe = func() { retained = int64(len(body)) + orangeLiveHeap() - before }
					run()
					u.probe = nil
					if retained == 0 {
						b.Fatal("SSE not read")
					}
					first := make([]int, b.N)
					b.ResetTimer()
					for i := range first {
						first[i] = run()
					}
					b.StopTimer()
					slices.Sort(first)
					b.ReportMetric(float64(retained)/(1<<20), "live-MiB")
					b.ReportMetric(float64(first[(len(first)*95-1)/100]), "first-p95-ms")
				})
			}
		}
	}
}
