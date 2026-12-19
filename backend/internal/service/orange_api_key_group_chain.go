// Orange 特有：API Key 分组优先级链（密钥级兜底分组 + 聚合分组）。
//
// 普通密钥只有主组，兜底密钥有一个候选，聚合密钥可有 1 至 8 个候选。
// 两组也可指定聚合模式。两种模式共用同一套有序路由。
//
// 关键约定：
//  1. 链首恒等于 api_keys.group_id（上游既有列、既有语义），本表只存链首之后的候选；
//  2. 候选顺序与当前组分离，当前组只向后切换。认证快照中的 GroupID 不得原地修改。
//  3. 选号无号和上游故障分别处理，后者由网关判定是否可重试及重置组内预算。
package service

import (
	"context"
	"errors"
	"log/slog"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
)

// Orange 特有分组链的参数。
// 链首外最多 8 个候选。
const orangeChainMaxCandidates = 8

// Orange 特有分组链的模式取值（对外 DTO 的 mode 字段）。
const (
	OrangeGroupChainModeNone      = "none"
	OrangeGroupChainModeFallback  = "fallback"
	OrangeGroupChainModeAggregate = "aggregate"
)

// OrangeGroupChainMember 是 orange_api_key_group_chain 表的一行，即"链首之后的候选"。
// Priority 从 1 起，数值越小越先尝试。
type OrangeGroupChainMember struct {
	GroupID  int64
	Priority int
}

// APIKeyGroupEntry 是分组优先级链上的一项（含链首）。
type APIKeyGroupEntry struct {
	Group    *Group
	Priority int
}

// orangeKeyGroupRouting 是请求内的分组路由链。普通密钥不安装。
type orangeKeyGroupRouting struct {
	orangeGroupAttempt
	cursor int
	chain  []APIKeyGroupEntry
	apiKey *APIKey
}

type orangeKeyGroupRoutingContextKey struct{}

// GroupChain 返回该 Key 的分组优先级链（含链首，按 priority 升序）。
// 链上 Group 为空/无效的项会被跳过；未配置链时返回 nil。
func (k *APIKey) GroupChain() []*APIKeyGroupEntry {
	if k == nil || len(k.Groups) == 0 {
		return nil
	}
	chain := make([]*APIKeyGroupEntry, 0, len(k.Groups))
	for _, entry := range k.Groups {
		if entry == nil || entry.Group == nil || entry.Group.ID <= 0 {
			continue
		}
		chain = append(chain, entry)
	}
	if len(chain) == 0 {
		return nil
	}
	return chain
}

// HasGroupChain 报告该 Key 是否配置了分组链（兜底或聚合）。
func (k *APIKey) HasGroupChain() bool {
	return len(k.GroupChain()) >= 2
}

// IsAggregated 优先采用持久化模式，兼容只有两个分组的聚合密钥。
func (k *APIKey) IsAggregated() bool {
	return k.OrangeGroupChainMode() == OrangeGroupChainModeAggregate
}

// OrangeGroupChainMode 返回该 Key 的分组链模式：none / fallback / aggregate。
// 装载链时写入的持久化模式优先（聚合密钥可能只配了 2 个分组），否则按链长推断。
func (k *APIKey) OrangeGroupChainMode() string {
	if k != nil && (k.GroupChainMode == OrangeGroupChainModeFallback || k.GroupChainMode == OrangeGroupChainModeAggregate) {
		return k.GroupChainMode
	}
	switch len(k.GroupChain()) {
	case 0, 1:
		return OrangeGroupChainModeNone
	case 2:
		return OrangeGroupChainModeFallback
	default:
		return OrangeGroupChainModeAggregate
	}
}

