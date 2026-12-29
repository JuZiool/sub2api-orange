package service

import (
	"context"
	"net/http"
	"sync/atomic"
)

// Orange 特有：未知长度上传只在编码完整、最后一个字节被传输层读取后发布计数。
// 不修改线上 ContentLength；与请求正文、账号和编码器的生命周期解耦。
type orangeUploadKey struct{}

func WithOrangeUpload(ctx context.Context, completed *atomic.Int64) context.Context {
	return context.WithValue(ctx, orangeUploadKey{}, completed)
}

func OrangeUploadedBytes(req *http.Request) *int64 {
	completed, _ := req.Context().Value(orangeUploadKey{}).(*atomic.Int64)
	if completed != nil {
		if n := completed.Load(); n > 0 {
			return &n
		}
	}
	return nil
}
