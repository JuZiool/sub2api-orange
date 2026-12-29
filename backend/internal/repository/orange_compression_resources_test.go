package repository

import (
	"bytes"
	"fmt"
	"io"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func orangeCheckReleased(t *testing.T) {
	t.Helper()
	require.Eventually(t, func() bool {
		return orangeEncodingCPU.Load() == 0 && orangeEncodingReserved.Load() == 0
	}, 3*time.Second, time.Millisecond)
}

func TestOrangeCompressionQuota(t *testing.T) {
	require.EqualValues(t, 64<<20+orangeChunk, orangeMemoryBudget(0))
	require.EqualValues(t, 16<<20, orangeMemoryBudget(256<<20))
	require.EqualValues(t, 128<<20, orangeMemoryBudget(8<<30))
	require.EqualValues(t, 1, orangeCPUQuota(1, 128<<20))
	require.EqualValues(t, 2, orangeCPUQuota(16, 16<<20))
	require.EqualValues(t, 3, orangeCPUQuota(4, 128<<20))
	require.EqualValues(t, 8, orangeCPUQuota(128, 128<<20))
	var used atomic.Int64
	require.Equal(t, 2, orangeWorkers("zstd", orangeLargeRequest, 4, &used))
	require.Equal(t, 1, orangeWorkers("zstd", orangeLargeRequest, 4, &used))
	require.Equal(t, 1, orangeWorkers("gzip", orangeLargeRequest, 4, &used))
	require.Zero(t, orangeWorkers("gzip", orangeLargeRequest, 4, &used))
	require.EqualValues(t, 4, used.Load())
	used.Store(0)
	require.Equal(t, 1, orangeWorkers("zstd", orangeLargeRequest-1, 8, &used))
	require.Equal(t, 1, orangeWorkers("gzip", orangeLargeRequest, 8, &used))
}

func TestOrangeCompressionBufferAndReplay(t *testing.T) {
	// Gzip 最快档遇到无匹配的 Base64 块可直接原样存储，加入可压缩的文本段。
	data := orangeBase64JSON(strings.Repeat("one", 16000), 640<<10)
	req := orangeReq(t, "https://example.test/responses", data)
	for _, code := range []string{"zstd", "gzip"} {
		wire, why, _ := orangeEncodeRequest(req, code, false, true)
		require.Equal(t, "compressed", why)
		require.Positive(t, wire.ContentLength)
		require.Zero(t, orangeEncodingCPU.Load())
		require.GreaterOrEqual(t, orangeEncodingReserved.Load(), wire.ContentLength)
		require.Greater(t, len(wire.Body.(*orangeBufferedBody).blocks), 1)
		replay, err := wire.GetBody()
		require.NoError(t, err)
		first := make([]byte, 1234)
		_, err = io.ReadFull(replay, first)
		require.NoError(t, err)
		encoded, err := io.ReadAll(wire.Body)
		require.NoError(t, err)
		require.NoError(t, wire.Body.Close())
		require.NoError(t, wire.Body.Close())
		require.Zero(t, orangeEncodingReserved.Load())
		other, err := io.ReadAll(replay)
		require.NoError(t, err)
		require.NoError(t, replay.Close())
		require.Equal(t, encoded, append(first, other...))
		decoded, err := orangeRead(encoded, code)
		require.NoError(t, err)
		require.Equal(t, data, decoded)
	}
	// 只剩复制工作区和一个小块，申请第二块中途失败也必须释放此前的预留。
	occupied := orangeBudget() - orangeChunk - 1024
	orangeEncodingReserved.Add(occupied)
	wire, reason, _ := orangeEncodeRequest(req, "zstd", false, false)
	orangeEncodingReserved.Add(-occupied)
	require.Same(t, req, wire)
	require.Equal(t, "busy", reason)
	orangeCheckReleased(t)
	text := bytes.Repeat([]byte("word"), 1<<20)
	wire, reason, _ = orangeEncodeRequest(orangeReq(t, req.URL.String(), text), "zstd", false, false)
	require.Equal(t, "compressed", reason)
	require.Positive(t, wire.ContentLength)
	require.Less(t, orangeEncodingReserved.Load(), int64(32<<10))
	require.NoError(t, wire.Body.Close())
	orangeCheckReleased(t)
}

func TestOrangeCompressionConcurrentIsolation(t *testing.T) {
	var wg sync.WaitGroup
	var encoded atomic.Int64
	for i := range 20 {
		code := []string{"zstd", "gzip"}[i%2]
		data := bytes.Repeat([]byte(fmt.Sprintf("separate body #%02d ", i)), 4096)
		req := orangeReq(t, "https://example.test/responses", data)
		wg.Go(func() {
			for range 4 {
				wire, why, _ := orangeEncodeRequest(req, code, false, false)
				if why == "busy" && wire == req {
					continue
				}
				got, err := io.ReadAll(wire.Body)
				_ = wire.Body.Close()
				plain, decodeErr := orangeRead(got, code)
				if why != "compressed" || err != nil || decodeErr != nil || !bytes.Equal(plain, data) {
					t.Errorf("invalid %s output for #%d: %s / %v / %v", code, i, why, err, decodeErr)
					return
				}
				encoded.Add(1)
			}
		})
	}
	wg.Wait()
	require.Positive(t, encoded.Load())
	orangeCheckReleased(t)
}

// 同时保留两份待发送的大结果；只在基准测试里分配这份较大的合成附件。
func BenchmarkOrangeConcurrentLarge(b *testing.B) {
	if orangeBudget() < 72<<20 || orangeCPUQuota(runtime.GOMAXPROCS(0), orangeBudget()) < 2 {
		b.Skip("not enough budget for two large buffered requests")
	}
	data := orangeBase64JSON(strings.Repeat("example repeated system prompt and message ", 14200), 36_240_000)
	req := orangeReq(b, "https://example.test/v1/responses", data)
	b.SetBytes(req.ContentLength * 2)
	var reserved int64
	for b.Loop() {
		var wg sync.WaitGroup
		var responses [2]io.ReadCloser
		for i := range responses {
			wg.Go(func() {
				wire, why, _ := orangeEncodeRequest(req, "zstd", false, false)
				if why != "compressed" || wire.ContentLength <= 0 || wire.ContentLength >= req.ContentLength {
					b.Errorf("large request %d: %s", i, why)
				}
				responses[i] = wire.Body
			})
		}
		wg.Wait()
		reserved = orangeEncodingReserved.Load()
		for _, body := range responses {
			_ = body.Close()
		}
		if orangeEncodingReserved.Load() != 0 || orangeEncodingCPU.Load() != 0 {
			b.Fatal("resource leak")
		}
	}
	b.ReportMetric(float64(reserved), "held-B/pair")
}
