// Orange 特有：按写入增长的分块缓冲。重放只新建游标，不拼接或复用未发送完的块。
package repository

import (
	"context"
	"io"
	"sync"
)

type orangeOutput struct {
	ctx                   context.Context
	limit, size, reserved int64
	blocks                [][]byte
	tail                  *io.PipeWriter // 刷新前缀并确认节省后，后续字节直接写入上传管道。
}

func orangeOutputLimit(n int64, probe bool) int64 {
	if probe {
		return n + 4096
	}
	return n - 1
}

func (o *orangeOutput) Write(p []byte) (int, error) {
	if err := o.ctx.Err(); err != nil {
		return 0, err
	}
	if int64(len(p)) > o.limit-o.size {
		return 0, io.ErrShortBuffer
	}
	if o.tail != nil {
		n, err := o.tail.Write(p)
		o.size += int64(n)
		return n, err
	}
	written := 0
	for len(p) > 0 {
		last := len(o.blocks) - 1
		if last < 0 || len(o.blocks[last]) == cap(o.blocks[last]) {
			// 小文本的帧头只需小块；连续输出逐步增至 256 KiB。
			size := max(1024, len(p))
			if last >= 0 {
				size = max(size, cap(o.blocks[last])*4)
			}
			size = min(size, 256<<10, int(o.limit-o.size))
			if !orangeReserve(&orangeEncodingReserved, int64(size), orangeBudget()) {
				return written, errOrangeBusy
			}
			o.reserved += int64(size)
			o.blocks = append(o.blocks, make([]byte, 0, size))
			last++
		}
		block := o.blocks[last]
		n := min(len(p), cap(block)-len(block))
		o.blocks[last] = append(block, p[:n]...)
		o.size += int64(n)
		written += n
		p = p[n:]
	}
	return written, nil
}

func (o *orangeOutput) release() {
	orangeEncodingReserved.Add(-o.reserved)
}

type orangeBlockReader struct {
	blocks [][]byte
	offset int
}

func (r *orangeBlockReader) Read(p []byte) (int, error) {
	if len(r.blocks) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.blocks[0][r.offset:])
	r.offset += n
	if r.offset == len(r.blocks[0]) {
		r.blocks = r.blocks[1:]
		r.offset = 0
	}
	return n, nil
}

type orangeBufferedBody struct {
	orangeBlockReader
	once    sync.Once
	release func()
}

func (b *orangeBufferedBody) Close() error {
	b.once.Do(b.release)
	return nil
}
