// Orange 特有：流式能力只由管理员单独验证；普通压缩测试不能授予未知长度上传权限。
package service

import (
	"context"
	"net/http"
	"time"
)

func (p OrangeCompressionPolicy) forReport() OrangeCompressionPolicy {
	p.ActiveCoding = p.Coding(time.Now())
	return p
}

func (p *OrangeCompressionPolicy) disableStreaming() error {
	if p.Stale || p.Version == 0 {
		return ErrOrangeCompressionInput
	}
	// 自动模式可能在两个算法间切换，停用必须覆盖两者，不改账号的压缩选择。
	p.Results.Zstd.Stream = false
	p.Results.Gzip.Stream = false
	return nil
}

func (s *AccountTestService) orangeVerifyStream(ctx context.Context, t orangeProbeTarget, in OrangeCompressionInput, p *OrangeCompressionPolicy) ([]OrangeCompressionProbe, error) {
	coding := p.Coding(time.Now())
	if p.Stale || p.Version == 0 || coding == "identity" {
		return nil, ErrOrangeCompressionInput
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	body, err := orangeProbePayload(t, in)
	if err != nil {
		return nil, err
	}
	// 只发一次当前算法的流式请求，不发原文基准，也不轮询备用算法。
	step := s.orangeProbe(ctx, t, in, body, coding)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.Results.Codec(coding).Stream = step.Result == "passed"
	return []OrangeCompressionProbe{step}, nil
}

func (step *OrangeCompressionProbe) observeStreamUpload(req *http.Request) bool {
	// 不把定长回退或未完整写入的请求误判为上游支持流式上传。
	if req.ContentLength >= 0 || req.Header.Get("Content-Length") != "" {
		return false
	}
	if n := OrangeUploadedBytes(req); n != nil && *n > 0 {
		step.Sent = *n
	}
	if step.Status == http.StatusLengthRequired {
		step.Result = "rejected"
		return false
	}
	return step.Sent > 0
}
