package service

import (
	"context"
	"log/slog"
	"time"
)

// Orange 特有：组级 RPM 拒绝发生在选号之后，handler 看不到已被丢弃的临时绑定。
func (s *GatewayService) orangeRollbackRejectedSticky(ctx context.Context, groupID *int64, session string, sel *AccountSelectionResult) {
	if !sel.StickySessionBound() || sel.Account == nil || session == "" {
		return
	}
	if sel.EffectiveGroup != nil {
		groupID = &sel.EffectiveGroup.ID
	}
	var restore int64
	if sel.StickyInitialKnown() && !sel.StickySessionCleared() {
		restore = sel.StickyInitialAccountID()
	}
	rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.RollbackTentativeStickySession(rollbackCtx, groupID, session, sel.Account.ID, restore); err != nil {
		slog.WarnContext(ctx, "orange.rollback_rejected_sticky_failed", "group_id", derefGroupID(groupID), "account_id", sel.Account.ID, "error", err)
	}
}
