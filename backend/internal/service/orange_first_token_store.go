// Orange 特有：保持上游 UsageLogRepository 接口不变。
package service

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

type orangeFirstTokenStore interface {
	SaveOrangeFirstToken(context.Context, *UsageLog, *OrangeFirstTokenDetail) error
	GetOrangeFirstToken(context.Context, int64) (*OrangeFirstTokenDetail, error)
}

func orangeSaveFirstToken(repo UsageLogRepository, row *UsageLog, detail *OrangeFirstTokenDetail) {
	if detail == nil || row == nil || row.RequestID == "" || row.FirstTokenMs == nil || *row.FirstTokenMs != detail.FirstTokenMS {
		return
	}
	store, ok := repo.(orangeFirstTokenStore)
	if !ok {
		return
	}
	// 已在用量任务中。单次短超时，不占用原计费时间预算，也不触发计费重试。
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := store.SaveOrangeFirstToken(ctx, row, detail); err != nil {
		slog.Warn("orange.first_token.save_failed", "error", err)
	}
}

func (s *UsageService) OrangeFirstToken(ctx context.Context, id int64) (*OrangeFirstTokenDetail, error) {
	store, ok := s.usageRepo.(orangeFirstTokenStore)
	if !ok {
		return nil, errors.New("first token repository unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return store.GetOrangeFirstToken(ctx, id)
}
