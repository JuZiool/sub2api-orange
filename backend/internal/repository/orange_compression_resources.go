// Orange 特有：API Key 出站编码器、按 CPU 加权的准入和共享缓冲区预算。
package repository

import (
	"compress/gzip"
	"errors"
	"io"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/Wei-Shaw/sub2api/internal/pkg/sysutil"
	"github.com/klauspost/compress/zstd"
)

const (
	orangeChunk        = 32 << 10
	orangeLargeRequest = 4 << 20
)

var errOrangeBusy = errors.New("compression buffer budget exceeded")

// 内存上限只在首次使用时读取；CPU 配额随 GOMAXPROCS 更新。
var orangeBudget = sync.OnceValue(func() int64 { return orangeMemoryBudget(sysutil.MemoryLimitBytes()) })

func orangeMemoryBudget(limit uint64) int64 {
	if limit == 0 {
		return 64<<20 + orangeChunk
	}
	return int64(min(limit/16, 128<<20))
}

var orangeEncodingCPU, orangeEncodingReserved atomic.Int64

func orangeCPUQuota(procs int, budget int64) int64 {
	// 小实例至少允许一次单线程压缩；大实例留出网关处理空间。
	return max(1, min(8, int64(procs-procs/4), budget/(8<<20)))
}

func orangeReserve(counter *atomic.Int64, delta, limit int64) bool {
	for {
		used := counter.Load()
		if delta > limit-used {
			return false
		}
		if counter.CompareAndSwap(used, used+delta) {
			return true
		}
	}
}

func orangeWorkers(code string, n, quota int64, used *atomic.Int64) int {
	// 只有还可以给另一请求保留一个槽时，才给大 Zstd 第二份 CPU。
	if code == "zstd" && n >= orangeLargeRequest && orangeReserve(used, 2, quota-1) {
		return 2
	}
	if orangeReserve(used, 1, quota) {
		return 1
	}
	return 0
}

type orangeCompressor interface {
	io.WriteCloser
	Flush() error
	Reset(io.Writer)
}

var orangeGzipPool, orangeZstdPool, orangeParallelPool sync.Pool

type orangeEncoder struct {
	orangeCompressor
	pool    *sync.Pool
	workers int64
}

func orangeAcquireEncoder(dst io.Writer, code string, n int64) (*orangeEncoder, error) {
	quota := orangeCPUQuota(runtime.GOMAXPROCS(0), orangeBudget())
	workers := orangeWorkers(code, n, quota, &orangeEncodingCPU)
	if workers == 0 {
		return nil, errOrangeBusy
	}
	pool := &orangeZstdPool
	if code == "gzip" {
		pool = &orangeGzipPool
	} else if workers == 2 {
		pool = &orangeParallelPool
	}
	w, _ := pool.Get().(orangeCompressor)
	var err error
	switch {
	case w != nil:
		w.Reset(dst)
	case code == "gzip":
		w, err = gzip.NewWriterLevel(dst, gzip.BestSpeed)
	default:
		w, err = zstd.NewWriter(dst,
			zstd.WithEncoderLevel(zstd.SpeedFastest), zstd.WithEncoderConcurrency(workers),
			zstd.WithWindowSize(1<<20), zstd.WithLowerEncoderMem(true),
			zstd.WithAllLitEntropyCompression(true), // 最快档也压缩低重复的 Base64 字面量。
		)
	}
	if err != nil {
		orangeEncodingCPU.Add(-int64(workers))
		return nil, err
	}
	return &orangeEncoder{w, pool, int64(workers)}, nil
}

func (e *orangeEncoder) finish(copyErr error) error {
	err := e.Close()
	// Reset 也会等待异步块写完。异常对象不入池，绝不携带前次的输出目标。
	e.Reset(io.Discard)
	if copyErr == nil && err == nil {
		e.pool.Put(e.orangeCompressor)
	}
	orangeEncodingCPU.Add(-e.workers)
	if copyErr != nil {
		return copyErr
	}
	return err
}
