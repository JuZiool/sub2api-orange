//go:build integration

package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestOrangeUserPacketLifecycle(t *testing.T) {
	ctx := context.Background()
	client := testEntClient(t)
	repo := &redeemCodeRepository{client: client}
	svc := service.NewRedeemService(repo, nil, nil, nil, nil, client, nil, nil)
	sender, err := client.User.Create().SetEmail("packetsender@example.com").SetPasswordHash("test").SetBalance(10.003).Save(ctx)
	require.NoError(t, err)
	other, err := client.User.Create().SetEmail("packetrecipient@example.com").SetPasswordHash("test").SetBalance(0).Save(ctx)
	require.NoError(t, err)
	uid := sender.ID
	t.Cleanup(func() {
		for _, q := range []string{
			"DELETE FROM orange_lucky_claims WHERE packet_id IN(SELECT id FROM orange_lucky_packets WHERE sender_id=$1)",
			"DELETE FROM orange_lucky_packets WHERE sender_id=$1",
			"DELETE FROM orange_settings WHERE updated_by=$1 AND key='user_lucky_packet_config'",
		} {
			_, e := integrationDB.Exec(q, uid)
			require.NoError(t, e)
		}
		for _, q := range []string{"DELETE FROM redeem_codes WHERE used_by IN ($1,$2)", "DELETE FROM users WHERE id IN ($1,$2)"} {
			_, e := integrationDB.Exec(q, uid, other.ID)
			require.NoError(t, e)
		}
	})
	send := func() (int64, error) { return svc.SendUserPacket(ctx, uid, 900, 3, "packet-test-key") }
	_, err = send()
	require.ErrorIs(t, err, service.ErrPacketDisabled)
	cfg := service.OrangePacketConfig{Enabled: true, MaxCents: 1000, DailyCents: 1000, MaxShares: 10}
	require.NoError(t, repo.SavePacketConfig(ctx, uid, cfg))
	var wg sync.WaitGroup
	results := make([]int64, 8)
	errs := make([]error, 8)
	for i := range results {
		wg.Add(1)
		go func() { defer wg.Done(); results[i], errs[i] = send() }()
	}
	wg.Wait()
	id := results[0]
	for i := range results {
		require.NoError(t, errs[i])
		require.Equal(t, id, results[i])
	}
	_, err = svc.SendUserPacket(ctx, uid, 899, 3, "packet-test-key")
	require.ErrorIs(t, err, service.ErrPacketConflict)
	_, err = svc.SendUserPacket(ctx, uid, 101, 3, "packet-test-key2")
	require.ErrorIs(t, err, service.ErrPacketLimit)
	cfg.DailyCents = 3000
	require.NoError(t, repo.SavePacketConfig(ctx, uid, cfg))
	_, err = svc.SendUserPacket(ctx, uid, 101, 3, "packet-test-key2")
	require.ErrorIs(t, err, service.ErrPacketBalance)
	_, err = (&userRepository{client: client}).OrangeDeductRefund(ctx, uid, 2)
	require.ErrorIs(t, err, service.ErrBalanceNegative)
	cfg.Enabled = false
	require.NoError(t, repo.SavePacketConfig(ctx, uid, cfg))
	replay, err := send()
	require.NoError(t, err)
	require.Equal(t, id, replay)
	p, err := repo.PacketDetail(ctx, uid, id)
	require.NoError(t, err)
	require.NotEmpty(t, p.Code)
	require.Empty(t, p.Email)
	_, err = repo.PacketDetail(ctx, other.ID, id)
	require.ErrorIs(t, err, service.ErrPacketMissing)
	_, err = repo.OrangePacketByID(ctx, id)
	require.ErrorIs(t, err, sql.ErrNoRows)
	_, err = svc.TryOrangePacket(ctx, uid, p.Code)
	require.ErrorIs(t, err, service.ErrPacketSelf)
	claim, err := svc.TryOrangePacket(ctx, other.ID, p.Code)
	require.NoError(t, err)
	audit, err := repo.PacketDetail(ctx, 0, id)
	require.NoError(t, err)
	require.Empty(t, audit.Code)
	require.Equal(t, sender.Email, audit.Email)
	require.Len(t, audit.Claims, 1)
	require.Equal(t, other.Email, audit.Claims[0].Email)
	_, err = integrationDB.Exec("UPDATE orange_lucky_packets SET expires_at=NOW() WHERE id=$1", id)
	require.NoError(t, err)
	for range 6 {
		wg.Add(1)
		go func() { defer wg.Done(); svc.SettleOrangePackets(ctx) }()
	}
	wg.Wait()
	p, err = repo.PacketDetail(ctx, uid, id)
	require.NoError(t, err)
	require.Equal(t, "returned", p.State)
	require.Equal(t, int64(1), p.Used)
	require.Equal(t, int64(900), claim.Cents+p.Returned)
	require.Empty(t, p.Claims)
	require.Empty(t, p.Code)
	repeat, err := svc.TryOrangePacket(ctx, other.ID, auditCode(t, id))
	require.NoError(t, err)
	require.True(t, repeat.Repeated)
	require.Equal(t, claim.Cents, repeat.Cents)
	list, err := repo.PacketRecords(ctx, service.OrangePacketFilter{State: "returned", Source: "user", Email: sender.Email, Limit: 10})
	require.NoError(t, err)
	require.Len(t, list, 1)
	var ok bool
	require.NoError(t, integrationDB.QueryRow("SELECT sum(balance)=10.003 FROM users WHERE id IN ($1,$2)", uid, other.ID).Scan(&ok))
	require.True(t, ok)
	var n int
	require.NoError(t, integrationDB.QueryRow("SELECT count(*) FROM redeem_codes WHERE used_by IN ($1,$2) AND notes LIKE $3", uid, other.ID, fmt.Sprintf("%% #%d", id)).Scan(&n))
	require.Equal(t, 3, n)
	for _, user := range []int64{uid, other.ID} {
		total, err := repo.SumPositiveBalanceByUser(ctx, user)
		require.NoError(t, err)
		require.Zero(t, total)
	}
	cfg.Enabled = true
	require.NoError(t, repo.SavePacketConfig(ctx, uid, cfg))
	// 多笔不同键同时争抢仅够创建一包的余额。
	amount := 1000 - claim.Cents
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = svc.SendUserPacket(ctx, uid, amount, 1, fmt.Sprintf("race-key-%d", i))
		}()
	}
	wg.Wait()
	won := 0
	for _, e := range errs {
		if e == nil {
			won++
		} else {
			require.True(t, errors.Is(e, service.ErrPacketBalance) || errors.Is(e, service.ErrPacketLimit))
		}
	}
	require.Equal(t, 1, won)
	// 账号被软删除时必须整笔回滚，恢复后即使账号被停用也退回原账户。
	for _, packetID := range results {
		if packetID == 0 {
			continue
		}
		_, err = integrationDB.Exec("UPDATE orange_lucky_packets SET expires_at=NOW() WHERE id=$1", packetID)
		require.NoError(t, err)
		_, err = integrationDB.Exec("UPDATE users SET deleted_at=NOW() WHERE id=$1", uid)
		require.NoError(t, err)
		_, err = repo.ReturnPacket(ctx, packetID)
		require.ErrorIs(t, err, service.ErrUserNotFound)
		pending, e := repo.PacketDetail(ctx, uid, packetID)
		require.NoError(t, e)
		require.Equal(t, "pending", pending.State)
		require.Zero(t, pending.Returned)
		_, err = integrationDB.Exec("UPDATE users SET deleted_at=NULL,status='disabled' WHERE id=$1", uid)
		require.NoError(t, err)
		svc.SettleOrangePackets(ctx)
		returned, e := repo.PacketDetail(ctx, uid, packetID)
		require.NoError(t, e)
		require.Equal(t, amount, returned.Returned)
		require.Zero(t, returned.Used)
	}
	_, err = integrationDB.Exec("UPDATE users SET status='active' WHERE id=$1", uid)
	require.NoError(t, err)
	full, err := svc.SendUserPacket(ctx, uid, 1, 1, "one-cent-key")
	require.NoError(t, err)
	last, err := svc.TryOrangePacket(ctx, other.ID, auditCode(t, full))
	require.NoError(t, err)
	require.Equal(t, int64(1), last.Cents)
	_, err = integrationDB.Exec("UPDATE orange_lucky_packets SET expires_at=NOW() WHERE id=$1", full)
	require.NoError(t, err)
	svc.SettleOrangePackets(ctx)
	end, err := repo.PacketDetail(ctx, uid, full)
	require.NoError(t, err)
	require.Equal(t, "empty", end.State)
	require.Zero(t, end.Returned)
	require.NoError(t, integrationDB.QueryRow("SELECT sum(balance)=10.003 FROM users WHERE id IN ($1,$2)", uid, other.ID).Scan(&ok))
	require.True(t, ok)
}

func auditCode(t *testing.T, id int64) string {
	var code string
	require.NoError(t, integrationDB.QueryRow("SELECT code FROM orange_lucky_packets WHERE id=$1", id).Scan(&code))
	return code
}
