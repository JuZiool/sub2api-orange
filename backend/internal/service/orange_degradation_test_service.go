package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/robfig/cron/v3"
)

const (
	orangeDowngradeConfigKey      = "downgrade_test_config_v1"
	orangeDowngradeLatestKey      = "downgrade_test_latest_v1"
	orangeDowngradeMaxGroups      = 20
	orangeDowngradeMaxQuestions   = 10
	orangeDowngradeDefaultWorkers = 2
	orangeDowngradeMaxWorkers     = 5
	orangeDowngradeAnswerLimit    = 4000
	orangeDowngradeDefaultCron    = "0 * * * *"
)

type OrangeDowngradeQuestion struct {
	Prompt         string `json:"prompt"`
	ExpectedAnswer string `json:"expected_answer"`
	MatchMode      string `json:"match_mode"`
}

// OrangeDowngradeConfig is the admin-saved probe configuration. Concurrency
// caps how many probes run at once and is always clamped on read and write; a
// stored 0 means the document predates the field, so the default applies.
type OrangeDowngradeConfig struct {
	GroupIDs         []int64                   `json:"group_ids"`
	Model            string                    `json:"model"`
	ReasoningEffort  string                    `json:"reasoning_effort"`
	AppendAnswerOnly bool                      `json:"append_answer_only"`
	CronExpression   string                    `json:"cron_expression"`
	Concurrency      int                       `json:"concurrency"`
	Questions        []OrangeDowngradeQuestion `json:"questions"`
	UpdatedAt        time.Time                 `json:"updated_at"`
}

type OrangeDowngradeResult struct {
	GroupID         int64     `json:"group_id"`
	GroupName       string    `json:"group_name"`
	GroupPlatform   string    `json:"group_platform"`
	Model           string    `json:"model"`
	ReasoningEffort string    `json:"reasoning_effort"`
	AccountID       int64     `json:"account_id,omitempty"`
	AccountName     string    `json:"account_name,omitempty"`
	Prompt          string    `json:"prompt"`
	Answer          string    `json:"answer"`
	ExpectedAnswer  string    `json:"expected_answer"`
	Verdict         string    `json:"verdict"`
	Passed          bool      `json:"passed"`
	Status          string    `json:"status"`
	ErrorMessage    string    `json:"error_message,omitempty"`
	StartedAt       time.Time `json:"started_at,omitzero"`
	DurationMS      *int64    `json:"duration_ms,omitempty"`
	FinishedAt      time.Time `json:"finished_at"`
}

type OrangeDowngradeLatest struct {
	LastRunAt *time.Time              `json:"last_run_at,omitempty"`
	Results   []OrangeDowngradeResult `json:"results"`
}

type OrangeDowngradeTestService struct {
	history    OrangeDowngradeHistoryRepository
	settings   *OrangeSettingsService
	groups     GroupRepository
	groupTests *OrangeIQGroupTestService
	location   *time.Location

	cronMu  sync.Mutex
	cron    *cron.Cron
	nextRun time.Time
	runMu   sync.Mutex
}

func NewOrangeDowngradeTestService(settings *OrangeSettingsService, groups GroupRepository, groupTests *OrangeIQGroupTestService, cfg *config.Config) *OrangeDowngradeTestService {
	loc := time.Local
	if cfg != nil {
		if parsed, err := time.LoadLocation(cfg.Timezone); err == nil && parsed != nil {
			loc = parsed
		}
	}
	return &OrangeDowngradeTestService{settings: settings, groups: groups, groupTests: groupTests, location: loc}
}

func (s *OrangeDowngradeTestService) Config(ctx context.Context) (*OrangeDowngradeConfig, error) {
	var value OrangeDowngradeConfig
	if err := s.settings.ReadDocument(ctx, orangeDowngradeConfigKey, &value); err != nil {
		return nil, err
	}
	if strings.TrimSpace(value.CronExpression) == "" {
		value.CronExpression = orangeDowngradeDefaultCron
	}
	value.Concurrency = orangeDowngradeClampWorkers(value.Concurrency)
	if value.GroupIDs == nil {
		value.GroupIDs = []int64{}
	}
	if value.Questions == nil {
		value.Questions = []OrangeDowngradeQuestion{}
	}
	return &value, nil
}

