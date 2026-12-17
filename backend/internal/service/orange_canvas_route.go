// Orange 特有：仅收窄画布请求已获授权的分组链，普通 Chat / Images 保持原行为。
package service

import (
	"context"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
)

// OrangeCanvasChatModel 只接受本站明确配置过的绘图型号，不能借请求头切换普通文本模型的分组。
func OrangeCanvasChatModel(name string) bool {
	switch strings.ToLower(name) {
	case "gemini-nano-banana-2.1", "gemini-nano-banana-3", "nai-diffusion-5-full", "nai-diffusion-5-curated", "nai-diffusion-furry-3":
		return true
	}
	return false
}

// OrangeRestrictCanvasRoute 在渠道映射、计费检查之前收窄候选；选号和故障切换都只看到允许生图的组。
// 不从客户端接受分组 ID，也不从 key.Groups 重建链（认证可能已排除未授权的成员）。
func OrangeRestrictCanvasRoute(ctx context.Context, key *APIKey, model string) bool {
	allowed := func(g *Group) bool {
		return g != nil && g.IsActive() && g.Platform == PlatformOpenAI && GroupAllowsImageGeneration(g) && OrangeModelSupportedByGroup(g, model, PlatformOpenAI)
	}
	if key == nil || key.Group == nil || key.Group.Platform != PlatformOpenAI {
		return false
	}
	route, ok := orangeKeyRoutingFromContext(ctx)
	if !ok {
		return allowed(key.Group)
	}
	if route.apiKey != key || key.GroupID == nil || route.cursor != 0 || *key.GroupID != route.chain[0].Group.ID {
		return false
	}
	eligible := make([]APIKeyGroupEntry, 0, len(route.chain))
	for _, entry := range route.chain {
		if allowed(entry.Group) {
			eligible = append(eligible, entry)
		}
	}
	if len(eligible) == 0 {
		return false
	}
	if forced, _ := ctx.Value(ctxkey.ForcePlatform).(string); forced != "" {
		return allowed(key.Group)
	}
	route.chain = eligible
	first := eligible[0].Group.ID
	return first == *key.GroupID || activateOrangeKeyRouting(ctx, first)
}
