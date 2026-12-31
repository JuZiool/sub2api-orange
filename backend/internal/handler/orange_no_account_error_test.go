//go:build unit

package handler

import (
	"context"
	"net/http"
	"strconv"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

// Orange 特有：合成池重试传入的选号上下文可能与 Gin 请求不同，切组限流仍应保留。
func TestOrangeNoAccountAdmissionUsesSelectionContext(t *testing.T) {
	tail := orangeHandlerTestGroup(2)
	key := orangeHandlerTestAPIKey(orangeHandlerTestGroup(1), tail)
	ctx := service.WithOrangeKeyGroupRouting(context.Background(), key)
	service.OrangeBindGroupRoute(ctx, "model", false, func(ctx context.Context, _ *service.APIKey) (context.Context, string, error) {
		return ctx, "", service.ErrGroupRPMExceeded
	})
	require.True(t, service.ActivateOrangeChainGroupForRequest(ctx, key, tail))
	_, err := new(service.GatewayService).SelectAccountForModelWithExclusions(ctx, key.GroupID, "", "model", nil)
	require.ErrorIs(t, err, service.ErrGroupRPMExceeded)

	c := newTestGinContextWithRequest()
	diag := &fakeDiagnoser{}
	cls := classifyNoAccountErrorWithContext(c, ctx, diag, key, "model", "model", service.PlatformAnthropic)
	require.Equal(t, http.StatusTooManyRequests, cls.Status)
	require.Equal(t, "rate_limit_exceeded", cls.ErrType)
	require.Positive(t, cls.RetryAfterSeconds)
	require.Equal(t, strconv.Itoa(cls.RetryAfterSeconds), c.Writer.Header().Get("Retry-After"))
	require.Empty(t, diag.calls)

	plain := newTestGinContextWithRequest()
	cls = classifyNoAccountErrorFromGin(plain, diag, key, "model", "model", service.PlatformAnthropic)
	require.Equal(t, http.StatusServiceUnavailable, cls.Status)
	require.Empty(t, plain.Writer.Header().Get("Retry-After"))
	require.Len(t, diag.calls, 1)
}
