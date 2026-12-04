// Orange 特有：验证 Responses 入口合入上游 JSON 扫描优化后仍保留分组链生图准入。
package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOrangeResponsesImagePermissionGate(t *testing.T) {
	const imageBody = `{"model":"gpt-5.5","tools":[{"type":"image_generation"}],"input":"draw a cat"}`
	const passiveBody = `{"model":"gpt-5.5","tools":[{"type":"namespace","name":"image_gen","tools":[{"type":"function","name":"imagegen"}]}],"tool_choice":"auto","input":"write code"}`

	tests := []struct {
		name       string
		chain      bool
		headAllows bool
		tailAllows bool
		body       string
		wantStatus int
	}{
		{name: "链首禁用而尾组允许时通过权限门", chain: true, tailAllows: true, body: imageBody, wantStatus: http.StatusTooManyRequests},
		{name: "全链禁用时拒绝生图", chain: true, body: imageBody, wantStatus: http.StatusForbidden},
		{name: "普通密钥禁用时保持上游拒绝", body: imageBody, wantStatus: http.StatusForbidden},
		{name: "普通密钥允许时通过权限门", headAllows: true, body: imageBody, wantStatus: http.StatusTooManyRequests},
		{name: "被动声明不触发生图权限或并发限制", chain: true, body: passiveBody},
		{name: "非法JSON在生图准入前拒绝", chain: true, tailAllows: true, body: imageBody + "{", wantStatus: http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			head := orangeChainTestGroup(9701, service.PlatformOpenAI)
			tail := orangeChainTestGroup(9702, service.PlatformOpenAI)
			head.AllowImageGeneration = tt.headAllows
			tail.AllowImageGeneration = tt.tailAllows
			apiKey := &service.APIKey{ID: 9703, GroupID: &head.ID, Group: head}
			if tt.chain {
				apiKey = orangeHandlerTestAPIKey(head, tail)
			}
			apiKey.User = &service.User{ID: 9704, Status: service.StatusActive}

			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(tt.body))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Set(string(middleware2.ContextKeyAPIKey), apiKey)
			c.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: apiKey.User.ID, Concurrency: 1})

			h := &OpenAIGatewayHandler{
				gatewayService:      &service.OpenAIGatewayService{},
				billingCacheService: service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, &config.Config{RunMode: config.RunModeSimple}, nil),
				apiKeyService:       &service.APIKeyService{},
				concurrencyHelper:   &ConcurrencyHelper{concurrencyService: service.NewConcurrencyService(&helperConcurrencyCacheStub{userSeq: []bool{true}})},
				cfg: &config.Config{Gateway: config.GatewayConfig{ImageConcurrency: config.ImageConcurrencyConfig{
					Enabled: true, MaxConcurrentRequests: 1, OverflowMode: config.ImageConcurrencyOverflowModeReject,
				}}},
				imageLimiter: &imageConcurrencyLimiter{},
			}
			// 占满生图槽位，使通过权限门的真实生图请求稳定停在下一层 429，避免发起上游请求。
			release, acquired := h.acquireImageGenerationSlot(c, false)
			require.True(t, acquired)
			require.NotNil(t, release)
			defer release()

			h.Responses(c)

			if tt.wantStatus != 0 {
				require.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			} else {
				require.NotEqual(t, http.StatusForbidden, rec.Code, rec.Body.String())
				require.NotEqual(t, http.StatusTooManyRequests, rec.Code, rec.Body.String())
			}
			if tt.wantStatus == http.StatusForbidden {
				require.Contains(t, rec.Body.String(), service.ImageGenerationPermissionMessage())
			} else {
				require.NotContains(t, rec.Body.String(), service.ImageGenerationPermissionMessage())
			}
			if tt.wantStatus == http.StatusTooManyRequests {
				require.Contains(t, rec.Body.String(), "Image generation concurrency limit exceeded")
			} else {
				require.NotContains(t, rec.Body.String(), "Image generation concurrency limit exceeded")
			}
		})
	}
}
