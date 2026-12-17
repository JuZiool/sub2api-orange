package dto

import (
	"regexp"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type OrangePacketRequest struct {
	TotalCents int64 `json:"total_cents" binding:"required"`
	Shares     int64 `json:"shares" binding:"required"`
}

var orangePacketNotes = map[string]*regexp.Regexp{
	service.OrangePacketSend:    regexp.MustCompile("^发出拼手气红包 #[1-9][0-9]*$"),
	service.OrangePacketReceive: regexp.MustCompile("^领取拼手气红包 #[1-9][0-9]*$"),
	service.OrangePacketReturn:  regexp.MustCompile("^拼手气红包退回 #[1-9][0-9]*$"),
}

func orangePacketNote(rc *service.RedeemCode) bool {
	pattern := orangePacketNotes[rc.Type]
	return pattern != nil && rc.Status == service.StatusUsed && pattern.MatchString(rc.Notes)
}
