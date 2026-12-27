// Orange 特有：仅管理员路由使用，无测试时不调用上游。错误原因不包含第三方响应。
package admin

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *AccountHandler) OrangeCompression(action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			response.BadRequest(c, "Invalid account")
			return
		}
		ctx := c.Request.Context()
		var result any
		if action == "stats" {
			hours, _ := strconv.Atoi(c.Query("hours"))
			result, err = h.accountTestService.OrangeCompressionStats(ctx, id, hours)
		} else {
			in := service.OrangeCompressionInput{Endpoint: c.Query("endpoint")}
			if action != "read" {
				c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
				var req dto.OrangeCompressionRequest
				if c.ShouldBindJSON(&req) != nil || req.Version == nil {
					response.BadRequest(c, "Invalid compression options")
					return
				}
				in = service.OrangeCompressionInput{Endpoint: req.Endpoint, Mode: req.Mode, Version: *req.Version, Model: req.Model}
			}
			result, err = h.accountTestService.OrangeCompression(ctx, id, action, in)
		}
		switch {
		case err == nil:
			response.Success(c, result)
		case errors.Is(err, service.ErrOrangeCompressionConflict):
			response.Error(c, 409, "Settings changed. Reload and try again.")
		case errors.Is(err, service.ErrOrangeCompressionBusy):
			response.Error(c, 429, "A compression test is already running.")
		case errors.Is(err, service.ErrOrangeCompressionInput):
			response.BadRequest(c, "Check the account, endpoint and compression policy. A model is required only for testing.")
		default:
			response.InternalError(c, "Compression service unavailable")
		}
	}
}
