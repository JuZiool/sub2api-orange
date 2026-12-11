package dto

import "github.com/Wei-Shaw/sub2api/internal/service"

// Orange 特有：管理员配置视图保留不可用成员，不复用用户端的过滤/自愈视图。
type OrangeAdminChainMember struct {
	GroupID  int64  `json:"group_id"`
	Priority int    `json:"priority"`
	Group    *Group `json:"group"`
	State    string `json:"state"`
}

type OrangeAdminKeyChain struct {
	APIKeyID       int64                    `json:"api_key_id"`
	PrimaryGroupID *int64                   `json:"primary_group_id"`
	Mode           string                   `json:"mode"`
	Members        []OrangeAdminChainMember `json:"members"`
	Revision       string                   `json:"revision"`
	Constraints    struct {
		MaxGroupCount int `json:"max_group_count"`
	} `json:"constraints"`
}

type OrangeAdminAPIKey struct {
	APIKey
	OrangeGroupChain OrangeAdminKeyChain `json:"orange_group_chain"`
}

func OrangeAdminAPIKeyFromService(view service.OrangeAdminKeyView, language string) *OrangeAdminAPIKey {
	base := APIKeyFromService(view.Key).Localized(language)
	chain := OrangeAdminKeyChain{APIKeyID: view.Chain.APIKeyID, PrimaryGroupID: view.Chain.PrimaryGroupID, Mode: view.Chain.Mode, Revision: view.Chain.Revision, Members: []OrangeAdminChainMember{}}
	chain.Constraints.MaxGroupCount = service.OrangeAdminMaxKeyGroups()
	base.Groups = []APIKeyGroupEntry{}
	base.GroupChainMode = chain.Mode
	for _, member := range view.Chain.Members {
		group := GroupFromServiceShallow(member.Group).Localized(language)
		chain.Members = append(chain.Members, OrangeAdminChainMember{member.GroupID, member.Priority, group, member.State})
		base.Groups = append(base.Groups, APIKeyGroupEntry{GroupID: member.GroupID, Priority: member.Priority, Group: group})
	}
	return &OrangeAdminAPIKey{APIKey: *base, OrangeGroupChain: chain}
}

type OrangeAdminKeyChainResult struct {
	APIKey                 *OrangeAdminAPIKey `json:"api_key"`
	AutoGrantedGroupAccess bool               `json:"auto_granted_group_access"`
	GrantedGroupName       string             `json:"granted_group_name,omitempty"`
	FallbackCleared        bool               `json:"fallback_cleared"`
}

func OrangeAdminKeyChainResultFromService(result *service.OrangeAdminChainResult, language string) OrangeAdminKeyChainResult {
	out := OrangeAdminKeyChainResult{APIKey: OrangeAdminAPIKeyFromService(result.View, language), FallbackCleared: result.FallbackCleared}
	if result.GrantedGroup != nil {
		out.AutoGrantedGroupAccess = true
		out.GrantedGroupName = GroupFromServiceShallow(result.GrantedGroup).Localized(language).Name
	}
	return out
}

type OrangeAdminKeyGroupOption struct {
	Group     *Group `json:"group"`
	CanBind   bool   `json:"can_bind"`
	AutoGrant bool   `json:"auto_grant"`
}

type OrangeAdminKeyGroupOptions struct {
	Items          []OrangeAdminKeyGroupOption `json:"items"`
	UserGroupRates map[int64]float64           `json:"user_group_rates"`
}
