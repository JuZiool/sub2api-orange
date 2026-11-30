package service

import (
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/claude"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const (
	orangeIQEffortContextKey = "orange_iq_test_effort"
	orangeIQMaxOutputTokens  = 8192
)

var orangeIQEffortLevels = []string{"low", "medium", "high", "max"}

// OrangeIQNormalizeEffort validates a requested effort without silently downgrading it.
func OrangeIQNormalizeEffort(platform, model, raw string) (string, error) {
	effort := strings.ToLower(strings.TrimSpace(raw))
	if effort == "" {
		return "", nil
	}
	if platform == PlatformAnthropic {
		for _, supported := range claude.EffortLevelsForModel(model) {
			if effort == supported {
				return effort, nil
			}
		}
		return "", fmt.Errorf("reasoning effort %q is not known to be supported by model %q", effort, model)
	}
	known := false
	for _, supported := range orangeIQEffortLevels {
		if effort == supported {
			known = true
			break
		}
	}
	if !known {
		return "", fmt.Errorf("unsupported reasoning effort %q", raw)
	}
	if effort == "max" {
		if !supportsOpenAIReasoningEffortMax(model) {
			return "", fmt.Errorf("reasoning effort %q is not known to be supported by model %q", effort, model)
		}
	}
	normalized := normalizeOpenAIReasoningEffortForModel(effort, model)
	if normalized == "" {
		return "", fmt.Errorf("reasoning effort %q is not supported by model %q", effort, model)
	}
	if err := openai.ValidateGPT61ReasoningEffort(model, normalized); err != nil {
		return "", err
	}
	return normalized, nil
}

func orangeIQSetEffort(c *gin.Context, effort string) {
	if c != nil && effort != "" {
		c.Set(orangeIQEffortContextKey, effort)
	}
}

func orangeIQApplyEffort(c *gin.Context, body []byte) []byte {
	if c == nil || len(body) == 0 {
		return body
	}
	effort := strings.TrimSpace(c.GetString(orangeIQEffortContextKey))
	if effort == "" {
		return body
	}
	model := strings.TrimSpace(gjson.GetBytes(body, "model").String())
	if len(claude.EffortLevelsForModel(model)) > 0 {
		updated, err := sjson.SetBytes(body, "output_config.effort", effort)
		if err != nil {
			return body
		}
		current := gjson.GetBytes(updated, "max_tokens").Int()
		if current < orangeIQMaxOutputTokens {
			if raised, setErr := sjson.SetBytes(updated, "max_tokens", orangeIQMaxOutputTokens); setErr == nil {
				updated = raised
			}
		}
		return updated
	}
	path := "reasoning_effort"
	if gjson.GetBytes(body, "input").Exists() {
		path = "reasoning.effort"
	}
	updated, err := sjson.SetBytes(body, path, effort)
	if err != nil {
		return body
	}
	return updated
}