func (s *OrangeDowngradeTestService) SaveConfig(ctx context.Context, value OrangeDowngradeConfig, updatedBy int64) (*OrangeDowngradeConfig, error) {
	value.Model = strings.TrimSpace(value.Model)
	value.ReasoningEffort = strings.TrimSpace(value.ReasoningEffort)
	value.CronExpression = strings.TrimSpace(value.CronExpression)
	if value.CronExpression == "" {
		value.CronExpression = orangeDowngradeDefaultCron
	}
	if _, err := cron.ParseStandard(value.CronExpression); err != nil {
		return nil, fmt.Errorf("invalid cron expression: %w", err)
	}
	// Clamp instead of rejecting so an older client that never sends the field
	// still saves, and a hand-edited value cannot stampede the gateway.
	value.Concurrency = orangeDowngradeClampWorkers(value.Concurrency)
	if value.Model == "" || len(value.Model) > 200 {
		return nil, errors.New("a model is required")
	}
	groupIDs, err := s.normalizeGroupIDs(ctx, value.GroupIDs)
	if err != nil {
		return nil, err
	}
	value.GroupIDs = groupIDs
	if len(value.Questions) == 0 || len(value.Questions) > orangeDowngradeMaxQuestions {
		return nil, fmt.Errorf("1-%d questions are required", orangeDowngradeMaxQuestions)
	}
	for i := range value.Questions {
		question := &value.Questions[i]
		question.Prompt = strings.TrimSpace(question.Prompt)
		question.ExpectedAnswer = strings.TrimSpace(question.ExpectedAnswer)
		if question.MatchMode == "" {
			question.MatchMode = "integer"
		}
		if question.MatchMode != "integer" && question.MatchMode != "text" {
			return nil, fmt.Errorf("question %d has an invalid match mode", i+1)
		}
		if _, err := orangeIQNormalizeInput(OrangeIQTestInput{
			GroupID: value.GroupIDs[0], Model: value.Model, ReasoningEffort: value.ReasoningEffort,
			Prompt: question.Prompt, ExpectedAnswer: question.ExpectedAnswer, MatchMode: question.MatchMode,
			AppendAnswerOnly: value.AppendAnswerOnly,
		}); err != nil {
			return nil, fmt.Errorf("question %d: %w", i+1, err)
		}
	}
	value.UpdatedAt = time.Now().UTC()
	if err := s.settings.WriteDocument(ctx, orangeDowngradeConfigKey, value, updatedBy); err != nil {
		return nil, err
	}
	s.resetSchedule(value.CronExpression)
	return &value, nil
}

