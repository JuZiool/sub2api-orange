package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
)

const orangeIQCaptureLimit = 2 << 20

var errOrangeIQOutputLimit = errors.New("iq test response exceeded capture limit")

type orangeIQUpstreamObservation struct {
	mu             sync.Mutex
	requestBody    []byte
	response       []byte
	status         int
	attemptCount   int
	firstRequestAt time.Time
	cancel         context.CancelFunc
	overflow       bool
}

func (o *orangeIQUpstreamObservation) recordRequest(req *http.Request) {
	if req == nil {
		return
	}
	o.mu.Lock()
	if o.attemptCount == 0 {
		o.firstRequestAt = time.Now()
	}
	o.attemptCount++
	o.mu.Unlock()
	if req.Body == nil {
		return
	}
	var raw []byte
	if req.GetBody != nil {
		body, err := req.GetBody()
		if err == nil {
			raw, _ = io.ReadAll(io.LimitReader(body, orangeIQCaptureLimit+1))
			_ = body.Close()
		}
	}
	if len(raw) == 0 {
		return
	}
	o.mu.Lock()
	o.requestBody = append(o.requestBody[:0], raw...)
	o.mu.Unlock()
}

func (o *orangeIQUpstreamObservation) wrapResponse(resp *http.Response) {
	if resp == nil || resp.Body == nil {
		return
	}
	o.mu.Lock()
	o.status = resp.StatusCode
	o.response = o.response[:0]
	o.overflow = false
	o.mu.Unlock()
	resp.Body = &orangeIQObservedBody{ReadCloser: resp.Body, observation: o}
}

func (o *orangeIQUpstreamObservation) snapshot() (request, response []byte, status int, overflow bool, attempts int, firstRequestAt time.Time) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]byte(nil), o.requestBody...), append([]byte(nil), o.response...), o.status, o.overflow, o.attemptCount, o.firstRequestAt
}

type orangeIQObservedBody struct {
	io.ReadCloser
	observation *orangeIQUpstreamObservation
}

func (r *orangeIQObservedBody) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	remaining := orangeIQCaptureLimit + 1
	r.observation.mu.Lock()
	if r.observation.overflow {
		r.observation.mu.Unlock()
		return 0, errOrangeIQOutputLimit
	}
	remaining -= len(r.observation.response)
	r.observation.mu.Unlock()
	if remaining <= 0 {
		return 0, r.exceeded()
	}
	if len(p) > remaining {
		p = p[:remaining]
	}
	n, err := r.ReadCloser.Read(p)
	if n > 0 {
		r.observation.mu.Lock()
		r.observation.response = append(r.observation.response, p[:n]...)
		overflow := len(r.observation.response) > orangeIQCaptureLimit
		if overflow {
			r.observation.overflow = true
		}
		r.observation.mu.Unlock()
		if overflow {
			if r.observation.cancel != nil {
				r.observation.cancel()
			}
			return n, errOrangeIQOutputLimit
		}
	}
	return n, err
}

func (r *orangeIQObservedBody) exceeded() error {
	r.observation.mu.Lock()
	r.observation.overflow = true
	r.observation.mu.Unlock()
	if r.observation.cancel != nil {
		r.observation.cancel()
	}
	return errOrangeIQOutputLimit
}

type orangeIQObservingUpstream struct {
	delegate    HTTPUpstream
	observation *orangeIQUpstreamObservation
}

func (u orangeIQObservingUpstream) Do(req *http.Request, proxyURL string, accountID int64, accountConcurrency int) (*http.Response, error) {
	u.observation.recordRequest(req)
	resp, err := u.delegate.Do(req, proxyURL, accountID, accountConcurrency)
	if err == nil {
		u.observation.wrapResponse(resp)
	}
	return resp, err
}

func (u orangeIQObservingUpstream) DoWithTLS(req *http.Request, proxyURL string, accountID int64, accountConcurrency int, profile *tlsfingerprint.Profile) (*http.Response, error) {
	u.observation.recordRequest(req)
	resp, err := u.delegate.DoWithTLS(req, proxyURL, accountID, accountConcurrency, profile)
	if err == nil {
		u.observation.wrapResponse(resp)
	}
	return resp, err
}

func orangeIQRequestModelAndEffort(raw []byte) (string, string) {
	var payload map[string]any
	if json.Unmarshal(raw, &payload) != nil {
		return "", ""
	}
	model, _ := payload["model"].(string)
	effort := ""
	if reasoning, ok := payload["reasoning"].(map[string]any); ok {
		effort, _ = reasoning["effort"].(string)
	}
	if effort == "" {
		effort, _ = payload["reasoning_effort"].(string)
	}
	if effort == "" {
		if output, ok := payload["output_config"].(map[string]any); ok {
			effort, _ = output["effort"].(string)
		}
	}
	return strings.TrimSpace(model), strings.TrimSpace(effort)
}

