package service

import "context"

// Orange 特有：旧管理员入口仅对带链/模式的密钥接管；无配置仍走上游单组逻辑。
func (s *adminServiceImpl) orangeAdminChangeKeyPrimary(ctx context.Context, key *APIKey, groupID *int64) (*AdminUpdateAPIKeyGroupIDResult, bool, error) {
	if groupID == nil {
		return nil, false, nil
	}
	repo, ok := s.apiKeyRepo.(orangeGroupChainRepository)
	if !ok {
		return nil, false, nil
	}
	tails, err := repo.OrangeLoadGroupChains(ctx, []int64{key.ID})
	if err != nil {
		return nil, true, err
	}
	modes, err := repo.OrangeLoadGroupChainModes(ctx, []int64{key.ID})
	if err != nil {
		return nil, true, err
	}
	if len(tails[key.ID]) == 0 && modes[key.ID] == "" {
		return nil, false, nil
	}
	core := orangeAdminChainService{s.apiKeyRepo, s.userRepo, s.groupRepo, s.userSubRepo, s.authCacheInvalidator}
	updated, err := core.update(ctx, key.ID, OrangeAdminChainUpdate{Action: "change_primary", PrimaryGroupID: groupID})
	if err != nil {
		return nil, true, err
	}
	result := &AdminUpdateAPIKeyGroupIDResult{APIKey: updated.View.Key}
	if updated.GrantedGroup != nil {
		result.AutoGrantedGroupAccess = true
		result.GrantedGroupID = &updated.GrantedGroup.ID
		result.GrantedGroupName = updated.GrantedGroup.Name
	}
	return result, true, nil
}
