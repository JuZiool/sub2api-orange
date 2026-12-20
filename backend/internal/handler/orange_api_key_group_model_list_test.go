// Orange 特有：聚合密钥模型目录合并的接入测试（/v1/models 与 Codex 清单）。
package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// orangeChainTestHandler 构造一个带"链首 + 1 个后续分组"的 handler 与 API Key。
func orangeChainTestHandler(t *testing.T, head, tail *service.Group, accounts map[int64][]service.Account) (*GatewayHandler, *service.APIKey) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	h := newGatewayModelsHandlerForTest(&gatewayModelsAccountRepoStub{byGroup: accounts})
	apiKey := &service.APIKey{
		ID:      1,
		GroupID: &head.ID,
		Group:   head,
		Groups: []*service.APIKeyGroupEntry{
			{Group: head, Priority: 1},
			{Group: tail, Priority: 2},
		},
	}
	return h, apiKey
}

func orangeChainTestGroup(id int64, platform string) *service.Group {
	return &service.Group{ID: id, Name: "orange-chain-group", Platform: platform, Status: service.StatusActive, Hydrated: true}
}

func TestGatewayModelsAggregatesGroupChainCatalogue(t *testing.T) {
	const headID, tailID int64 = 9100, 9101
	head := orangeChainTestGroup(headID, service.PlatformOpenAI)
	tail := orangeChainTestGroup(tailID, service.PlatformOpenAI)
	tail.AllowImageGeneration = true
	h, apiKey := orangeChainTestHandler(t, head, tail, map[int64][]service.Account{
		headID: {{ID: 1, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Credentials: map[string]any{
			"base_url":      "https://head.example/v1",
			"model_mapping": map[string]any{"head-only-model": "gpt-5.6"},
		}}},
		tailID: {{ID: 2, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Credentials: map[string]any{
			"base_url":      "https://tail.example/v1",
			"model_mapping": map[string]any{"tail-only-model": "gpt-6", "gpt-image-1": "gpt-image-1"},
		}}},
	})

	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	ctx.Set(string(middleware2.ContextKeyAPIKey), apiKey)
	h.Models(ctx)
	require.Equal(t, http.StatusOK, rec.Code)

	var response gatewayModelsResponseForTest
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	ids := modelIDsForTest(response.Data)
	require.Contains(t, ids, "head-only-model", "链首分组的模型必须保留")
	require.Contains(t, ids, "tail-only-model", "链上后续分组的模型必须出现在聚合目录里")
	require.Contains(t, ids, "gpt-image-1", "后续分组允许生图时，生图模型也应出现在聚合目录里")
}

func TestGatewayModelsAggregatedCatalogueSkipsDisallowedImageModels(t *testing.T) {
	const headID, tailID int64 = 9200, 9201
	head := orangeChainTestGroup(headID, service.PlatformOpenAI)
	tail := orangeChainTestGroup(tailID, service.PlatformOpenAI)
	h, apiKey := orangeChainTestHandler(t, head, tail, map[int64][]service.Account{
		headID: {{ID: 1, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Credentials: map[string]any{
			"base_url":      "https://head.example/v1",
			"model_mapping": map[string]any{"head-only-model": "gpt-5.6"},
		}}},
		tailID: {{ID: 2, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Credentials: map[string]any{
			"base_url":      "https://tail.example/v1",
			"model_mapping": map[string]any{"tail-only-model": "gpt-6", "gpt-image-1": "gpt-image-1"},
		}}},
	})

	ids, ok := h.orangeAggregateAvailableModels(context.Background(), apiKey, service.PlatformOpenAI)
	require.True(t, ok)
	require.Contains(t, ids, "tail-only-model")
	require.NotContains(t, ids, "gpt-image-1", "未开启生图的分组不得把生图模型列入目录")
}

func TestOrangeAggregateCodexModelIDsMergesChain(t *testing.T) {
	const headID, tailID int64 = 9300, 9301
	head := orangeChainTestGroup(headID, service.PlatformOpenAI)
	tail := orangeChainTestGroup(tailID, service.PlatformOpenAI)
	tail.AllowImageGeneration = true
	h, apiKey := orangeChainTestHandler(t, head, tail, map[int64][]service.Account{
		headID: {{ID: 1, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Credentials: map[string]any{
			"base_url":      "https://head.example/v1",
			"model_mapping": map[string]any{"head-only-model": "gpt-5.6"},
		}}},
		tailID: {{ID: 2, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Credentials: map[string]any{
			"base_url":      "https://tail.example/v1",
			"model_mapping": map[string]any{"tail-only-model": "gpt-6", "gpt-image-1": "gpt-image-1"},
		}}},
	})

	modelIDs, ok := h.orangeAggregateCodexModelIDs(context.Background(), apiKey, "")
	require.True(t, ok)
	require.Contains(t, modelIDs, "head-only-model")
	require.Contains(t, modelIDs, "tail-only-model")
	require.Contains(t, modelIDs, "gpt-image-1", "链上允许生图的分组应把生图模型带进 Codex 清单")

	// 普通 Key（无链）不合并，调用方沿用单分组结果。
	plainHeadID := headID
	plain := &service.APIKey{ID: 2, GroupID: &plainHeadID, Group: head}
	_, ok = h.orangeAggregateCodexModelIDs(context.Background(), plain, "")
	require.False(t, ok)
}

