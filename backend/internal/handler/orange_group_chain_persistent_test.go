//go:build unit

package handler

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// Orange 特有：同一别名在两组映射到不同模型时，首组的失败尝试不能决定最终用量档位。
func TestOrangeGroupChainPersistentUsage(t *testing.T) {
	const gpt63, gpt62 = "gpt-6.3-astra", "gpt-6.2-astra"
	for _, tc := range []struct {
		name, first, second, reasoning, want string
	}{
		{"disabled resolves on fallback", gpt62, gpt63, `{"effort":"disabled"}`, "persistent"},
		{"experimental resolves on fallback", gpt62, gpt63, `{"effort":"low","experimental":{"persistent":{}}}`, "persistent"},
		{"fallback keeps ordinary effort", gpt63, gpt62, `{"effort":"low","experimental":{"persistent":{}}}`, "low"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			accounts := &orangeRouteAccounts{grokCredentialHandlerRepo: &grokCredentialHandlerRepo{}}
			for i, model := range []string{tc.first, tc.second} {
				id := int64(i + 1)
				accounts.accounts = append(accounts.accounts, service.Account{
					ID: id, GroupIDs: []int64{id}, Platform: service.PlatformOpenAI,
					Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true,
					Credentials: map[string]any{"api_key": "test-only", "model_mapping": map[string]any{"public": model}},
				})
			}
			failure := &http.Response{
				StatusCode: http.StatusServiceUnavailable,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"error":{"message":"unavailable"}}`)),
			}
			const response = `{"id":"resp_chain","model":%q,"status":"completed","output":[],"usage":{"input_tokens":10,"output_tokens":1}}`
			success := &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": {"application/json"}},
				Body:       io.NopCloser(strings.NewReader(fmt.Sprintf(response, tc.second))),
			}
			upstream := newAstraProCapturedUpstream(failure, success)
			logs := &openAIWSUsageHandlerUsageLogRepoStub{created: make(chan *service.UsageLog, 2)}
			cfg := &config.Config{RunMode: config.RunModeStandard}
			cache := &orangeRouteBilling{}
			billing := service.NewBillingCacheService(cache, nil, cache, nil, cache, nil, cfg, nil)
			t.Cleanup(billing.Stop)
			gateway := service.NewOpenAIGatewayService(accounts, logs, &compatStreamUsageBillingRepo{}, nil, cache,
				nil, nil, cfg, nil, nil, service.NewBillingService(cfg, nil), nil, billing, upstream,
				&service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil)
			keys := service.NewAPIKeyService(nil, nil, nil, nil, nil, nil, cfg)
			h := NewOpenAIGatewayHandler(gateway, service.NewConcurrencyService(nil), billing, keys, nil, nil, nil, nil, cfg)
			c, rec := newAstraProFailoverContext(t, fmt.Sprintf(`{"model":"public","input":"hello","reasoning":%s}`, tc.reasoning))
			key := orangeHandlerTestAPIKey(orangeChainTestGroup(1, service.PlatformOpenAI), orangeChainTestGroup(2, service.PlatformOpenAI))
			key.User = &service.User{ID: 100, Status: service.StatusActive, Balance: 100}
			key.UserID = key.User.ID
			c.Set(string(middleware.ContextKeyAPIKey), key)
			ctx := context.WithValue(c.Request.Context(), ctxkey.Group, key.Group)
			c.Request = c.Request.WithContext(service.WithOrangeKeyGroupRouting(ctx, key))

			h.Responses(c)

			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			_, ids, bodies := upstream.snapshot()
			require.Equal(t, []int64{1, 2}, ids)
			require.Equal(t, tc.first, gjson.GetBytes(bodies[0], "model").String())
			require.Equal(t, tc.second, gjson.GetBytes(bodies[1], "model").String())
			require.Len(t, logs.created, 1)
			usage := <-logs.created
			require.NotNil(t, usage.GroupID)
			require.Equal(t, int64(2), *usage.GroupID)
			require.Equal(t, &tc.want, usage.RequestedReasoningEffort)
			require.Equal(t, &tc.want, usage.ReasoningEffort)
		})
	}
}