// orangeChainMemberUsableForUser 报告某个分组作为"分组链成员"在本请求内是否可用：
// 分组已停用、上下文不完整，或**用户已不再拥有该分组的绑定权限**时返回 false。
//
// 权限口径与上游单分组校验（middleware.validateAPIKeyGroupAllowed → user.CanBindGroup）
// 完全一致：专属分组必须在 user_allowed_groups 中；开启 restrict_public_groups 的用户，
// 公开分组也必须落在其中。分组链写在 orange_api_key_group_chain 表里是创建时的快照，
// 分组之后被改成专属 / 授权被撤销都不会回写该表，因此必须每请求判定一次。
//
// 链首失效时由 healOrangeKeyChainHead 统一处理。
func orangeChainMemberUsableForUser(user *User, group *Group) bool {
	if group == nil || group.ID <= 0 {
		return false
	}
	if !group.IsActive() || !IsGroupContextValid(group) {
		return false
	}
	return orangeGroupBindableForUser(user, group)
}

// orangeUsableKeyChain 按 priority 顺序构建"本次请求可用"的链：过滤空项、软删（GetByID 已剔除）、
// 停用、上下文不完整、**用户已无绑定权限**、重复分组，以及与链首不同平台/不同订阅类型的成员。
// 过滤而不是整链作废，这样单个候选被停用/删除/收回授权不会让整条链失效。
func orangeUsableKeyChain(apiKey *APIKey) []APIKeyGroupEntry {
	entries := apiKey.GroupChain()
	if len(entries) == 0 {
		return nil
	}
	chain := make([]APIKeyGroupEntry, 0, len(entries))
	seen := make(map[int64]struct{}, len(entries))
	skipped := 0
	for _, entry := range entries {
		group := entry.Group
		if _, ok := seen[group.ID]; ok {
			continue
		}
		if !orangeChainMemberUsableForUser(apiKey.User, group) {
			skipped++
			continue
		}
		if len(chain) > 0 {
			head := chain[0].Group
			if group.Platform != head.Platform || group.SubscriptionType != head.SubscriptionType {
				continue
			}
		}
		seen[group.ID] = struct{}{}
		chain = append(chain, APIKeyGroupEntry{Group: group, Priority: entry.Priority})
	}
	if skipped > 0 {
		slog.Debug("orange_key_group_chain_member_skipped",
			"api_key_id", apiKey.ID,
			"skipped_count", skipped,
			"remaining_count", len(chain),
			"reason", "member_not_entitled_or_unavailable")
	}
	return chain
}

// WithOrangeKeyGroupRouting 在鉴权通过后安装请求级分组路由链。
//
// 不满足条件时原样返回 ctx（退化为普通 Key，不报错）：链首必须就是当前主分组且可用，
// 其余成员必须可用、同平台、同订阅类型（跨平台链会在错误的网关上被调度；跨订阅类型会
// 绕过订阅限额校验）。
func WithOrangeKeyGroupRouting(ctx context.Context, apiKey *APIKey) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if apiKey == nil || apiKey.GroupID == nil || *apiKey.GroupID <= 0 {
		return ctx
	}
	chain := orangeUsableKeyChain(apiKey)
	if len(chain) < 2 {
		return ctx
	}
	head := chain[0]
	if head.Group.ID != *apiKey.GroupID {
		// 链首与主分组不一致（例如主分组刚被改动但缓存尚未刷新），本请求按普通 Key 处理。
		return ctx
	}
	// 鉴权随后将 apiKey.Group 写入 ctxkey.Group。单独物化可变视图，避免把 [A,B,C] 改为 [C,B,C]。
	apiKey.Group = cloneOrangeGroup(head.Group)
	if existing, _ := ctx.Value(ctxkey.Group).(*Group); existing == head.Group {
		ctx = context.WithValue(ctx, ctxkey.Group, apiKey.Group)
	}
	return context.WithValue(ctx, orangeKeyGroupRoutingContextKey{}, &orangeKeyGroupRouting{
		chain:  chain,
		apiKey: apiKey,
	})
}

