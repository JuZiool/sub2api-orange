package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOrangeCanvasChatOptIn(t *testing.T) {
	group := orangeChainTestGroup(1, service.PlatformOpenAI)
	h := &OpenAIGatewayHandler{}
	for _, tc := range []struct {
		model                 string
		marked, enabled, want bool
	}{
		{"gpt-5", false, false, true},
		{"nai-diffusion-5-full", false, false, true},
		{"nai-diffusion-5-full", true, false, false},
		{"nai-diffusion-5-full", true, true, true},
		{"gpt-5", true, true, false},
	} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		if tc.marked {
			c.Request.Header.Set(orangeCanvasHeader, "1")
		}
		group.AllowImageGeneration = tc.enabled
		_, ok := h.orangeCanvasChatSlot(c, &service.APIKey{Group: group}, tc.model)
		require.Equal(t, tc.want, ok)
		require.Empty(t, c.GetHeader(orangeCanvasHeader))
		if !ok {
			require.Equal(t, http.StatusForbidden, rec.Code)
		}
	}
}

func TestOrangeCanvasCatalogSkipsDisabledGroups(t *testing.T) {
	head := orangeChainTestGroup(1, service.PlatformOpenAI)
	tail := orangeChainTestGroup(2, service.PlatformOpenAI)
	tail.AllowImageGeneration = true
	account := func(id int64, name string) service.Account {
		return service.Account{ID: id, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Credentials: map[string]any{"model_mapping": map[string]any{name: name}}}
	}
	h, key := orangeChainTestHandler(t, head, tail, map[int64][]service.Account{
		1: {account(1, "nai-diffusion-5-full")},
		2: {account(2, "gemini-nano-banana-3")},
	})
	ids, ok := h.orangeAggregateModels(t.Context(), key, service.PlatformOpenAI, true)
	require.True(t, ok)
	require.Equal(t, []string{"gemini-nano-banana-3"}, ids)
	ordinary, _ := h.orangeAggregateAvailableModels(t.Context(), key, service.PlatformOpenAI)
	require.Contains(t, ordinary, "nai-diffusion-5-full")
}
