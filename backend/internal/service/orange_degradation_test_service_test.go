package service

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

type orangeDowngradeTestStore struct{ values map[string]string }

func (s *orangeDowngradeTestStore) OrangeGetAll(context.Context) (map[string]string, error) {
	copy := make(map[string]string, len(s.values))
	for key, value := range s.values {
		copy[key] = value
	}
	return copy, nil
}
func (s *orangeDowngradeTestStore) OrangeGet(_ context.Context, key string) (string, bool, error) {
	value, ok := s.values[key]
	return value, ok, nil
}
func (s *orangeDowngradeTestStore) OrangeUpsert(_ context.Context, key, value string, _ int64) error {
	s.values[key] = value
	return nil
}
func (*orangeDowngradeTestStore) OrangeUpdatedAt(context.Context) (*time.Time, error) {
	return nil, nil
}

func TestOrangeDowngradeSettingsAndDocumentPersistence(t *testing.T) {
	store := &orangeDowngradeTestStore{values: make(map[string]string)}
	settings := &OrangeSettingsService{store: store, now: time.Now}
	snapshot, err := settings.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snapshot[OrangeSettingDowngradeTestVisibleEnabled] || snapshot[OrangeSettingDowngradeTestScheduleEnabled] {
		t.Fatal("downgrade detection switches must default to disabled")
	}

	want := OrangeDowngradeConfig{
		GroupIDs: []int64{3, 7}, Model: "gpt-5.4", ReasoningEffort: "high",
		AppendAnswerOnly: true, CronExpression: "30 9 * * 1-5",
		Questions: []OrangeDowngradeQuestion{{Prompt: "question", ExpectedAnswer: "21", MatchMode: "integer"}},
	}
	if err := settings.WriteDocument(context.Background(), orangeDowngradeConfigKey, want, 7); err != nil {
		t.Fatal(err)
	}
	var got OrangeDowngradeConfig
	if err := settings.ReadDocument(context.Background(), orangeDowngradeConfigKey, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("document round trip = %#v, want %#v", got, want)
	}
	if err := settings.WriteDocument(context.Background(), "unexpected", want, 0); err == nil {
		t.Fatal("unexpected Orange document key should be rejected")
	}
}

func TestOrangeDowngradePublicLatestRequiresVisibleToggle(t *testing.T) {
	settings := &OrangeSettingsService{store: &orangeDowngradeTestStore{values: make(map[string]string)}, now: time.Now}
	svc := NewOrangeDowngradeTestService(settings, nil, nil, nil)
	if _, err := svc.PublicLatest(context.Background()); err == nil {
		t.Fatal("public latest should be blocked while visibility is disabled")
	}
	if _, err := settings.Update(context.Background(), map[string]bool{OrangeSettingDowngradeTestVisibleEnabled: true}, 1); err != nil {
		t.Fatal(err)
	}
	latest, err := svc.PublicLatest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if latest.LastRunAt != nil || len(latest.Results) != 0 {
		t.Fatalf("expected empty latest results before first run, got %#v", latest)
	}
}

func TestOrangeDowngradeSaveConfigRequiresSelectedGroups(t *testing.T) {
	settings := &OrangeSettingsService{store: &orangeDowngradeTestStore{values: make(map[string]string)}, now: time.Now}
	svc := NewOrangeDowngradeTestService(settings, nil, nil, nil)
	valid := OrangeDowngradeConfig{
		Model: "gpt-5.4", CronExpression: "0 * * * *",
		Questions: []OrangeDowngradeQuestion{{Prompt: "1+1=?", ExpectedAnswer: "2", MatchMode: "integer"}},
	}
	if _, err := svc.SaveConfig(context.Background(), valid, 1); err == nil {
		t.Fatal("saving without groups should be rejected")
	}
	valid.GroupIDs = []int64{1, 2}
	if _, err := svc.SaveConfig(context.Background(), valid, 1); err == nil {
		t.Fatal("saving with an unavailable group repository should be rejected")
	}
	tooMany := make([]int64, orangeDowngradeMaxGroups+1)
	for i := range tooMany {
		tooMany[i] = int64(i + 1)
	}
	valid.GroupIDs = tooMany
	if _, err := svc.SaveConfig(context.Background(), valid, 1); err == nil || !strings.Contains(err.Error(), "at most") {
		t.Fatalf("expected group limit error, got %v", err)
	}
}