// orangeKeyRoutingFromContext 读取请求内的分组路由链。
func orangeKeyRoutingFromContext(ctx context.Context) (*orangeKeyGroupRouting, bool) {
	if ctx == nil {
		return nil, false
	}
	routing, ok := ctx.Value(orangeKeyGroupRoutingContextKey{}).(*orangeKeyGroupRouting)
	if !ok || routing == nil {
		return nil, false
	}
	return routing, true
}

func orangeChainGroupByID(chain []APIKeyGroupEntry, groupID int64) *Group {
	for i := range chain {
		if chain[i].Group != nil && chain[i].Group.ID == groupID {
			return chain[i].Group
		}
	}
	return nil
}

// orangeClearUserGroupRPMOverride 清掉认证快照里按主分组算出的 (user, group) RPM 覆盖，
// 避免主分组的覆盖值泄漏到实际命中的分组。
func orangeClearUserGroupRPMOverride(apiKey *APIKey) {
	if apiKey == nil || apiKey.User == nil {
		return
	}
	if apiKey.User.UserGroupRPMOverride == nil && apiKey.User.UserGroupRPMOverrideGroupID == 0 {
		return
	}
	userCopy := *apiKey.User
	userCopy.UserGroupRPMOverride = nil
	userCopy.UserGroupRPMOverrideGroupID = 0
	apiKey.User = &userCopy
}

// activateOrangeKeyRouting 把请求级 apiKey / ctxkey.Group 切到实际命中的分组。
func activateOrangeKeyRouting(ctx context.Context, routedGroupID int64) bool {
	if ctx == nil || routedGroupID <= 0 {
		return false
	}
	routing, ok := orangeKeyRoutingFromContext(ctx)
	if !ok || routing.apiKey == nil || len(routing.chain) == 0 {
		return false
	}
	i := routing.cursor
	for i < len(routing.chain) && routing.chain[i].Group.ID != routedGroupID {
		i++
	}
	if i == len(routing.chain) {
		return false
	}
	routed := routing.chain[i].Group
	if !routing.supports(routed) {
		return false
	}
	routing.cursor = i
	if contextGroup, ok := ctx.Value(ctxkey.Group).(*Group); ok && contextGroup != nil {
		*contextGroup = *routed
	}
	// 必须分配新指针：认证快照里的 GroupID 指针是共享的，原地写会污染 L1/L2 缓存。
	groupID := routed.ID
	routing.apiKey.GroupID = &groupID
	routing.apiKey.Group = cloneOrangeGroup(routed)
	orangeClearUserGroupRPMOverride(routing.apiKey)
	return true
}

// healOrangeKeyChainHead 在链首分组失效（删除/停用/上下文不完整/**失去绑定权限**）时，把本请求的
// 主分组换成链上第一个可用成员。只改请求内指针，不写库（写库由读接口的自愈负责，见
// orange_api_key_group_chain_selfheal.go）；下次请求会再次自愈（幂等）。
//
// 失去绑定权限也归入"失效"的原因：分组链是用户配置的候选列表，站长要求"不显示 + 自动更新"，
// 因此当链首被改成专属且未授权时，聚合 Key 应继续沿链工作，而不是整条 Key 直接 403。
func healOrangeKeyChainHead(ctx context.Context, apiKey *APIKey) bool {
	if apiKey == nil || len(apiKey.Groups) == 0 {
		return false
	}
	// 强制平台路由（/antigravity 等）在中间件阶段就确定了平台，换组会把请求送进别的平台，
	// 因此这里不自愈，保持上游既有的 403 行为。
	if ctx != nil {
		if forcePlatform, _ := ctx.Value(ctxkey.ForcePlatform).(string); forcePlatform != "" {
			return false
		}
	}
	head := apiKey.Group
	if head != nil && head.ID > 0 && head.IsActive() && IsGroupContextValid(head) && orangeGroupBindableForUser(apiKey.User, head) {
		return false
	}

	healedIndex := -1
	var healed *Group
	for i, entry := range apiKey.Groups {
		if entry == nil || entry.Group == nil || entry.Group.ID <= 0 {
			continue
		}
		if head != nil && entry.Group.ID == head.ID {
			continue
		}
		if head != nil && head.Platform != "" && (head.Platform != entry.Group.Platform || head.SubscriptionType != entry.Group.SubscriptionType) {
			continue
		}
		group := entry.Group
		if !group.IsActive() || !IsGroupContextValid(group) {
			continue
		}
		if !orangeGroupBindableForUser(apiKey.User, group) {
			continue
		}
		healedIndex = i
		healed = group
		break
	}
	if healed == nil || healedIndex < 0 {
		return false
	}

	deadGroupID := int64(0)
	if head != nil {
		deadGroupID = head.ID
	}
	groupID := healed.ID
	apiKey.GroupID = &groupID
	apiKey.Group = healed
	apiKey.Groups = orangeRebuildChainFrom(apiKey.Groups, healedIndex)
	orangeClearUserGroupRPMOverride(apiKey)
	slog.Info("orange_key_group_chain_head_healed",
		"api_key_id", apiKey.ID,
		"dead_group_id", deadGroupID,
		"healed_group_id", healed.ID)
	return true
}

