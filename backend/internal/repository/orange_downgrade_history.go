package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

type orangeDowngradeHistoryRepository struct{ db *sql.DB }

func NewOrangeDowngradeHistoryRepository(db *sql.DB) service.OrangeDowngradeHistoryRepository {
	return &orangeDowngradeHistoryRepository{db: db}
}

func (r *orangeDowngradeHistoryRepository) SaveChecks(ctx context.Context, checks []service.OrangeDowngradeCheck) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO orange_downgrade_check_history
        (group_id,round_at,started_at,finished_at,model,effort,manual,total,passed,errors)
        VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
        ON CONFLICT (group_id,round_at) DO UPDATE SET
        started_at=EXCLUDED.started_at,finished_at=EXCLUDED.finished_at,
        model=EXCLUDED.model,effort=EXCLUDED.effort,total=EXCLUDED.total,
        passed=EXCLUDED.passed,errors=EXCLUDED.errors`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, v := range checks {
		if _, err := stmt.ExecContext(ctx, v.GroupID, v.RoundAt, v.StartedAt, v.FinishedAt, v.Model, v.Effort, v.Manual, v.Total, v.Passed, v.Errors); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *orangeDowngradeHistoryRepository) ListChecks(ctx context.Context, ids []int64, start, end time.Time) ([]service.OrangeDowngradeCheck, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT group_id,round_at,started_at,finished_at,model,effort,manual,total,passed,errors
        FROM orange_downgrade_check_history
        WHERE group_id=ANY($1) AND round_at >= $2 AND round_at < $3 ORDER BY round_at,group_id`, pq.Array(ids), start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var checks []service.OrangeDowngradeCheck
	for rows.Next() {
		var v service.OrangeDowngradeCheck
		if err := rows.Scan(&v.GroupID, &v.RoundAt, &v.StartedAt, &v.FinishedAt, &v.Model, &v.Effort, &v.Manual, &v.Total, &v.Passed, &v.Errors); err != nil {
			return nil, err
		}
		checks = append(checks, v)
	}
	return checks, rows.Err()
}

func (r *orangeDowngradeHistoryRepository) PruneChecks(ctx context.Context, before time.Time) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM orange_downgrade_check_history WHERE round_at < $1", before)
	return err
}
