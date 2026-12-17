package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

func (h *RedeemHandler) tryOrangePacket(c *gin.Context, userID int64, code string) bool {
	claim, err := h.redeemService.TryOrangePacket(c.Request.Context(), userID, code)
	if err != nil {
		response.ErrorFrom(c, err)
		return true
	}
	if claim == nil {
		return false
	}
	response.Success(c, dto.OrangePacketResult{Type: "orange_packet", Value: float64(claim.Cents) / 100, Repeated: claim.Repeated})
	return true
}
