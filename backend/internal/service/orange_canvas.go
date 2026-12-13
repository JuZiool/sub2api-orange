// Orange 特有：画布只支持 OpenAI Images，最终准入与计费仍由原网关完成。
package service

func OrangeCanvasKeyIssue(key *APIKey) string {
	switch {
	case key.IsExpired() || key.Status == "expired":
		return "expired"
	case key.IsQuotaExhausted() || key.Status == "quota_exhausted":
		return "quota"
	case !key.IsActive() || key.Group == nil || !key.Group.IsActive():
		return "disabled"
	case key.Group.Platform != PlatformOpenAI:
		return "platform"
	}
	if GroupAllowsImageGeneration(key.Group) {
		return ""
	}
	for _, group := range OrangeChainGroups(key) {
		if group.Platform == PlatformOpenAI && GroupAllowsImageGeneration(group) {
			return ""
		}
	}
	return "denied"
}
