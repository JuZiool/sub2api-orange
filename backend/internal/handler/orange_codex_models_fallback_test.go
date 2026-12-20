// Orange 特有：上游目录失效时，Codex 回退目录须保留分组链模型与最终 ETag。
package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type orangeCodexFallbackAccountRepo struct {
	codexModelsFailoverAccountRepo
	byGroup map[int64][]service.Account
}

func (r orangeCodexFallbackAccountRepo) ListSchedulableByGroupID(_ context.Context, groupID int64) ([]service.Account, error) {
	return append([]service.Account(nil), r.byGroup[groupID]...), nil
}

func (r orangeCodexFallbackAccountRepo) ListByGroup(ctx context.Context, groupID int64) ([]service.Account, error) {
	return r.ListSchedulableByGroupID(ctx, groupID)
}

func (r orangeCodexFallbackAccountRepo) ListModelAvailabilityCandidates(ctx context.Context, groupID *int64, _ []string, _ bool) ([]service.Account, error) {
	if groupID == nil {
		return nil, nil
	}
	return r.ListSchedulableByGroupID(ctx, *groupID)
}

func newOrangeCodexFallbackHandler(t *testing.T) (*OpenAIGatewayHandler, *service.APIKey, *codexModelsFailoverHTTPUpstream) {
	t.Helper()
	return newOrangeCodexCatalogHandler(t, false)
}

func newOrangeCodexCatalogHandler(t *testing.T, configured bool) (*OpenAIGatewayHandler, *service.APIKey, *codexModelsFailoverHTTPUpstream) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	head := orangeChainTestGroup(9400, service.PlatformOpenAI)
	tail := orangeChainTestGroup(9401, service.PlatformOpenAI)
	headAccount := service.Account{
		ID: 1, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
		Status: service.StatusActive, Schedulable: true, Concurrency: 1,
		Credentials: map[string]any{"api_key": "sk-head", "base_url": "https://head.example/v1"},
	}
	if configured {
		headAccount.Credentials["model_mapping"] = map[string]any{"orange-head": "gpt-5.6"}
	}
	tailAccount := service.Account{
		ID: 2, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
		Status: service.StatusActive, Schedulable: true, Concurrency: 1,
		Credentials: map[string]any{
			"api_key": "sk-tail", "base_url": "https://tail.example/v1",
			"model_mapping": map[string]any{"orange-tail-only": "gpt-5.6"},
		},
	}
	repo := orangeCodexFallbackAccountRepo{
		codexModelsFailoverAccountRepo: codexModelsFailoverAccountRepo{accounts: []service.Account{headAccount}},
		byGroup:                        map[int64][]service.Account{head.ID: {headAccount}, tail.ID: {tailAccount}},
	}
	upstream := &codexModelsFailoverHTTPUpstream{firstStatus: http.StatusServiceUnavailable}
	gatewayService := service.NewOpenAIGatewayService(
		repo, nil, nil, nil, nil, nil, nil, &config.Config{RunMode: config.RunModeSimple},
		nil, nil, nil, nil, nil, upstream, nil, nil, nil, nil, nil, nil, nil, nil,
	)
	apiKey := &service.APIKey{
		ID: 1, GroupID: &head.ID, Group: head,
		Groups: []*service.APIKeyGroupEntry{{Group: head, Priority: 1}, {Group: tail, Priority: 2}},
	}
	return &OpenAIGatewayHandler{gatewayService: gatewayService, maxAccountSwitches: 1}, apiKey, upstream
}

func performOrangeCodexFallbackRequest(t *testing.T, h *OpenAIGatewayHandler, apiKey *service.APIKey, etag string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/models?client_version=0.144.0", nil)
	if etag != "" {
		c.Request.Header.Set("If-None-Match", etag)
	}
	c.Set(string(middleware2.ContextKeyAPIKey), apiKey)
	h.CodexModels(c)
	return recorder
}

func TestOrangeCodexFallbackIncludesChainModelsAndRevalidatesFinalETag(t *testing.T) {
	h, apiKey, upstream := newOrangeCodexFallbackHandler(t)
	first := performOrangeCodexFallbackRequest(t, h, apiKey, "")
	require.Equal(t, http.StatusOK, first.Code, first.Body.String())
	require.NotEmpty(t, upstream.calls(), "必须实际尝试上游目录，才能覆盖回退挂载点")
	require.Contains(t, codexHandlerManifestSlugs(t, first), "orange-tail-only")
	etag := first.Header().Get("ETag")
	require.Equal(t, service.CodexModelsManifestETag(first.Body.Bytes()), etag)

	second := performOrangeCodexFallbackRequest(t, h, apiKey, etag)
	require.Equal(t, http.StatusNotModified, second.Code, second.Body.String())
	require.Equal(t, etag, second.Header().Get("ETag"))
	require.Empty(t, second.Body.Bytes())
}

