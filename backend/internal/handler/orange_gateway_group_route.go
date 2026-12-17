// Orange 特有：调度器切换分组时同步处理器持有的模型、请求内容和渠道计费信息。
package handler

import (
	"context"
	"errors"
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// body 始终保留原请求。每次切换均重新解析，禁止将上一次的映射结果当成输入。
type orangeOpenAIGroupRoute struct {
	model         string
	endpoint      string
	mapping       *service.ChannelMappingResult
	forwardModel  *string
	body          []byte
	forwardBody   *[]byte
	dispatchModel *string
	routeModel    *string
	requestCtx    *context.Context
	image         bool
	compact       bool
	images        *service.OpenAIImagesRequest
}

func (h *OpenAIGatewayHandler) orangeBindGroupRoute(c *gin.Context, route orangeOpenAIGroupRoute) {
	ctx := c.Request.Context()
	if route.requestCtx != nil && *route.requestCtx != nil {
		ctx = *route.requestCtx
	}
	public := clientRequestedModel(c, route.model)
	service.OrangeBindGroupRoute(ctx, public, route.image, func(attempt context.Context, key *service.APIKey) (context.Context, string, error) {
		attempt = service.WithHeaderOverrideRequestScope(attempt, key.UserID, key.ID, key.GroupID)
		model := route.model
		if key.Group.Platform == service.PlatformComposite {
			decision, err := h.compositeResolver.Resolve(service.WithoutCompositeRouteContext(attempt), key.Group.ID, public, route.endpoint)
			if err != nil || !decision.Matched {
				return attempt, "", service.ErrNoAvailableAccounts
			}
			attempt = service.WithCompositeRouteDecision(service.WithoutCompositeRouteContext(attempt), decision)
			model = public
			if len(decision.CandidatePlatforms) == 0 && decision.UpstreamModel != "" {
				model = decision.UpstreamModel
			}
		}
		c.Request = c.Request.WithContext(attempt)
		if route.dispatchModel != nil && !allowOpenAICompatibleMessagesDispatch(c, key) {
			return attempt, "", service.ErrNoAvailableAccounts
		}
		mapping, _ := h.gatewayService.ResolveChannelMappingAndRestrict(attempt, key.GroupID, model)
		if compositePoolAttemptPolicyApplies(c, key) {
			mapping = service.ChannelMappingResult{MappedModel: model}
		}
		if service.OrangeModelIsImageGenerationForPlatform(mapping.MappedModel, key.Group.Platform) && !service.GroupAllowsImageGeneration(key.Group) {
			return attempt, "", service.ErrNoAvailableAccounts
		}
		if route.body == nil && route.routeModel == nil && !mapping.Mapped && model != route.model {
			// 合成组切换后，Chat 和 Messages 仍从入口请求体派生转发内容。
			mapping.Mapped = true
		}
		*route.mapping = mapping
		forward := openAIChannelForwardModel(mapping, model)
		if route.routeModel != nil {
			*route.routeModel = model
		}
		if route.forwardBody != nil {
			*route.forwardBody = openAIModelMappedBody(route.body, mapping.Mapped || model != route.model, forward, h.gatewayService.ReplaceModelInBody)
		}
		if route.dispatchModel != nil {
			forward = service.NormalizeOpenAICompatRequestedModel(forward)
			*route.dispatchModel = resolveOpenAIMessagesDispatchMappedModel(c, key, model)
		}
		if route.forwardModel != nil {
			*route.forwardModel = forward
		}
		if route.endpoint == service.CompositeRouteEndpointResponses {
			attempt = service.WithOpenAIForwardModel(attempt, forward, route.compact)
		}
		if route.images != nil {
			attempt = service.OrangeWithImageCapability(attempt, route.images.RequiredCapabilityForModel(mapping.MappedModel))
		}
		c.Request = c.Request.WithContext(attempt)
		if route.requestCtx != nil {
			*route.requestCtx = attempt
		}
		if route.dispatchModel != nil && *route.dispatchModel != "" {
			forward = *route.dispatchModel
		}
		return attempt, forward, nil
	})
}

// Gemini 原生接口使用渠道映射后的模型选号；通用 Messages 由转发阶段应用映射。
func (h *GatewayHandler) orangeBindGroupMapping(c *gin.Context, model string, mapping *service.ChannelMappingResult, mappedModel *string, body []byte) {
	image := body != nil && service.OrangeGeminiImageIntent(body, model)
	service.OrangeBindGroupRoute(c.Request.Context(), model, image, func(ctx context.Context, key *service.APIKey) (context.Context, string, error) {
		ctx = service.WithHeaderOverrideRequestScope(ctx, key.UserID, key.ID, key.GroupID)
		c.Request = c.Request.WithContext(ctx)
		h.orangeRefreshChainGroupRequestContext(c, key)
		ctx = c.Request.Context()
		*mapping, _ = h.gatewayService.ResolveChannelMappingAndRestrict(ctx, key.GroupID, model)
		if service.GeminiImageGenerationDenied(key.Group, body, model, mapping.MappedModel) {
			return ctx, "", service.ErrNoAvailableAccounts
		}
		if mappedModel != nil {
			*mappedModel = openAIChannelForwardModel(*mapping, model)
			return ctx, *mappedModel, nil
		}
		return ctx, model, nil
	})
}

// Messages 在选号前已克隆请求，需同步新组和对应的合成路由模型。
func (h *GatewayHandler) orangeSyncSelectedRequestGroup(c *gin.Context, key *service.APIKey, parsed *service.ParsedRequest, model string, selection *service.AccountSelectionResult, sessionKey string, streamStarted bool) bool {
	if key == nil || parsed == nil || !key.HasGroupChain() || derefGroupID(parsed.GroupID) == derefGroupID(key.GroupID) {
		return true
	}
	parsed.GroupID = key.GroupID
	if parsed.Model != model && key.Group.Platform == service.PlatformComposite {
		if err := parsed.ReplaceBody(service.RewriteCompositeRequestModel(parsed.Body.Bytes(), "model", model)); err != nil {
			releaseCompositePoolSelection(selection)
			h.gatewayService.ReleaseAccountSession(context.Background(), selection.Account, sessionKey)
			h.handleStreamingAwareError(c, http.StatusBadRequest, "invalid_request_error", "Failed to parse request body", streamStarted)
			return false
		}
	}
	return true
}

// 与鉴权中间件保持一致，订阅的日、周、月额度耗尽应返回 429。
func orangeClassifyGroupAdmission(ctx context.Context) (noAccountErrorClassification, bool) {
	err := service.OrangeChainAdmissionError(ctx)
	if err == nil {
		return noAccountErrorClassification{}, false
	}
	status, code, message, retry := billingErrorDetails(err)
	if errors.Is(err, service.ErrDailyLimitExceeded) || errors.Is(err, service.ErrWeeklyLimitExceeded) || errors.Is(err, service.ErrMonthlyLimitExceeded) {
		status, code = http.StatusTooManyRequests, "rate_limit_exceeded"
	}
	return noAccountErrorClassification{Status: status, ErrType: code, Message: message, RetryAfterSeconds: retry}, true
}