// normalizeGroupIDs rejects duplicates, unknown groups, inactive groups, and
// platforms the gateway scheduler cannot route the IQ probe through.
func (s *OrangeDowngradeTestService) normalizeGroupIDs(ctx context.Context, input []int64) ([]int64, error) {
	if len(input) == 0 {
		return nil, errors.New("select at least one group")
	}
	if len(input) > orangeDowngradeMaxGroups {
		return nil, fmt.Errorf("select at most %d groups", orangeDowngradeMaxGroups)
	}
	if s.groups == nil {
		return nil, errors.New("group repository is unavailable")
	}
	seen := make(map[int64]struct{}, len(input))
	result := make([]int64, 0, len(input))
	for _, id := range input {
		if id <= 0 {
			return nil, errors.New("invalid group id")
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		group, err := s.groups.GetByIDLite(ctx, id)
		if err != nil || group == nil {
			return nil, fmt.Errorf("group %d not found", id)
		}
		if group.Status != StatusActive {
			return nil, fmt.Errorf("group %q is not active", group.Name)
		}
		if group.Platform != PlatformComposite && !orangeIQTestSupportedPlatform(group.Platform) {
			return nil, fmt.Errorf("group %q platform %q is not supported", group.Name, group.Platform)
		}
		result = append(result, id)
	}
	return result, nil
}

func (s *OrangeDowngradeTestService) Latest(ctx context.Context) (*OrangeDowngradeLatest, error) {
	var value OrangeDowngradeLatest
	if err := s.settings.ReadDocument(ctx, orangeDowngradeLatestKey, &value); err != nil {
		return nil, err
	}
	if value.Results == nil {
		value.Results = []OrangeDowngradeResult{}
	}
	return &value, nil
}

// PublicLatest exposes the latest run only while the display switch is on and
// strips the account that happened to serve each request.
func (s *OrangeDowngradeTestService) PublicLatest(ctx context.Context) (*OrangeDowngradeLatest, error) {
	visible, err := s.settings.IsEnabled(ctx, OrangeSettingDowngradeTestVisibleEnabled)
	if err != nil || !visible {
		return nil, errors.New("downgrade detection is disabled")
	}
	value, err := s.Latest(ctx)
	if err != nil {
		return nil, err
	}
	results := make([]OrangeDowngradeResult, len(value.Results))
	for i, row := range value.Results {
		row.AccountID = 0
		row.AccountName = ""
		results[i] = row
	}
	value.Results = results
	return value, nil
}

func (s *OrangeDowngradeTestService) Start() {
	if s == nil {
		return
	}
	s.cronMu.Lock()
	defer s.cronMu.Unlock()
	if s.cron != nil {
		return
	}
	c := cron.New(cron.WithLocation(s.location))
	if s.history != nil {
		_, _ = c.AddFunc("17 * * * *", s.pruneChecks)
	}
	if _, err := c.AddFunc("* * * * *", s.tick); err != nil {
		return
	}
	s.cron = c
	expression := orangeDowngradeDefaultCron
	if stored, err := s.Config(context.Background()); err == nil && stored.CronExpression != "" {
		expression = stored.CronExpression
	}
	s.nextRun = nextOrangeDowngradeRun(expression, time.Now().In(s.location))
	c.Start()
}

func (s *OrangeDowngradeTestService) Stop() {
	if s == nil {
		return
	}
	s.cronMu.Lock()
	c := s.cron
	s.cron = nil
	s.cronMu.Unlock()
	if c != nil {
		stopped := c.Stop()
		select {
		case <-stopped.Done():
		case <-time.After(3 * time.Second):
		}
	}
}

func (s *OrangeDowngradeTestService) resetSchedule(expression string) {
	s.cronMu.Lock()
	s.nextRun = nextOrangeDowngradeRun(expression, time.Now().In(s.location))
	s.cronMu.Unlock()
}

func (s *OrangeDowngradeTestService) tick() {
	s.cronMu.Lock()
	due := !s.nextRun.IsZero() && !time.Now().In(s.location).Before(s.nextRun)
	s.cronMu.Unlock()
	if !due {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Minute)
	defer cancel()
	cfg, err := s.Config(ctx)
	if err != nil {
		return
	}
	schedule, err := cron.ParseStandard(cfg.CronExpression)
	if err != nil {
		return
	}
	s.cronMu.Lock()
	s.nextRun = schedule.Next(time.Now().In(s.location))
	s.cronMu.Unlock()
	enabled, err := s.settings.IsEnabled(ctx, OrangeSettingDowngradeTestScheduleEnabled)
	if err != nil || !enabled || !orangeDowngradeConfigRunnable(cfg) {
		return
	}
	if !s.runMu.TryLock() {
		return
	}
	defer s.runMu.Unlock()
	if err := s.run(ctx, cfg, false); err != nil {
		s.writeFailedRun(ctx, err)
	}
}

// RunNow lets an administrator validate the saved configuration immediately
// instead of waiting for the next cron occurrence. The probe runs in the
// background because one run can span many groups; the admin page polls the
// latest snapshot for progress.
func (s *OrangeDowngradeTestService) RunNow(ctx context.Context) error {
	cfg, err := s.Config(ctx)
	if err != nil {
		return err
	}
	if !orangeDowngradeConfigRunnable(cfg) {
		return errors.New("configure groups, a model, and at least one question first")
	}
	if !s.runMu.TryLock() {
		return errors.New("a downgrade detection run is already in progress")
	}
	go func() {
		defer s.runMu.Unlock()
		runCtx, cancel := context.WithTimeout(context.Background(), 45*time.Minute)
		defer cancel()
		if err := s.run(runCtx, cfg, true); err != nil {
			s.writeFailedRun(runCtx, err)
		}
	}()
	return nil
}

func (s *OrangeDowngradeTestService) writeFailedRun(ctx context.Context, cause error) {
	finished := time.Now().UTC()
	_ = s.settings.WriteDocument(ctx, orangeDowngradeLatestKey, OrangeDowngradeLatest{
		LastRunAt: &finished,
		Results: []OrangeDowngradeResult{{
			Status: "failed", Verdict: OrangeIQVerdictUnknown,
			ErrorMessage: orangeDowngradePublicAnswer(cause.Error()), FinishedAt: finished,
		}},
	}, 0)
}

type orangeDowngradeJob struct {
	groupID  int64
	qIndex   int
	question OrangeDowngradeQuestion
}

func (s *OrangeDowngradeTestService) run(ctx context.Context, cfg *OrangeDowngradeConfig, manual bool) error {
	if cfg == nil || !orangeDowngradeConfigRunnable(cfg) {
		return errors.New("scheduled downgrade detection is not configured")
	}
	if s.groupTests == nil {
		return errors.New("group test service is unavailable")
	}
	finishChecks := s.beginChecks(cfg, manual)
	var results []OrangeDowngradeResult
	defer func() { finishChecks(results) }()
	groups := make([]*Group, 0, len(cfg.GroupIDs))
	for _, id := range cfg.GroupIDs {
		group, err := s.groups.GetByIDLite(ctx, id)
		if err != nil || group == nil {
			return fmt.Errorf("group %d is unavailable", id)
		}
		groups = append(groups, group)
	}

	jobs := make([]orangeDowngradeJob, 0, len(groups)*len(cfg.Questions))
	for _, group := range groups {
		for i, question := range cfg.Questions {
			jobs = append(jobs, orangeDowngradeJob{groupID: group.ID, qIndex: i, question: question})
		}
	}
	results = make([]OrangeDowngradeResult, len(jobs))
	for index, job := range jobs {
		group := groups[index/len(cfg.Questions)]
		results[index] = OrangeDowngradeResult{
			GroupID: group.ID, GroupName: group.Name, GroupPlatform: group.Platform,
			Model: cfg.Model, ReasoningEffort: cfg.ReasoningEffort,
			Prompt: job.question.Prompt, ExpectedAnswer: job.question.ExpectedAnswer,
			Verdict: OrangeIQVerdictUnknown, Status: "failed", FinishedAt: time.Now().UTC(),
		}
	}

	work := make(chan int)
	var wg sync.WaitGroup
	workers := orangeDowngradeClampWorkers(cfg.Concurrency)
	if workers > len(jobs) {
		workers = len(jobs)
	}
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range work {
				results[index] = s.runJob(ctx, jobs[index], results[index], cfg)
			}
		}()
	}
	for index := range jobs {
		work <- index
	}
	close(work)
	wg.Wait()

	finished := time.Now().UTC()
	latest := OrangeDowngradeLatest{LastRunAt: &finished, Results: results}
	return s.settings.WriteDocument(ctx, orangeDowngradeLatestKey, latest, 0)
}

