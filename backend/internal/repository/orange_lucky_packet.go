package repository

import (
	"context"
	"database/sql"
	"errors"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

var _ service.OrangePacketRepository = (*redeemCodeRepository)(nil)

func orangePacketRow(ctx context.Context, client *dbent.Client, query string, args []any, dest ...any) error {
	rows, err := client.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return err
		}
		return sql.ErrNoRows
	}
	return rows.Scan(dest...)
}

func (r *redeemCodeRepository) CreateOrangePacket(ctx context.Context, p *service.OrangeLuckyPacket) error {
	return orangePacketRow(ctx, r.client, `
 INSERT INTO orange_lucky_packets(code,total_cents,shares,remaining_cents,remaining)
 VALUES($1,$2,$3,$2,$3) RETURNING id,expires_at`, []any{p.Code, p.TotalCents, p.Shares}, &p.ID, &p.ExpiresAt)
}

func (r *redeemCodeRepository) OrangePacketByID(ctx context.Context, id int64) (*service.OrangeLuckyPacket, error) {
	p := service.OrangeLuckyPacket{ID: id}
	err := orangePacketRow(ctx, r.client, `SELECT code,total_cents,shares,remaining,expires_at
 FROM orange_lucky_packets WHERE id=$1 AND sender_id IS NULL`, []any{id}, &p.Code, &p.TotalCents, &p.Shares, &p.Remaining, &p.ExpiresAt)
	return &p, err
}

func (r *redeemCodeRepository) RecentOrangePackets(ctx context.Context) ([]service.OrangeLuckyPacket, error) {
	rows, err := r.client.QueryContext(ctx, `SELECT id,code,total_cents,shares,remaining,expires_at
 FROM orange_lucky_packets WHERE sender_id IS NULL ORDER BY id DESC LIMIT 20`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	packets := make([]service.OrangeLuckyPacket, 0, 20)
	for rows.Next() {
		var p service.OrangeLuckyPacket
		if err := rows.Scan(&p.ID, &p.Code, &p.TotalCents, &p.Shares, &p.Remaining, &p.ExpiresAt); err != nil {
			return nil, err
		}
		packets = append(packets, p)
	}
	return packets, rows.Err()
}

func (r *redeemCodeRepository) ClaimOrangePacket(ctx context.Context, code string, userID int64, draw func(int64, int64) (int64, error)) (*service.OrangeLuckyClaim, error) {
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	client := tx.Client()
	var id, cents, shares int64
	var sender sql.NullInt64
	var returned bool
	err = orangePacketRow(ctx, client, `SELECT id,remaining_cents,remaining,sender_id,refunded_at IS NOT NULL FROM orange_lucky_packets
 WHERE code=$1 FOR UPDATE`, []any{code}, &id, &cents, &shares, &sender, &returned)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	// 等到行锁后另起语句读取最新领取记录与数据库时间。抢完或过期仍允许查询原结果。
	var previous int64
	var expired bool
	err = orangePacketRow(ctx, client, `SELECT COALESCE(c.cents,0),p.expires_at <= clock_timestamp()
 FROM orange_lucky_packets p LEFT JOIN orange_lucky_claims c ON c.packet_id=p.id AND c.user_id=$2
 WHERE p.id=$1`, []any{id, userID}, &previous, &expired)
	if err != nil {
		return nil, err
	}
	if previous > 0 {
		return &service.OrangeLuckyClaim{Cents: previous, Repeated: true}, nil
	}
	if sender.Valid && sender.Int64 == userID {
		return nil, service.ErrPacketSelf
	}
	if returned {
		return nil, service.ErrOrangePacketExpired
	}
	if shares == 0 {
		return nil, service.ErrOrangePacketEmpty
	}
	if expired {
		return nil, service.ErrOrangePacketExpired
	}

	amount, err := draw(cents, shares)
	if err != nil {
		return nil, err
	}
	if _, err = client.ExecContext(ctx, `INSERT INTO orange_lucky_claims(packet_id,user_id,cents) VALUES($1,$2,$3)`, id, userID, amount); err != nil {
		return nil, err
	}
	if _, err = client.ExecContext(ctx, `UPDATE orange_lucky_packets SET remaining_cents=remaining_cents-$2,remaining=remaining-1 WHERE id=$1`, id, amount); err != nil {
		return nil, err
	}
	// 赠送余额不增加累计充值，不触发返佣。十进制加法也允许用户用红包抵扣负余额。
	res, err := client.ExecContext(ctx, `UPDATE users SET balance=balance+$1::numeric/100,updated_at=NOW()
 WHERE id=$2 AND deleted_at IS NULL`, amount, userID)
	if err != nil {
		return nil, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if n != 1 {
		return nil, service.ErrUserNotFound
	}

	kind := service.AdjustmentTypeAdminBalance
	if sender.Valid {
		kind = service.OrangePacketReceive
	}
	ledger := redeemCodeRepository{client: client}
	if err = ledger.packetReceipt(ctx, userID, id, amount, kind); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return &service.OrangeLuckyClaim{Cents: amount}, nil
}
