package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// OrangeDowngradeHistory 和矩阵使用同一时间范围与授权逻辑，管理权限由路由确定。
func (h *Handlers) OrangeDowngradeHistory(admin bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		monitor := h.ChannelMonitorV2
		cfg, err := monitor.service.GetConfig(c.Request.Context())
		if err != nil {
			response.ErrorFrom(c, err)
			return
		}
		if cfg == nil || !cfg.Enabled {
			response.ErrorFrom(c, service.ErrChannelMonitorDisabled)
			return
		}
		filter, err := monitor.service.ParseFilter("90m", nil, nil, nil)
		if err != nil {
			response.ErrorFrom(c, err)
			return
		}
		if !monitor.scopeFilter(c, &filter, admin) {
			return
		}
		h.Admin.OrangeDowngradeTest.History(c, filter)
	}
}
