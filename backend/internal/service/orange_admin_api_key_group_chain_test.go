package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

// Orange 特有：模拟事务只用于服务契约测试，真实 SQL 回滚另有仓储测试。
type orangeAdminTestRepo struct {
	*orangeChainOwnerReadAPIKeyRepoStub
	failSave  error
	loadErr   error
	writes    int
	rollbacks int
}

func (r *orangeAdminTestRepo) OrangeAdminWithKeyLock(ctx context.Context, _ int64, fn func(context.Context, APIKeyRepository, *APIKey) error) error {
	key := *r.key
	members := append([]OrangeGroupChainMember(nil), r.chainMembers...)
	mode := r.chainMode
	if err := fn(ctx, r, r.key); err != nil {
		r.key, r.chainMembers, r.chainMode = &key, members, mode
		r.rollbacks++
		return err
	}
	return nil
}
func (r *orangeAdminTestRepo) OrangeAdminSaveKeyChain(_ context.Context, _ int64, primary *int64, tail []int64, mode string) error {
	r.writes++
	r.key.GroupID = primary
	r.chainMode = mode
	r.chainMembers = nil
	for index, id := range tail {
		r.chainMembers = append(r.chainMembers, OrangeGroupChainMember{GroupID: id, Priority: index + 1})
	}
	return r.failSave
}
func (r *orangeAdminTestRepo) OrangeLoadGroupChains(ctx context.Context, ids []int64) (map[int64][]OrangeGroupChainMember, error) {
	if r.loadErr != nil {
		return nil, r.loadErr
	}
	return r.orangeChainOwnerReadAPIKeyRepoStub.OrangeLoadGroupChains(ctx, ids)
}

type orangeAdminTestUsers struct {
	*orangeChainOwnerReadUserRepoStub
	grants []int64
}

func (r *orangeAdminTestUsers) AddGroupToAllowedGroups(_ context.Context, _ int64, groupID int64) error {
	r.grants = append(r.grants, groupID)
	return nil
}

type orangeAdminTestSubscriptions struct {
	UserSubscriptionRepository
	err error
}

func (s *orangeAdminTestSubscriptions) GetActiveByUserIDAndGroupID(context.Context, int64, int64) (*UserSubscription, error) {
	return nil, s.err
}

type orangeAdminTestCache struct{ keys, users int }

func (s *orangeAdminTestCache) InvalidateAuthCacheByKey(context.Context, string)    { s.keys++ }
func (s *orangeAdminTestCache) InvalidateAuthCacheByUserID(context.Context, int64)  { s.users++ }
func (s *orangeAdminTestCache) InvalidateAuthCacheByGroupID(context.Context, int64) {}

func orangeAdminFixture() (orangeAdminChainService, *orangeAdminTestRepo, *orangeAdminTestCache) {
	head := orangePolicyTestGroup(1, PlatformOpenAI)
	groups := map[int64]*Group{1: head, 2: orangePolicyTestGroup(2, PlatformOpenAI), 3: orangePolicyTestGroup(3, PlatformOpenAI)}
	key := orangePolicyTestAPIKey(head)
	key.ID, key.UserID, key.Key = 991901, 77, "sk-admin-chain-test"
	repo := &orangeAdminTestRepo{orangeChainOwnerReadAPIKeyRepoStub: &orangeChainOwnerReadAPIKeyRepoStub{key: key, chainMode: OrangeGroupChainModeAggregate, chainMembers: []OrangeGroupChainMember{{GroupID: 2, Priority: 1}, {GroupID: 3, Priority: 2}}}}
	cache := &orangeAdminTestCache{}
	users := &orangeAdminTestUsers{orangeChainOwnerReadUserRepoStub: &orangeChainOwnerReadUserRepoStub{user: &User{ID: 77}}}
	return orangeAdminChainService{repo, users, &orangeChainOwnerReadGroupRepoStub{groups: groups}, &orangeAdminTestSubscriptions{err: ErrSubscriptionNotFound}, cache}, repo, cache
}

func TestOrangeAdminReadKeepsUnavailableMembersWithoutWriting(t *testing.T) {
	core, repo, cache := orangeAdminFixture()
	core.groups.(*orangeChainOwnerReadGroupRepoStub).groups[2].IsExclusive = true
	delete(core.groups.(*orangeChainOwnerReadGroupRepoStub).groups, 3)
	view, err := core.view(context.Background(), repo.key.ID)
	require.NoError(t, err)
	require.Len(t, view.Chain.Members, 3)
	require.Equal(t, "no_permission", view.Chain.Members[1].State)
	require.Equal(t, "missing", view.Chain.Members[2].State)
	require.Equal(t, 0, repo.writes)
	require.Equal(t, 0, repo.persistCalls)
	require.Equal(t, 0, cache.keys)
	core.users.(*orangeAdminTestUsers).err = errors.New("owner lookup failed")
	_, err = core.view(context.Background(), repo.key.ID)
	require.Error(t, err)
}

func TestOrangeAdminChangePrimaryRules(t *testing.T) {
	for _, test := range []struct {
		name, mode string
		primary    int64
		want       []int64
		resultMode string
	}{
		{"promote aggregate", "aggregate", 2, []int64{2, 1, 3}, "aggregate"},
		{"replace aggregate", "aggregate", 4, []int64{4, 2, 3}, "aggregate"},
		{"unbind aggregate", "aggregate", 0, []int64{}, "none"},
		{"replace fallback", "fallback", 3, []int64{3, 2}, "fallback"},
		{"fallback becomes primary", "fallback", 2, []int64{2}, "none"},
	} {
		t.Run(test.name, func(t *testing.T) {
			members := []OrangeAdminChainMember{{GroupID: 1}, {GroupID: 2}}
			if test.mode == "aggregate" {
				members = append(members, OrangeAdminChainMember{GroupID: 3})
			}
			mode, ids, _ := orangeAdminChangePrimary(OrangeAdminKeyChain{Mode: test.mode, Members: members}, &test.primary)
			require.Equal(t, test.want, ids)
			require.Equal(t, test.resultMode, mode)
		})
	}
}