// orangeRebuildChainFrom 用第 index 项作为新的链首重建链（丢弃它之前的失效项），并重排序号。
func orangeRebuildChainFrom(entries []*APIKeyGroupEntry, index int) []*APIKeyGroupEntry {
	if index < 0 || index >= len(entries) {
		return entries
	}
	rebuilt := make([]*APIKeyGroupEntry, 0, len(entries))
	rebuilt = append(rebuilt, &APIKeyGroupEntry{Group: entries[index].Group, Priority: 1})
	for i := index + 1; i < len(entries); i++ {
		if entries[i] == nil || entries[i].Group == nil || entries[i].Group.ID <= 0 {
			continue
		}
		rebuilt = append(rebuilt, &APIKeyGroupEntry{Group: entries[i].Group, Priority: len(rebuilt) + 1})
	}
	return rebuilt
}

// orangeGroupBindableForUser 报告用户是否还能使用该分组（自愈时的权限兜底）。
func orangeGroupBindableForUser(user *User, group *Group) bool {
	if user == nil || group == nil {
		return true
	}
	if group.IsSubscriptionType() {
		// 订阅类分组的可用性由订阅服务在鉴权阶段单独校验。
		return true
	}
	return user.CanBindGroup(group.ID, group.IsExclusive)
}

// orangeChainGuardContextKey 标记「本 ctx 已在分组链的组内选号」。
//
// 外壳组内选号时递归调用公开入口（这样上游函数体可以原样留在上游文件里，不必劈成
// InGroup 副本）；被调用的入口看到本标记就直接执行原逻辑，不再推进链——保证一次请求
// 里链只推进一次，也不会 A→B→A 抖动。
type orangeChainGuardContextKey struct{}

// withOrangeChainGuard 给「组内选号」的 ctx 打上链外壳标记。
func withOrangeChainGuard(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, orangeChainGuardContextKey{}, true)
}

// orangeChainGuardActive 报告 ctx 是否已由链外壳接管（即当前正在组内选号）。
func orangeChainGuardActive(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	guarded, _ := ctx.Value(orangeChainGuardContextKey{}).(bool)
	return guarded
}

// orangeChainOutcome 打包「组内选号结果 + 是否已由链外壳处理」。
//
// Handled=false 表示本请求没有分组链（或已在组内选号），调用方必须继续执行上游原有逻辑，
// 此时 Value/Err 无意义——这正是「无该配置时行为与上游完全一致」的落地点。
type orangeChainOutcome[T any] struct {
	Value   T
	Err     error
	Handled bool
}

