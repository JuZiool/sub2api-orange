package service

import (
	"bytes"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

var errOrangeEmptyChatHistory = errors.New("messages must include input other than assistant reasoning")

// 在已选定 Responses 出站后才处理混合请求，不参与账号或协议选择。
// 与旧式 Responses 入口一致，已有原生 input 时忽略 messages，保留加密的推理项。
func orangePreferResponsesInput(body []byte, responsesShape bool) ([]byte, bool) {
	if responsesShape || !bytes.Contains(body, []byte(`"input"`)) {
		return body, responsesShape
	}
	input := gjson.GetBytes(body, "input")
	if input.Type == gjson.String || input.IsArray() {
		if cleaned, err := sjson.DeleteBytes(body, "messages"); err == nil {
			return cleaned, true
		}
	}
	return body, false
}

// Orange 特有：按本次选定的上游判断。只认已知文本模型，不能凭 gpt- 前缀
// 把 gpt-oss、媒体模型或自定义别名当作 Codex。原生 Chat 与 Grok 独立桥不经过这里。
func orangeDropChatReasoning(account *Account, model, protocol string) bool {
	id := strings.ToLower(codexProviderQualifiedModelID(model))
	if ResolveThinkingProtocol(id) == ThinkingProtocolPassbackRequired {
		return false
	}
	if rejectsVisibleHistoryReasoning(model) {
		return true
	}
	if protocol != APIProtocolResponses || account == nil || !account.IsOpenAI() {
		return false
	}
	if canonical := canonicalizeOpenAIModelAliasSpelling(id); canonical != "" {
		id = canonical
	}
	if !isOfficialOpenAICodexCatalogModel(id) {
		return false
	}
	// 只拆一层已知后缀。模型归一化对未知 GPT-5 别名有兜底映射，不能据此判断是否可过滤。
	switch {
	case strings.HasSuffix(id, "-openai-compact"):
		id = strings.TrimSuffix(id, "-openai-compact")
	case len(id) > 11 && id[len(id)-11] == '-' && isCodexDateSuffix(id[len(id)-10:]):
		id = id[:len(id)-11]
	default:
		if n := strings.LastIndexByte(id, '-'); n > 0 && (id[n+1:] == "max" || isKnownCodexModelSuffix(id[n+1:])) {
			id = id[:n]
		}
	}
	if getNormalizedCodexModel(id) != "" {
		return true
	}
	switch id {
	case "gpt-6", "gpt-5.6", "gpt-5.4-nano", "gpt-4o", "gpt-4o-mini", "gpt-4.1", "gpt-4.1-mini", "gpt-4.1-nano",
		"o1", "o1-mini", "o1-pro", "o3", "o3-mini", "o3-pro", "o4-mini":
		return true
	}
	return false
}

// HTTP 已处理账号映射和 compact 规则，WebSocket 在确认有旧式 messages 后再解析模型。
type orangeChatHistoryTarget struct {
	account *Account
	model   string
	gemini  bool
}

func orangeDropLegacyReasoning(request map[string]any, upstreamModel string, targets []orangeChatHistoryTarget) bool {
	if request["input"] != nil {
		return false
	}
	if len(targets) == 0 {
		return orangeDropChatReasoning(nil, upstreamModel, APIProtocolAnthropic)
	}
	target := targets[0]
	if target.gemini {
		return true
	}
	a := target.account
	if a == nil || a.Platform == PlatformGrok || (a.routesByModel() && !isNativeUpstreamProtocol(a.GetAPIProtocol())) {
		// 尚需查询协议目录才能确定去向，保留原来的回放行为。
		return false
	}
	protocol := resolveUpstreamProtocol(a, APIProtocolResponses, "", nil)
	if protocol == APIProtocolChatCompletions {
		return false
	}
	if target.model == "" {
		requested, _ := request["model"].(string)
		target.model = resolveOpenAIAccountUpstreamModelForRequest(a, requested, false)
	}
	return orangeDropChatReasoning(a, target.model, protocol)
}

func orangeChatHistoryToResponses(cfg *config.Config, req *apicompat.ChatCompletionsRequest, drop bool) (*apicompat.ResponsesRequest, error) {
	return orangeChatHistoryWithOptions(req, drop, apicompat.ChatCompletionsToResponsesOptions{MinOutputTokens: configuredMinOutputTokens(cfg)})
}

// 按需复制 assistant 所在的消息切片，保留重试原文。签名块由上游根据 opts 单独处理。
func orangeChatHistoryWithOptions(req *apicompat.ChatCompletionsRequest, drop bool, opts apicompat.ChatCompletionsToResponsesOptions) (*apicompat.ResponsesRequest, error) {
	if !drop {
		return apicompat.ChatCompletionsToResponsesWithOptions(req, opts)
	}
	filtered := *req
	filtered.Messages = slices.Clone(req.Messages)
	changed := false
	for i, original := range req.Messages {
		if original.Role != "assistant" {
			continue
		}
		dropChatHistoryReasoning(filtered.Messages[i : i+1])
		if original.ReasoningContent != "" || original.Reasoning != "" || !bytes.Equal(original.Content, filtered.Messages[i].Content) {
			changed = true
		}
	}
	out, err := apicompat.ChatCompletionsToResponsesWithOptions(&filtered, opts)
	if err == nil && changed && (len(out.Input) == 0 || string(out.Input) == "null" || string(out.Input) == "[]") {
		return nil, errOrangeEmptyChatHistory
	}
	return out, err
}

func orangeWriteEmptyHistoryError(c *gin.Context, err error) {
	if errors.Is(err, errOrangeEmptyChatHistory) {
		if gatewaySSEStarted(c) {
			writeResponsesError(c, http.StatusBadRequest, "invalid_request_error", err.Error())
		} else {
			writeOpenAIResponsesFallbackError(c, http.StatusBadRequest, "invalid_request_error", err.Error())
		}
	}
}

func orangeWriteChatValidationError(c *gin.Context, err error) {
	if errors.Is(err, errOrangeEmptyChatHistory) {
		writeChatCompletionsError(c, http.StatusBadRequest, "invalid_request_error", err.Error())
		return
	}
	writeChatInputAudioValidationError(c, err)
}
