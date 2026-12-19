//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestOrangeGatewayStickyRejectedSelectionSnapshot(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		initial, current, want int64
		cleared                bool
	}{
		{"restore", 11, 12, 11, false},
		{"cleared", 11, 12, 0, true},
		{"concurrent", 11, 13, 13, false},
		{"same account", 12, 12, 12, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cache := &compositePoolTestCache{}
			svc := &GatewayService{cache: cache}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			require.NoError(t, cache.SetSessionAccountID(ctx, 2, "session", tc.current, time.Minute))
			sel := &AccountSelectionResult{Account: &Account{ID: 12}, EffectiveGroup: &Group{ID: 2},
				stickyInitialKnown: true, stickyInitialAccountID: tc.initial, stickySessionBound: true, stickySessionCleared: tc.cleared}
			cancel()
			svc.orangeRollbackRejectedSticky(ctx, nil, "session", sel)
			id, found := cache.binding(2, "session")
			require.Equal(t, tc.want > 0, found)
			require.Equal(t, tc.want, id)
		})
	}
}

// Orange 特有：已完成选号、尚未交给 handler 的账号也可能被分组 RPM 拒绝。
func TestOrangeGatewayStickyRejectedByGroupRPM(t *testing.T) {
	const session = "rpm-before-handler"
	for _, tc := range []struct {
		name   string
		counts []int
	}{
		{"fallback", []int{3, 1}},
		{"exhausted", []int{3, 3}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, b := orangePolicyTestGroup(11, PlatformAnthropic), orangePolicyTestGroup(12, PlatformAnthropic)
			a.RPMLimit, b.RPMLimit = 2, 2
			key := orangePolicyTestAPIKey(a, b)
			key.User = &User{ID: 7, RPMLimit: 20}
			ctx, _ := orangePolicyTestRoutingCtx(key)
			billing := &BillingCacheService{userRPMCache: &userRPMCacheStub{userGroupCounts: tc.counts}}
			OrangeBindGroupRoute(ctx, "claude-opus-4-6", false, func(ctx context.Context, _ *APIKey) (context.Context, string, error) {
				return ctx, "claude-opus-4-6", nil
			})
			require.NoError(t, billing.orangeCheckRequestRPM(ctx, key.User, key, a, nil))
			cache := &compositePoolTestCache{}
			repo := &r5FallbackAccountRepo{}
			repo.accounts = []Account{
				genericPoolTestAccount(101, a.Platform, a.ID, 1, nil, nil),
				genericPoolTestAccount(102, b.Platform, b.ID, 1, nil, nil),
			}
			svc := &GatewayService{cfg: &config.Config{}, cache: cache, accountRepo: repo,
				groupRepo: &r5MultiGroupRepo{byID: map[int64]*Group{a.ID: a, b.ID: b}}}
			sel, err := svc.SelectAccountWithLoadAwareness(ctx, key.GroupID, session, "claude-opus-4-6", nil, "", key.User.ID)
			if tc.counts[1] > b.RPMLimit {
				require.Error(t, err)
				require.Nil(t, sel)
				require.ErrorIs(t, err, OrangeChainAdmissionError(ctx))
			} else {
				require.NoError(t, err)
				require.Equal(t, int64(102), sel.Account.ID)
				if sel.ReleaseFunc != nil {
					sel.ReleaseFunc()
				}
			}
			require.Equal(t, []string{session, session}, cache.setKeys, "both groups must have written a tentative binding")
			_, found := cache.binding(a.ID, session)
			require.False(t, found, "group A was rejected before forwarding")
			id, found := cache.binding(b.ID, session)
			require.Equal(t, tc.counts[1] <= b.RPMLimit, found)
			if found {
				require.Equal(t, int64(102), id)
			}
		})
	}
}
