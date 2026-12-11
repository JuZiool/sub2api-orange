package service

// Orange 特有：管理员读取完整配置与原子修改分组链；不调用用户端的读时自愈。
import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
)

type OrangeAdminChainMember struct {
	GroupID  int64
	Priority int
	Group    *Group
	State    string
}

type OrangeAdminKeyChain struct {
	APIKeyID       int64
	PrimaryGroupID *int64
	Mode           string
	Members        []OrangeAdminChainMember
	Revision       string
}

type OrangeAdminKeyView struct {
	Key   *APIKey
	Chain OrangeAdminKeyChain
}

type OrangeAdminChainUpdate struct {
	Action           string  `json:"action" binding:"required,oneof=replace change_primary"`
	Mode             string  `json:"mode"`
	GroupIDs         []int64 `json:"group_ids"`
	PrimaryGroupID   *int64  `json:"primary_group_id"`
	ExpectedRevision string  `json:"expected_revision"`
}

type OrangeAdminChainResult struct {
	View            OrangeAdminKeyView
	GrantedGroup    *Group
	FallbackCleared bool
}

type OrangeAdminGroupOption struct {
	Group     *Group
	CanBind   bool
	AutoGrant bool
}

// 只扩展 Orange 窄接口，不改变上游 APIKeyRepository 和 AdminService。
type orangeAdminChainRepository interface {
	orangeGroupChainRepository
	OrangeAdminWithKeyLock(context.Context, int64, func(context.Context, APIKeyRepository, *APIKey) error) error
	OrangeAdminSaveKeyChain(context.Context, int64, *int64, []int64, string) error
}

type orangeAdminChainService struct {
	keys          APIKeyRepository
	users         UserRepository
	groups        GroupRepository
	subscriptions UserSubscriptionRepository
	cache         APIKeyAuthCacheInvalidator
}

func (s *APIKeyService) orangeAdminChains() orangeAdminChainService {
	return orangeAdminChainService{s.apiKeyRepo, s.userRepo, s.groupRepo, s.userSubRepo, s}
}

func OrangeAdminMaxKeyGroups() int { return orangeChainMaxCandidates + 1 }

