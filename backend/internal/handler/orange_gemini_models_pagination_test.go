// Orange 特有：合并上游分页校验后，聚合目录与各组模型白名单仍须生效。
package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/gemini"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOrangeGeminiModelsPaginationPreservesAggregateCatalogue(t *testing.T) {
	for _, query := range []string{"", "?pageSize=1"} {
		t.Run(query, func(t *testing.T) {
			head := orangeChainTestGroup(9400, service.PlatformGemini)
			tail := orangeChainTestGroup(9401, service.PlatformGemini)
			head.ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{"gemini-head"}}
			tail.ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: []string{"gemini-tail"}}
			h, apiKey := orangeChainTestHandler(t, head, tail, map[int64][]service.Account{
				head.ID: {{ID: 1, Platform: service.PlatformGemini, Type: service.AccountTypeAPIKey, Credentials: map[string]any{
					"model_mapping": map[string]any{"gemini-head": "gemini-3.5-flash", "gemini-blocked": "gemini-3.5-flash"},
				}}},
				tail.ID: {{ID: 2, Platform: service.PlatformGemini, Type: service.AccountTypeAPIKey, Credentials: map[string]any{
					"model_mapping": map[string]any{"gemini-tail": "gemini-3.5-flash", "gemini-blocked": "gemini-3.5-flash"},
				}}},
			})

			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodGet, "/v1beta/models"+query, nil)
			c.Set(string(middleware.ContextKeyAPIKey), apiKey)
			h.GeminiV1BetaListModels(c)

			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			var response gemini.ModelsListResponse
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
			names := make([]string, 0, len(response.Models))
			for _, model := range response.Models {
				names = append(names, model.Name)
			}
			// 聚合目录是本地完整目录，不能重新套链首白名单或截断尾组模型。
			require.ElementsMatch(t, []string{"models/gemini-head", "models/gemini-tail"}, names)
		})
	}
}

func TestOrangeGeminiModelsRejectsInvalidPaginationBeforeAggregation(t *testing.T) {
	for _, query := range []string{"?pageSize=-1", "?pageSize=abc", "?pageToken=bad%00token"} {
		t.Run(query, func(t *testing.T) {
			head := orangeChainTestGroup(9500, service.PlatformGemini)
			tail := orangeChainTestGroup(9501, service.PlatformGemini)
			h, apiKey := orangeChainTestHandler(t, head, tail, nil)
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodGet, "/v1beta/models"+query, nil)
			c.Set(string(middleware.ContextKeyAPIKey), apiKey)
			h.GeminiV1BetaListModels(c)

			require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			require.Contains(t, rec.Body.String(), "error")
			require.NotContains(t, rec.Body.String(), "models/gemini")
		})
	}
}
