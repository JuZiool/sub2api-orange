package service

import (
	"context"
	"errors"
)

// OrangeRefreshGroupChainRoute drops routing metadata from the previous chain
// group and resolves the same public model against the newly active group.
func (s *GatewayService) OrangeRefreshGroupChainRoute(ctx context.Context, group *Group, publicModel, endpoint string) (context.Context, CompositeRouteDecision, error) {
	if s == nil || ctx == nil || !IsGroupContextValid(group) {
		return ctx, CompositeRouteDecision{}, errors.New("invalid Orange group-chain route context")
	}
	ctx = WithoutCompositeRouteContext(ctx)
	ctx = s.withGroupContext(ctx, group)
	if group.Platform != PlatformComposite {
		return ctx, CompositeRouteDecision{}, nil
	}
	decision, ok, err := s.resolveCompositeRouteDecision(ctx, group, publicModel, endpoint)
	if err != nil {
		return ctx, CompositeRouteDecision{}, err
	}
	if !ok || !decision.Matched {
		return ctx, CompositeRouteDecision{}, errors.New("Orange chain group has no matching composite route")
	}
	return WithCompositeRouteDecision(ctx, decision), decision, nil
}
