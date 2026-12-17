package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

var _ service.OrangeUserPacketRepository = (*redeemCodeRepository)(nil)

const orangePacketConfigKey = "user_lucky_packet_config"

func (r *redeemCodeRepository) PacketConfig(ctx context.Context) (service.OrangePacketConfig, error) {
	var raw string
	var cfg service.OrangePacketConfig
	err := orangePacketRow(ctx, r.client, "SELECT value FROM orange_settings WHERE key=$1", []any{orangePacketConfigKey}, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return service.OrangePacketConfig{MaxCents: 1000, DailyCents: 3000, MaxShares: 100}, nil
	}
	if err != nil {
		return cfg, err
	}
	if json.Unmarshal([]byte(raw), &cfg) != nil || !cfg.Valid() {
		return service.OrangePacketConfig{}, service.ErrPacketDisabled
	}
	return cfg, nil
}

func (r *redeemCodeRepository) SavePacketConfig(ctx context.Context, admin int64, cfg service.OrangePacketConfig) error {
	if !cfg.Valid() {
		return service.ErrPacketInvalid
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	return (&settingRepository{client: r.client}).OrangeUpsert(ctx, orangePacketConfigKey, string(raw), admin)
}

func (r *redeemCodeRepository) UserPacketLimits(ctx context.Context, uid int64) (service.OrangePacketLimits, error) {
	cfg, err := r.PacketConfig(ctx)
	if err != nil {
		return service.OrangePacketLimits{}, err
	}
	limits := service.OrangePacketLimits{OrangePacketConfig: cfg}
	var spent int64
	err = orangePacketRow(ctx, r.client, `SELECT COALESCE(SUM(total_cents),0),
 EXISTS(SELECT 1 FROM orange_lucky_packets WHERE sender_id=$1)
 FROM orange_lucky_packets WHERE sender_id=$1 AND created_at > statement_timestamp()-interval '24 hours'`, []any{uid}, &spent, &limits.HasHistory)
	limits.Available = max(0, cfg.DailyCents-spent)
	return limits, err
}

func (r *redeemCodeRepository) SendUserPacket(ctx context.Context, uid, cents, shares int64, hash, code string) (int64, error) {
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	client := tx.Client()
	var active bool
	err = orangePacketRow(ctx, client, `SELECT status='active' FROM users WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, []any{uid}, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, service.ErrUserNotFound
	}
	if err != nil {
		return 0, err
	}
	if !active {
		return 0, service.ErrPacketDisabled
	}

	// 等待发送者锁以后另起语句，重试命中原单时忽略后来变化的限额和开关。
	var id, original, parts int64
	err = orangePacketRow(ctx, client, `SELECT id,total_cents,shares FROM orange_lucky_packets
 WHERE sender_id=$1 AND request_key_hash=$2`, []any{uid, hash}, &id, &original, &parts)
	if err == nil {
		if original != cents || parts != shares {
			return 0, service.ErrPacketConflict
		}
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	repo := &redeemCodeRepository{client: client}
	limits, err := repo.UserPacketLimits(ctx, uid)
	if err != nil {
		return 0, err
	}
	if !limits.Enabled {
		return 0, service.ErrPacketDisabled
	}
	if cents > limits.MaxCents || shares > limits.MaxShares || cents > limits.Available {
		return 0, service.ErrPacketLimit
	}
	var pending bool
	err = orangePacketRow(ctx, client, `SELECT EXISTS(SELECT 1 FROM payment_orders WHERE user_id=$1 AND order_type='balance'
 AND status IN ('REFUND_REQUESTED','REFUNDING','REFUND_PENDING'))`, []any{uid}, &pending)
	if err != nil {
		return 0, err
	}
	if pending {
		return 0, service.ErrPacketRefund
	}
	err = orangePacketRow(ctx, client, `UPDATE users SET balance=balance-$2::numeric/100,updated_at=NOW()
 WHERE id=$1 AND balance>=$2::numeric/100 RETURNING id`, []any{uid, cents}, &id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, service.ErrPacketBalance
	}
	if err != nil {
		return 0, err
	}
	err = orangePacketRow(ctx, client, `INSERT INTO orange_lucky_packets
 (sender_id,request_key_hash,code,total_cents,shares,remaining_cents,remaining,created_at,expires_at)
 VALUES($1,$2,$3,$4,$5,$4,$5,statement_timestamp(),statement_timestamp()+interval '24 hours') RETURNING id`,
		[]any{uid, hash, code, cents, shares}, &id)
	if err != nil {
		return 0, err
	}
	if err = repo.packetReceipt(ctx, uid, id, -cents, service.OrangePacketSend); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// 入账使用独立的已使用流水码，绝不存放可领取的分享码。
func (r *redeemCodeRepository) packetReceipt(ctx context.Context, uid, id, cents int64, kind string) error {
	receipt, err := service.GenerateRedeemCode()
	if err != nil {
		return err
	}
	title := map[string]string{
		service.OrangePacketSend:           "发出拼手气红包",
		service.OrangePacketReceive:        "领取拼手气红包",
		service.OrangePacketReturn:         "拼手气红包退回",
		service.AdjustmentTypeAdminBalance: "拼手气红包",
	}[kind]
	now := time.Now()
	return r.Create(ctx, &service.RedeemCode{Code: receipt, Type: kind, Value: float64(cents) / 100,
		Status: service.StatusUsed, UsedBy: &uid, UsedAt: &now, Notes: fmt.Sprintf("%s #%d", title, id)})
}

func (r *redeemCodeRepository) ExpiredPacketIDs(ctx context.Context, after time.Time, last int64, limit int) ([]int64, time.Time, error) {
	rows, err := r.client.QueryContext(ctx, `SELECT id,expires_at FROM orange_lucky_packets
 WHERE sender_id IS NOT NULL AND remaining>0 AND refunded_at IS NULL AND expires_at<=statement_timestamp()
 AND (expires_at,id)>($1,$2) ORDER BY expires_at,id LIMIT $3`, after, last, limit)
	if err != nil {
		return nil, after, err
	}
	defer func() { _ = rows.Close() }()
	ids := make([]int64, 0, limit)
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id, &after); err != nil {
			return nil, after, err
		}
		ids = append(ids, id)
	}
	return ids, after, rows.Err()
}

func (r *redeemCodeRepository) ReturnPacket(ctx context.Context, id int64) (int64, error) {
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	client := tx.Client()
	var sender, cents int64
	err = orangePacketRow(ctx, client, `SELECT sender_id,remaining_cents FROM orange_lucky_packets
 WHERE id=$1 AND sender_id IS NOT NULL AND remaining>0 AND refunded_at IS NULL
 AND expires_at<=clock_timestamp() FOR UPDATE SKIP LOCKED`, []any{id}, &sender, &cents)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var updated int64
	err = orangePacketRow(ctx, client, `UPDATE orange_lucky_packets SET refunded_cents=remaining_cents,
 refunded_shares=remaining,remaining=0,remaining_cents=0,refunded_at=clock_timestamp()
 WHERE id=$1 AND expires_at<=clock_timestamp() AND refunded_at IS NULL RETURNING id`, []any{id}, &updated)
	if err != nil {
		return 0, err
	}
	err = orangePacketRow(ctx, client, `UPDATE users SET balance=balance+$1::numeric/100,updated_at=NOW()
 WHERE id=$2 AND deleted_at IS NULL RETURNING id`, []any{cents, sender}, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, service.ErrUserNotFound
	}
	if err != nil {
		return 0, err
	}
	repo := redeemCodeRepository{client: client}
	if err = repo.packetReceipt(ctx, sender, id, cents, service.OrangePacketReturn); err != nil {
		return 0, err
	}
	return sender, tx.Commit()
}

// 支付退款先锁定订单状态，再与发包共用用户行锁。已发过红包的账户必须能足额扣款。
func (r *userRepository) OrangeDeductRefund(ctx context.Context, uid int64, amount float64) (float64, error) {
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	client := tx.Client()
	var id int64
	if err = orangePacketRow(ctx, client, "SELECT id FROM users WHERE id=$1 AND deleted_at IS NULL FOR UPDATE", []any{uid}, &id); err != nil {
		return 0, err
	}
	var sent bool
	if err = orangePacketRow(ctx, client, "SELECT EXISTS(SELECT 1 FROM orange_lucky_packets WHERE sender_id=$1)", []any{uid}, &sent); err != nil {
		return 0, err
	}
	txCtx := dbent.NewTxContext(ctx, tx)
	if sent {
		_, err = r.AdjustBalance(txCtx, uid, -amount)
	} else {
		amount, err = r.DeductAvailableBalance(txCtx, uid, amount)
	}
	if err != nil {
		return 0, err
	}
	return amount, tx.Commit()
}
