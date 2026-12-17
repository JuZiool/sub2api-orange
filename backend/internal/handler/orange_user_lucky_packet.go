package handler

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func packetResponse(c *gin.Context, data any, err error) {
	c.Header("Cache-Control", "private, no-store")
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, data)
}

func packetUser(c *gin.Context) int64 {
	sub, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || sub.UserID <= 0 {
		response.Unauthorized(c, "User not authenticated")
		return 0
	}
	return sub.UserID
}

func (h *RedeemHandler) SendUserPacket(c *gin.Context) {
	uid := packetUser(c)
	if uid == 0 {
		return
	}
	var req dto.OrangePacketRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	if c.ShouldBindJSON(&req) != nil {
		response.ErrorFrom(c, service.ErrPacketInvalid)
		return
	}
	id, err := h.redeemService.SendUserPacket(c.Request.Context(), uid, req.TotalCents, req.Shares, c.GetHeader("Idempotency-Key"))
	packetResponse(c, gin.H{"id": id}, err)
}

func (h *RedeemHandler) UserPacketLimits(c *gin.Context) {
	uid := packetUser(c)
	if uid == 0 {
		return
	}
	limits, err := h.redeemService.OrangeUserPackets().UserPacketLimits(c.Request.Context(), uid)
	packetResponse(c, limits, err)
}

func (h *RedeemHandler) AdminPacketSettings(c *gin.Context) {
	repo := h.redeemService.OrangeUserPackets()
	ctx := c.Request.Context()
	if c.Request.Method == http.MethodGet {
		cfg, err := repo.PacketConfig(ctx)
		packetResponse(c, cfg, err)
		return
	}
	admin := packetUser(c)
	if admin == 0 {
		return
	}
	var cfg service.OrangePacketConfig
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	if c.ShouldBindJSON(&cfg) != nil || !cfg.Valid() {
		response.ErrorFrom(c, service.ErrPacketInvalid)
		return
	}
	packetResponse(c, cfg, repo.SavePacketConfig(ctx, admin, cfg))
}

func (h *RedeemHandler) MyPackets(c *gin.Context) {
	if uid := packetUser(c); uid > 0 {
		h.packetRecords(c, uid)
	}
}

func (h *RedeemHandler) AdminPacketRecords(c *gin.Context) { h.packetRecords(c, 0) }

func (h *RedeemHandler) packetRecords(c *gin.Context, owner int64) {
	repo := h.redeemService.OrangeUserPackets()
	ctx := c.Request.Context()
	if raw := c.Param("id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			response.ErrorFrom(c, service.ErrPacketMissing)
			return
		}
		detail, err := repo.PacketDetail(ctx, owner, id)
		packetResponse(c, detail, err)
		return
	}
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil || page < 1 || page > 1000000 {
		response.BadRequest(c, "Invalid page")
		return
	}
	const size = 15
	f := service.OrangePacketFilter{Owner: owner, Offset: (page - 1) * size, Limit: size + 1}
	if owner == 0 {
		f.Source = c.Query("source")
		f.State = c.Query("state")
		f.Email = strings.TrimSpace(c.Query("email"))
		if raw := c.Query("id"); raw != "" {
			f.ID, err = strconv.ParseInt(strings.TrimPrefix(raw, "#"), 10, 64)
			if err != nil || f.ID <= 0 {
				response.BadRequest(c, "Invalid ID")
				return
			}
		}
	}
	records, err := repo.PacketRecords(ctx, f)
	packetResponse(c, gin.H{"items": records[:min(size, len(records))], "more": len(records) > size}, err)
}

// 用户红包不能通过管理员复制入口读取。
func (h *RedeemHandler) AdminPacketCode(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.ErrorFrom(c, service.ErrPacketMissing)
		return
	}
	p, err := h.redeemService.OrangePacketByID(c.Request.Context(), id)
	if err != nil || p.Remaining <= 0 || !p.ExpiresAt.After(time.Now()) {
		response.ErrorFrom(c, service.ErrPacketMissing)
		return
	}
	packetResponse(c, gin.H{"code": p.Code}, nil)
}
