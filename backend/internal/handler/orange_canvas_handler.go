// Orange 特有：登录用户的脱敏画布密钥目录，沿用既有分页和分组链加载。
package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *APIKeyHandler) OrangeCanvasKeys(settings *service.SettingService) gin.HandlerFunc {
	flags := orangeSettingsServiceFor(settings)
	return func(c *gin.Context) {
		subject, ok := middleware.GetAuthSubjectFromContext(c)
		if !ok {
			response.Unauthorized(c, "User not authenticated")
			return
		}
		ctx := c.Request.Context()
		if enabled, _ := flags.IsEnabled(ctx, service.OrangeSettingCanvasEnabled); !enabled {
			response.Forbidden(c, "Canvas disabled")
			return
		}
		page, size := response.ParsePagination(c)
		params := pagination.PaginationParams{Page: page, PageSize: size, SortBy: "created_at", SortOrder: "desc"}
		keys, result, err := h.apiKeyService.List(ctx, subject.UserID, params, service.APIKeyListFilters{})
		if err != nil {
			response.ErrorFrom(c, err)
			return
		}
		items := make([]dto.OrangeCanvasKey, 0, len(keys))
		for i := range keys {
			items = append(items, dto.NewOrangeCanvasKey(&keys[i]))
		}
		c.Header("Cache-Control", "no-store")
		response.Paginated(c, items, result.Total, page, size)
	}
}
