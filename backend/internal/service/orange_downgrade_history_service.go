package service

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/robfig/cron/v3"
)

type OrangeDowngradeHistoryRepository interface {
	SaveChecks(context.Context, []OrangeDowngradeCheck) error
	ListChecks(context.Context, []int64, time.Time, time.Time) ([]OrangeDowngradeCheck, error)
	PruneChecks(context.Context, time.Time) error
}

// 一轮中所有分组以同一个时间归档。每组耗时按其首个请求至最后一次完成计算。
func orangeSummarizeChecks(results []OrangeDowngradeResult, at time.Time, manual bool) []OrangeDowngradeCheck {
	checks := make([]OrangeDowngradeCheck, 0)
	indices := make(map[int64]int)
	for _, row := range results {
		if row.GroupID <= 0 {
			continue
		}
		i, ok := indices[row.GroupID]
		if !ok {
			i = len(checks)
			indices[row.GroupID] = i
			checks = append(checks, OrangeDowngradeCheck{GroupID: row.GroupID, RoundAt: at, Manual: manual, Model: row.Model, Effort: row.ReasoningEffort})
		}
		v := &checks[i]
		v.Total++
		if !row.StartedAt.IsZero() && (v.StartedAt.IsZero() || row.StartedAt.Before(v.StartedAt)) {
			v.StartedAt = row.StartedAt
		}
		if v.FinishedAt == nil || row.FinishedAt.After(*v.FinishedAt) {
			end := row.FinishedAt
			v.FinishedAt = &end
		}
		switch {
		case row.Status != "completed":
			v.Errors++
		case row.Verdict == OrangeIQVerdictCorrect:
			v.Passed++
		case row.Verdict != OrangeIQVerdictIncorrect:
			v.Errors++
		}
	}
	for i := range checks {
		if checks[i].StartedAt.IsZero() {
			checks[i].StartedAt = at
		}
	}
	return checks
}

// 不让历史库故障改变原有检测任务的成功状态或覆盖最新结果。
func (s *OrangeDowngradeTestService) saveChecks(checks []OrangeDowngradeCheck) {
	if s.history == nil || len(checks) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := s.history.SaveChecks(ctx, checks); err != nil {
		slog.Warn("orange downgrade history write failed", "error", err)
	}
}

func (s *OrangeDowngradeTestService) beginChecks(cfg *OrangeDowngradeConfig, manual bool) func([]OrangeDowngradeResult) {
	at := time.Now().UTC()
	checks := make([]OrangeDowngradeCheck, 0, len(cfg.GroupIDs))
	for _, id := range cfg.GroupIDs {
		checks = append(checks, OrangeDowngradeCheck{GroupID: id, RoundAt: at, StartedAt: at, Manual: manual, Model: cfg.Model, Effort: cfg.ReasoningEffort, Total: len(cfg.Questions)})
	}
	s.saveChecks(checks)
	return func(results []OrangeDowngradeResult) {
		if len(results) > 0 {
			s.saveChecks(orangeSummarizeChecks(results, at, manual))
			return
		}
		// 任务初始化失败，整轮不可判定。
		end := time.Now().UTC()
		for i := range checks {
			checks[i].Errors = checks[i].Total
			checks[i].FinishedAt = &end
		}
		s.saveChecks(checks)
	}
}

func (s *OrangeDowngradeTestService) pruneChecks() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := s.history.PruneChecks(ctx, time.Now().Add(-7*24*time.Hour)); err != nil {
		slog.Warn("orange downgrade history cleanup failed", "error", err)
	}
}

// 定时器每分钟检查一次。仅返回窗口中的计划时点，不向用户端发送配置。
func orangeCheckPlan(expression string, loc *time.Location, start, end time.Time) []time.Time {
	schedule, err := cron.ParseStandard(expression)
	if err != nil {
		return nil
	}
	var ticks []time.Time
	cursor := start.In(loc).Add(-time.Minute)
	for len(ticks) < 90 {
		next := schedule.Next(cursor)
		if next.IsZero() || !next.Before(end) {
			break
		}
		cursor = next.Truncate(time.Minute)
		if cursor.Before(next) {
			cursor = cursor.Add(time.Minute)
		}
		if !cursor.Before(start) && cursor.Before(end) {
			ticks = append(ticks, cursor.UTC())
		}
	}
	return ticks
}

func (s *OrangeDowngradeTestService) History(ctx context.Context, filter ChannelMonitorV2Filter) (OrangeDowngradeHistory, error) {
	var out OrangeDowngradeHistory
	if filter.RestrictGroups {
		visible, err := s.settings.IsEnabled(ctx, OrangeSettingDowngradeTestVisibleEnabled)
		if err != nil || !visible {
			return out, err
		}
	}
	cfg, err := s.Config(ctx)
	if err != nil {
		return out, err
	}
	out.Visible = true
	// 调用统计可切换长周期，检测时间轴单独沿用服务端的 90 分钟窗口。
	out.RequestedStart, out.RequestedEnd = &filter.Start, &filter.End
	for _, id := range cfg.GroupIDs {
		if !filter.RestrictGroups || slices.Contains(filter.AllowedGroupIDs, id) {
			out.GroupIDs = append(out.GroupIDs, id)
		}
	}
	if len(out.GroupIDs) == 0 || !orangeDowngradeConfigRunnable(cfg) {
		return out, nil
	}
	out.Scheduled, err = s.settings.IsEnabled(ctx, OrangeSettingDowngradeTestScheduleEnabled)
	if err != nil {
		return out, err
	}
	if out.Scheduled {
		out.Planned = orangeCheckPlan(cfg.CronExpression, s.location, filter.Start, filter.End)
	}
	out.Checks, err = s.history.ListChecks(ctx, out.GroupIDs, filter.Start, filter.End)
	if err != nil {
		return out, err
	}
	// 兼容升级前唯一留存的快照，只取窗口内有真实时间且仍获授权的分组。
	if len(out.Checks) == 0 {
		last, err := s.Latest(ctx)
		if err != nil {
			return out, err
		}
		if last.LastRunAt != nil && !last.LastRunAt.Before(filter.Start) && last.LastRunAt.Before(filter.End) {
			for _, v := range orangeSummarizeChecks(last.Results, *last.LastRunAt, false) {
				if slices.Contains(out.GroupIDs, v.GroupID) && !v.StartedAt.Before(filter.Start) && v.StartedAt.Before(filter.End) {
					v.RoundAt = v.StartedAt
					out.Checks = append(out.Checks, v)
				}
			}
		}
	}
	return out, nil
}
