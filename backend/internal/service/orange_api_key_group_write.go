// Orange 特有：密钥字段、主分组和完整分组链一次提交。未传链时沿用原仓储方法。
package service

import "context"

type OrangeKeyGroupWrite struct {
	GroupIDs []int64 `json:"group_ids"`
	Mode     string  `json:"mode"`
}

type orangeKeyGroupWriter interface {
	OrangeWriteKeyWithChain(ctx context.Context, key *APIKey, fields *APIKeyUpdateFields, tail []int64, mode string) error
}

func (s *APIKeyService) orangeValidateChainMembers(ctx context.Context, owner *User, ids []int64) ([]*APIKeyGroupEntry, error) {
	entries := make([]*APIKeyGroupEntry, 0, len(ids))
	for _, id := range ids {
		group, err := s.groupRepo.GetByID(ctx, id)
		if err != nil || group == nil {
			return nil, ErrGroupNotFound
		}
		if !group.IsActive() || !s.canUserBindGroup(ctx, owner, group) {
			return nil, ErrOrangeGroupChainInvalid
		}
		if len(entries) > 0 {
			head := entries[0].Group
			if head.Platform != group.Platform || head.SubscriptionType != group.SubscriptionType {
				return nil, ErrOrangeGroupChainInvalid
			}
		}
		entries = append(entries, &APIKeyGroupEntry{Group: group, Priority: len(entries) + 1})
	}
	return entries, nil
}

// fields 为空表示创建。编辑分组链要求同时明确传入主组，避免用旧快照覆盖并发改组。
func (s *APIKeyService) orangeWriteKey(ctx context.Context, key *APIKey, fields *APIKeyUpdateFields, chain *OrangeKeyGroupWrite) error {
	if chain == nil {
		if fields == nil {
			return s.apiKeyRepo.Create(ctx, key)
		}
		return s.apiKeyRepo.Update(ctx, key, *fields)
	}
	writer, ok := s.apiKeyRepo.(orangeKeyGroupWriter)
	if !ok {
		return ErrOrangeGroupChainUnavailable
	}
	ids := chain.GroupIDs
	if key.GroupID == nil || (fields != nil && !fields.GroupID) || len(ids) == 0 || ids[0] != *key.GroupID {
		return ErrOrangeGroupChainInvalid
	}
	if len(ids) > orangeChainMaxCandidates+1 {
		return ErrOrangeGroupChainTooLong
	}
	if len(orangeDedupeGroupIDs(ids)) != len(ids) {
		return ErrOrangeGroupChainDuplicate
	}
	mode, err := orangeNormalizeGroupChainMode(chain.Mode, len(ids))
	if err != nil {
		return err
	}
	owner, err := s.orangeLoadGroupChainOwner(ctx, key.UserID)
	if err != nil {
		return err
	}
	entries, err := s.orangeValidateChainMembers(ctx, owner, ids)
	if err != nil {
		return err
	}
	if len(ids) == 1 {
		mode = ""
	}
	if err := writer.OrangeWriteKeyWithChain(ctx, key, fields, ids[1:], mode); err != nil {
		return err
	}
	InvalidateOrangeGroupChainCache(key.ID)
	key.Group = entries[0].Group
	key.GroupChainMode = orangeResolveGroupChainMode(mode, len(entries)-1)
	key.Groups = nil
	if len(entries) > 1 {
		key.Groups = entries
	}
	return nil
}
