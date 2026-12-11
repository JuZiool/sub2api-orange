package handler

// Orange 特有：这些方法只在 orange.go 的管理员中间件组注册。
import (
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func orangeAdminKeyParam(c *gin.Context, name string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid "+name)
		return 0, false
	}
	return id, true
}

func (h *APIKeyHandler) OrangeAdminListKeys(c *gin.Context) {
	userID, ok := orangeAdminKeyParam(c, "user_id")
	if !ok {
		return
	}
	page, pageSize := response.ParsePagination(c)
	views, result, err := h.apiKeyService.OrangeAdminListKeys(c.Request.Context(), userID, pagination.PaginationParams{Page: page, PageSize: pageSize, SortBy: "created_at", SortOrder: "desc"})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	items := make([]*dto.OrangeAdminAPIKey, 0, len(views))
	for _, view := range views {
		items = append(items, dto.OrangeAdminAPIKeyFromService(view, c.GetHeader("Accept-Language")))
	}
	response.Paginated(c, items, result.Total, page, pageSize)
}

func (h *APIKeyHandler) OrangeAdminKeyGroupOptions(c *gin.Context) {
	userID, ok := orangeAdminKeyParam(c, "user_id")
	if !ok {
		return
	}
	options, rates, err := h.apiKeyService.OrangeAdminKeyGroupOptions(c.Request.Context(), userID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	out := dto.OrangeAdminKeyGroupOptions{Items: []dto.OrangeAdminKeyGroupOption{}, UserGroupRates: rates}
	for _, option := range options {
		out.Items = append(out.Items, dto.OrangeAdminKeyGroupOption{Group: dto.GroupFromServiceShallow(option.Group).Localized(c.GetHeader("Accept-Language")), CanBind: option.CanBind, AutoGrant: option.AutoGrant})
	}
	response.Success(c, out)
}

func (h *APIKeyHandler) OrangeAdminGetKeyChain(c *gin.Context) {
	keyID, ok := orangeAdminKeyParam(c, "id")
	if !ok {
		return
	}
	view, err := h.apiKeyService.OrangeAdminGetKeyChain(c.Request.Context(), keyID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, dto.OrangeAdminAPIKeyFromService(view, c.GetHeader("Accept-Language")))
}

func (h *APIKeyHandler) OrangeAdminUpdateKeyChain(c *gin.Context) {
	keyID, ok := orangeAdminKeyParam(c, "id")
	if !ok {
		return
	}
	var input service.OrangeAdminChainUpdate
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	result, err := h.apiKeyService.OrangeAdminUpdateKeyChain(c.Request.Context(), keyID, input)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, dto.OrangeAdminKeyChainResultFromService(result, c.GetHeader("Accept-Language")))
}
