package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOrangePacketDraw(t *testing.T) {
	for _, p := range [][2]int64{{1, 1}, {17, 17}, {18, 17}, {9876, 13}, {100000000, 10000}} {
		cents := p[0]
		for shares := p[1]; shares > 0; shares-- {
			n, err := drawOrangeCents(cents, shares)
			require.NoError(t, err)
			require.Greater(t, n, int64(0))
			require.LessOrEqual(t, n, 2*cents/shares)
			cents -= n
			require.GreaterOrEqual(t, cents, shares-1)
		}
		require.Zero(t, cents)
	}
}

func TestOrangePacketValidation(t *testing.T) {
	s := &RedeemService{}
	for _, p := range [][2]int64{{0, 1}, {200, 0}, {2, 3}, {10001, 10001}, {100000001, 1}} {
		_, err := s.CreateOrangePacket(context.Background(), p[0], p[1])
		require.Error(t, err)
		require.NotErrorIs(t, err, errOrangePacketUnsupported)
	}
	for _, code := range []string{"ordinary", "HB-123", "", "12345678901234567890123456789012"} {
		require.False(t, orangePacketPattern.MatchString(code))
		claim, err := s.TryOrangePacket(context.Background(), 1, code)
		require.NoError(t, err)
		require.Nil(t, claim)
	}
}