func (s *APIKeyService) OrangeAdminListKeys(ctx context.Context, userID int64, params pagination.PaginationParams) ([]OrangeAdminKeyView, *pagination.PaginationResult, error) {
	core := s.orangeAdminChains()
	owner, err := core.users.GetByID(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	keys, page, err := core.keys.ListByUserID(ctx, userID, params, APIKeyListFilters{})
	if err != nil {
		return nil, nil, err
	}
	views, err := core.views(ctx, keys, owner)
	return views, page, err
}

func (s *APIKeyService) OrangeAdminGetKeyChain(ctx context.Context, keyID int64) (OrangeAdminKeyView, error) {
	return s.orangeAdminChains().view(ctx, keyID)
}

func (s *APIKeyService) OrangeAdminUpdateKeyChain(ctx context.Context, keyID int64, input OrangeAdminChainUpdate) (*OrangeAdminChainResult, error) {
	return s.orangeAdminChains().update(ctx, keyID, input)
}

func (s *APIKeyService) OrangeAdminKeyGroupOptions(ctx context.Context, userID int64) ([]OrangeAdminGroupOption, map[int64]float64, error) {
	core := s.orangeAdminChains()
	owner, err := core.users.GetByID(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	groups, err := core.groups.ListActive(ctx)
	if err != nil {
		return nil, nil, err
	}
	options := make([]OrangeAdminGroupOption, 0, len(groups))
	for i := range groups {
		group := &groups[i]
		allowed, err := core.canBind(ctx, owner, group)
		if err != nil {
			return nil, nil, err
		}
		options = append(options, OrangeAdminGroupOption{group, allowed, !allowed && group.IsExclusive && !group.IsSubscriptionType()})
	}
	rates, err := s.GetUserGroupRates(ctx, userID)
	if rates == nil {
		rates = map[int64]float64{}
	}
	return options, rates, err
}

func (s orangeAdminChainService) canBind(ctx context.Context, owner *User, group *Group) (bool, error) {
	if group.IsSubscriptionType() {
		if s.subscriptions == nil {
			return false, ErrOrangeGroupChainUnavailable
		}
		_, err := s.subscriptions.GetActiveByUserIDAndGroupID(ctx, owner.ID, group.ID)
		if errors.Is(err, ErrSubscriptionNotFound) {
			return false, nil
		}
		return err == nil, err
	}
	return owner.CanBindGroup(group.ID, group.IsExclusive), nil
}

func orangeAdminChainRevision(primary *int64, tail []OrangeGroupChainMember, mode string) string {
	// 保存持久化模式而非推断值，候选的重复项与顺序也参与指纹。
	data, _ := json.Marshal(struct {
		Primary *int64
		Tail    []OrangeGroupChainMember
		Mode    string
	}{primary, tail, mode})
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func (s orangeAdminChainService) views(ctx context.Context, keys []APIKey, owner *User) ([]OrangeAdminKeyView, error) {
	repo, ok := s.keys.(orangeGroupChainRepository)
	if !ok {
		return nil, ErrOrangeGroupChainUnavailable
	}
	ids := make([]int64, len(keys))
	for i := range keys {
		ids[i] = keys[i].ID
	}
	tails, err := repo.OrangeLoadGroupChains(ctx, ids)
	if err != nil {
		return nil, err
	}
	modes, err := repo.OrangeLoadGroupChainModes(ctx, ids)
	if err != nil {
		return nil, err
	}
	groups := make(map[int64]*Group)
	allowed := make(map[int64]bool)
	views := make([]OrangeAdminKeyView, 0, len(keys))
	for i := range keys {
		key := &keys[i]
		chain := OrangeAdminKeyChain{APIKeyID: key.ID, PrimaryGroupID: key.GroupID, Mode: orangeResolveGroupChainMode(modes[key.ID], len(tails[key.ID])), Members: []OrangeAdminChainMember{}, Revision: orangeAdminChainRevision(key.GroupID, tails[key.ID], modes[key.ID])}
		memberIDs := make([]int64, 0, len(tails[key.ID])+1)
		if key.GroupID != nil {
			memberIDs = append(memberIDs, *key.GroupID)
		}
		for _, member := range tails[key.ID] {
			memberIDs = append(memberIDs, member.GroupID)
		}
		var head *Group
		for index, groupID := range memberIDs {
			group, loaded := groups[groupID]
			if !loaded {
				group, err = s.groups.GetByID(ctx, groupID)
				if err != nil && !errors.Is(err, ErrGroupNotFound) {
					return nil, err
				}
				groups[groupID] = group
				if group != nil {
					allowed[groupID], err = s.canBind(ctx, owner, group)
					if err != nil {
						return nil, err
					}
				}
			}
			if index == 0 && key.GroupID != nil {
				head = group
			}
			state := "available"
			switch {
			case group == nil:
				state = "missing"
			case !group.IsActive() || !IsGroupContextValid(group):
				state = "disabled"
			case !allowed[groupID]:
				state = "no_permission"
			case head != nil && (head.Platform != group.Platform || head.SubscriptionType != group.SubscriptionType):
				state = "scope_mismatch"
			}
			chain.Members = append(chain.Members, OrangeAdminChainMember{groupID, index + 1, group, state})
		}
		views = append(views, OrangeAdminKeyView{key, chain})
	}
	return views, nil
}

func (s orangeAdminChainService) view(ctx context.Context, keyID int64) (OrangeAdminKeyView, error) {
	key, err := s.keys.GetByID(ctx, keyID)
	if err != nil {
		return OrangeAdminKeyView{}, err
	}
	owner, err := s.users.GetByID(ctx, key.UserID)
	if err != nil {
		return OrangeAdminKeyView{}, err
	}
	views, err := s.views(ctx, []APIKey{*key}, owner)
	if err != nil {
		return OrangeAdminKeyView{}, err
	}
	return views[0], nil
}

func orangeAdminChangePrimary(current OrangeAdminKeyChain, primary *int64) (string, []int64, bool) {
	if primary == nil || *primary == 0 {
		return OrangeGroupChainModeNone, []int64{}, current.Mode == OrangeGroupChainModeFallback
	}
	ids := []int64{*primary}
	if current.Mode == OrangeGroupChainModeAggregate {
		inChain := false
		for _, member := range current.Members {
			if member.GroupID == *primary {
				inChain = true
			}
		}
		for index, member := range current.Members {
			if member.GroupID != *primary && (inChain || index > 0) {
				ids = append(ids, member.GroupID)
			}
		}
		return current.Mode, ids, false
	}
	if current.Mode == OrangeGroupChainModeFallback && len(current.Members) > 1 {
		fallback := current.Members[1].GroupID
		if fallback == *primary {
			return OrangeGroupChainModeNone, ids, true
		}
		return current.Mode, append(ids, fallback), false
	}
	return OrangeGroupChainModeNone, ids, false
}

func orangeAdminValidateChain(mode string, ids []int64) error {
	if len(ids) > OrangeAdminMaxKeyGroups() {
		return ErrOrangeGroupChainTooLong
	}
	valid := (mode == OrangeGroupChainModeNone && len(ids) <= 1) || (mode == OrangeGroupChainModeFallback && len(ids) == 2) || (mode == OrangeGroupChainModeAggregate && len(ids) >= 2)
	if !valid {
		return ErrOrangeGroupChainInvalid
	}
	seen := make(map[int64]bool)
	for _, id := range ids {
		if id <= 0 {
			return ErrOrangeGroupChainInvalid
		}
		if seen[id] {
			return ErrOrangeGroupChainDuplicate
		}
		seen[id] = true
	}
	return nil
}

func (s orangeAdminChainService) update(ctx context.Context, keyID int64, input OrangeAdminChainUpdate) (*OrangeAdminChainResult, error) {
	repo, ok := s.keys.(orangeAdminChainRepository)
	if !ok {
		return nil, ErrOrangeGroupChainUnavailable
	}
	result := &OrangeAdminChainResult{}
	var keyValue string
	var ownerID int64
	err := repo.OrangeAdminWithKeyLock(ctx, keyID, func(txCtx context.Context, txKeys APIKeyRepository, key *APIKey) error {
		core := s
		core.keys = txKeys
		owner, err := core.users.GetByID(txCtx, key.UserID)
		if err != nil {
			return err
		}
		views, err := core.views(txCtx, []APIKey{*key}, owner)
		if err != nil {
			return err
		}
		current := views[0].Chain
		mode, ids := input.Mode, input.GroupIDs
		switch input.Action {
		case "replace":
			if input.ExpectedRevision == "" || input.ExpectedRevision != current.Revision {
				return infraerrors.Conflict("ORANGE_GROUP_CHAIN_CHANGED", "分组配置已变化，请刷新后重试")
			}
		case "change_primary":
			if input.PrimaryGroupID != nil && *input.PrimaryGroupID < 0 {
				return ErrOrangeGroupChainInvalid
			}
			if input.PrimaryGroupID != nil && *input.PrimaryGroupID > 0 {
				currentIDs := make([]int64, 0, len(current.Members))
				for _, member := range current.Members {
					currentIDs = append(currentIDs, member.GroupID)
				}
				if (current.PrimaryGroupID == nil && len(currentIDs) > 0) || orangeAdminValidateChain(current.Mode, currentIDs) != nil {
					return infraerrors.BadRequest("ORANGE_GROUP_CHAIN_INVALID", "历史分组配置不完整，请通过编辑分组配置明确修正成员")
				}
			}
			mode, ids, result.FallbackCleared = orangeAdminChangePrimary(current, input.PrimaryGroupID)
		default:
			return ErrOrangeGroupChainInvalid
		}
		if err := orangeAdminValidateChain(mode, ids); err != nil {
			return err
		}
		var primary *int64
		var head *Group
		for index, groupID := range ids {
			group, err := core.groups.GetByID(txCtx, groupID)
			if err != nil {
				return err
			}
			if !group.IsActive() || !IsGroupContextValid(group) {
				return infraerrors.BadRequest("ORANGE_GROUP_CHAIN_INVALID", fmt.Sprintf("分组 %s (#%d) 已停用或不可用", group.Name, group.ID))
			}
			if index == 0 {
				head = group
				id := group.ID
				primary = &id
			} else if head.Platform != group.Platform || head.SubscriptionType != group.SubscriptionType {
				return infraerrors.BadRequest("ORANGE_GROUP_CHAIN_INVALID", fmt.Sprintf("分组 %s (#%d) 与主分组的平台或订阅类型不一致", group.Name, group.ID))
			}
			bindable, err := core.canBind(txCtx, owner, group)
			if err != nil {
				return err
			}
			if !bindable && index == 0 && group.IsExclusive && !group.IsSubscriptionType() {
				if err := core.users.AddGroupToAllowedGroups(txCtx, owner.ID, group.ID); err != nil {
					return err
				}
				result.GrantedGroup = group
				bindable = true
			}
			if !bindable {
				return infraerrors.BadRequest("ORANGE_GROUP_CHAIN_NO_PERMISSION", fmt.Sprintf("用户无权使用分组 %s (#%d)，或缺少有效订阅", group.Name, group.ID))
			}
		}
		tail := []int64{}
		if len(ids) > 1 {
			tail = ids[1:]
		}
		storedMode := mode
		if mode == OrangeGroupChainModeNone {
			storedMode = ""
		}
		if err := txKeys.(orangeAdminChainRepository).OrangeAdminSaveKeyChain(txCtx, key.ID, primary, tail, storedMode); err != nil {
			return err
		}
		keyValue, ownerID = key.Key, key.UserID
		return nil
	})
	if err != nil {
		return nil, err
	}
	InvalidateOrangeGroupChainCache(keyID)
	if s.cache != nil {
		s.cache.InvalidateAuthCacheByKey(ctx, keyValue)
		if result.GrantedGroup != nil {
			s.cache.InvalidateAuthCacheByUserID(ctx, ownerID)
		}
	}
	result.View, err = s.view(ctx, keyID)
	return result, err
}
