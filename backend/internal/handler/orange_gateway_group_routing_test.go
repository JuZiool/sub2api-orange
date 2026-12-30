//go:build unit

package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// Orange 特有：从真实鉴权开始，检查调度顺序、实际转发内容和扣费命令。
type orangeRouteKeys struct {
	service.APIKeyRepository
	groups []*service.Group
}

const orangeRouteKeyID = 819300

func (r *orangeRouteKeys) GetByKeyForAuth(context.Context, string) (*service.APIKey, error) {
	return &service.APIKey{ID: orangeRouteKeyID, UserID: 70, Status: service.StatusActive, GroupID: &r.groups[0].ID, Group: r.groups[0],
		User: &service.User{ID: 70, Status: service.StatusActive, Balance: 100, RPMLimit: 20}}, nil
}
func (*orangeRouteKeys) UpdateLastUsed(context.Context, int64, time.Time) error { return nil }
func (r *orangeRouteKeys) OrangeLoadGroupChains(context.Context, []int64) (map[int64][]service.OrangeGroupChainMember, error) {
	var tail []service.OrangeGroupChainMember
	for i, g := range r.groups[1:] {
		tail = append(tail, service.OrangeGroupChainMember{GroupID: g.ID, Priority: i + 1})
	}
	return map[int64][]service.OrangeGroupChainMember{orangeRouteKeyID: tail}, nil
}
func (*orangeRouteKeys) OrangeLoadGroupChainModes(context.Context, []int64) (map[int64]string, error) {
	return nil, nil
}
func (*orangeRouteKeys) OrangeReplaceGroupChain(context.Context, int64, []int64) error {
	panic("unexpected write")
}
func (*orangeRouteKeys) OrangeReplaceGroupChainAndPrimary(context.Context, int64, int64, []int64, string) error {
	panic("unexpected write")
}
func (*orangeRouteKeys) OrangeSetGroupChainMode(context.Context, int64, string) error {
	panic("unexpected write")
}
func (*orangeRouteKeys) OrangeListAPIKeyIDsByChainGroup(context.Context, int64) ([]int64, error) {
	return nil, nil
}

type orangeRouteGroups struct {
	service.GroupRepository
	groups []*service.Group
}

func (r *orangeRouteGroups) GetByIDLite(_ context.Context, id int64) (*service.Group, error) {
	return r.groups[id-1], nil
}

type orangeRouteAccounts struct {
	*grokCredentialHandlerRepo
	selected []int64
}

func (r *orangeRouteAccounts) ListSchedulableByGroupIDAndPlatform(ctx context.Context, id int64, platform string) ([]service.Account, error) {
	r.selected = append(r.selected, id)
	accounts, _ := r.ListSchedulableByPlatform(ctx, platform)
	for _, a := range accounts {
		if a.ID == id {
			return []service.Account{a}, nil
		}
	}
	return nil, nil
}

type orangeRouteBilling struct {
	service.BillingCache
	service.UserRPMCache
	service.UserSubscriptionRepository
	missing, limited, exhausted int64
	global                      int
	rpm                         []int64
}

