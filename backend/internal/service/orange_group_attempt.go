// Orange 特有：一次网关请求独占的分组准入和路由状态。
package service

import (
	"context"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
)

type orangeGroupAttempt struct {
	model         string
	models        []string
	image         bool
	refresh       func(context.Context, *APIKey) (context.Context, string, error)
	preparedGroup int64
	servedGroup   int64
	rpmGroup      int64
	billing       *BillingCacheService
	subscriptions *SubscriptionService
	eligible      map[int64]*UserSubscription
	subscription  *UserSubscription
	denied        error
}

func orangeRoutingForSelection(ctx context.Context, groupID *int64) (*orangeKeyGroupRouting, bool) {
	r, ok := orangeKeyRoutingFromContext(ctx)
	if !ok || r.cursor >= len(r.chain) || groupID == nil || r.apiKey == nil || r.apiKey.GroupID == nil ||
		*groupID != *r.apiKey.GroupID || r.chain[r.cursor].Group.ID != *groupID || orangeChainGuardActive(ctx) {
		return nil, false
	}
	forced, _ := ctx.Value(ctxkey.ForcePlatform).(string)
	return r, forced == ""
}

// OrangeBindGroupRoute 标记会经过选号的入口，记录入口模型和首次映射对应的组。
// 计数入口在预检之后才生成映射，可以先注册空回调，保证组级 RPM 在选号时只计一次。
func OrangeBindGroupRoute(ctx context.Context, model string, image bool, refresh func(context.Context, *APIKey) (context.Context, string, error)) {
	if r, ok := orangeKeyRoutingFromContext(ctx); ok {
		r.setModel(ctx, model)
		r.image = r.image || image || OpenAIImageGenerationIntentFromContext(ctx)
		if r.preparedGroup == 0 {
			r.preparedGroup = r.chain[r.cursor].Group.ID
		}
		r.refresh = refresh
	}
}

func (r *orangeKeyGroupRouting) setModel(ctx context.Context, model string) {
	if r.model != "" {
		return
	}
	if public, ok := RequestedPublicModelFromContext(ctx); ok {
		model = public
	}
	r.model = strings.TrimSpace(model)
}

func (r *orangeKeyGroupRouting) supports(group *Group) bool {
	if !orangeChainMemberUsableForUser(r.apiKey.User, group) ||
		(r.image && !GroupAllowsImageGeneration(group)) ||
		!OrangeModelSupportedByGroup(group, r.model, group.Platform) {
		return false
	}
	for _, model := range r.models {
		if !OrangeModelSupportedByGroup(group, model, group.Platform) {
			return false
		}
	}
	return true
}

// OrangeChainModelAdmission 将重复键等全部模型候选绑定到同一分组，避免跨组拼接白名单。
// 未安装路由时把候选原样交回中间件。已经裁决的链只返回被拒绝的模型名或空串。
func OrangeChainModelAdmission(ctx context.Context, models []string) (blocked string, unchecked []string) {
	r, ok := orangeKeyRoutingFromContext(ctx)
	if !ok || len(models) == 0 {
		return "", models
	}
	r.models = models
	r.setModel(ctx, models[0])
	forced, _ := ctx.Value(ctxkey.ForcePlatform).(string)
	for i := r.cursor; i < len(r.chain); i++ {
		if r.supports(r.chain[i].Group) {
			return "", nil
		}
		if forced != "" {
			break
		}
	}
	return models[0], nil
}

