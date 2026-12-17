package service

import "context"

type orangeRefundDeductor interface {
	OrangeDeductRefund(context.Context, int64, float64) (float64, error)
}

func (s *PaymentService) orangeDeductBeforeRefund(ctx context.Context, p *RefundPlan) (float64, error) {
	if repo, ok := s.userRepo.(orangeRefundDeductor); ok && !p.Force {
		return repo.OrangeDeductRefund(ctx, p.Order.UserID, p.BalanceToDeduct)
	}
	return s.deductAvailableBalance(ctx, p.Order.UserID, p.BalanceToDeduct)
}
