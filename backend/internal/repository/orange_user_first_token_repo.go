// Orange 特有：在查询内限制用量归属，其他用户的记录与无快照的记录均返回空。
package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

func (r *usageLogRepository) GetOrangeUserFirstToken(ctx context.Context, userID, usageID int64) (*service.OrangeUserFirstToken, error) {
	var d service.OrangeUserFirstToken
	err := scanSingleRow(ctx, r.sql, `
		SELECT d.first_token_ms, d.prepare_ms, d.connection_ms, d.write_ms, d.headers_ms, d.output_ms, d.request_bytes,
		       d.pre_forward_ms, d.inbound_read_ms, d.includes_retry AS includes_wait
		FROM usage_logs u
		JOIN orange_first_token_detail d ON d.usage_log_id = u.id
		WHERE u.user_id = $1 AND u.id = $2`, []any{userID, usageID},
		&d.FirstTokenMS, &d.PrepareMS, &d.ConnectionMS, &d.WriteMS, &d.HeadersMS, &d.OutputMS, &d.RequestBytes,
		&d.PreForwardMS, &d.InboundReadMS, &d.IncludesWait)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}
