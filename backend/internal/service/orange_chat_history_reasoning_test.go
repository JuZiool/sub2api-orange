//go:build unit

package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const orangeChatHistoryBody = `{"model":"alias","reasoning_effort":"high","messages":[
	{"role":"user","content":"<thinking>literal</thinking>"},
	{"role":"assistant","reasoning_content":"PRIVATE-A","content":null,"tool_calls":[{"id":"call_1","type":"function","function":{"name":"lookup","arguments":"{\"x\":1}"}}]},
	{"role":"tool","tool_call_id":"call_1","content":"result"},
	{"role":"assistant","reasoning":"PRIVATE-B","content":[{"type":"thinking","thinking":"PRIVATE-C"},{"type":"text","text":"answer"},{"type":"reasoning","text":"PRIVATE-D"}]},
	{"role":"assistant","reasoning_content":"PRIVATE-E"},
	{"role":"assistant","content":"<thinking>answer</thinking>"},
	{"role":"user","content":"next"}
]}`

func orangeHistoryAccount(model string) *Account {
	return &Account{ID: 101, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Concurrency: 1,
		Credentials: map[string]any{"api_key": "sk-test", "model_mapping": map[string]any{"alias": model}},
		Extra:       map[string]any{"openai_responses_supported": true}}
}

func orangeHistoryForward(t *testing.T, body []byte, path string, account *Account) ([]byte, int, string) {
	t.Helper()
	c, rec := newAntigravityCompatContext(http.MethodPost, path, body)
	SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)
	upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: http.StatusBadRequest, Header: http.Header{"Content-Type": []string{"application/json"}},
		Body: io.NopCloser(strings.NewReader(`{"error":{"type":"invalid_request_error","message":"request captured"}}`))}}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
	original := bytes.Clone(body)
	var err error
	if path == "/v1/chat/completions" {
		_, err = svc.ForwardAsChatCompletions(context.Background(), c, account, body, "history-cache", "")
	} else {
		_, err = svc.Forward(context.Background(), c, account, body)
	}
	require.Error(t, err)
	require.Equal(t, original, body)
	return upstream.lastBody, rec.Code, rec.Body.String()
}

func orangeCheckHistory(t *testing.T, sent []byte) {
	t.Helper()
	require.NotContains(t, string(sent), "PRIVATE-")
	require.Equal(t, "high", gjson.GetBytes(sent, "reasoning.effort").String())
	input := gjson.GetBytes(sent, "input").Array()
	require.Len(t, input, 6)
	require.Equal(t, "<thinking>literal</thinking>", input[0].Get("content").String())
	require.Equal(t, "function_call", input[1].Get("type").String())
	require.Equal(t, "lookup", input[1].Get("name").String())
	require.JSONEq(t, `{"x":1}`, input[1].Get("arguments").String())
	require.Equal(t, "call_1", input[1].Get("call_id").String())
	require.Equal(t, "function_call_output", input[2].Get("type").String())
	require.Equal(t, "call_1", input[2].Get("call_id").String())
	require.Equal(t, "result", input[2].Get("output").String())
	require.Equal(t, "answer", input[3].Get("content.0.text").String())
	require.Equal(t, "<thinking>answer</thinking>", input[4].Get("content.0.text").String())
	require.Equal(t, "next", input[5].Get("content").String())
}

func TestOrangeHistoryReasoningForward(t *testing.T) {
	body := []byte(orangeChatHistoryBody)
	for _, path := range []string{"/v1/chat/completions", "/v1/responses"} {
		t.Run(path, func(t *testing.T) {
			sent, _, _ := orangeHistoryForward(t, body, path, orangeHistoryAccount("gpt-5.4"))
			orangeCheckHistory(t, sent)
			if path == "/v1/chat/completions" {
				require.Equal(t, "history-cache", gjson.GetBytes(sent, "prompt_cache_key").String())
			}
			for _, model := range []string{"deepseek-v4-pro", "kimi-k3", "gpt-oss-120b", "gpt-custom", "gpt-5.4-vendor", "other-model"} {
				kept, _, _ := orangeHistoryForward(t, body, path, orangeHistoryAccount(model))
				require.Contains(t, string(kept), "PRIVATE-A", model)
				require.Contains(t, string(kept), "PRIVATE-C", model)
			}
		})
	}
	oauth := forwardOAuthChatCompletionsForUpstreamBody(t, body)
	require.NotContains(t, string(oauth), "PRIVATE-")
	require.Contains(t, string(oauth), "answer")
}