// OrangeActiveChainSubscription 鉴权时只把有效且有额度的订阅组交给模型目录和调度。
// GetActiveSubscription 返回请求副本。未命中的候选只读，真正使用时才维护订阅窗口。
func OrangeActiveChainSubscription(ctx context.Context, s *SubscriptionService, userID, groupID int64, check bool) (*UserSubscription, error) {
	r, ok := orangeRoutingForSelection(ctx, &groupID)
	if !ok || !check {
		return s.GetActiveSubscription(ctx, userID, groupID)
	}
	r.subscriptions = s
	r.eligible = make(map[int64]*UserSubscription)
	entries := make([]APIKeyGroupEntry, 0, len(r.chain))
	var first *UserSubscription
	var firstErr error
	for _, entry := range r.chain {
		group := entry.Group
		sub, err := s.GetActiveSubscription(ctx, userID, group.ID)
		if err == nil && (sub.UserID != userID || sub.GroupID != group.ID || sub.Status != SubscriptionStatusActive) {
			err = ErrSubscriptionInvalid
		}
		if group.ID == groupID {
			first, firstErr = sub, err
		}
		if err != nil {
			continue
		}
		probe := *sub
		if _, err := s.ValidateAndCheckLimits(&probe, group); err != nil {
			continue
		}
		r.eligible[group.ID] = sub
		entries = append(entries, entry)
	}
	if len(entries) == 0 {
		// 保留原鉴权对过期、限额错误的状态码。
		return first, firstErr
	}
	head := entries[0].Group
	if head.ID != groupID && !activateOrangeKeyRouting(ctx, head.ID) {
		return nil, ErrSubscriptionInvalid
	}
	r.chain, r.cursor = entries, 0
	r.apiKey.Groups = make([]*APIKeyGroupEntry, len(entries))
	for i := range entries {
		r.apiKey.Groups[i] = &entries[i]
	}
	return r.eligible[head.ID], nil
}

// 缓存用量可能比鉴权快照更新。仅组级额度或订阅失效允许尝试下一组，计费服务异常直接返回。
// 切换后仍由 prepare 在首次选号时刷新渠道，不重复增加用户 RPM。
func (s *BillingCacheService) orangeCheckRequestSubscription(ctx context.Context, userID int64, key *APIKey, group *Group, sub *UserSubscription) error {
	r, ok := orangeRoutingForSelection(ctx, &group.ID)
	if !ok || r.apiKey != key || r.subscription != sub || r.billing != nil || r.subscriptions == nil {
		return s.checkSubscriptionEligibility(ctx, userID, group, sub)
	}
	var err error
	if sub.GroupID == group.ID && sub.UserID == userID {
		err = s.checkSubscriptionEligibility(ctx, userID, group, sub)
	} else {
		// 画布请求可能已经收窄候选并更换了当前组。
		err = r.ensureSubscription(ctx, group, s)
	}
	for r.preparedGroup != 0 && (err == ErrSubscriptionInvalid || err == ErrDailyLimitExceeded || err == ErrWeeklyLimitExceeded || err == ErrMonthlyLimitExceeded) {
		next, found := OrangeChainNextGroupAfterFailure(ctx, key, nil)
		if !found || !activateOrangeKeyRouting(ctx, next.ID) {
			break
		}
		err = r.ensureSubscription(ctx, next, s)
	}
	return err
}

// 准入时先检查用户全局 RPM。绑定选号的入口在命中账号时才计组级 RPM，
// 其它入口沿用原预检，实际切组后补查目标组。组内换号不会重复计数。
func (s *BillingCacheService) orangeCheckRequestRPM(ctx context.Context, user *User, key *APIKey, group *Group, sub *UserSubscription) error {
	r, ok := orangeKeyRoutingFromContext(ctx)
	if !ok || group == nil || r.apiKey != key || r.billing != nil {
		return s.checkRPM(ctx, user, group)
	}
	if forced, _ := ctx.Value(ctxkey.ForcePlatform).(string); forced != "" {
		return s.checkRPM(ctx, user, group)
	}
	r.billing, r.subscription = s, sub
	if r.preparedGroup == 0 {
		r.rpmGroup = group.ID
		return s.checkRPM(ctx, user, group)
	}
	return s.checkRPM(ctx, user, nil)
}

