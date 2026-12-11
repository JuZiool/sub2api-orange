package repository

// Orange 特有：真实仓储事务边界，覆盖解绑、模式失败回滚与旧写入口行锁。
import (
	"context"
	"errors"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func orangeAdminSQLFixture(t *testing.T) (*apiKeyRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	t.Cleanup(func() { _ = client.Close() })
	return newAPIKeyRepositoryWithSQL(client, db), mock
}

func TestOrangeAdminSQLSaveRequiresTransaction(t *testing.T) {
	repo, mock := orangeAdminSQLFixture(t)
	require.ErrorIs(t, repo.OrangeAdminSaveKeyChain(context.Background(), 7, nil, nil, ""), service.ErrOrangeGroupChainUnavailable)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestOrangeAdminSQLSaveAtomic(t *testing.T) {
	for _, kind := range []string{"unbind", "aggregate", "mode failure", "authorization rollback"} {
		t.Run(kind, func(t *testing.T) {
			repo, mock := orangeAdminSQLFixture(t)
			mock.ExpectBegin()
			tx, err := repo.client.Tx(context.Background())
			require.NoError(t, err)
			ctx := dbent.NewTxContext(context.Background(), tx)
			var primary *int64
			var tail []int64
			mode := ""
			if kind != "unbind" {
				id := int64(1)
				primary, tail, mode = &id, []int64{2}, "aggregate"
			}
			if kind == "authorization rollback" {
				mock.ExpectExec(`INSERT INTO "user_allowed_groups"`).WithArgs(sqlmock.AnyArg(), int64(77), int64(1)).WillReturnResult(sqlmock.NewResult(0, 1))
				users := &userRepository{client: repo.client}
				require.NoError(t, users.AddGroupToAllowedGroups(ctx, 77, 1))
			}
			mock.ExpectExec(`UPDATE api_keys SET group_id`).WithArgs(primary, int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectExec(`DELETE FROM orange_api_key_group_chain WHERE`).WithArgs(int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
			if kind == "unbind" {
				mock.ExpectExec(`DELETE FROM orange_api_key_group_chain_meta`).WithArgs(int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
			} else {
				mock.ExpectExec(`INSERT INTO orange_api_key_group_chain \(`).WithArgs(int64(7), int64(2), 1).WillReturnResult(sqlmock.NewResult(0, 1))
				expected := mock.ExpectExec(`INSERT INTO orange_api_key_group_chain_meta`).WithArgs(int64(7), "aggregate")
				if kind == "aggregate" {
					expected.WillReturnResult(sqlmock.NewResult(0, 1))
				} else {
					expected.WillReturnError(errors.New("mode write failed"))
				}
			}
			err = repo.OrangeAdminSaveKeyChain(ctx, 7, primary, tail, mode)
			if kind == "mode failure" || kind == "authorization rollback" {
				require.ErrorContains(t, err, "mode write failed")
				mock.ExpectRollback()
				require.NoError(t, tx.Rollback())
			} else {
				require.NoError(t, err)
				mock.ExpectCommit()
				require.NoError(t, tx.Commit())
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestOrangeAdminSQLMissingKeyStopsAllWriters(t *testing.T) {
	for _, kind := range []string{"admin", "clear", "mode"} {
		t.Run(kind, func(t *testing.T) {
			repo, mock := orangeAdminSQLFixture(t)
			mock.ExpectBegin()
			mock.ExpectQuery(`SELECT id FROM api_keys .* FOR UPDATE`).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"id"}))
			mock.ExpectRollback()
			var err error
			switch kind {
			case "admin":
				err = repo.OrangeAdminWithKeyLock(context.Background(), 7, func(context.Context, service.APIKeyRepository, *service.APIKey) error {
					t.Fatal("callback must not run without a locked key")
					return nil
				})
			case "clear":
				err = repo.OrangeReplaceGroupChain(context.Background(), 7, nil)
			case "mode":
				err = repo.OrangeSetGroupChainMode(context.Background(), 7, "aggregate")
			}
			require.ErrorIs(t, err, service.ErrAPIKeyNotFound)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
