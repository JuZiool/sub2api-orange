//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

// Orange 特有：首组无账号时只在兜底组建立绑定，新请求应复用该组的账号。
func TestOrangeOpenAIChainStickyBindingAfterFallback(t *testing.T) {
	head := orangePolicyTestGroup(1, PlatformOpenAI)
	fallback := orangePolicyTestGroup(2, PlatformOpenAI)
	accounts := newLegacySchedulerDecisionTestAccounts(fallback.ID, true)
	cache := &compositePoolTestCache{}
	svc := &OpenAIGatewayService{
		cfg:         newSchedulerTestOpenAIWSV2Config(),
		accountRepo: schedulerGroupAwareOpenAIAccountRepo{schedulerTestOpenAIAccountRepo{accounts: accounts}},
		cache:       cache,
	}
	const session = "orange-chain-sticky"
	selectAccount := func(excluded map[int64]struct{}) {
		t.Helper()
		key := orangePolicyTestAPIKey(head, fallback)
		ctx := WithOrangeKeyGroupRouting(context.Background(), key)
		account, err := svc.SelectAccountForModelWithExclusions(ctx, key.GroupID, session, "gpt-5.1", excluded)
		require.NoError(t, err)
		require.NotNil(t, account)
		require.Equal(t, fallback.ID, *key.GroupID)
		require.Equal(t, accounts[1].ID, account.ID)
		_, err = svc.getStickySessionAccountID(ctx, &head.ID, session)
		require.ErrorIs(t, err, ErrStickySessionNotFound)
		bound, err := svc.getStickySessionAccountID(ctx, &fallback.ID, session)
		require.NoError(t, err)
		require.Equal(t, account.ID, bound)
	}

	// 第二次允许高优先级账号参选，验证粘性命中优先且不会重复写入。
	selectAccount(map[int64]struct{}{accounts[0].ID: {}})
	selectAccount(nil)
	require.Len(t, cache.setKeys, 1)
}