func TestOrangeAdminAtomicSaveAndConflict(t *testing.T) {
	core, repo, cache := orangeAdminFixture()
	ctx := context.Background()
	initial, err := core.view(ctx, repo.key.ID)
	require.NoError(t, err)
	input := OrangeAdminChainUpdate{Action: "replace", Mode: "aggregate", GroupIDs: []int64{3, 1, 2}, ExpectedRevision: initial.Chain.Revision}
	result, err := core.update(ctx, repo.key.ID, input)
	require.NoError(t, err)
	require.Equal(t, int64(3), *result.View.Key.GroupID)
	require.Equal(t, int64(1), repo.chainMembers[0].GroupID)
	require.Equal(t, 1, cache.keys)
	_, err = core.update(ctx, repo.key.ID, input)
	require.ErrorContains(t, err, "分组配置已变化")
	require.Equal(t, 1, repo.writes)
	input.ExpectedRevision = result.View.Chain.Revision
	input.GroupIDs = []int64{2, 3, 1}
	repo.failSave = errors.New("failed mode write")
	_, err = core.update(ctx, repo.key.ID, input)
	require.Error(t, err)
	require.Equal(t, int64(3), *repo.key.GroupID)
	require.Equal(t, 1, cache.keys, "失败事务不得发布缓存失效")
}

func TestOrangeAdminValidationAndPrimaryGrant(t *testing.T) {
	for _, kind := range []string{"duplicate", "cross-platform", "disabled", "candidate-permission", "subscription", "two-group-aggregate", "primary-grant", "unbind"} {
		t.Run(kind, func(t *testing.T) {
			core, repo, cache := orangeAdminFixture()
			groups := core.groups.(*orangeChainOwnerReadGroupRepoStub).groups
			input := OrangeAdminChainUpdate{Action: "replace", Mode: "aggregate", GroupIDs: []int64{1, 2}}
			switch kind {
			case "duplicate":
				input.GroupIDs = []int64{1, 1}
			case "cross-platform":
				groups[2].Platform = PlatformAnthropic
			case "disabled":
				groups[2].Status = StatusDisabled
			case "candidate-permission":
				groups[2].IsExclusive = true
			case "subscription":
				groups[1].SubscriptionType = SubscriptionTypeSubscription
			case "primary-grant":
				groups[1].IsExclusive = true
			case "unbind":
				input.Mode, input.GroupIDs = "none", []int64{}
			}
			view, err := core.view(context.Background(), repo.key.ID)
			require.NoError(t, err)
			input.ExpectedRevision = view.Chain.Revision
			result, err := core.update(context.Background(), repo.key.ID, input)
			if kind == "two-group-aggregate" || kind == "primary-grant" || kind == "unbind" {
				require.NoError(t, err)
				if kind == "two-group-aggregate" {
					require.Equal(t, "aggregate", result.View.Chain.Mode)
				}
				if kind == "primary-grant" {
					require.NotNil(t, result.GrantedGroup)
					require.Equal(t, 1, cache.users)
				}
				if kind == "unbind" {
					require.Nil(t, repo.key.GroupID)
					require.Empty(t, repo.chainMembers)
					require.Empty(t, repo.chainMode)
				}
			} else {
				require.Error(t, err)
				require.Zero(t, repo.writes)
			}
		})
	}
}

func TestOrangeAdminLegacyHookDoesNotIgnoreReadErrors(t *testing.T) {
	core, repo, cache := orangeAdminFixture()
	svc := &adminServiceImpl{apiKeyRepo: repo, userRepo: core.users, groupRepo: core.groups, userSubRepo: core.subscriptions, authCacheInvalidator: cache}
	primary := int64(2)
	repo.loadErr = errors.New("chain query failed")
	_, handled, err := svc.orangeAdminChangeKeyPrimary(context.Background(), repo.key, &primary)
	require.True(t, handled)
	require.Error(t, err)
	require.Zero(t, repo.writes)
	_, handled, err = svc.orangeAdminChangeKeyPrimary(context.Background(), repo.key, nil)
	require.False(t, handled)
	require.NoError(t, err)
	repo.loadErr, repo.chainMembers, repo.chainMode = nil, nil, ""
	_, handled, err = svc.orangeAdminChangeKeyPrimary(context.Background(), repo.key, &primary)
	require.False(t, handled)
	require.NoError(t, err)
}

func TestOrangeAdminPrimaryChangeDoesNotTrimMalformedFallback(t *testing.T) {
	core, repo, _ := orangeAdminFixture()
	repo.chainMode = OrangeGroupChainModeFallback // 三个历史成员，不能按双组兜底静默裁剪。
	id := int64(2)
	_, err := core.update(context.Background(), repo.key.ID, OrangeAdminChainUpdate{Action: "change_primary", PrimaryGroupID: &id})
	require.ErrorContains(t, err, "历史分组配置不完整")
	require.Zero(t, repo.writes)
	require.Len(t, repo.chainMembers, 2)
}
