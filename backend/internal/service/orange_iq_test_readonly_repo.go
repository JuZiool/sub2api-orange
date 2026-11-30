package service

import (
	"context"
	"time"
)

type orangeIQReadOnlyAccountRepository struct {
	AccountRepository
}

func (orangeIQReadOnlyAccountRepository) Create(context.Context, *Account) error        { return nil }
func (orangeIQReadOnlyAccountRepository) Update(context.Context, *Account) error        { return nil }
func (orangeIQReadOnlyAccountRepository) Delete(context.Context, int64) error           { return nil }
func (orangeIQReadOnlyAccountRepository) SetError(context.Context, int64, string) error { return nil }
func (orangeIQReadOnlyAccountRepository) ClearError(context.Context, int64) error       { return nil }
func (orangeIQReadOnlyAccountRepository) SetSchedulable(context.Context, int64, bool) error {
	return nil
}
func (orangeIQReadOnlyAccountRepository) BindGroups(context.Context, int64, []int64) error {
	return nil
}
func (orangeIQReadOnlyAccountRepository) UpdateLastUsed(context.Context, int64) error { return nil }
func (orangeIQReadOnlyAccountRepository) BatchUpdateLastUsed(context.Context, map[int64]time.Time) error {
	return nil
}
func (orangeIQReadOnlyAccountRepository) SetRateLimited(context.Context, int64, time.Time) error {
	return nil
}
func (orangeIQReadOnlyAccountRepository) SetModelRateLimit(context.Context, int64, string, time.Time, ...string) error {
	return nil
}
func (orangeIQReadOnlyAccountRepository) SetOverloaded(context.Context, int64, time.Time) error {
	return nil
}
func (orangeIQReadOnlyAccountRepository) SetTempUnschedulable(context.Context, int64, time.Time, string) error {
	return nil
}
func (orangeIQReadOnlyAccountRepository) ClearTempUnschedulable(context.Context, int64) error {
	return nil
}
func (orangeIQReadOnlyAccountRepository) ClearRateLimit(context.Context, int64) error { return nil }
func (orangeIQReadOnlyAccountRepository) ClearAntigravityQuotaScopes(context.Context, int64) error {
	return nil
}
func (orangeIQReadOnlyAccountRepository) ClearModelRateLimits(context.Context, int64) error {
	return nil
}
func (orangeIQReadOnlyAccountRepository) ClearModelRateLimit(context.Context, int64, string) error {
	return nil
}
func (orangeIQReadOnlyAccountRepository) UpdateSessionWindow(context.Context, int64, *time.Time, *time.Time, string) error {
	return nil
}
func (orangeIQReadOnlyAccountRepository) UpdateSessionWindowEnd(context.Context, int64, time.Time) error {
	return nil
}
func (orangeIQReadOnlyAccountRepository) UpdateExtra(context.Context, int64, map[string]any) error {
	return nil
}
func (orangeIQReadOnlyAccountRepository) BulkUpdate(context.Context, []int64, AccountBulkUpdate) (int64, error) {
	return 0, nil
}
func (orangeIQReadOnlyAccountRepository) IncrementQuotaUsed(context.Context, int64, float64) error {
	return nil
}
func (orangeIQReadOnlyAccountRepository) ResetQuotaUsedAndClearRateLimitCooldown(context.Context, int64) error {
	return nil
}
func (orangeIQReadOnlyAccountRepository) AutoPauseExpiredAccounts(context.Context, time.Time) (int64, error) {
	return 0, nil
}
