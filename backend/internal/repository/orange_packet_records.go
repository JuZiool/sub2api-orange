package repository

import (
	"context"
	"encoding/json"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// Owner 由用户路由从登录态设置。只有管理员明细读取领取人邮箱，只有本人明细读取用户码。
func (r *redeemCodeRepository) PacketRecords(ctx context.Context, f service.OrangePacketFilter) ([]service.OrangePacketRecord, error) {
	rows, err := r.client.QueryContext(ctx, `WITH records AS (
 SELECT p.*,CASE WHEN sender_id IS NULL THEN 'admin' ELSE 'user' END AS source,
 CASE WHEN $1::bigint=0 THEN COALESCE(u.email,'') ELSE '' END AS email,
 CASE WHEN refunded_at IS NOT NULL THEN 'returned' WHEN remaining=0 THEN 'empty'
 WHEN expires_at>statement_timestamp() THEN 'open' WHEN sender_id IS NULL THEN 'expired' ELSE 'pending' END AS state
 FROM orange_lucky_packets p LEFT JOIN users u ON u.id=p.sender_id AND $1=0
 WHERE ($1=0 OR sender_id=$1) AND ($2::bigint=0 OR p.id=$2)
 )
 SELECT id,source,email,total_cents,shares,total_cents-remaining_cents-refunded_cents,
 shares-remaining-refunded_shares,refunded_cents,created_at,expires_at,refunded_at,state,
 CASE WHEN $2>0 AND $1>0 AND state='open' THEN code ELSE '' END,
 CASE WHEN $1=0 AND $2>0 THEN (
 SELECT json_agg(json_build_object('email',COALESCE(recipient.email,''),'cents',c.cents,'claimed_at',c.claimed_at)
 ORDER BY c.claimed_at) FROM orange_lucky_claims c LEFT JOIN users recipient ON recipient.id=c.user_id
 WHERE c.packet_id=records.id) END
 FROM records WHERE ($3='' OR source=$3) AND ($4='' OR lower(email)=lower($4))
 AND ($5='' OR state=$5) ORDER BY id DESC LIMIT $6 OFFSET $7`,
		f.Owner, f.ID, f.Source, f.Email, f.State, f.Limit, f.Offset)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	records := make([]service.OrangePacketRecord, 0)
	for rows.Next() {
		var p service.OrangePacketRecord
		var claims []byte
		if err = rows.Scan(&p.ID, &p.Source, &p.Email, &p.Total, &p.Shares, &p.Claimed, &p.Used, &p.Returned, &p.Created, &p.Expires, &p.Refunded, &p.State, &p.Code, &claims); err != nil {
			return nil, err
		}
		if len(claims) > 0 {
			if err = json.Unmarshal(claims, &p.Claims); err != nil {
				return nil, err
			}
		}
		records = append(records, p)
	}
	return records, rows.Err()
}

func (r *redeemCodeRepository) PacketDetail(ctx context.Context, owner, id int64) (*service.OrangePacketRecord, error) {
	records, err := r.PacketRecords(ctx, service.OrangePacketFilter{Owner: owner, ID: id, Limit: 1})
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, service.ErrPacketMissing
	}
	return &records[0], nil
}
