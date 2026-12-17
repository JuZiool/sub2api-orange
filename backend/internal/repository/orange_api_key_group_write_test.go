// Orange 特有：验证创建、编辑与候选和模式写入共用事务。
package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestOrangeGroupChainAtomicKeyWrite(t *testing.T) {
	for _, tc := range []struct {
		name         string
		create, fail bool
	}{
		{"create", true, false}, {"create rollback", true, true}, {"edit", false, false}, {"edit rollback", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, mock := orangeAdminSQLFixture(t)
			primary := int64(3)
			key := &service.APIKey{UserID: 4, Name: "changed", Key: "fixture", GroupID: &primary, Status: service.StatusActive}
			mock.ExpectBegin()
			var fields *service.APIKeyUpdateFields
			if tc.create {
				mock.ExpectQuery(`INSERT INTO "api_keys"`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
			} else {
				key.ID = 7
				fields = &service.APIKeyUpdateFields{GroupID: true, Name: true}
				mock.ExpectExec(`UPDATE "api_keys" SET`).WillReturnResult(sqlmock.NewResult(0, 1))
			}
			mock.ExpectExec(`DELETE FROM orange_api_key_group_chain WHERE`).WithArgs(int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectExec(`INSERT INTO orange_api_key_group_chain \(`).WithArgs(int64(7), int64(9), 1).WillReturnResult(sqlmock.NewResult(0, 1))
			mode := mock.ExpectExec(`INSERT INTO orange_api_key_group_chain_meta`).WithArgs(int64(7), "aggregate")
			if tc.fail {
				mode.WillReturnError(errors.New("mode write failed"))
				mock.ExpectRollback()
			} else {
				mode.WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			}
			err := repo.OrangeWriteKeyWithChain(context.Background(), key, fields, []int64{9}, "aggregate")
			if tc.fail {
				require.ErrorContains(t, err, "mode write failed")
			} else {
				require.NoError(t, err)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