func TestOrangeDowngradeFirstRequestTime(t *testing.T) {
	obs := &orangeIQUpstreamObservation{}
	_, _, _, _, _, before := obs.snapshot()
	if !before.IsZero() {
		t.Fatal("probe without an upstream request must not have a request time")
	}
	obs.recordRequest(&http.Request{})
	_, _, _, _, _, first := obs.snapshot()
	obs.recordRequest(&http.Request{})
	_, _, _, _, attempts, afterRetry := obs.snapshot()
	if first.IsZero() || !afterRetry.Equal(first) || attempts != 2 {
		t.Fatal("retries must preserve the first request time")
	}
}

func TestOrangeDowngradePublicLatestStripsAccountIdentity(t *testing.T) {
	store := &orangeDowngradeTestStore{values: make(map[string]string)}
	settings := &OrangeSettingsService{store: store, now: time.Now}
	finished := time.Now().UTC()
	started := finished.Add(-21500 * time.Millisecond)
	duration := int64(21500)
	latest := OrangeDowngradeLatest{LastRunAt: &finished, Results: []OrangeDowngradeResult{{
		GroupID: 9, GroupName: "group", GroupPlatform: "openai",
		Model: "gpt-6.1-sol", ReasoningEffort: "high",
		AccountID: 77, AccountName: "secret-account",
		Prompt: "question", Answer: "answer", ExpectedAnswer: "answer",
		Verdict: OrangeIQVerdictCorrect, Passed: true, Status: "completed",
		StartedAt: started, DurationMS: &duration, FinishedAt: finished,
	}}}
	if err := settings.WriteDocument(context.Background(), orangeDowngradeLatestKey, latest, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := settings.Update(context.Background(), map[string]bool{OrangeSettingDowngradeTestVisibleEnabled: true}, 1); err != nil {
		t.Fatal(err)
	}
	svc := NewOrangeDowngradeTestService(settings, nil, nil, nil)
	public, err := svc.PublicLatest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(public.Results) != 1 {
		t.Fatalf("expected one public row, got %d", len(public.Results))
	}
	if row := public.Results[0]; !row.StartedAt.Equal(started) || row.DurationMS == nil || *row.DurationMS != duration {
		t.Fatalf("public result lost request timing: %#v", row)
	}
	if row := public.Results[0]; row.AccountID != 0 || row.AccountName != "" {
		t.Fatalf("public result must not expose the serving account: %#v", row)
	}
	if row := public.Results[0]; row.GroupName != "group" || !row.Passed || row.Answer != "answer" {
		t.Fatalf("public result lost display fields: %#v", row)
	}
	if row := public.Results[0]; row.Model != "gpt-6.1-sol" || row.ReasoningEffort != "high" {
		t.Fatalf("public result must keep the model and effort: %#v", row)
	}
	admin, err := svc.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if admin.Results[0].AccountID != 77 || admin.Results[0].AccountName != "secret-account" {
		t.Fatal("admin latest should keep the serving account")
	}
}

func TestOrangeDowngradeConfigRunnable(t *testing.T) {
	if orangeDowngradeConfigRunnable(nil) {
		t.Fatal("nil config must not be runnable")
	}
	cfg := &OrangeDowngradeConfig{Model: "gpt-5.4", Questions: []OrangeDowngradeQuestion{{Prompt: "q", ExpectedAnswer: "a"}}}
	if orangeDowngradeConfigRunnable(cfg) {
		t.Fatal("config without groups must not be runnable")
	}
	cfg.GroupIDs = []int64{1}
	cfg.Model = ""
	if orangeDowngradeConfigRunnable(cfg) {
		t.Fatal("config without a model must not be runnable")
	}
	cfg.Model = "gpt-5.4"
	cfg.Questions = nil
	if orangeDowngradeConfigRunnable(cfg) {
		t.Fatal("config without questions must not be runnable")
	}
	cfg.Questions = []OrangeDowngradeQuestion{{Prompt: "q", ExpectedAnswer: "a"}}
	if !orangeDowngradeConfigRunnable(cfg) {
		t.Fatal("complete config should be runnable")
	}
}

func TestNextOrangeDowngradeRunSupportsCustomCron(t *testing.T) {
	location := time.FixedZone("test", 8*60*60)
	tests := []struct {
		name       string
		expression string
		now        time.Time
		want       time.Time
	}{
		{
			name:       "hourly default",
			expression: "0 * * * *",
			now:        time.Date(2026, 11, 30, 10, 12, 0, 0, location),
			want:       time.Date(2026, 11, 30, 11, 0, 0, 0, location),
		},
		{
			name:       "custom weekday time",
			expression: "30 9 * * 1-5",
			now:        time.Date(2026, 11, 30, 9, 30, 1, 0, location),
			want:       time.Date(2026, 12, 1, 9, 30, 0, 0, location),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := nextOrangeDowngradeRun(tt.expression, tt.now)
			if !got.Equal(tt.want) {
				t.Fatalf("nextOrangeDowngradeRun() = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestOrangeDowngradeClampWorkers(t *testing.T) {
	tests := []struct {
		name string
		in   int
		want int
	}{
		{name: "legacy document without the field", in: 0, want: orangeDowngradeDefaultWorkers},
		{name: "negative value", in: -3, want: orangeDowngradeDefaultWorkers},
		{name: "serial run", in: 1, want: 1},
		{name: "configured value", in: 4, want: 4},
		{name: "above the ceiling", in: orangeDowngradeMaxWorkers + 5, want: orangeDowngradeMaxWorkers},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := orangeDowngradeClampWorkers(tt.in); got != tt.want {
				t.Fatalf("orangeDowngradeClampWorkers(%d) = %d, want %d", tt.in, got, tt.want)
			}
		})
	}
}

func TestOrangeDowngradeConfigDefaultsConcurrency(t *testing.T) {
	store := &orangeDowngradeTestStore{values: map[string]string{
		orangeDowngradeConfigKey: `{"group_ids":[1],"model":"gpt-5.4","cron_expression":"0 * * * *"}`,
	}}
	settings := &OrangeSettingsService{store: store, now: time.Now}
	svc := NewOrangeDowngradeTestService(settings, nil, nil, nil)
	cfg, err := svc.Config(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Concurrency != orangeDowngradeDefaultWorkers {
		t.Fatalf("stored document without concurrency read as %d, want %d", cfg.Concurrency, orangeDowngradeDefaultWorkers)
	}
	overflow := &orangeDowngradeTestStore{values: map[string]string{
		orangeDowngradeConfigKey: `{"group_ids":[1],"model":"gpt-5.4","cron_expression":"0 * * * *","concurrency":99}`,
	}}
	cfg, err = NewOrangeDowngradeTestService(&OrangeSettingsService{store: overflow, now: time.Now}, nil, nil, nil).Config(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Concurrency != orangeDowngradeMaxWorkers {
		t.Fatalf("out-of-range concurrency read as %d, want %d", cfg.Concurrency, orangeDowngradeMaxWorkers)
	}
}

func TestOrangeDowngradePublicAnswerLimit(t *testing.T) {
	short := "答案"
	if got := orangeDowngradePublicAnswer(short); got != short {
		t.Fatalf("short answer changed: %q", got)
	}
	long := strings.Repeat("答", orangeDowngradeAnswerLimit+1)
	got := orangeDowngradePublicAnswer(long)
	if runeCount := utf8.RuneCountInString(got); runeCount != orangeDowngradeAnswerLimit+3 {
		t.Fatalf("truncated answer rune count = %d", runeCount)
	}
	if !strings.HasSuffix(got, "...") {
		t.Fatal("truncated answer should include an ellipsis")
	}
}

func TestNextOrangeDowngradeRunRejectsInvalidCron(t *testing.T) {
	if got := nextOrangeDowngradeRun("not cron", time.Now()); !got.IsZero() {
		t.Fatalf("invalid cron should return zero time, got %s", got)
	}
}
