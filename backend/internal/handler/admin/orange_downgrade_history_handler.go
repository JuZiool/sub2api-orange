package admin

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// History 只接收服务端已授权的窗口和分组，忽略客户端提交的范围。
func (h *OrangeDowngradeTestHandler) History(c *gin.Context, filter service.ChannelMonitorV2Filter) {
	value, err := h.tests.History(c.Request.Context(), filter)
	if err != nil {
		response.InternalError(c, "failed to load downgrade history")
		return
	}
	c.Header("Cache-Control", "private, no-store")
	response.Success(c, value)
}