func (r *orangeKeyGroupRouting) prepare(ctx context.Context, model string) (context.Context, string, error) {
	group := r.chain[r.cursor].Group
	if !r.supports(group) {
		return ctx, model, ErrNoAvailableAccounts
	}
	if group.ID == r.preparedGroup {
		return ctx, model, nil
	}
	if err := r.ensureSubscription(ctx, group, r.billing); err != nil {
		return ctx, model, err
	}
	if r.refresh != nil {
		next, mapped, err := r.refresh(ctx, r.apiKey)
		if err != nil {
			return ctx, model, err
		}
		if r.billing != nil && group.Platform == PlatformComposite {
			platform := QuotaPlatform(next, r.apiKey)
			if err := r.billing.CheckUserPlatformQuotaEligibilityForRequest(next, r.apiKey.User, group, r.subscription, platform); err != nil {
				return ctx, model, err
			}
		}
		ctx, model = next, mapped
	}
	r.preparedGroup = group.ID
	return ctx, model, nil
}

func (r *orangeKeyGroupRouting) ensureSubscription(ctx context.Context, group *Group, billing *BillingCacheService) error {
	if !group.IsSubscriptionType() || (billing == nil && r.subscriptions == nil) {
		return nil
	}
	if r.subscription != nil && r.subscription.GroupID == group.ID && r.subscription.UserID == r.apiKey.User.ID {
		return nil
	}
	sub := r.eligible[group.ID]
	if sub == nil || r.subscriptions == nil || r.subscription == nil {
		return ErrSubscriptionInvalid
	}
	maintenance, err := r.subscriptions.ValidateAndCheckLimits(sub, group)
	if maintenance {
		refreshed, refreshErr := r.subscriptions.EnsureWindowMaintenance(ctx, sub)
		if refreshErr != nil {
			return ErrBillingServiceUnavailable.WithCause(refreshErr)
		}
		sub = refreshed
		_, err = r.subscriptions.ValidateAndCheckLimits(sub, group)
	}
	if err != nil {
		return err
	}
	if sub.GroupID != group.ID || sub.UserID != r.apiKey.User.ID || sub.Status != SubscriptionStatusActive {
		return ErrSubscriptionInvalid
	}
	if billing != nil {
		if err := billing.checkSubscriptionEligibility(ctx, r.apiKey.User.ID, group, sub); err != nil {
			return err
		}
	}
	// Gin 和处理器在选号前已经持有请求独占的订阅视图，必须同步其内容。
	*r.subscription = *sub
	return nil
}

// OrangeRequestSubscription 将鉴权服务（包括窗口维护后回读）的订阅与可变的请求视图分开。
func OrangeRequestSubscription(ctx context.Context, sub *UserSubscription) *UserSubscription {
	r, ok := orangeKeyRoutingFromContext(ctx)
	if !ok || sub == nil {
		return sub
	}
	view := *sub
	r.subscription = &view
	return r.subscription
}

func (r *orangeKeyGroupRouting) admit(ctx context.Context, group *Group) error {
	if r.billing == nil || r.rpmGroup == group.ID {
		return nil
	}
	user := *r.apiKey.User
	user.RPMLimit = 0
	if err := r.billing.checkRPM(ctx, &user, group); err != nil {
		return err
	}
	r.rpmGroup = group.ID
	return nil
}

func orangeReleaseRejectedSelection(result any) {
	var selection *AccountSelectionResult
	switch v := result.(type) {
	case *AccountSelectionResult:
		selection = v
	case orangeOpenAIScheduleResult:
		selection = v.Selection
	}
	if selection != nil && selection.ReleaseFunc != nil {
		selection.ReleaseFunc()
	}
}

// OrangeChainAdmissionError 让网关保留组级失败的 HTTP 语义，避免误报无账号。
func OrangeChainAdmissionError(ctx context.Context) error {
	if r, ok := orangeKeyRoutingFromContext(ctx); ok {
		return r.denied
	}
	return nil
}

// OrangeGeminiImageIntent 让请求在挑选分组前使用与 Gemini 转发层相同的图片判定。
func OrangeGeminiImageIntent(body []byte, model string) bool {
	return isGeminiImageGenerationIntent(body, model)
}

type orangeImageCapabilityKey struct{}

// OrangeWithImageCapability 在切换渠道后按目标模型更新生图能力要求。
func OrangeWithImageCapability(ctx context.Context, capability OpenAIImagesCapability) context.Context {
	return context.WithValue(ctx, orangeImageCapabilityKey{}, capability)
}