// selectWithOrangeGroupChain 只在本组尚未选中过账号时处理无号。排除失败账号后的
// 无号交回 handler，保留上游 403/429 等原始错误及其跨组策略。
func selectWithOrangeGroupChain[T any](
	ctx context.Context, groupID *int64, requestedModel string,
	selectInGroup func(context.Context, *int64, string) (T, error),
	isHit func(T) bool, onRejected func(T),
) (T, error) {
	r, ok := orangeRoutingForSelection(ctx, groupID)
	if !ok {
		return selectInGroup(withOrangeChainGuard(ctx), groupID, requestedModel)
	}
	ctx, _ = orangePreselectChainGroupForModel(ctx, groupID, requestedModel)
	r.denied = nil
	for {
		group := r.chain[r.cursor].Group
		var result T
		attempt, model, err := r.prepare(ctx, requestedModel)
		if err == nil {
			result, err = selectInGroup(withOrangeChainGuard(attempt), r.apiKey.GroupID, model)
			if err == nil && isHit(result) {
				if err = r.admit(attempt, group); err == nil {
					r.servedGroup, r.denied = group.ID, nil
					return result, nil
				}
				orangeReleaseRejectedSelection(result)
				if onRejected != nil {
					onRejected(result)
				}
				var zero T
				result = zero
			} else if err == nil {
				err = ErrNoAvailableAccounts
			} else if !orangeNoAccounts(err) {
				return result, err
			}
		}
		if !orangeNoAccounts(err) {
			r.denied = err
		}
		if r.servedGroup == group.ID || ctx.Err() != nil || errors.Is(err, ErrBillingServiceUnavailable) {
			return result, err
		}
		next, found := OrangeChainNextGroupAfterFailure(ctx, r.apiKey, nil)
		if !found || !activateOrangeKeyRouting(ctx, next.ID) {
			if r.denied != nil {
				return result, r.denied
			}
			return result, err
		}
	}
}

func orangeNoAccounts(err error) bool {
	return errors.Is(err, ErrNoAvailableAccounts) || errors.Is(err, ErrNoAvailableCompactAccounts)
}

// orangeAccountSelectionHit 报告 *Account 选号是否命中。
func orangeAccountSelectionHit(account *Account) bool { return account != nil }

// orangeSelectionResultHit 报告 *AccountSelectionResult 选号是否命中。
func orangeSelectionResultHit(selection *AccountSelectionResult) bool {
	return selection != nil && selection.Account != nil
}

// orangeOpenAIScheduleResult 把 OpenAI 调度器的三返回值打包，便于复用同一套链推进逻辑。
type orangeOpenAIScheduleResult struct {
	Selection *AccountSelectionResult
	Decision  OpenAIAccountScheduleDecision
	Err       error
}

func (r orangeOpenAIScheduleResult) hit() bool {
	return r.Err == nil && r.Selection != nil && r.Selection.Account != nil
}

// 调度器也复用同一个推进循环，保留最后一次选号的决策。
func selectWithOrangeGroupChainOpenAISchedule(
	ctx context.Context, groupID *int64, requestedModel string,
	selectInGroup func(context.Context, *int64, string) orangeOpenAIScheduleResult,
) orangeOpenAIScheduleResult {
	result, err := selectWithOrangeGroupChain(ctx, groupID, requestedModel,
		func(ctx context.Context, id *int64, model string) (orangeOpenAIScheduleResult, error) {
			r := selectInGroup(ctx, id, model)
			return r, r.Err
		}, orangeOpenAIScheduleResult.hit, nil)
	result.Err = err
	return result
}

// ---- 上游选号入口的薄挂载点外壳 ----
//
// 每个外壳只做两件事：无链时返回 Handled=false 让上游原逻辑照跑；有链时按链推进。
// 组内选号一律递归回调「公开入口本身」（ctx 已带链标记，不会再推进），因此上游函数体
// 可以原样留在上游文件里，只需在入口加 2~4 行挂载。