func (*orangeRouteBilling) GetUserBalance(context.Context, int64) (float64, error)  { return 100, nil }
func (*orangeRouteBilling) DeductUserBalance(context.Context, int64, float64) error { return nil }
func (*orangeRouteBilling) GetUserPlatformQuotaCache(context.Context, int64, string) (*service.UserPlatformQuotaCacheEntry, bool, error) {
	return nil, true, nil
}
func (*orangeRouteBilling) UpdateSubscriptionUsage(context.Context, int64, int64, float64) error {
	return nil
}
func (r *orangeRouteBilling) GetSubscriptionCache(_ context.Context, _, groupID int64) (*service.SubscriptionCacheData, error) {
	data := &service.SubscriptionCacheData{Status: service.SubscriptionStatusActive, ExpiresAt: time.Now().Add(time.Hour)}
	if groupID == r.exhausted {
		data.DailyUsage = 10
	}
	return data, nil
}
func (r *orangeRouteBilling) GetActiveByUserIDAndGroupID(_ context.Context, user, id int64) (*service.UserSubscription, error) {
	if id == r.missing {
		return nil, service.ErrSubscriptionNotFound
	}
	now := time.Now()
	return &service.UserSubscription{ID: 100 + id, UserID: user, GroupID: id, Status: service.SubscriptionStatusActive, ExpiresAt: now.Add(time.Hour), DailyWindowStart: &now, WeeklyWindowStart: &now, MonthlyWindowStart: &now}, nil
}
func (r *orangeRouteBilling) IncrementUserRPM(context.Context, int64) (int, error) {
	r.global++
	return r.global, nil
}
func (r *orangeRouteBilling) IncrementUserGroupRPM(_ context.Context, _, id int64) (int, error) {
	r.rpm = append(r.rpm, id)
	if r.limited == id {
		return 10, nil
	}
	return 1, nil
}

