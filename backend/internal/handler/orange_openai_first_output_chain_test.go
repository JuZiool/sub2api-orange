//go:build unit

package handler

import (
	"net/http"
	"testing"

	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

// Orange 特有：在共享账号池中，首组按配置换号两次，切组后仍能再次换号。
func TestOrangeGroupChainFirstOutputSwitchBudget(t *testing.T) {
	upstream := &firstOutputSwitchUpstream{recoverAt: 5}
	h := newFirstOutputSwitchLimitHandler(t, 2, upstream)
	c, rec := newFirstOutputSwitchLimitContext(t)
	head := orangeChainTestGroup(4244, service.PlatformOpenAI)
	tail := orangeChainTestGroup(4245, service.PlatformOpenAI)
	key := orangeHandlerTestAPIKey(head, tail)
	key.User = &service.User{ID: 444, Status: service.StatusActive}
	c.Set(string(middleware2.ContextKeyAPIKey), key)
	c.Request = c.Request.WithContext(service.WithOrangeKeyGroupRouting(c.Request.Context(), key))

	h.Responses(c)

	require.Equal(t, []int64{1, 2, 3, 1, 2}, upstream.callIDs())
	require.Equal(t, tail.ID, *key.GroupID)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), "response.completed")
	require.NotContains(t, rec.Body.String(), "response.failed")
}