func TestOrangeHistoryReasoningModelScope(t *testing.T) {
	account := orangeHistoryAccount("gpt-5.4")
	for _, id := range []string{"OpenAI/gpt-6.3-astra", "gpt-6.3-astra-2026-12-10", "gpt-6.3-astra-max",
		"gpt-6.2-sol-openai-compact", "gpt-6.1-terra-high", "gpt-6-astra", "gpt-5.6-sol", "gpt-5.5",
		"gpt5.4mini", "gpt-5.3-codex", "codex-auto-review", "o3-mini"} {
		require.True(t, orangeDropChatReasoning(account, id, APIProtocolResponses), id)
	}
	for _, id := range []string{"gpt-oss-120b", "gpt-6.3-astra-custom", "gpt-5.4-client", "gpt-video",
		"gpt-image-2", "gpt-4o-audio", "gpt-private", "codex-vendor", "other/unknown", "deepseek-claude"} {
		require.False(t, orangeDropChatReasoning(account, id, APIProtocolResponses), id)
	}
}

func TestOrangeHistoryReasoningLegacyWebSocket(t *testing.T) {
	account := orangeHistoryAccount("gpt-5.3-codex")
	account.Type = AccountTypeOAuth
	sent, changed, err := normalizeOpenAIResponsesWebSocketCompatibilityBody([]byte(orangeChatHistoryBody), account, false)
	require.NoError(t, err)
	require.True(t, changed)
	orangeCheckHistory(t, sent)

	native := []byte(`{"model":"alias","messages":[{"role":"assistant","reasoning_content":"PRIVATE-A"}],"input":[{"type":"reasoning","encrypted_content":"opaque","summary":[{"type":"summary_text","text":"keep"}]}]}`)
	sent, _, err = normalizeOpenAIResponsesWebSocketCompatibilityBody(native, account, false)
	require.NoError(t, err)
	require.JSONEq(t, gjson.GetBytes(native, "input").Raw, gjson.GetBytes(sent, "input").Raw)
	require.False(t, gjson.GetBytes(sent, "messages").Exists())

	for _, path := range []string{"/v1/chat/completions", "/v1/responses"} {
		sent, _, _ = orangeHistoryForward(t, native, path, orangeHistoryAccount("gpt-5.4"))
		require.JSONEq(t, gjson.GetBytes(native, "input").Raw, gjson.GetBytes(sent, "input").Raw)
		require.False(t, gjson.GetBytes(sent, "messages").Exists())
	}
}

func TestOrangeHistoryReasoningLeavesRawChatAndRetryIntact(t *testing.T) {
	account := orangeHistoryAccount("gpt-5.4")
	account.Extra["openai_responses_supported"] = false
	sent, _, _ := orangeHistoryForward(t, []byte(orangeChatHistoryBody), "/v1/chat/completions", account)
	require.Equal(t, "PRIVATE-A", gjson.GetBytes(sent, "messages.1.reasoning_content").String())
	require.Equal(t, "PRIVATE-C", gjson.GetBytes(sent, "messages.3.content.0.thinking").String())

	var req apicompat.ChatCompletionsRequest
	require.NoError(t, json.Unmarshal([]byte(orangeChatHistoryBody), &req))
	first, err := orangeChatHistoryToResponses(nil, &req, true)
	require.NoError(t, err)
	require.NotContains(t, string(first.Input), "PRIVATE-")
	require.Equal(t, "PRIVATE-B", req.Messages[3].Reasoning)
	retry, err := orangeChatHistoryToResponses(nil, &req, false)
	require.NoError(t, err)
	require.Contains(t, string(retry.Input), "PRIVATE-A")
	require.Contains(t, string(retry.Input), "PRIVATE-D")
}