func TestOrangeGroupChainResponses(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, allowed, accounts     string
		statuses                    []int
		expected                    []int64
		subscription, mapping       bool
		sharedStream                bool
		missing, limited, exhausted int64
		httpStatus                  int
		endpoint                    string
	}{
		{name: "chat maps fallback", allowed: "11", accounts: "01", mapping: true, expected: []int64{2}, endpoint: "/v1/chat/completions"},
		{name: "messages maps fallback", allowed: "11", accounts: "01", mapping: true, expected: []int64{2}, endpoint: "/v1/messages"},
		{name: "cached primary limit", allowed: "11", accounts: "11", subscription: true, exhausted: 1, mapping: true, expected: []int64{2}},
		{name: "cached fallback limit", allowed: "11", accounts: "01", subscription: true, exhausted: 2, httpStatus: 429},
		{name: "subscription after 503", allowed: "11", accounts: "11", statuses: []int{503}, subscription: true, expected: []int64{1, 2}},
		{name: "subscription preselect", allowed: "01", accounts: "11", subscription: true, expected: []int64{2}},
		{name: "primary RPM denied", allowed: "11", accounts: "11", limited: 1, expected: []int64{2}},
		{name: "all groups deny model", allowed: "00", accounts: "11", httpStatus: 404},
		{name: "prefer primary", allowed: "11", accounts: "11", expected: []int64{1}},
		{name: "no account skips forbidden model", allowed: "101", accounts: "011", expected: []int64{3}},
		{name: "no matching account never goes back", allowed: "001", accounts: "000"},
		{name: "upstream fault skips forbidden group", allowed: "101", accounts: "111", statuses: []int{503}, expected: []int64{1, 3}},
		{name: "two faults advance once each", allowed: "1101", accounts: "1111", statuses: []int{503, 503}, expected: []int64{1, 2, 4}},
		{name: "403 stays in group", allowed: "11", accounts: "11", statuses: []int{403}, expected: []int64{1}},
		{name: "429 stays in group", allowed: "11", accounts: "11", statuses: []int{429}, expected: []int64{1}},
		{name: "missing subscription", allowed: "11", accounts: "01", subscription: true, missing: 2},
		{name: "active subscription owns billing", allowed: "11", accounts: "01", subscription: true, expected: []int64{2}},
		{name: "skip expired primary", allowed: "11", accounts: "11", subscription: true, missing: 1, expected: []int64{2}},
		{name: "group RPM denied", allowed: "01", accounts: "11", limited: 2, httpStatus: 429},
		{name: "skip denied RPM", allowed: "111", accounts: "011", limited: 2, expected: []int64{3}},
		{name: "remap after empty group", allowed: "11", accounts: "01", mapping: true, expected: []int64{2}},
		{name: "remap after failure", allowed: "11", accounts: "11", mapping: true, statuses: []int{503}, expected: []int64{1, 2}},
		{name: "shared stream remaps and bills fallback after 503", allowed: "11", accounts: "11", mapping: true, subscription: true, sharedStream: true, statuses: []int{503}, expected: []int64{1, 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service.InvalidateOrangeGroupChainCache(orangeRouteKeyID)
			t.Cleanup(func() { service.InvalidateOrangeGroupChainCache(orangeRouteKeyID) })
			cfg := &config.Config{RunMode: config.RunModeStandard}
			cfg.Gateway.ResponsesBodySharing = tc.sharedStream
			groups := make([]*service.Group, len(tc.allowed))
			accounts := &orangeRouteAccounts{grokCredentialHandlerRepo: &grokCredentialHandlerRepo{}}
			for i := range groups {
				id := int64(i + 1)
				model := "gpt-5.1"
				if tc.allowed[i] == '0' {
					model = "disabled-model"
				}
				group := &service.Group{ID: id, Hydrated: true, Status: service.StatusActive, Platform: service.PlatformOpenAI, RateMultiplier: float64(id), RPMLimit: 2, SubscriptionType: service.SubscriptionTypeStandard, ModelAllowlist: service.GroupModelAllowlist{Enabled: true, Models: []string{model}}}
				group.AllowMessagesDispatch = true
				if tc.subscription {
					group.SubscriptionType = service.SubscriptionTypeSubscription
					limit := 10.0
					group.DailyLimitUSD = &limit
				}
				groups[i] = group
				if tc.accounts[i] == '1' {
					accounts.accounts = append(accounts.accounts, service.Account{ID: id, Name: "account", Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, Credentials: map[string]any{"api_key": "test-only"}, GroupIDs: []int64{id}})
				}
			}
			var answers []*http.Response
			for _, status := range tc.statuses {
				resp := astra403()
				resp.StatusCode = status
				if status == 429 {
					resp.Header.Set("Retry-After", "60")
				}
				answers = append(answers, resp)
			}
			success := astra200()
			if tc.sharedStream || tc.endpoint == "/v1/chat/completions" || tc.endpoint == "/v1/messages" {
				success = openAIResponsesSSEOKResponse("gpt-5.4")
			}
			upstream := newAstraProCapturedUpstream(append(answers, success)...)
			var channels *service.ChannelService
			if tc.mapping {
				repo := &poolAttemptFakeChannelRepo{platforms: map[int64]string{1: service.PlatformOpenAI, 2: service.PlatformOpenAI}}
				for i, mapped := range []string{"gpt-5.2", "gpt-5.4"} {
					id := int64(i + 1)
					repo.channels = append(repo.channels, service.Channel{ID: id, Status: service.StatusActive, GroupIDs: []int64{id}, ModelMapping: map[string]map[string]string{service.PlatformOpenAI: {"gpt-5.1": mapped}}})
				}
				channels = service.NewChannelService(repo, nil, nil, nil, nil)
			}
			cache := &orangeRouteBilling{missing: tc.missing, limited: tc.limited, exhausted: tc.exhausted}
			billing := service.NewBillingCacheService(cache, nil, cache, nil, cache, nil, cfg, nil)
			t.Cleanup(billing.Stop)
			keys := service.NewAPIKeyService(&orangeRouteKeys{groups: groups}, nil, &orangeRouteGroups{groups: groups}, cache, nil, nil, cfg)
			subs := service.NewSubscriptionService(nil, cache, billing, nil, cfg)
			t.Cleanup(subs.Stop)
			logs := &openAIWSUsageHandlerUsageLogRepoStub{created: make(chan *service.UsageLog, 4)}
			charges := &compatStreamUsageBillingRepo{}
			gateway := service.NewOpenAIGatewayService(accounts, logs, charges, nil, cache, nil, nil, cfg, nil, nil, service.NewBillingService(cfg, nil), nil, billing, upstream, service.NewDeferredService(accounts, nil, time.Minute), nil, nil, nil, channels, nil, nil, nil)
			h := NewOpenAIGatewayHandler(gateway, service.NewConcurrencyService(nil), billing, keys, nil, nil, nil, nil, cfg)
			h.maxAccountSwitches = 3
			engine := gin.New()
			path, handler := tc.endpoint, h.Responses
			body := `{"model":"gpt-5.1","input":"hello","stream":false}`
			var sharedInput string
			switch path {
			case "/v1/chat/completions", "/v1/messages":
				handler = h.ChatCompletions
				if path == "/v1/messages" {
					handler = h.Messages
				}
				body = `{"model":"gpt-5.1","messages":[{"role":"user","content":"hello"}],"max_tokens":40,"stream":false}`
			default:
				path = "/v1/responses"
				if tc.sharedStream {
					// 无工具时，账号转发会删掉 parallel_tool_calls，产生与渠道基准不同的 >512 KiB 转发体。
					sharedInput = strings.Repeat("orange-context-", 40<<10) + "end"
					body = `{"model":"gpt-5.1","stream":true,"parallel_tool_calls":true,"input":"` + sharedInput + `"}`
				}
			}
			engine.POST(path, gin.HandlerFunc(middleware.NewAPIKeyAuthMiddleware(keys, subs, cfg)), middleware.GroupModelAllowlist(), handler)
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer test-orange-chain")
			engine.ServeHTTP(rec, req)
			_, ids, bodies := upstream.snapshot()
			require.Equal(t, tc.expected, ids, "HTTP %d: %s, selected=%v", rec.Code, rec.Body.String(), accounts.selected)
			if tc.httpStatus != 0 {
				require.Equal(t, tc.httpStatus, rec.Code, rec.Body.String())
			}
			if tc.httpStatus == 404 {
				require.Zero(t, cache.global)
				return
			}
			require.Equal(t, 1, cache.global)
			if tc.allowed == "001" {
				require.Equal(t, []int64{3}, accounts.selected)
			}
			if tc.limited != 0 {
				require.Equal(t, tc.limited, cache.rpm[0])
			}
			if tc.mapping {
				require.Equal(t, "gpt-5.4", gjson.GetBytes(bodies[len(bodies)-1], "model").String())
			}
			if tc.sharedStream {
				require.Equal(t, "gpt-5.2", gjson.GetBytes(bodies[0], "model").String())
				for i, sent := range bodies {
					require.True(t, gjson.ValidBytes(sent))
					require.True(t, gjson.GetBytes(sent, "stream").Bool())
					require.False(t, gjson.GetBytes(sent, "parallel_tool_calls").Exists())
					require.True(t, gjson.GetBytes(sent, "input").String() == sharedInput, "attempt %d changed input", i+1)
				}
				require.Contains(t, rec.Body.String(), "response.completed")
			}
			if len(tc.expected) <= len(tc.statuses) {
				require.GreaterOrEqual(t, rec.Code, 400)
				return
			}
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			require.Equal(t, ids[len(ids)-1], cache.rpm[len(cache.rpm)-1])
			if tc.subscription {
				require.Len(t, charges.commands, 1)
				require.Equal(t, int64(102), *charges.commands[0].SubscriptionID)
				require.Positive(t, charges.commands[0].SubscriptionCost)
				select {
				case log := <-logs.created:
					require.Equal(t, int64(2), *log.GroupID)
					require.Equal(t, int64(102), *log.SubscriptionID)
					require.Equal(t, 2.0, log.RateMultiplier)
					if tc.sharedStream {
						require.Equal(t, service.HashUsageRequestPayload([]byte(body)), charges.commands[0].RequestPayloadHash)
						require.Equal(t, int64(2), log.AccountID)
						require.True(t, log.Stream)
						require.NotNil(t, log.FirstTokenMs)
						require.Equal(t, 5, log.InputTokens)
						require.Equal(t, 3, log.OutputTokens)
					}
					if tc.mapping {
						require.NotNil(t, log.ChannelID)
						require.Equal(t, int64(2), *log.ChannelID)
					}
				default:
					t.Fatal("missing usage log")
				}
			}
		})
	}
}

func (*orangeRouteBilling) IncrUserPlatformQuotaUsageCache(context.Context, int64, string, float64, time.Duration, bool) error {
	return nil
}
