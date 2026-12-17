package admin

import (
	"context"
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *RedeemHandler) CreateOrangePacket(c *gin.Context) {
	var req struct {
		TotalCents int64 `json:"total_cents" binding:"required"`
		Shares     int64 `json:"shares" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid packet amount or shares")
		return
	}
	// 幂等存储只保存 ID。重试时重新读取有效码和当前领取进度，不缓存可兑换的明文。
	result, err := executeAdminIdempotent(c, "admin.orange.lucky_packets.create", req, service.DefaultWriteIdempotencyTTL(), func(ctx context.Context) (any, error) {
		packet, err := h.redeemService.CreateOrangePacket(ctx, req.TotalCents, req.Shares)
		if err != nil {
			return nil, err
		}
		return strconv.FormatInt(packet.ID, 10), nil
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	raw, _ := result.Data.(string)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	packet, err := h.redeemService.OrangePacketByID(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if result.Replayed {
		c.Header("X-Idempotency-Replayed", "true")
	}
	response.Success(c, dto.OrangePacketFromService(*packet))
}

func (h *RedeemHandler) RecentOrangePackets(c *gin.Context) {
	packets, err := h.redeemService.RecentOrangePackets(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	out := make([]dto.OrangeLuckyPacket, 0, len(packets))
	for _, p := range packets {
		out = append(out, dto.OrangePacketFromService(p))
	}
	response.Success(c, out)
}
