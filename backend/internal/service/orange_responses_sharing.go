// Orange 特有：适配 Wei-Shaw/sub2api#9538，仅在一次流式 HTTP Responses 尝试内借用换号原文。
package service

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"slices"

	"github.com/Wei-Shaw/sub2api/internal/config"
)

const orangeResponsesMinBody = 512 << 10

type orangeResponsesBaseKey struct{}

// OrangeWithResponsesBase 只用于即将调用 Forward 的局部 context，不写回客户端请求。
func OrangeWithResponsesBase(ctx context.Context, cfg *config.Config, account *Account, stream bool, base []byte) context.Context {
	if !stream || cfg == nil || !cfg.Gateway.ResponsesBodySharing || len(base) < orangeResponsesMinBody || account == nil || !account.IsOpenAI() {
		return ctx
	}
	return context.WithValue(ctx, orangeResponsesBaseKey{}, base)
}

// 引号只是找长片段的提示，不依赖 JSON 解码或转义规则来判断相等。
// 两边都只向前查找，遇到未匹配的长片段就停止，避免反复扫描同一段原文。
func orangeResponsesParts(base, body []byte) net.Buffers {
	if bytes.Equal(base, body) {
		return net.Buffers{base}
	}
	var parts net.Buffers
	start, end, gap, shared := 0, 0, 0, 0
	for token := range bytes.SplitAfterSeq(body, []byte{'"'}) {
		end += len(token)
		if bytes.HasSuffix(token, []byte(`\"`)) {
			continue
		}
		if end-start > 1024 {
			chunk := body[start:end]
			i := bytes.Index(base, chunk)
			if i < 0 {
				break
			}
			parts = append(parts, body[gap:start], base[i:i+len(chunk)])
			base = base[i+len(chunk):]
			shared += len(chunk)
			gap = end
			if len(parts) >= 8192 { // 每个重放游标都要复制片段头，限制极碎输入的开销。
				break
			}
		}
		start = end
	}
	if shared*2 < len(body) {
		return nil
	}
	parts = append(parts, body[gap:])
	// 差异即使只有一个字节也不能再引用整块转发体。
	for i := 0; i < len(parts); i += 2 {
		parts[i] = bytes.Clone(parts[i])
	}
	return parts
}

// 构造器可能再次改写出站内容。只读独立副本，校验失败不消费首发的 Body。
func orangeResponsesMatch(req *http.Request, body []byte) bool {
	if req.Body == nil || req.GetBody == nil || req.ContentLength != int64(len(body)) {
		return false
	}
	r, err := req.GetBody()
	if r != nil {
		defer func() { _ = r.Close() }()
	}
	if err != nil || r == nil {
		return false
	}
	var buf [32 << 10]byte
	for chunk := range slices.Chunk(body, len(buf)) {
		dst := buf[:len(chunk)]
		if _, err := io.ReadFull(r, dst); err != nil || !bytes.Equal(dst, chunk) {
			return false
		}
	}
	n, err := r.Read(buf[:1])
	return n == 0 && err == io.EOF
}

// Buffers.Read 会推进切片头。每次读取独立复制头而非数据；不暴露 WriteTo，避免小片段单独写网。
type orangeResponsesReader struct{ parts net.Buffers }

func (r *orangeResponsesReader) Read(p []byte) (int, error) { return r.parts.Read(p) }
func (*orangeResponsesReader) Close() error                 { return nil }

// 普通转发有请求视图、解析结果和密文溯源，透传只有 body。引用只在当前转发循环使用，
// 不能被传输层的 GetBody 闭包捕获，否则还原后会再次保活完整请求体。
type orangeResponsesAttempt struct {
	body    *[]byte
	view    *openAIRequestView
	decoded *map[string]any
	lineage *[]byte

	parts       net.Buffers
	sameLineage bool
	tier        *string
}

func (a *orangeResponsesAttempt) share(ctx context.Context, req *http.Request, stream bool, retry *openAIResponsesRejectedFieldRetryState) {
	body := *a.body
	if !stream || len(body) < orangeResponsesMinBody {
		return
	}
	base, _ := ctx.Value(orangeResponsesBaseKey{}).([]byte)
	if len(base) == 0 || &base[0] == &body[0] || !orangeResponsesMatch(req, body) {
		return
	}
	parts := orangeResponsesParts(base, body)
	if parts == nil {
		return
	}
	retry.mu.Lock()
	retry.ensureInitialHashLocked()
	retry.mu.Unlock()
	open := func() (io.ReadCloser, error) { return &orangeResponsesReader{parts: slices.Clone(parts)}, nil }
	_ = req.Body.Close()
	req.Body, _ = open()
	req.GetBody = open
	a.parts = parts
	if a.view != nil {
		a.sameLineage = bytes.Equal(*a.lineage, body)
		if a.sameLineage {
			*a.lineage = nil
		}
		// ServiceTier 已在 newOpenAIRequestView 中独立复制，仍由原路径计费。
		*a.view = openAIRequestView{ServiceTier: a.view.ServiceTier}
		*a.decoded = nil
	} else {
		a.tier = extractOpenAIServiceTierFromBody(body)
	}
	*a.body = nil
}

func (a *orangeResponsesAttempt) passthroughTier() *string {
	if a.parts == nil {
		return extractOpenAIServiceTierFromBody(*a.body)
	}
	return a.tier
}

func (a *orangeResponsesAttempt) restore() {
	if a.parts == nil {
		return
	}
	body := bytes.Join(a.parts, nil)
	a.parts = nil
	*a.body = body
	if a.view != nil {
		*a.view = newOpenAIRequestView(body)
		if a.sameLineage {
			*a.lineage = body
		}
	}
}