func (s *OrangeDowngradeTestService) runJob(ctx context.Context, job orangeDowngradeJob, row OrangeDowngradeResult, cfg *OrangeDowngradeConfig) OrangeDowngradeResult {
	result, err := s.groupTests.Run(ctx, OrangeIQTestInput{
		GroupID: job.groupID, Model: cfg.Model, ReasoningEffort: cfg.ReasoningEffort,
		Prompt: job.question.Prompt, ExpectedAnswer: job.question.ExpectedAnswer,
		MatchMode: job.question.MatchMode, AppendAnswerOnly: cfg.AppendAnswerOnly,
	})
	if err != nil {
		row.ErrorMessage = orangeDowngradePublicAnswer(err.Error())
		return row
	}
	row.GroupID = result.GroupID
	row.GroupName = result.GroupName
	row.GroupPlatform = result.GroupPlatform
	if result.RequestedModel != "" {
		row.Model = result.RequestedModel
	}
	if result.RequestedEffort != "" {
		row.ReasoningEffort = result.RequestedEffort
	}
	row.AccountID = result.AccountID
	row.AccountName = result.AccountName
	row.Answer = orangeDowngradePublicAnswer(result.AnswerText)
	row.Status = result.Status
	row.Verdict = result.Verdict
	row.Passed = result.Verdict == OrangeIQVerdictCorrect
	row.FinishedAt = result.FinishedAt
	if !result.firstRequestAt.IsZero() {
		row.StartedAt = result.firstRequestAt.UTC()
		duration := result.FinishedAt.Sub(result.firstRequestAt).Milliseconds()
		row.DurationMS = &duration
	}
	row.ErrorMessage = orangeDowngradePublicAnswer(strings.TrimSpace(result.ErrorMessage))
	return row
}

func orangeDowngradeConfigRunnable(cfg *OrangeDowngradeConfig) bool {
	return cfg != nil && len(cfg.GroupIDs) > 0 && strings.TrimSpace(cfg.Model) != "" && len(cfg.Questions) > 0
}

// orangeDowngradeClampWorkers keeps the probe fan-out inside the range the
// admin UI offers. A zero value comes from documents written before the field
// existed, so it falls back to the default instead of serializing the run.
func orangeDowngradeClampWorkers(value int) int {
	if value <= 0 {
		return orangeDowngradeDefaultWorkers
	}
	if value > orangeDowngradeMaxWorkers {
		return orangeDowngradeMaxWorkers
	}
	return value
}

func nextOrangeDowngradeRun(expression string, now time.Time) time.Time {
	schedule, err := cron.ParseStandard(expression)
	if err != nil {
		return time.Time{}
	}
	return schedule.Next(now)
}

func orangeDowngradePublicAnswer(value string) string {
	runes := []rune(value)
	if len(runes) <= orangeDowngradeAnswerLimit {
		return value
	}
	return string(runes[:orangeDowngradeAnswerLimit]) + "..."
}
