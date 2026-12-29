// Orange 特有：管理员可以直接启用流式上传，也可先做一次可选验证。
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

func (p OrangeCompressionPolicy) streamCoding(now time.Time) (string, error) {
	coding := p.Coding(now)
	if p.Stale || p.Version == 0 || coding == "identity" {
		return "", ErrOrangeCompressionInput
	}
	return coding, nil
}

func (p *OrangeCompressionPolicy) enableStreaming(now time.Time) error {
	coding, err := p.streamCoding(now)
	if err != nil {
		return err
	}
	// 只保存当前生效算法的开关；直接开启不代表已通过上游验证。
	p.Results.Codec(coding).Stream = true
	return nil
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
	coding, err := p.streamCoding(time.Now())
	if err != nil {
		return nil, err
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
