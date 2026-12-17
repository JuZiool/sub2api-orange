//go:build integration

package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestOrangePacketConcurrentClaims(t *testing.T) {
	ctx := context.Background()
	client := testEntClient(t)
	svc := service.NewRedeemService(NewRedeemCodeRepository(client), nil, nil, nil, nil, client, nil, nil)
	p, err := svc.CreateOrangePacket(ctx, 1234, 8)
	require.NoError(t, err)
	ids := make([]int64, 0, 12)
	t.Cleanup(func() {
		for _, query := range []string{
			"DELETE FROM orange_lucky_claims WHERE packet_id IN (SELECT id FROM orange_lucky_packets WHERE code=$1)",
			"DELETE FROM orange_lucky_packets WHERE code=$1",
		} {
			_, e := integrationDB.Exec(query, p.Code)
			require.NoError(t, e)
		}
		_, e := integrationDB.Exec("DELETE FROM redeem_codes WHERE used_by=ANY($1)", pq.Array(ids))
		require.NoError(t, e)
		_, e = integrationDB.Exec("DELETE FROM users WHERE id=ANY($1)", pq.Array(ids))
		require.NoError(t, e)
	})
	for i := 0; i < 12; i++ {
		u, e := client.User.Create().SetEmail(fmt.Sprintf("packet%d@example.com", i)).SetPasswordHash("test").SetBalance(0).Save(ctx)
		require.NoError(t, e)
		ids = append(ids, u.ID)
	}
	list, err := svc.RecentOrangePackets(ctx)
	require.NoError(t, err)
	require.Contains(t, list, *p)
	replayed, err := svc.OrangePacketByID(ctx, p.ID)
	require.NoError(t, err)
	require.Equal(t, p, replayed)
	miss, err := svc.TryOrangePacket(ctx, ids[0], "HB-"+strings.Repeat("0", 32))
	require.NoError(t, err)
	require.Nil(t, miss)
	_, err = svc.TryOrangePacket(ctx, -1, p.Code)
	require.ErrorIs(t, err, service.ErrUserNotFound)
	_, err = integrationDB.Exec("UPDATE orange_lucky_packets SET expires_at=NOW() WHERE code=$1", p.Code)
	require.NoError(t, err)
	_, err = svc.TryOrangePacket(ctx, ids[0], p.Code)
	require.ErrorIs(t, err, service.ErrOrangePacketExpired)
	_, err = integrationDB.Exec("UPDATE orange_lucky_packets SET expires_at=NOW()+interval '1 hour' WHERE code=$1", p.Code)
	require.NoError(t, err)

	type result struct {
		id    int64
		claim *service.OrangeLuckyClaim
		err   error
	}
	results := make(chan result, 3*len(ids))
	start := make(chan struct{})
	for _, id := range ids {
		for range 3 {
			go func() {
				<-start
				c, e := svc.TryOrangePacket(ctx, id, strings.ToLower(p.Code))
				results <- result{id, c, e}
			}()
		}
	}
	close(start)
	got := make([]result, cap(results))
	for i := range got {
		got[i] = <-results
	}
	wins := map[int64]int64{}
	var total, fresh, duplicates, empty int64
	for _, r := range got {
		if errors.Is(r.err, service.ErrOrangePacketEmpty) {
			empty++
			continue
		}
		require.NoError(t, r.err)
		require.NotNil(t, r.claim)
		if v, ok := wins[r.id]; ok {
			require.Equal(t, v, r.claim.Cents)
		}
		wins[r.id] = r.claim.Cents
		if r.claim.Repeated {
			duplicates++
		} else {
			fresh++
			total += r.claim.Cents
		}
	}
	require.Len(t, wins, 8)
	require.Equal(t, []int64{1234, 8, 16, 12}, []int64{total, fresh, duplicates, empty})
	var balance, receipts, claimed, remaining int64
	require.NoError(t, integrationDB.QueryRow("SELECT (SUM(balance)*100)::bigint FROM users WHERE id=ANY($1)", pq.Array(ids)).Scan(&balance))
	require.NoError(t, integrationDB.QueryRow("SELECT COUNT(*) FROM redeem_codes WHERE used_by=ANY($1) AND type='admin_balance' AND status='used'", pq.Array(ids)).Scan(&receipts))
	require.NoError(t, integrationDB.QueryRow("SELECT SUM(c.cents),MAX(p.remaining_cents) FROM orange_lucky_packets p JOIN orange_lucky_claims c ON c.packet_id=p.id WHERE p.code=$1", p.Code).Scan(&claimed, &remaining))
	require.Equal(t, []int64{1234, 8, 1234, 0}, []int64{balance, receipts, claimed, remaining})
}
