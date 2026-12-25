//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

// Orange 特有：兜底组临时换模型时不能覆盖该组原有会话，也不能写回链首。
func TestOrangeChainFallbackPreservesStickyAcrossModels(t *testing.T) {
	head := orangePolicyTestGroup(1, PlatformOpenAI)
	tail := orangePolicyTestGroup(2, PlatformOpenAI)
	accounts := []Account{
		stickyTestAccount(11, 1, tail.ID, stickyModelCreds("big-model")),
		stickyTestAccount(12, 2, tail.ID, stickyModelCreds("big-model", "small-model")),
	}
	cache := &compositePoolTestCache{}
	svc := &OpenAIGatewayService{
		cfg:         newSchedulerTestOpenAIWSV2Config(),
		accountRepo: schedulerGroupAwareOpenAIAccountRepo{schedulerTestOpenAIAccountRepo{accounts: accounts}},
		cache:       cache,
	}
	const session = "orange-chain-model-switch"
	for _, step := range []struct {
		model string
		want  int64
	}{{"big-model", 11}, {"small-model", 12}, {"big-model", 11}} {
		key := orangePolicyTestAPIKey(head, tail)
		ctx := WithOrangeKeyGroupRouting(context.Background(), key)
		account, err := svc.SelectAccountForModelWithExclusions(ctx, key.GroupID, session, step.model, nil)
		require.NoError(t, err)
		require.NotNil(t, account)
		require.Equal(t, step.want, account.ID)
		require.Equal(t, tail.ID, *key.GroupID)
		bound, err := svc.getStickySessionAccountID(ctx, &tail.ID, session)
		require.NoError(t, err)
		require.Equal(t, int64(11), bound)
		_, err = svc.getStickySessionAccountID(ctx, &head.ID, session)
		require.ErrorIs(t, err, ErrStickySessionNotFound)
	}
	require.Len(t, cache.setKeys, 1)
}
