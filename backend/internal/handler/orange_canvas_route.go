// Orange 特有：显式标记只增加限制，不能代替 API Key 认证、额度、审核或实际选号。
package handler

import (
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

const orangeCanvasHeader = "X-Orange-Canvas"

func (h *OpenAIGatewayHandler) orangeCanvasRoute(c *gin.Context, key *service.APIKey, model string, chat bool) bool {
	if c.GetHeader(orangeCanvasHeader) != "1" {
		return true
	}
	c.Request.Header.Del(orangeCanvasHeader)
	if (chat && !service.OrangeCanvasChatModel(model)) || !service.OrangeRestrictCanvasRoute(c.Request.Context(), key, model) {
		h.errorResponse(c, http.StatusForbidden, "permission_error", service.ImageGenerationPermissionMessage())
		return false
	}
	return true
}

func (h *OpenAIGatewayHandler) orangeCanvasChatSlot(c *gin.Context, key *service.APIKey, model string) (func(), bool) {
	if c.GetHeader(orangeCanvasHeader) != "1" {
		return nil, true
	}
	if !h.orangeCanvasRoute(c, key, model, true) {
		return nil, false
	}
	return h.acquireImageGenerationSlot(c, false)
}
