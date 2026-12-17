package dto

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestOrangePacketPublicNotes(t *testing.T) {
	for kind, title := range map[string]string{service.OrangePacketSend: "发出拼手气红包", service.OrangePacketReceive: "领取拼手气红包", service.OrangePacketReturn: "拼手气红包退回"} {
		rc := service.RedeemCode{Type: kind, Status: service.StatusUsed, Notes: title + " #27"}
		require.Equal(t, &rc.Notes, RedeemCodeFromService(&rc).Notes)
		rc.Notes += " private"
		require.Nil(t, RedeemCodeFromService(&rc).Notes)
	}
}
