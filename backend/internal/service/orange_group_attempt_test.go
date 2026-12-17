//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/stretchr/testify/require"
)

// 与真实鉴权相同，使用同一份主组对象拼接候选、设置 GroupID 和安装上下文。
func TestOrangeGroupChainRequestIsolation(t *testing.T) {
	a := orangePolicyTestGroup(1, PlatformOpenAI)
	b := orangePolicyTestGroup(2, PlatformOpenAI)
	c := orangePolicyTestGroup(3, PlatformOpenAI)
	snapshot := orangePolicyTestAPIKey(a, b, c)
	snapshot.GroupID = &a.ID
	req := *snapshot
	ctx := WithOrangeKeyGroupRouting(context.Background(), &req)
	ctx = context.WithValue(ctx, ctxkey.Group, req.Group)
	require.True(t, ActivateOrangeChainGroupForRequest(ctx, &req, b))
	require.True(t, ActivateOrangeChainGroupForRequest(ctx, &req, c))
	require.False(t, ActivateOrangeChainGroupForRequest(ctx, &req, a))
	require.Equal(t, int64(3), ctx.Value(ctxkey.Group).(*Group).ID)
	require.Equal(t, int64(1), *snapshot.GroupID)
	require.Equal(t, int64(1), snapshot.Group.ID)
	for i, entry := range req.Groups {
		require.Equal(t, int64(i+1), entry.Group.ID)
	}
	newReq := *snapshot
	nextCtx := WithOrangeKeyGroupRouting(context.Background(), &newReq)
	require.Equal(t, int64(1), OrangeChainCurrentGroupID(nextCtx, &newReq))
	next, ok := OrangeChainNextGroupAfterFailure(nextCtx, &newReq, nil)
	require.True(t, ok)
	require.Equal(t, b.ID, next.ID)
}

func TestOrangeGroupChainCompatibleCandidates(t *testing.T) {
	a := orangePolicyTestGroup(1, PlatformOpenAI)
	b := orangePolicyTestGroup(2, PlatformGemini)
	c := orangePolicyTestGroup(3, PlatformOpenAI)
	c.SubscriptionType = SubscriptionTypeSubscription
	d := orangePolicyTestGroup(4, PlatformOpenAI)
	a.ModelAllowlist = orangePolicyTestAllowlist("a")
	d.ModelAllowlist = orangePolicyTestAllowlist("d")
	key := orangePolicyTestAPIKey(a, b, c, d)
	ctx := WithOrangeKeyGroupRouting(context.Background(), key)
	require.Equal(t, []*Group{a, d}, OrangeChainGroups(key))
	require.False(t, OrangeChainAllowsModel(key, "other"))
	blocked, unchecked := OrangeChainModelAdmission(ctx, []string{"a", "d"})
	require.Empty(t, unchecked)
	require.NotEmpty(t, blocked)
	blocked, unchecked = OrangeChainModelAdmission(context.Background(), []string{"a", "d"})
	require.Empty(t, blocked)
	require.Equal(t, []string{"a", "d"}, unchecked)
	_, found := OrangeChainNextGroupAfterFailure(ctx, key, nil)
	require.False(t, found)
}

func TestOrangeGroupChainBoundCacheDoesNotSwitch(t *testing.T) {
	a := orangePolicyTestGroup(1, PlatformGemini)
	b := orangePolicyTestGroup(2, PlatformGemini)
	key := orangePolicyTestAPIKey(a, b)
	ctx := WithGeminiCachedContentBound(WithOrangeKeyGroupRouting(context.Background(), key))
	visited := []int64{}
	_, err := selectWithOrangeGroupChain(ctx, key.GroupID, "gemini", func(_ context.Context, id *int64, _ string) (*Account, error) {
		visited = append(visited, *id)
		return nil, ErrNoAvailableAccounts
	}, orangeAccountSelectionHit, nil)
	require.ErrorIs(t, err, ErrNoAvailableAccounts)
	require.Equal(t, []int64{1}, visited)
}

func TestOrangeGroupChainEmptySelectionAdvances(t *testing.T) {
	key := orangePolicyTestAPIKey(orangePolicyTestGroup(1, PlatformOpenAI), orangePolicyTestGroup(2, PlatformOpenAI))
	ctx := WithOrangeKeyGroupRouting(context.Background(), key)
	account, err := selectWithOrangeGroupChain(ctx, key.GroupID, "model", func(_ context.Context, id *int64, _ string) (*Account, error) {
		if *id == 1 {
			return nil, nil
		}
		return &Account{ID: *id}, nil
	}, orangeAccountSelectionHit, nil)
	require.NoError(t, err)
	require.NotNil(t, account)
	require.Equal(t, int64(2), account.ID)
}

