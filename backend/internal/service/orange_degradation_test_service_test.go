package service

import (
	"context"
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
		AccountID: 42, Model: "gpt-5.4", ReasoningEffort: "high", CronExpression: "30 9 * * 1-5",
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
	svc := NewOrangeDowngradeTestService(settings, nil, nil, nil, nil)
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
