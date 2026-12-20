package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type orangeCheckHistoryStub struct {
	ids     []int64
	records []OrangeDowngradeCheck
	cutoff  time.Time
}

func (s *orangeCheckHistoryStub) SaveChecks(_ context.Context, items []OrangeDowngradeCheck) error {
	s.records = append([]OrangeDowngradeCheck(nil), items...)
	return nil
}
func (s *orangeCheckHistoryStub) ListChecks(_ context.Context, ids []int64, _, _ time.Time) ([]OrangeDowngradeCheck, error) {
	s.ids = ids
	return nil, nil
}
func (s *orangeCheckHistoryStub) PruneChecks(_ context.Context, before time.Time) error {
	s.cutoff = before
	return nil
}

func TestOrangeDowngradePlan(t *testing.T) {
	start := time.Date(2026, 12, 17, 6, 10, 0, 0, time.UTC)
	end := start.Add(90 * time.Minute)
	loc := time.FixedZone("CST", 8*3600)
	for expr, count := range map[string]int{"*/5 * * * *": 18, "*/10 * * * *": 9, "*/15 * * * *": 6, "*/30 * * * *": 3, "0 * * * *": 1, "15,23 14 * * *": 2, "* * * * *": 90, "invalid": 0} {
		plan := orangeCheckPlan(expr, loc, start, end)
		require.Len(t, plan, count, expr)
		for _, at := range plan {
			require.False(t, at.Before(start))
			require.True(t, at.Before(end))
		}
	}
}

func TestOrangeDowngradeRoundHistory(t *testing.T) {
	repo := &orangeCheckHistoryStub{}
	svc := &OrangeDowngradeTestService{history: repo}
	cfg := &OrangeDowngradeConfig{GroupIDs: []int64{3, 7}, Model: "test", Questions: make([]OrangeDowngradeQuestion, 2)}
	done := svc.beginChecks(cfg, true)
	require.Len(t, repo.records, 2)
	first := repo.records[0]
	require.Nil(t, first.FinishedAt)
	require.True(t, first.Manual)
	at := first.RoundAt
	done([]OrangeDowngradeResult{
		{GroupID: 3, StartedAt: at.Add(time.Second), FinishedAt: at.Add(2 * time.Second), Status: "completed", Verdict: OrangeIQVerdictCorrect, Prompt: "SECRET", AccountName: "SECRET"},
		{GroupID: 3, StartedAt: at, FinishedAt: at.Add(3 * time.Second), Status: "completed", Verdict: OrangeIQVerdictIncorrect, Answer: "SECRET"},
		{GroupID: 7, FinishedAt: at, Status: "failed", ErrorMessage: "SECRET"},
		{GroupID: 7, FinishedAt: at, Status: "completed", Verdict: OrangeIQVerdictUnknown},
	})
	require.Equal(t, at, repo.records[0].RoundAt)
	require.Equal(t, at, repo.records[0].StartedAt)
	require.Equal(t, 3*time.Second, repo.records[0].FinishedAt.Sub(at))
	require.Equal(t, 1, repo.records[0].Passed)
	require.Zero(t, repo.records[0].Errors)
	require.Equal(t, 2, repo.records[1].Errors)
	raw, err := json.Marshal(repo.records)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "SECRET")
	svc.beginChecks(cfg, false)(nil)
	require.False(t, repo.records[1].Manual)
	require.NotNil(t, repo.records[1].FinishedAt)
	require.Equal(t, 2, repo.records[1].Errors)
	svc.pruneChecks()
	require.WithinDuration(t, time.Now().Add(-7*24*time.Hour), repo.cutoff, time.Second)
}

func TestOrangeDowngradeHistoryAuthorization(t *testing.T) {
	ctx := context.Background()
	start := time.Now().UTC().Truncate(time.Hour)
	filter := ChannelMonitorV2Filter{Start: start, End: start.Add(90 * time.Minute), RestrictGroups: true, AllowedGroupIDs: []int64{7, 10}}
	repo := &orangeCheckHistoryStub{}
	store := &orangeDowngradeTestStore{values: map[string]string{
		orangeDowngradeConfigKey:                  `{"group_ids":[3,7],"model":"test","cron_expression":"*/15 * * * *","questions":[{"prompt":"SECRET"}]}`,
		OrangeSettingDowngradeTestScheduleEnabled: "true",
	}}
	svc := NewOrangeDowngradeTestService(&OrangeSettingsService{store: store, now: time.Now}, nil, nil, nil)
	svc.history = repo
	hidden, err := svc.History(ctx, filter)
	require.NoError(t, err)
	require.False(t, hidden.Visible)
	require.Nil(t, hidden.RequestedStart)
	require.Nil(t, hidden.RequestedEnd)
	require.Empty(t, repo.ids)
	store.values[OrangeSettingDowngradeTestVisibleEnabled] = "true"
	svc.settings = &OrangeSettingsService{store: store, now: time.Now}
	last := start.Add(20 * time.Minute)
	latest := OrangeDowngradeLatest{LastRunAt: &last, Results: []OrangeDowngradeResult{
		{GroupID: 3, StartedAt: last, FinishedAt: last, Model: "PRIVATE"},
		{GroupID: 7, StartedAt: last, FinishedAt: last, Model: "test", AccountName: "SECRET", Answer: "SECRET"},
	}}
	require.NoError(t, svc.settings.WriteDocument(ctx, orangeDowngradeLatestKey, latest, 0))
	history, err := svc.History(ctx, filter)
	require.NoError(t, err)
	require.Equal(t, []int64{7}, repo.ids)
	require.Equal(t, repo.ids, history.GroupIDs)
	require.Equal(t, &filter.Start, history.RequestedStart)
	require.Equal(t, &filter.End, history.RequestedEnd)
	require.Len(t, history.Checks, 1)
	require.Len(t, history.Planned, 6)
	raw, err := json.Marshal(history)
	require.NoError(t, err)
	for _, s := range []string{"SECRET", "PRIVATE", "cron", "*/15", "account"} {
		require.NotContains(t, string(raw), s)
	}
	filter.AllowedGroupIDs = nil
	empty, err := svc.History(ctx, filter)
	require.NoError(t, err)
	require.Empty(t, empty.GroupIDs)
	require.Empty(t, empty.Checks)
	filter.RestrictGroups = false
	admin, err := svc.History(ctx, filter)
	require.NoError(t, err)
	require.Len(t, admin.Checks, 2)
	filter.Start = filter.End
	filter.End = filter.Start.Add(90 * time.Minute)
	expired, err := svc.History(ctx, filter)
	require.NoError(t, err)
	require.Empty(t, expired.Checks)
}