func TestOrangeGroupChainReleaseAndRetryRPM(t *testing.T) {
	a := orangePolicyTestGroup(1, PlatformAnthropic)
	b := orangePolicyTestGroup(2, PlatformAnthropic)
	a.RPMLimit, b.RPMLimit = 2, 2
	key := orangePolicyTestAPIKey(a, b)
	key.User = &User{ID: 7, RPMLimit: 20}
	ctx := WithOrangeKeyGroupRouting(context.Background(), key)
	cache := &userRPMCacheStub{userGroupCounts: []int{3, 1}}
	billing := &BillingCacheService{userRPMCache: cache}
	OrangeBindGroupRoute(ctx, "m", false, func(ctx context.Context, _ *APIKey) (context.Context, string, error) { return ctx, "m", nil })
	require.NoError(t, billing.orangeCheckRequestRPM(ctx, key.User, key, key.Group, nil))
	var released, sessionReleased []int64
	selectInGroup := func(_ context.Context, id *int64, _ string) (*AccountSelectionResult, error) {
		return &AccountSelectionResult{Account: &Account{ID: *id}, ReleaseFunc: func() { released = append(released, *id) }}, nil
	}
	for range 2 {
		result, err := selectWithOrangeGroupChain(ctx, key.GroupID, "m", selectInGroup, orangeSelectionResultHit, func(v *AccountSelectionResult) {
			sessionReleased = append(sessionReleased, v.Account.ID)
		})
		require.NoError(t, err)
		require.Equal(t, b.ID, result.Account.ID)
	}
	require.Equal(t, []int64{a.ID}, released)
	require.Equal(t, []int64{a.ID}, sessionReleased)
	require.Equal(t, int32(1), cache.userCalls)
	require.Equal(t, int32(2), cache.userGroupCalls)
}

type orangeChainWriteRecorder struct {
	APIKeyRepository
	calls int
	mode  string
	tail  []int64
}

func (r *orangeChainWriteRecorder) OrangeWriteKeyWithChain(_ context.Context, _ *APIKey, _ *APIKeyUpdateFields, tail []int64, mode string) error {
	r.calls++
	r.mode, r.tail = mode, tail
	return nil
}

func TestOrangeGroupChainWriteValidation(t *testing.T) {
	a := orangePolicyTestGroup(1, PlatformOpenAI)
	b := orangePolicyTestGroup(2, PlatformGemini)
	c := orangePolicyTestGroup(3, PlatformOpenAI)
	d := orangePolicyTestGroup(4, PlatformOpenAI)
	d.IsExclusive = true
	key := orangePolicyTestAPIKey(a)
	key.ID, key.UserID = 898900, 7
	repo := &orangeChainWriteRecorder{}
	s := &APIKeyService{apiKeyRepo: repo, userRepo: &orangeChainOwnerReadUserRepoStub{user: orangeEntitlementTestUser()},
		groupRepo: &orangeChainOwnerReadGroupRepoStub{groups: map[int64]*Group{1: a, 2: b, 3: c, 4: d}}}
	ctx := context.Background()
	fields := &APIKeyUpdateFields{GroupID: true}
	for _, ids := range [][]int64{nil, {1, 1}, {1, 2}, {1, 4}, {3, 1}, {1, -1}} {
		require.Error(t, s.orangeWriteKey(ctx, key, fields, &OrangeKeyGroupWrite{GroupIDs: ids}))
	}
	chain := &OrangeKeyGroupWrite{GroupIDs: []int64{1, 3}, Mode: OrangeGroupChainModeAggregate}
	require.ErrorIs(t, s.orangeWriteKey(ctx, key, &APIKeyUpdateFields{}, chain), ErrOrangeGroupChainInvalid)
	require.Zero(t, repo.calls)
	require.NoError(t, s.orangeWriteKey(ctx, key, fields, chain))
	require.True(t, key.IsAggregated())
	require.Equal(t, []int64{3}, repo.tail)
	require.Equal(t, OrangeGroupChainModeAggregate, repo.mode)
	require.NoError(t, s.orangeWriteKey(ctx, key, fields, &OrangeKeyGroupWrite{GroupIDs: []int64{1}}))
	require.Empty(t, repo.tail)
	require.Empty(t, repo.mode)
	require.False(t, key.HasGroupChain())
	require.Equal(t, 2, repo.calls)
}
