package service

import (
	"context"
	"crypto/rand"
	"errors"
	"math/big"
	"regexp"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

var (
	orangePacketPattern        = regexp.MustCompile(`^HB-[A-F0-9]{32}$`)
	ErrOrangePacketEmpty       = infraerrors.Conflict("ORANGE_PACKET_EMPTY", "all shares have been claimed")
	ErrOrangePacketExpired     = infraerrors.Conflict("ORANGE_PACKET_EXPIRED", "lucky packet has expired")
	errOrangePacketUnsupported = errors.New("lucky packet repository unavailable")
)

type OrangeLuckyPacket struct {
	ID                            int64
	Code                          string
	TotalCents, Shares, Remaining int64
	ExpiresAt                     time.Time
}

type OrangeLuckyClaim struct {
	Cents    int64
	Repeated bool
}

// Orange 特有：仅实际兑换仓储提供扩展，普通兑换无需增加新的依赖。
type OrangePacketRepository interface {
	CreateOrangePacket(ctx context.Context, packet *OrangeLuckyPacket) error
	OrangePacketByID(ctx context.Context, id int64) (*OrangeLuckyPacket, error)
	RecentOrangePackets(ctx context.Context) ([]OrangeLuckyPacket, error)
	ClaimOrangePacket(ctx context.Context, code string, userID int64, draw func(int64, int64) (int64, error)) (*OrangeLuckyClaim, error)
}

func (s *RedeemService) CreateOrangePacket(ctx context.Context, cents, shares int64) (*OrangeLuckyPacket, error) {
	if shares < 1 || shares > 10000 || cents < shares || cents > 100000000 {
		return nil, infraerrors.BadRequest("ORANGE_PACKET_INVALID", "invalid packet amount or shares")
	}
	repo, ok := s.redeemRepo.(OrangePacketRepository)
	if !ok {
		return nil, errOrangePacketUnsupported
	}
	code, err := GenerateRedeemCode()
	if err != nil {
		return nil, err
	}
	packet := &OrangeLuckyPacket{Code: "HB-" + strings.ToUpper(code), TotalCents: cents, Shares: shares, Remaining: shares}
	if err := repo.CreateOrangePacket(ctx, packet); err != nil {
		return nil, err
	}
	return packet, nil
}

func (s *RedeemService) OrangePacketByID(ctx context.Context, id int64) (*OrangeLuckyPacket, error) {
	repo, ok := s.redeemRepo.(OrangePacketRepository)
	if !ok {
		return nil, errOrangePacketUnsupported
	}
	return repo.OrangePacketByID(ctx, id)
}

func (s *RedeemService) RecentOrangePackets(ctx context.Context) ([]OrangeLuckyPacket, error) {
	repo, ok := s.redeemRepo.(OrangePacketRepository)
	if !ok {
		return nil, errOrangePacketUnsupported
	}
	return repo.RecentOrangePackets(ctx)
}

// TryOrangePacket 未匹配返回 nil, nil，交回原兑换流程（包括普通码的错误计数）。
func (s *RedeemService) TryOrangePacket(ctx context.Context, userID int64, code string) (*OrangeLuckyClaim, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if !orangePacketPattern.MatchString(code) {
		return nil, nil
	}
	repo, ok := s.redeemRepo.(OrangePacketRepository)
	if !ok {
		return nil, nil
	}
	if err := s.checkRedeemRateLimit(ctx, userID); err != nil {
		return nil, err
	}
	claim, err := repo.ClaimOrangePacket(ctx, code, userID, drawOrangeCents)
	if err == nil && claim != nil && !claim.Repeated {
		s.invalidateRedeemCaches(context.WithoutCancel(ctx), userID, &RedeemCode{Type: RedeemTypeBalance})
	}
	return claim, err
}

// 每人至少一分，最后一人取余款。取整后仍要给后续每人保留一分。
func drawOrangeCents(cents, shares int64) (int64, error) {
	if shares == 1 {
		return cents, nil
	}
	limit := min(2*cents/shares, cents-shares+1)
	n, err := rand.Int(rand.Reader, big.NewInt(limit))
	if err != nil {
		return 0, err
	}
	return n.Int64() + 1, nil
}
