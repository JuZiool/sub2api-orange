package dto

import (
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type OrangeLuckyPacket struct {
	ID         int64     `json:"id"`
	Code       string    `json:"code"`
	TotalCents int64     `json:"total_cents"`
	Shares     int64     `json:"shares"`
	Remaining  int64     `json:"remaining"`
	ExpiresAt  time.Time `json:"expires_at"`
}

func OrangePacketFromService(p service.OrangeLuckyPacket) OrangeLuckyPacket {
	return OrangeLuckyPacket{ID: p.ID, Code: p.Code, TotalCents: p.TotalCents, Shares: p.Shares, Remaining: p.Remaining, ExpiresAt: p.ExpiresAt}
}

type OrangePacketResult struct {
	Type     string  `json:"type"`
	Value    float64 `json:"value"`
	Repeated bool    `json:"repeated"`
}