// orangeChainGatewaySelectAccountForModelExclusions 挂载 GatewayService.SelectAccountForModelWithExclusions。
func (s *GatewayService) orangeChainGatewaySelectAccountForModelExclusions(ctx context.Context, groupID *int64, sessionHash string, requestedModel string, excludedIDs map[int64]struct{}) orangeChainOutcome[*Account] {
	if _, ok := orangeRoutingForSelection(ctx, groupID); !ok {
		return orangeChainOutcome[*Account]{}
	}
	account, err := selectWithOrangeGroupChain(ctx, groupID, requestedModel,
		func(groupCtx context.Context, chainGroupID *int64, model string) (*Account, error) {
			return s.SelectAccountForModelWithExclusions(groupCtx, chainGroupID, sessionHash, model, excludedIDs)
		}, orangeAccountSelectionHit, nil)
	return orangeChainOutcome[*Account]{Value: account, Err: err, Handled: true}
}

// orangeChainGatewaySelectAccountWithLoadAwareness 挂载 GatewayService.SelectAccountWithLoadAwareness。
func (s *GatewayService) orangeChainGatewaySelectAccountWithLoadAwareness(ctx context.Context, groupID *int64, sessionHash string, requestedModel string, excludedIDs map[int64]struct{}, metadataUserID string, sub2apiUserID int64) orangeChainOutcome[*AccountSelectionResult] {
	routing, ok := orangeRoutingForSelection(ctx, groupID)
	if !ok {
		return orangeChainOutcome[*AccountSelectionResult]{}
	}
	selection, err := selectWithOrangeGroupChain(ctx, groupID, requestedModel,
		func(groupCtx context.Context, chainGroupID *int64, model string) (*AccountSelectionResult, error) {
			return s.SelectAccountWithLoadAwareness(groupCtx, chainGroupID, sessionHash, model, excludedIDs, metadataUserID, sub2apiUserID)
		}, orangeSelectionResultHit, func(sel *AccountSelectionResult) {
			s.orangeRollbackRejectedSticky(ctx, routing.apiKey.GroupID, sessionHash, sel)
			s.ReleaseAccountSession(context.Background(), sel.Account, sessionHash)
		})
	return orangeChainOutcome[*AccountSelectionResult]{Value: selection, Err: err, Handled: true}
}

// orangeChainOpenAISelectAccountForModelExclusions 挂载 OpenAI 的账号选择原语。
//
// OpenAI 侧两个公开入口（SelectAccountForModelWithExclusions / SelectAccountForTokenCount）
// 都收敛到同一个私有原语 selectAccountForModelWithExclusions，且没有其他调用方，因此挂载点
// 放在该原语入口即可等价覆盖两者：组内沿用原来的「每个分组重新取一次配额自动暂停设置」。
func (s *OpenAIGatewayService) orangeChainOpenAISelectAccountForModelExclusions(ctx context.Context, groupID *int64, platform string, sessionHash string, requestedModel string, excludedIDs map[int64]struct{}, requireCompact bool, stickyAccountID int64, requiredCapability OpenAIEndpointCapability, preferLowUpstreamRate bool) orangeChainOutcome[*Account] {
	if _, ok := orangeRoutingForSelection(ctx, groupID); !ok {
		return orangeChainOutcome[*Account]{}
	}
	account, err := selectWithOrangeGroupChain(ctx, groupID, requestedModel,
		func(groupCtx context.Context, chainGroupID *int64, model string) (*Account, error) {
			return s.selectAccountForModelWithExclusions(s.withOpenAIQuotaAutoPauseContext(groupCtx), chainGroupID, platform, sessionHash, model, excludedIDs, requireCompact, stickyAccountID, requiredCapability, preferLowUpstreamRate)
		}, orangeAccountSelectionHit, nil)
	return orangeChainOutcome[*Account]{Value: account, Err: err, Handled: true}
}

