package repository

// Orange 特有：行锁、主分组（含解绑）、候选及模式共用一次事务。
import (
	"context"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

func (r *apiKeyRepository) OrangeAdminWithKeyLock(ctx context.Context, keyID int64, fn func(context.Context, service.APIKeyRepository, *service.APIKey) error) error {
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	txCtx := dbent.NewTxContext(ctx, tx)
	scoped := *r
	scoped.client, scoped.sql = tx.Client(), tx.Client()
	if err := orangeLockKeyChain(txCtx, scoped.sql, keyID); err != nil {
		return err
	}
	key, err := scoped.GetByID(txCtx, keyID)
	if err != nil {
		return err
	}
	if err := fn(txCtx, &scoped, key); err != nil {
		return err
	}
	return tx.Commit()
}

// 所有 Orange 链写入共用 api_keys 行锁，防止旧的清链/改模式路径越过管理员版本校验。
func orangeLockKeyChain(ctx context.Context, exec sqlExecutor, keyID int64) error {
	rows, err := exec.QueryContext(ctx, `SELECT id FROM api_keys WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, keyID)
	if err != nil {
		return err
	}
	found := rows.Next()
	readErr := rows.Err()
	closeErr := rows.Close()
	if readErr != nil {
		return readErr
	}
	if closeErr != nil {
		return closeErr
	}
	if !found {
		return service.ErrAPIKeyNotFound
	}
	return nil
}

func (r *apiKeyRepository) OrangeAdminSaveKeyChain(ctx context.Context, keyID int64, primary *int64, tail []int64, mode string) error {
	if dbent.TxFromContext(ctx) == nil {
		return service.ErrOrangeGroupChainUnavailable
	}
	exec := clientFromContext(ctx, r.client)
	result, err := exec.ExecContext(ctx, `UPDATE api_keys SET group_id = $1, updated_at = NOW() WHERE id = $2 AND deleted_at IS NULL`, primary, keyID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return service.ErrAPIKeyNotFound
	}
	if err := orangeReplaceGroupChainRows(ctx, exec, keyID, tail); err != nil {
		return err
	}
	return orangeUpsertGroupChainMode(ctx, exec, keyID, mode)
}
