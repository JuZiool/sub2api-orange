// Orange 特有：每条用量最多一条首字快照，不修改上游表。
package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// 批写不会回填 ID。用去重键、原入库时间、账号和首字值确认归属，避免重放串到旧记录。
func (r *usageLogRepository) SaveOrangeFirstToken(ctx context.Context, row *service.UsageLog, d *service.OrangeFirstTokenDetail) error {
	_, err := r.sql.ExecContext(ctx, `
        INSERT INTO orange_first_token_detail (
            usage_log_id, first_token_ms, prepare_ms, connection_ms, write_ms, headers_ms, output_ms,
            request_bytes, sent_bytes, request_encoding, response_encoding, protocol, reused,
            other_in_flight, switches, attempts, compression_us, compression_reason, compression_verified,
            pre_forward_ms, inbound_read_ms, includes_retry
        )
        SELECT id, first_token_ms, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16,
               $17, $18, $19, $20, $21, $22, $23, $24, $25
        FROM usage_logs WHERE request_id = $1 AND api_key_id = $2 AND created_at = $3
            AND account_id = $4 AND first_token_ms = $5
        ON CONFLICT (usage_log_id) DO NOTHING`,
		row.RequestID, row.APIKeyID, row.CreatedAt, row.AccountID, d.FirstTokenMS,
		d.PrepareMS, d.ConnectionMS, d.WriteMS, d.HeadersMS, d.OutputMS,
		d.RequestBytes, d.SentBytes, d.RequestEncoding, d.ResponseEncoding, d.Protocol,
		d.Reused, d.OtherInFlight, d.Switches, d.Attempts, d.CompressionUS, d.CompressionReason, d.CompressionVerified,
		d.PreForwardMS, d.InboundReadMS, d.IncludesRetry)
	return err
}

func (r *usageLogRepository) GetOrangeFirstToken(ctx context.Context, id int64) (*service.OrangeFirstTokenDetail, error) {
	var d service.OrangeFirstTokenDetail
	err := scanSingleRow(ctx, r.sql, `
        SELECT first_token_ms, prepare_ms, connection_ms, write_ms, headers_ms, output_ms,
               request_bytes, sent_bytes, request_encoding, response_encoding, protocol, reused,
               other_in_flight, switches, attempts, compression_us, coalesce(compression_reason,''), compression_verified,
               pre_forward_ms, inbound_read_ms, includes_retry
        FROM orange_first_token_detail WHERE usage_log_id = $1`, []any{id},
		&d.FirstTokenMS, &d.PrepareMS, &d.ConnectionMS, &d.WriteMS, &d.HeadersMS, &d.OutputMS,
		&d.RequestBytes, &d.SentBytes, &d.RequestEncoding, &d.ResponseEncoding, &d.Protocol,
		&d.Reused, &d.OtherInFlight, &d.Switches, &d.Attempts, &d.CompressionUS, &d.CompressionReason, &d.CompressionVerified,
		&d.PreForwardMS, &d.InboundReadMS, &d.IncludesRetry)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}
