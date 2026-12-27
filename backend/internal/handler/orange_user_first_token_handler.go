// Orange 特有：个人用量的归属仅取自登录身份。
package handler

import (
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

func (h *UsageHandler) OrangeUserFirstToken(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid usage ID")
		return
	}
	detail, err := h.usageService.OrangeUserFirstToken(c.Request.Context(), subject.UserID, id)
	if err != nil {
		response.InternalError(c, "Could not load first token details")
		return
	}
	response.Success(c, dto.OrangeUserFirstTokenResponse{Detail: detail})
}