// orangeChainOpenAISelectAccountWithLoadAwareness 挂载 OpenAIGatewayService.SelectAccountWithLoadAwareness。
func (s *OpenAIGatewayService) orangeChainOpenAISelectAccountWithLoadAwareness(ctx context.Context, groupID *int64, sessionHash string, requestedModel string, excludedIDs map[int64]struct{}) orangeChainOutcome[*AccountSelectionResult] {
	if _, ok := orangeRoutingForSelection(ctx, groupID); !ok {
		return orangeChainOutcome[*AccountSelectionResult]{}
	}
	selection, err := selectWithOrangeGroupChain(ctx, groupID, requestedModel,
		func(groupCtx context.Context, chainGroupID *int64, model string) (*AccountSelectionResult, error) {
			return s.SelectAccountWithLoadAwareness(groupCtx, chainGroupID, sessionHash, model, excludedIDs)
		}, orangeSelectionResultHit, nil)
	return orangeChainOutcome[*AccountSelectionResult]{Value: selection, Err: err, Handled: true}
}

// orangeChainOpenAISelectAccountWithScheduler 挂载 OpenAI 调度原语。
//
// 三个公开调度入口（SelectAccountWithScheduler / ForCapability / ForImages 的两次内部调用）
// 都收敛到同一私有原语，且没有其他调用方；ForImages 需要「整入口换组」语义，因此它另有
// 自己的入口级挂载，链推进期间由链标记抑制本挂载（与改造前逐行等价）。
func (s *OpenAIGatewayService) orangeChainOpenAISelectAccountWithScheduler(ctx context.Context, groupID *int64, previousResponseID string, sessionHash string, requestedModel string, excludedIDs map[int64]struct{}, requiredTransport OpenAIUpstreamTransport, requiredCapability OpenAIEndpointCapability, requiredImageCapability OpenAIImagesCapability, requireCompact bool, platform string, previousResponseCanMove bool, useUpstreamTokenCost bool) orangeChainOutcome[orangeOpenAIScheduleResult] {
	if _, ok := orangeRoutingForSelection(ctx, groupID); !ok {
		return orangeChainOutcome[orangeOpenAIScheduleResult]{}
	}
	result := selectWithOrangeGroupChainOpenAISchedule(ctx, groupID, requestedModel,
		func(groupCtx context.Context, chainGroupID *int64, model string) orangeOpenAIScheduleResult {
			selection, decision, err := s.selectAccountWithScheduler(groupCtx, chainGroupID, previousResponseID, sessionHash, model, excludedIDs, requiredTransport, requiredCapability, requiredImageCapability, requireCompact, platform, previousResponseCanMove, useUpstreamTokenCost)
			return orangeOpenAIScheduleResult{Selection: selection, Decision: decision, Err: err}
		})
	return orangeChainOutcome[orangeOpenAIScheduleResult]{Value: result, Handled: true}
}

// orangeChainOpenAISelectAccountWithSchedulerForImages 挂载 SelectAccountWithSchedulerForImages：
// 生图入口内部有 native→basic 两次选号 + 回退分支，必须整入口换组（不能按单次选号换）。
func (s *OpenAIGatewayService) orangeChainOpenAISelectAccountWithSchedulerForImages(ctx context.Context, groupID *int64, sessionHash string, requestedModel string, excludedIDs map[int64]struct{}, requiredCapability OpenAIImagesCapability) orangeChainOutcome[orangeOpenAIScheduleResult] {
	if _, ok := orangeRoutingForSelection(ctx, groupID); !ok {
		return orangeChainOutcome[orangeOpenAIScheduleResult]{}
	}
	result := selectWithOrangeGroupChainOpenAISchedule(ctx, groupID, requestedModel,
		func(groupCtx context.Context, chainGroupID *int64, model string) orangeOpenAIScheduleResult {
			if capability, ok := groupCtx.Value(orangeImageCapabilityKey{}).(OpenAIImagesCapability); ok {
				requiredCapability = capability
			}
			selection, decision, err := s.SelectAccountWithSchedulerForImages(groupCtx, chainGroupID, sessionHash, model, excludedIDs, requiredCapability)
			return orangeOpenAIScheduleResult{Selection: selection, Decision: decision, Err: err}
		})
	return orangeChainOutcome[orangeOpenAIScheduleResult]{Value: result, Handled: true}
}