func TestOrangeHistoryReasoningEmpty(t *testing.T) {
	body := []byte(`{"model":"alias","messages":[{"role":"assistant","reasoning_content":"PRIVATE"}]}`)
	for _, path := range []string{"/v1/chat/completions", "/v1/responses"} {
		sent, status, response := orangeHistoryForward(t, body, path, orangeHistoryAccount("gpt-5.4"))
		require.Empty(t, sent)
		require.Equal(t, http.StatusBadRequest, status)
		require.Equal(t, "invalid_request_error", gjson.Get(response, "error.type").String())
	}
}

func TestOrangeHistoryReasoningAnthropicPassbackBeforeClaudeName(t *testing.T) {
	body := []byte(`{"model":"alias","messages":[{"role":"user","content":"hi"},
		{"role":"assistant","reasoning_content":"PRIVATE-A","content":[{"type":"thinking","thinking":"PRIVATE-B"},{"type":"text","text":"visible"}]},
		{"role":"user","content":"next"}]}`)
	for _, path := range []string{"/v1/chat/completions", "/v1/responses"} {
		t.Run(path, func(t *testing.T) {
			c, _ := newAntigravityCompatContext(http.MethodPost, path, body)
			upstream := &httpUpstreamRecorder{resp: &http.Response{
				StatusCode: http.StatusBadRequest,
				Header:     http.Header{"Content-Type": {"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"error":{"type":"invalid_request_error","message":"request captured"}}`)),
			}}
			svc := &GatewayService{cfg: &config.Config{}, httpUpstream: upstream}
			account := orangeHistoryAccount("deepseek-claude")
			account.Platform = PlatformAnthropic
			forward := svc.ForwardAsChatCompletions
			if path == "/v1/responses" {
				forward = svc.ForwardAsResponses
			}
			_, err := forward(context.Background(), c, account, body, nil)
			require.Error(t, err)
			require.Equal(t, "deepseek-claude", gjson.GetBytes(upstream.lastBody, "model").String())
			require.Contains(t, string(upstream.lastBody), "PRIVATE-A")
			require.Contains(t, string(upstream.lastBody), "PRIVATE-B")
			require.Contains(t, string(upstream.lastBody), "visible")
		})
	}
}

func TestOrangeHistoryReasoningNativeAnthropic(t *testing.T) {
	body := []byte(`{"model":"alias","messages":[{"role":"user","content":"hi"},{"role":"assistant","reasoning_content":"PRIVATE","content":"visible"},{"role":"user","content":"next"}]}`)
	for _, model := range []string{"claude-sonnet-4-5", "kimi-k3", "deepseek-v4-pro"} {
		upstream := chatMetaStreamUpstream()
		svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
		account := nativeAnthropicTestAccount()
		account.Credentials["model_mapping"] = map[string]any{"alias": model}
		_, err := svc.forwardChatCompletionsViaNativeAnthropic(context.Background(), chatMetaContext(body), account, body, "")
		require.NoError(t, err)
		require.Contains(t, string(upstream.lastBody), "visible")
		require.Equal(t, model != "claude-sonnet-4-5", strings.Contains(string(upstream.lastBody), "PRIVATE"), model)
	}
}

func TestOrangeHistoryReasoningGeminiResponses(t *testing.T) {
	body := []byte(`{"model":"gemini-3.8-flash","store":false,"messages":[{"role":"user","content":"hi"},{"role":"assistant","reasoning_content":"PRIVATE","content":"visible"},{"role":"user","content":"next"}]}`)
	upstream := &queuedHTTPUpstreamStub{responses: []*http.Response{{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}},
		Body: io.NopCloser(strings.NewReader(`{"candidates":[{"content":{"parts":[{"text":"ok"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":3,"candidatesTokenCount":1}}`))}}}
	svc := &GeminiMessagesCompatService{cfg: &config.Config{}, httpUpstream: upstream}
	c, _ := newAntigravityCompatContext(http.MethodPost, "/v1/responses", body)
	_, err := svc.ForwardAsResponses(context.Background(), c, geminiCompatThinkingTestAccount(), body)
	require.NoError(t, err)
	require.Len(t, upstream.requestBodies, 1)
	require.NotContains(t, string(upstream.requestBodies[0]), "PRIVATE")
	require.Contains(t, string(upstream.requestBodies[0]), "visible")
}
