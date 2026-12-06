package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/stretchr/testify/require"
)

func TestOrangeRefreshGroupChainRouteReplacesPreviousCompositeDecision(t *testing.T) {
	resolver := NewCompositeRouteResolver(compositeRouteRepoStub{routes: []CompositeModelRoute{{
		ID: 2, GroupID: 22, PublicModel: "public-model", MatchType: CompositeRouteMatchExact,
		TargetPlatform: PlatformOpenAI, UpstreamModel: "new-upstream-model", Endpoint: CompositeRouteEndpointResponses, Enabled: true,
	}}})
	gateway := &GatewayService{compositeResolver: resolver}
	oldGroup := &Group{ID: 11, Platform: PlatformComposite, Status: "active", Hydrated: true}
	newGroup := &Group{ID: 22, Platform: PlatformComposite, Status: "active", Hydrated: true}
	ctx := context.WithValue(context.Background(), ctxkey.Group, oldGroup)
	ctx = WithCompositeRouteDecision(ctx, CompositeRouteDecision{
		Matched: true, GroupID: oldGroup.ID, PublicModel: "public-model", TargetPlatform: PlatformGemini,
		UpstreamModel: "stale-upstream-model", Endpoint: CompositeRouteEndpointResponses,
	})

	refreshed, decision, err := gateway.OrangeRefreshGroupChainRoute(ctx, newGroup, "public-model", CompositeRouteEndpointResponses)

	require.NoError(t, err)
	require.Equal(t, PlatformOpenAI, decision.TargetPlatform)
	require.Equal(t, "new-upstream-model", decision.UpstreamModel)
	gotGroup, ok := refreshed.Value(ctxkey.Group).(*Group)
	require.True(t, ok)
	require.Same(t, newGroup, gotGroup)
	platform, ok := ResolvedTargetPlatformFromContext(refreshed)
	require.True(t, ok)
	require.Equal(t, PlatformOpenAI, platform)
}
