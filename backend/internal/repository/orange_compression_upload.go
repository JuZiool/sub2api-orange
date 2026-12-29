// Orange 特有：只压缩可重放原文的独立副本。定长和流式共用同一编码流程。
package repository

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

const orangeStreamPrefix = 512 << 10

var orangeScratch = sync.Pool{New: func() any { return new([orangeChunk]byte) }}
var errOrangeSource = errors.New("request body cannot be replayed")

type orangeUpload struct {
	src         io.ReadCloser
	out         *orangeOutput
	encoder     *orangeEncoder
	buf         *[orangeChunk]byte
	closeSource func()
}

func (u *orangeUpload) copy(n int64) error {
	// 限定单次拷贝大小，不让 ReaderFrom 绕过工作区和长度校验。
	copied, err := io.CopyBuffer(struct{ io.Writer }{u.encoder}, io.LimitReader(u.src, n), u.buf[:])
	if err == nil && copied != n {
		return io.ErrUnexpectedEOF
	}
	return err
}

func (u *orangeUpload) finish(remaining int64, err error) error {
	if err == nil {
		err = u.copy(remaining)
	}
	if err == nil {
		// 不允许 GetBody 比声明长度多一个字节；错误时不能生成有效的截断帧。
		if _, eof := io.ReadFull(u.src, u.buf[:1]); eof != io.EOF {
			err = io.ErrUnexpectedEOF
		}
	}
	if err != nil && u.out.tail != nil {
		_ = u.out.tail.CloseWithError(err)
	}
	err = u.encoder.finish(err)
	u.closeSource()
	clear(u.buf[:])
	orangeScratch.Put(u.buf)
	orangeEncodingReserved.Add(-orangeChunk)
	return err
}

func orangeCompressBody(req *http.Request, code string, probe, stream bool) (*http.Request, error) {
	n := req.ContentLength
	src, err := req.GetBody()
	if err != nil || src == nil {
		if src != nil {
			_ = src.Close()
		}
		return nil, errOrangeSource
	}
	if !orangeReserve(&orangeEncodingReserved, orangeChunk, orangeBudget()) {
		_ = src.Close()
		return nil, errOrangeBusy
	}
	out := &orangeOutput{ctx: req.Context(), limit: orangeOutputLimit(n, probe)}
	enc, err := orangeAcquireEncoder(out, code, n)
	if err != nil {
		_ = src.Close()
		orangeEncodingReserved.Add(-orangeChunk)
		return nil, err
	}
	closeSrc := sync.OnceFunc(func() { _ = src.Close() })
	// 读取定长请求和流式前缀也可能阻塞；切到管道后由其取消回调接管。
	stop := context.AfterFunc(req.Context(), closeSrc)
	defer stop()
	u := &orangeUpload{src: src, out: out, encoder: enc, buf: orangeScratch.Get().(*[orangeChunk]byte), closeSource: closeSrc}
	remaining := n
	if stream && !probe {
		remaining -= orangeStreamPrefix
		err = u.copy(orangeStreamPrefix)
		if err == nil {
			err = enc.Flush() // 等待双线程写完前缀，再切换输出目标。
		}
		// 最快档 Zstd/Gzip 原样块约 64 KiB，每块 3/5 字节开销。
		// 按每 32 KiB 留 16 字节并预留帧尾；不足时同帧继续定长，不重压。
		stream = err == nil && orangeStreamPrefix-out.size > 64+16*(1+remaining/orangeChunk)
	}
	if stream {
		return u.streamRequest(req, remaining), nil
	}
	if err = u.finish(remaining, err); err != nil || out.size == 0 {
		out.release()
		if err == nil {
			err = io.ErrUnexpectedEOF
		}
		return nil, err
	}
	wire := req.Clone(req.Context())
	wire.ContentLength = out.size
	blocks := out.blocks
	wire.Body = &orangeBufferedBody{orangeBlockReader: orangeBlockReader{blocks: blocks}, release: out.release}
	wire.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(&orangeBlockReader{blocks: blocks}), nil
	}
	return wire, nil
}

// 关闭读端即解除写端背压；源读取阻塞时也要能由取消或提前响应打断。
type orangeStreamBody struct {
	*io.PipeReader
	closeSource func()
}

func (b *orangeStreamBody) Close() error {
	err := b.PipeReader.Close()
	b.closeSource()
	return err
}

func (u *orangeUpload) streamRequest(req *http.Request, remaining int64) *http.Request {
	reader, writer := io.Pipe()
	completed := new(atomic.Int64)
	wire := req.Clone(service.WithOrangeUpload(req.Context(), completed))
	body := &orangeStreamBody{reader, u.closeSource}
	wire.Body, wire.ContentLength, wire.GetBody = body, -1, nil
	// 只让 net/http 根据协商结果决定 HTTP/1.1 chunked 或 HTTP/2 DATA。
	// 外层 req.GetBody 保持原样，未知长度的编码副本不允许底层偷换原文重放。
	stop := context.AfterFunc(wire.Context(), func() { _ = body.Close() })
	go func() {
		defer stop()
		u.out.tail = writer
		var err error
		for _, block := range u.out.blocks {
			if _, err = writer.Write(block); err != nil {
				break
			}
		}
		u.out.release()
		u.out.blocks = nil
		err = u.finish(remaining, err)
		if err == nil {
			// PipeWriter.Write 返回时，读端已消费全部字节。
			completed.Store(u.out.size)
		}
		_ = writer.CloseWithError(err)
	}()
	return wire
}

func orangeFinishUpload(wire *http.Request, resp *http.Response, err error) {
	if err != nil || resp == nil || resp.StatusCode >= 300 || resp.Body == nil {
		_ = wire.Body.Close()
	} else if wire.ContentLength < 0 && service.OrangeUploadedBytes(wire) == nil {
		// 允许成功响应与上传并行；若上游提前结束，关闭响应时也要唤醒上传者。
		resp.Body = &orangeEarlyResponse{resp.Body, wire.Body}
	}
	if resp != nil && resp.Request == wire {
		// RoundTrip 已返回，移除 SSE 响应对编码块及重放闭包的引用。
		// 副本不影响传输层可能仍在进行的 Body.Close，也不改外层重定向使用的原请求。
		sent := wire.WithContext(wire.Context())
		sent.Body, sent.GetBody = nil, nil
		resp.Request = sent
	}
}

type orangeEarlyResponse struct {
	io.ReadCloser
	upload io.Closer
}

func (b *orangeEarlyResponse) Close() error {
	_ = b.upload.Close()
	return b.ReadCloser.Close()
}

// 模型或参数错误也会返回 400，除非上游明确要求定长，否则不要更改授权。
func orangeLengthRejected(body []byte) bool {
	s := strings.NewReplacer("-", " ", "_", " ").Replace(strings.ToLower(string(body)))
	return strings.Contains(s, "content length required") || strings.Contains(s, "content length is required") ||
		strings.Contains(s, "missing content length") || strings.Contains(s, "unsupported transfer encoding") ||
		(strings.Contains(s, "chunked") && (strings.Contains(s, "not supported") || strings.Contains(s, "unsupported") || strings.Contains(s, "not allowed")))
}
