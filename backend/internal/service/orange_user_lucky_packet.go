package service

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	OrangePacketSend    = "orange_packet_send"
	OrangePacketReceive = "orange_packet_recv"
	OrangePacketReturn  = "orange_packet_return"
)

var (
	ErrPacketInvalid  = infraerrors.BadRequest("ORANGE_PACKET_INVALID", "invalid amount, shares or request key")
	ErrPacketDisabled = infraerrors.Forbidden("ORANGE_PACKET_DISABLED", "sending packets is disabled")
	ErrPacketLimit    = infraerrors.Conflict("ORANGE_PACKET_LIMIT", "packet limit exceeded")
	ErrPacketBalance  = infraerrors.Conflict("ORANGE_PACKET_BALANCE", "insufficient available balance")
	ErrPacketRefund   = infraerrors.Conflict("ORANGE_PACKET_REFUND", "balance refund in progress")
	ErrPacketConflict = infraerrors.Conflict("ORANGE_PACKET_CONFLICT", "request key already used for another packet")
	ErrPacketSelf     = infraerrors.Forbidden("ORANGE_PACKET_SELF", "cannot claim your own packet")
	ErrPacketMissing  = infraerrors.NotFound("ORANGE_PACKET_MISSING", "packet not found")
)

type OrangePacketConfig struct {
	Enabled    bool  `json:"enabled"`
	MaxCents   int64 `json:"max_cents"`
	DailyCents int64 `json:"daily_cents"`
	MaxShares  int64 `json:"max_shares"`
}

func (c OrangePacketConfig) Valid() bool {
	return c.MaxCents > 0 && c.MaxCents <= 100000000 && c.DailyCents >= c.MaxCents && c.DailyCents <= 100000000 && c.MaxShares > 0 && c.MaxShares <= 10000
}

type OrangePacketLimits struct {
	OrangePacketConfig
	Available  int64 `json:"available_cents"`
	HasHistory bool  `json:"has_history"`
}

type OrangePacketFilter struct {
	Owner, ID            int64
	Source, Email, State string
	Offset, Limit        int
}

type OrangePacketRecord struct {
	ID       int64                   `json:"id"`
	Source   string                  `json:"source"`
	Email    string                  `json:"email,omitempty"`
	Total    int64                   `json:"total_cents"`
	Shares   int64                   `json:"shares"`
	Claimed  int64                   `json:"claimed_cents"`
	Used     int64                   `json:"used"`
	Returned int64                   `json:"refunded_cents"`
	Created  time.Time               `json:"created_at"`
	Expires  time.Time               `json:"expires_at"`
	Refunded *time.Time              `json:"refunded_at,omitempty"`
	State    string                  `json:"state"`
	Code     string                  `json:"code,omitempty"`
	Claims   []OrangePacketRecipient `json:"claims,omitempty"`
}

type OrangePacketRecipient struct {
	Email string    `json:"email"`
	Cents int64     `json:"cents"`
	At    time.Time `json:"claimed_at"`
}

type OrangeUserPacketRepository interface {
	PacketConfig(context.Context) (OrangePacketConfig, error)
	SavePacketConfig(context.Context, int64, OrangePacketConfig) error
	UserPacketLimits(context.Context, int64) (OrangePacketLimits, error)
	SendUserPacket(context.Context, int64, int64, int64, string, string) (int64, error)
	PacketRecords(context.Context, OrangePacketFilter) ([]OrangePacketRecord, error)
	PacketDetail(context.Context, int64, int64) (*OrangePacketRecord, error)
	ExpiredPacketIDs(context.Context, time.Time, int64, int) ([]int64, time.Time, error)
	ReturnPacket(context.Context, int64) (int64, error)
}

func (s *RedeemService) OrangeUserPackets() OrangeUserPacketRepository {
	repo, _ := s.redeemRepo.(OrangeUserPacketRepository)
	return repo
}

func (s *RedeemService) SendUserPacket(ctx context.Context, uid, cents, shares int64, key string) (int64, error) {
	key = strings.TrimSpace(key)
	if uid <= 0 || len(key) < 8 || len(key) > 128 || shares < 1 || shares > 10000 || cents < shares || cents > 100000000 {
		return 0, ErrPacketInvalid
	}
	code, err := GenerateRedeemCode()
	if err != nil {
		return 0, err
	}
	id, err := s.OrangeUserPackets().SendUserPacket(ctx, uid, cents, shares, fmt.Sprintf("%x", sha256.Sum256([]byte(key))), "HB-"+strings.ToUpper(code))
	if err == nil {
		s.invalidatePacketBalance(ctx, uid)
	}
	return id, err
}

// 余额已提交后才失效缓存。重试仅清缓存，不重复执行资金操作。
func (s *RedeemService) invalidatePacketBalance(ctx context.Context, uid int64) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if s.authCacheInvalidator != nil {
		s.authCacheInvalidator.InvalidateAuthCacheByUserID(ctx, uid)
	}
	if s.billingCacheService == nil {
		return
	}
	for i := 0; i < 3; i++ {
		err := s.billingCacheService.InvalidateUserBalance(ctx, uid)
		if err == nil {
			return
		}
		if i == 2 || ctx.Err() != nil {
			slog.Error("orange packet balance cache", "user_id", uid, "error", err)
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// 服务启动时补退，关闭新发不影响已扣款红包。游标越过异常单，下轮重试。
func (s *RedeemService) StartOrangePacketReturns() func() {
	if s == nil || s.OrangeUserPackets() == nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			s.SettleOrangePackets(ctx)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return func() { cancel(); <-done }
}

func (s *RedeemService) SettleOrangePackets(ctx context.Context) {
	repo := s.OrangeUserPackets()
	var after time.Time
	var last int64
	for ctx.Err() == nil {
		ids, until, err := repo.ExpiredPacketIDs(ctx, after, last, 100)
		if err != nil {
			slog.Error("scan expired orange packets", "error", err)
			return
		}
		for _, id := range ids {
			if ctx.Err() != nil {
				return
			}
			task, cancel := context.WithTimeout(ctx, 5*time.Second)
			sender, err := repo.ReturnPacket(task, id)
			cancel()
			if err != nil {
				slog.Error("return orange packet", "packet_id", id, "error", err)
				continue
			}
			if sender > 0 {
				s.invalidatePacketBalance(ctx, sender)
			}
		}
		if len(ids) < 100 {
			return
		}
		after, last = until, ids[len(ids)-1]
	}
}