func TestOrangeAggregateModelsUseEachGroupsChannelRestriction(t *testing.T) {
	const headID, tailID int64 = 9400, 9401
	head := orangeChainTestGroup(headID, service.PlatformOpenAI)
	tail := orangeChainTestGroup(tailID, service.PlatformOpenAI)
	accounts := &gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{
		headID: {{ID: 1, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Credentials: map[string]any{
			"base_url": "https://head.example/v1", "model_mapping": map[string]any{"head-model": "head-model", "tail-model": "tail-model", "head-blocked": "gpt-5.6"},
		}}},
		tailID: {{ID: 2, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Credentials: map[string]any{
			"base_url": "https://tail.example/v1", "model_mapping": map[string]any{"tail-model": "tail-model", "tail-blocked": "gpt-5.6"},
		}}},
	}}
	channels := service.NewChannelService(&poolAttemptFakeChannelRepo{
		channels: []service.Channel{
			{ID: 1, Status: service.StatusActive, GroupIDs: []int64{headID}, RestrictModels: true, ModelPricing: []service.ChannelModelPricing{{Platform: service.PlatformOpenAI, Models: []string{"head-model"}}}},
			{ID: 2, Status: service.StatusActive, GroupIDs: []int64{tailID}, RestrictModels: true, ModelPricing: []service.ChannelModelPricing{{Platform: service.PlatformOpenAI, Models: []string{"tail-model"}}}},
		},
		platforms: map[int64]string{headID: service.PlatformOpenAI, tailID: service.PlatformOpenAI},
	}, nil, nil, nil, nil)
	h := newGatewayModelsHandlerWithChannel(accounts, channels)
	apiKey := &service.APIKey{GroupID: &head.ID, Group: head, Groups: []*service.APIKeyGroupEntry{{Group: head, Priority: 1}, {Group: tail, Priority: 2}}}
	check := func(want []string) {
		t.Helper()
		for _, codex := range []bool{false, true} {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodGet, "/v1/models", nil)
			c.Set(string(middleware2.ContextKeyAPIKey), apiKey)
			if codex {
				h.CodexModels(c)
				require.Equal(t, http.StatusOK, rec.Code)
				require.ElementsMatch(t, want, codexHandlerManifestSlugs(t, rec))
			} else {
				h.Models(c)
				require.Equal(t, http.StatusOK, rec.Code)
				var response gatewayModelsResponseForTest
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
				require.NotNil(t, response.Data)
				require.ElementsMatch(t, want, modelIDsForTest(response.Data))
			}
		}
	}
	check([]string{"head-model", "tail-model"})
	head.ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{"head-blocked"}}
	tail.ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{"tail-blocked"}}
	check([]string{})
}

type orangeChainRoutes struct {
	service.CompositeModelRouteRepository
}

func (orangeChainRoutes) ListByGroup(_ context.Context, id int64, _ bool) ([]service.CompositeModelRoute, error) {
	alias, target := "head-route", "gpt-5.4"
	if id == 9501 {
		alias, target = "tail-route", "gpt-5.6"
	}
	route := service.CompositeModelRoute{
		ID: id, GroupID: id, PublicModel: alias, UpstreamModel: target, Enabled: true,
		MatchType: service.CompositeRouteMatchExact, TargetPlatform: service.PlatformOpenAI, Endpoint: service.CompositeRouteEndpointAny,
	}
	blocked := route
	blocked.ID += 100
	blocked.PublicModel, blocked.UpstreamModel = "blocked", "unpriced"
	return []service.CompositeModelRoute{route, blocked}, nil
}

func TestOrangeCompositeChainListsPricedRoutesAcrossGroups(t *testing.T) {
	head := orangeChainTestGroup(9500, service.PlatformComposite)
	tail := orangeChainTestGroup(9501, service.PlatformComposite)
	_, key := orangeChainTestHandler(t, head, tail, nil)
	channel := func(id int64, model string) service.Channel {
		return service.Channel{ID: id, Status: service.StatusActive, GroupIDs: []int64{id}, RestrictModels: true,
			ModelPricing: []service.ChannelModelPricing{{Platform: service.PlatformOpenAI, Models: []string{model}}}}
	}
	channels := service.NewChannelService(&poolAttemptFakeChannelRepo{
		channels:  []service.Channel{channel(head.ID, "gpt-5.4"), channel(tail.ID, "gpt-5.6")},
		platforms: map[int64]string{head.ID: head.Platform, tail.ID: tail.Platform},
	}, nil, nil, nil, nil)
	h := newGatewayModelsHandlerWithChannel(&gatewayModelsAccountRepoStub{}, channels, orangeChainRoutes{})
	get := func(model string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodGet, "/v1/models", nil)
		c.Set(string(middleware2.ContextKeyAPIKey), key)
		if model != "" {
			c.Params = gin.Params{{Key: "model", Value: model}}
		}
		h.Models(c)
		return rec
	}
	var list gatewayModelsResponseForTest
	require.NoError(t, json.Unmarshal(get("").Body.Bytes(), &list))
	require.Equal(t, []string{"head-route", "tail-route"}, modelIDsForTest(list.Data))
	require.Equal(t, http.StatusOK, get("tail-route").Code)
	require.Equal(t, http.StatusNotFound, get("blocked").Code)
}
