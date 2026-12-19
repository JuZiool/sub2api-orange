//go:build unit

package handler

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

// Orange 特有：按组隔离测试缓存，避免第二组成功写入掩盖第一组的残留。
type orangeStickyGroups struct {
	service.GatewayCache
	groups map[int64]*stickyRollbackTestCache
}

func (g orangeStickyGroups) GetSessionAccountID(ctx context.Context, id int64, key string) (int64, error) {
	return g.groups[id].GetSessionAccountID(ctx, id, key)
}
func (g orangeStickyGroups) SetSessionAccountID(ctx context.Context, id int64, key string, account int64, ttl time.Duration) error {
	return g.groups[id].SetSessionAccountID(ctx, id, key, account, ttl)
}
func (g orangeStickyGroups) RefreshSessionTTL(ctx context.Context, id int64, key string, ttl time.Duration) error {
	return g.groups[id].RefreshSessionTTL(ctx, id, key, ttl)
}
func (g orangeStickyGroups) DeleteSessionAccountID(ctx context.Context, id int64, key string) error {
	return g.groups[id].DeleteSessionAccountID(ctx, id, key)
}
func (g orangeStickyGroups) CompareAndRollbackSessionAccountID(ctx context.Context, id int64, key string, expected, restore int64, ttl time.Duration) (bool, error) {
	return g.groups[id].CompareAndRollbackSessionAccountID(ctx, id, key, expected, restore, ttl)
}
func (g orangeStickyGroups) CompareAndBindSessionAccountID(ctx context.Context, id int64, key string, account int64, replace []int64, ttl time.Duration) (bool, error) {
	return g.groups[id].CompareAndBindSessionAccountID(ctx, id, key, account, replace, ttl)
}

type orangeStickySnapshot struct{ fakeSchedulerCache }

func TestOrangeGatewayStickyResetOnlyAfterSwitch(t *testing.T) {
	key := orangeHandlerTestAPIKey(orangeHandlerTestGroup(31), orangeHandlerTestGroup(32))
	c, _ := orangeHandlerTestContext(t, key)
	h := &GatewayHandler{maxAccountSwitches: 1}
	fs := NewFailoverState(1, false)
	guard := newStickySessionRollbackGuard(nil, "test")
	guard.RecordSelection(key.GroupID, &service.AccountSelectionResult{Account: &service.Account{ID: 81}})
	attempts := []int64{81}
	state := newOrangeGatewayFailover(guard, &attempts)
	for _, status := range []int{400, 502} {
		err := &service.UpstreamFailoverError{StatusCode: status}
		switched := state.switchGatewayFailoverState(h, c, err, &key, &fs, false, false, false)
		require.Equal(t, status == 502, switched)
		require.Equal(t, !switched, len(attempts) > 0)
		require.Equal(t, !switched, len(guard.byGroup) > 0)
	}
}

func (s *orangeStickySnapshot) GetSnapshot(_ context.Context, bucket service.SchedulerBucket) ([]*service.Account, bool, error) {
	for _, a := range s.accounts {
		if a.AccountGroups[0].GroupID == bucket.GroupID {
			return []*service.Account{a}, true, nil
		}
	}
	return nil, false, nil
}

func TestOrangeGatewayStickyAfterGroupSwitch(t *testing.T) {
	for _, mode := range []string{"success", "both fail", "concurrent rebind"} {
		t.Run(mode, func(t *testing.T) {
			a, b := orangeHandlerTestGroup(71), orangeHandlerTestGroup(72)
			key := orangeHandlerTestAPIKey(a, b)
			key.UserID, key.User = 7, &service.User{ID: 7, Balance: 100}
			c, _ := orangeHandlerTestContext(t, key)
			c.Request.Body = io.NopCloser(strings.NewReader(`{"model":"claude-opus-4-6","max_tokens":16,"messages":[{"role":"user","content":"orange sticky"}]}`))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Set(string(middleware.ContextKeyAPIKey), key)
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: key.UserID})

			cache := map[int64]*stickyRollbackTestCache{a.ID: {}, b.ID: {}}
			snap := &orangeStickySnapshot{}
			for _, group := range []*service.Group{a, b} {
				group.RateMultiplier, group.SubscriptionType = 1, service.SubscriptionTypeStandard
				id := group.ID + 100
				snap.accounts = append(snap.accounts, &service.Account{
					ID: id, Platform: group.Platform, Type: service.AccountTypeAPIKey,
					Status: service.StatusActive, Schedulable: true, Concurrency: 5,
					Credentials: map[string]any{"api_key": "test-key"}, Extra: map[string]any{"anthropic_passthrough": true},
					AccountGroups: []service.AccountGroup{{GroupID: group.ID, AccountID: id}},
				})
			}
			reply := func(code int, data string) *http.Response {
				return &http.Response{StatusCode: code, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(data))}
			}
			var atSwitch int64
			upstream := &stickyWritebackUpstream{responses: map[int64]func() *http.Response{
				171: func() *http.Response {
					require.Equal(t, int64(171), cache[71].accountID)
					if mode == "concurrent rebind" {
						cache[71].accountID = 999
					}
					return reply(502, `{"type":"error","error":{"type":"upstream_error","message":"temporary 502"}}`)
				},
				172: func() *http.Response {
					atSwitch = cache[71].accountID
					if mode == "both fail" {
						return reply(400, `{"type":"error","error":{"type":"invalid_request_error","message":"invalid"}}`)
					}
					if mode == "concurrent rebind" {
						cache[72].accountID = 171
					}
					return reply(200, `{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-4-6","content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`)
				},
			}}
			cfg := &config.Config{RunMode: config.RunModeSimple}
			cfg.Gateway.Scheduling.LoadBatchEnabled = true
			conc := service.NewConcurrencyService(&fakeConcurrencyCache{})
			snapshot := service.NewSchedulerSnapshotService(snap, nil, nil, nil, nil)
			gw := service.NewGatewayService(nil, &fakeGroupRepo{group: a}, nil, nil, nil, nil, nil, orangeStickyGroups{groups: cache}, cfg,
				snapshot, conc, service.NewBillingService(cfg, nil), nil, nil, nil, upstream,
				&service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
			billing := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil)
			t.Cleanup(billing.Stop)
			h := &GatewayHandler{gatewayService: gw, billingCacheService: billing, cfg: cfg,
				concurrencyHelper: NewConcurrencyHelper(conc, SSEPingFormatClaude, 0)}
			h.Messages(c)
			require.Equal(t, []int64{171, 172}, upstream.seen)
			require.Equal(t, int64(72), *key.GroupID)
			wantA, wantB, status := int64(0), int64(172), http.StatusOK
			switch mode {
			case "both fail":
				wantB, status = 0, 400
			case "concurrent rebind":
				wantA, wantB = 999, 171
			}
			require.Equal(t, status, c.Writer.Status())
			require.Equal(t, wantA, atSwitch, "the old group must be settled before the next forward")
			require.Equal(t, wantA, cache[71].accountID)
			require.Equal(t, wantB, cache[72].accountID)
			require.Equal(t, 1, cache[71].rollbackCalls)
		})
	}
}