func orangeIQSSEEvents(raw []byte) []orangeIQSSEEvent {
	raw = bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
	chunks := bytes.Split(raw, []byte("\n\n"))
	out := make([]orangeIQSSEEvent, 0, len(chunks))
	for _, chunk := range chunks {
		var eventName string
		var data strings.Builder
		for _, line := range bytes.Split(chunk, []byte("\n")) {
			line = bytes.TrimSuffix(line, []byte("\r"))
			if bytes.HasPrefix(line, []byte("event:")) {
				eventName = strings.TrimSpace(string(bytes.TrimPrefix(line, []byte("event:"))))
			} else if bytes.HasPrefix(line, []byte("data:")) {
				if data.Len() > 0 {
					_ = data.WriteByte('\n')
				}
				_, _ = data.Write(bytes.TrimSpace(bytes.TrimPrefix(line, []byte("data:"))))
			}
		}
		if data.Len() > 0 {
			out = append(out, orangeIQSSEEvent{name: eventName, data: data.String()})
		}
	}
	return out
}

type orangeIQSSEEvent struct {
	name string
	data string
}

type orangeIQCompletion struct {
	complete      bool
	refused       bool
	truncated     bool
	reportedModel string
}

func orangeIQVerifyCompletion(raw []byte, platform string, fixedCandy bool) orangeIQCompletion {
	result := orangeIQCompletion{}
	if platform == PlatformAnthropic {
		var stopped bool
		for _, event := range orangeIQSSEEvents(raw) {
			var payload map[string]any
			if json.Unmarshal([]byte(event.data), &payload) != nil {
				continue
			}
			typeName, _ := payload["type"].(string)
			if typeName == "" {
				typeName = event.name
			}
			switch typeName {
			case "message_start":
				if msg, ok := payload["message"].(map[string]any); ok {
					result.reportedModel, _ = msg["model"].(string)
				}
			case "message_delta":
				if delta, ok := payload["delta"].(map[string]any); ok {
					reason, _ := delta["stop_reason"].(string)
					stopped = reason == "end_turn" || reason == "stop_sequence"
					result.truncated = reason == "max_tokens"
					result.refused = reason == "refusal"
				}
			case "message_stop":
				result.complete = stopped && !result.truncated && !result.refused
			}
		}
		return result
	}
	var terminal bool
	var completedStatus bool
	for _, event := range orangeIQSSEEvents(raw) {
		if event.data == "[DONE]" {
			terminal = true
			continue
		}
		var payload map[string]any
		if json.Unmarshal([]byte(event.data), &payload) != nil {
			continue
		}
		typeName, _ := payload["type"].(string)
		// Orange 特有：糖果题与连接测试的正常结束事件对齐，空详情不代表截断。
		if fixedCandy && typeName == "response.done" {
			typeName = "response.completed"
		}
		if typeName == "response.completed" || typeName == "response.incomplete" || typeName == "response.failed" {
			terminal = typeName == "response.completed"
			if response, ok := payload["response"].(map[string]any); ok {
				status, _ := response["status"].(string)
				completedStatus = status == "completed"
				result.reportedModel, _ = response["model"].(string)
				if details, present := response["incomplete_details"]; present && (!fixedCandy || details != nil) {
					result.truncated = true
				}
				result.refused = orangeIQResponsesRefused(response)
			}
			if typeName != "response.completed" {
				result.truncated = typeName == "response.incomplete"
			}
		}
		if choices, ok := payload["choices"].([]any); ok && len(choices) > 0 {
			if choice, ok := choices[0].(map[string]any); ok {
				reason, _ := choice["finish_reason"].(string)
				switch reason {
				case "stop":
					completedStatus = true
				case "length":
					result.truncated = true
				}
				if reason == "stop" || reason == "length" || reason == "content_filter" {
					terminal = true
				}
				if message, ok := choice["message"].(map[string]any); ok {
					if refusal, _ := message["refusal"].(string); strings.TrimSpace(refusal) != "" {
						result.refused = true
					}
				}
				if delta, ok := choice["delta"].(map[string]any); ok {
					if refusal, _ := delta["refusal"].(string); strings.TrimSpace(refusal) != "" {
						result.refused = true
					}
				}
			}
		}
		if model, ok := payload["model"].(string); ok && result.reportedModel == "" {
			result.reportedModel = model
		}
		if event.name == "response.refusal.delta" || typeName == "response.refusal.delta" {
			result.refused = true
		}
	}
	result.complete = terminal && completedStatus && !result.truncated && !result.refused
	return result
}

func orangeIQResponsesRefused(response map[string]any) bool {
	output, _ := response["output"].([]any)
	for _, item := range output {
		entry, _ := item.(map[string]any)
		content, _ := entry["content"].([]any)
		for _, part := range content {
			block, _ := part.(map[string]any)
			typeName, _ := block["type"].(string)
			if typeName == "refusal" {
				return true
			}
		}
	}
	return false
}
