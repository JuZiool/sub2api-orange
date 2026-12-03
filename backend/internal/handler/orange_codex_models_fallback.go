// Orange 特有：Codex 本地回退目录的分组链适配。
package handler

import (
	"net/http"

	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *OpenAIGatewayHandler) orangeWriteLocalCodexModelsFallback(
	c *gin.Context,
	group *service.Group,
	manifest *service.OpenAIModelsResponse,
) bool {
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if ok && len(service.OrangeChainGroups(apiKey)) > 1 {
		// 上游可能按链首 ETag 提前生成 304，需取回正文后再计算全链 ETag。
		if manifest.NotModified {
			fresh, configured, err := h.gatewayService.BuildLocalCodexModelsFallbackManifest(c.Request.Context(), group, "")
			if err != nil {
				h.errorResponse(c, http.StatusInternalServerError, "api_error", "Failed to build Codex models manifest")
				return true
			}
			if !configured || fresh == nil {
				return false
			}
			manifest = fresh
		}
		if err := h.orangeMergeAggregatedCodexManifest(
			c.Request.Context(), apiKey, manifest, true, c.GetHeader("If-None-Match"),
		); err != nil {
			h.errorResponse(c, http.StatusInternalServerError, "api_error", "Failed to build Codex models manifest")
			return true
		}
		// 即使后续分组没有可追加模型，也应对最终目录正确应用条件请求。
		if service.CodexModelsManifestETagMatches(c.GetHeader("If-None-Match"), manifest.ETag) {
			manifest.Body = nil
			manifest.NotModified = true
		}
	}
	if c.Request.Context().Err() != nil {
		return true
	}
	h.writeCodexModelsResponse(c, group, manifest)
	return true
}
