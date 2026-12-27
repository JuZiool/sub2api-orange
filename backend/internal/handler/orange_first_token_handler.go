// Orange 特有：由管理员鉴权和合规守卫保护的单条首字查询。
package handler

import (
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

func (h *UsageHandler) OrangeAdminFirstToken(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid usage ID")
		return
	}
	detail, err := h.usageService.OrangeFirstToken(c.Request.Context(), id)
	if err != nil {
		response.InternalError(c, "Could not load first token details")
		return
	}
	response.Success(c, dto.OrangeFirstTokenResponse{Detail: detail})
}
