// Orange 特有：独立探针复用账号构造器及真实传输，不经过账号健康状态写入。
package service

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/tidwall/gjson"
)

func orangeProbePayload(t orangeProbeTarget, in OrangeCompressionInput) ([]byte, error) {
	model := orangeAccountTestModel(t.account, in.Model)
	if in.Mode == "stream" && t.account.IsOpenAI() && IsGPTImageGenerationModel(model) {
		return nil, ErrOrangeCompressionInput
	}
	var payload map[string]any
	switch in.Endpoint {
	case "responses":
		payload = createOpenAITestPayload(model, false)
		delete(payload, "instructions")
		payload["max_output_tokens"] = 128
	case "chat":
		payload = createOpenAIChatCompletionsTestPayload(model, "hi")
		payload["max_completion_tokens"] = 128
	case "messages":
		var err error
		payload, err = createClaudeAccountTestPayload(t.account, model)
		if err != nil {
			return nil, err
		}
		payload["max_tokens"] = 128
	}
	return json.Marshal(payload)
}

func (s *AccountTestService) orangeRunProbes(ctx context.Context, t orangeProbeTarget, in OrangeCompressionInput) ([]OrangeCompressionProbe, error) {
	ctx, cancel := context.WithTimeout(ctx, 75*time.Second)
	defer cancel()
	body, err := orangeProbePayload(t, in)
	if err != nil {
		return nil, err
	}
	codes := []string{"identity", in.Mode}
	if in.Mode == "auto" {
		codes = []string{"identity", "zstd", "gzip"}
	}
	attempts := make([]OrangeCompressionProbe, 0, len(codes))
	for _, coding := range codes {
		if ctx.Err() != nil {
			break
		}
		step := s.orangeProbe(ctx, t, in, body, coding)
		attempts = append(attempts, step)
		if (coding == "identity" && step.Result != "passed") || (coding != "identity" && step.Result != "rejected") {
			break
		}
	}
	return attempts, nil
}

func (s *AccountTestService) orangeProbe(ctx context.Context, t orangeProbeTarget, in OrangeCompressionInput, body []byte, coding string) OrangeCompressionProbe {
	step := OrangeCompressionProbe{Encoding: coding, Stream: in.Mode == "stream", Result: "unknown", Raw: int64(len(body))}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	ctx = context.WithValue(ctx, orangeProbeKey{}, &step)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.address, bytes.NewReader(body))
	if err != nil {
		return step
	}
	a := t.account
	if in.Endpoint == "messages" {
		if err = s.applyClaudeAccountTestHeaders(req, a, t.token, in.Model); err != nil {
			return step
		}
	} else {
		req = req.WithContext(WithHTTPUpstreamProfile(ctx, HTTPUpstreamProfileOpenAI))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "text/event-stream")
		if in.Endpoint == "responses" && !isOfficialOpenAIModelsBaseURL(t.address) {
			applyOpenAICodexProbeHeaders(req.Header)
		}
		req.Header.Set("Authorization", "Bearer "+t.token)
		applyOpenCodeUpstreamUserAgent(a, t.address, req.Header)
		a.ApplyHeaderOverrides(req.Context(), req.Header)
	}
	resp, err := s.httpUpstream.DoWithTLS(req, t.proxy, a.ID, a.Concurrency, s.tlsFPProfileService.ResolveTLSProfile(a))
	if err != nil || resp == nil {
		return step
	}
	defer resp.Body.Close()
	step.Status = resp.StatusCode
	if resp.Request == nil || resp.Request.URL == nil || OrangeCompressionTarget(resp.Request.URL) != t.target ||
		orangeEncoding(resp.Request.Header.Get("Content-Encoding")) != coding {
		return step
	}
	if step.Stream {
		if !step.observeStreamUpload(resp.Request) {
			return step
		}
	} else if resp.Request.ContentLength > 0 {
		step.Sent = resp.Request.ContentLength
	} else {
		return step
	}
	if step.Status != http.StatusOK {
		if coding != "identity" && (step.Status == 415 || step.Status == 400) {
			data, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
			if OrangeEncodingRejected(resp, coding, data) {
				step.Result = "rejected"
			}
		}
		return step
	}
	if orangeHasOutput(resp.Body, in.Endpoint) {
		step.Result = "passed"
	}
	return step
}

func orangeHasOutput(body io.Reader, endpoint string) bool {
	scanner := bufio.NewScanner(io.LimitReader(body, 512<<10))
	scanner.Buffer(make([]byte, 4096), 256<<10)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			return false
		}
		if !gjson.Valid(data) {
			continue
		}
		obj := gjson.Parse(data)
		if obj.Get("error").Exists() || obj.Get("type").String() == "response.failed" {
			return false
		}
		var text gjson.Result
		switch endpoint {
		case "responses":
			if obj.Get("type").String() != "response.output_text.delta" {
				continue
			}
			text = obj.Get("delta")
		case "chat":
			text = obj.Get("choices.0.delta.content")
		case "messages":
			if obj.Get("type").String() != "content_block_delta" || obj.Get("delta.type").String() != "text_delta" {
				continue
			}
			text = obj.Get("delta.text")
		}
		if text.Type == gjson.String && strings.TrimSpace(text.String()) != "" {
			return true
		}
	}
	return false
}

// 只把明确的编码拒绝标成不支持。含糊的 415 由传输层短暂冷却。
func OrangeEncodingRejected(resp *http.Response, code string, data []byte) bool {
	if resp.StatusCode != 415 && resp.StatusCode != 400 {
		return false
	}
	if resp.StatusCode == 415 {
		accepted := strings.ToLower(strings.TrimSpace(resp.Header.Get("Accept-Encoding")))
		if accepted != "" && !strings.ContainsAny(accepted, "*;") {
			plain, match := false, false
			for _, enc := range strings.Split(accepted, ",") {
				switch strings.TrimSpace(enc) {
				case "identity", "gzip", "zstd", "br", "deflate":
					plain = true
				default:
					return false
				}
				if strings.TrimSpace(enc) == code {
					match = true
				}
			}
			if plain && !match {
				return true
			}
		}
	}
	message := strings.ToLower(string(data))
	if gjson.ValidBytes(data) {
		message = strings.ToLower(gjson.GetBytes(data, "error.message").String() + " " + gjson.GetBytes(data, "message").String() + " " + gjson.GetBytes(data, "error.code").String())
	}
	message = strings.NewReplacer("_", " ", "-", " ").Replace(message)
	return strings.Contains(message, "unsupported content encoding") ||
		strings.Contains(message, "content encoding not supported") ||
		strings.Contains(message, "content encoding is not supported") ||
		strings.Contains(message, "unsupported request encoding")
}