func TestOrangeCodexFallbackHeadETagDoesNotHideTailModels(t *testing.T) {
	h, apiKey, _ := newOrangeCodexFallbackHandler(t)
	plain := &service.APIKey{ID: 2, GroupID: apiKey.GroupID, Group: apiKey.Group}
	head := performOrangeCodexFallbackRequest(t, h, plain, "")
	require.Equal(t, http.StatusOK, head.Code, head.Body.String())
	require.NotContains(t, codexHandlerManifestSlugs(t, head), "orange-tail-only")
	headETag := head.Header().Get("ETag")
	require.NotEmpty(t, headETag)

	chain := performOrangeCodexFallbackRequest(t, h, apiKey, headETag)
	require.Equal(t, http.StatusOK, chain.Code, chain.Body.String())
	require.Contains(t, codexHandlerManifestSlugs(t, chain), "orange-tail-only")
	require.NotEqual(t, headETag, chain.Header().Get("ETag"))
	require.Equal(t, service.CodexModelsManifestETag(chain.Body.Bytes()), chain.Header().Get("ETag"))
}

func TestOrangeConfiguredCodexChecksETagAfterMergingTail(t *testing.T) {
	h, key, upstream := newOrangeCodexCatalogHandler(t, true)
	tail := key.Groups[1].Group
	tail.ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{"other"}}
	initial := performOrangeCodexFallbackRequest(t, h, key, "")
	require.Equal(t, http.StatusOK, initial.Code)
	require.Equal(t, []string{"orange-head"}, codexHandlerManifestSlugs(t, initial))
	tag := initial.Header().Get("ETag")
	require.NotEmpty(t, tag)
	require.Equal(t, http.StatusNotModified, performOrangeCodexFallbackRequest(t, h, key, tag).Code)
	tail.ModelAllowlist = service.GroupModelAllowlist{}
	updated := performOrangeCodexFallbackRequest(t, h, key, tag)
	require.Equal(t, http.StatusOK, updated.Code)
	require.Contains(t, codexHandlerManifestSlugs(t, updated), "orange-tail-only")
	require.NotEqual(t, tag, updated.Header().Get("ETag"))
	require.Equal(t, http.StatusNotModified, performOrangeCodexFallbackRequest(t, h, key, updated.Header().Get("ETag")).Code)
	require.Empty(t, upstream.calls())
}

func TestOrangeCodexFallbackPlainKeyPreservesUpstreamConditionalResponse(t *testing.T) {
	h, apiKey, upstream := newOrangeCodexFallbackHandler(t)
	plain := &service.APIKey{ID: 2, GroupID: apiKey.GroupID, Group: apiKey.Group}
	first := performOrangeCodexFallbackRequest(t, h, plain, "")
	require.Equal(t, http.StatusOK, first.Code, first.Body.String())
	require.NotEmpty(t, upstream.calls())
	require.NotContains(t, codexHandlerManifestSlugs(t, first), "orange-tail-only")
	etag := first.Header().Get("ETag")
	require.Equal(t, service.CodexModelsManifestETag(first.Body.Bytes()), etag)

	second := performOrangeCodexFallbackRequest(t, h, plain, etag)
	require.Equal(t, http.StatusNotModified, second.Code, second.Body.String())
	require.Equal(t, etag, second.Header().Get("ETag"))
	require.Empty(t, second.Body.Bytes())
}

func TestOrangeCodexFallbackUnchangedChainRevalidatesETag(t *testing.T) {
	h, apiKey, _ := newOrangeCodexFallbackHandler(t)
	// 固定账号目录不额外拉取，后续分组没有条目追加时也应保留 304 语义。
	apiKey.Groups[1].Group.CodexModelsManifestConfig.Enabled = true
	first := performOrangeCodexFallbackRequest(t, h, apiKey, "")
	require.Equal(t, http.StatusOK, first.Code, first.Body.String())
	require.NotContains(t, codexHandlerManifestSlugs(t, first), "orange-tail-only")
	etag := first.Header().Get("ETag")
	require.Equal(t, service.CodexModelsManifestETag(first.Body.Bytes()), etag)

	second := performOrangeCodexFallbackRequest(t, h, apiKey, etag)
	require.Equal(t, http.StatusNotModified, second.Code, second.Body.String())
	require.Equal(t, etag, second.Header().Get("ETag"))
	require.Empty(t, second.Body.Bytes())
}
