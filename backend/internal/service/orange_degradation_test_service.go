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
	orangeDowngradeConfigKey    = "downgrade_test_config_v1"
	orangeDowngradeLatestKey    = "downgrade_test_latest_v1"
	orangeDowngradeMaxQuestions = 20
	orangeDowngradeAnswerLimit  = 4000
)

type OrangeDowngradeQuestion struct {
	Prompt         string `json:"prompt"`
	ExpectedAnswer string `json:"expected_answer"`
	MatchMode      string `json:"match_mode"`
}

type OrangeDowngradeConfig struct {
	AccountID       int64                     `json:"account_id"`
	Model           string                    `json:"model"`
	ReasoningEffort string                    `json:"reasoning_effort"`
	CronExpression  string                    `json:"cron_expression"`
	Questions       []OrangeDowngradeQuestion `json:"questions"`
	UpdatedAt       time.Time                 `json:"updated_at"`
}

type OrangeDowngradeResult struct {
	GroupName      string    `json:"group_name"`
	Prompt         string    `json:"prompt"`
	Answer         string    `json:"answer"`
	ExpectedAnswer string    `json:"expected_answer"`
	Verdict        string    `json:"verdict"`
	Passed         bool      `json:"passed"`
	Status         string    `json:"status"`
	FinishedAt     time.Time `json:"finished_at"`
}

type OrangeDowngradeLatest struct {
	LastRunAt *time.Time              `json:"last_run_at,omitempty"`
	Results   []OrangeDowngradeResult `json:"results"`
}

type OrangeDowngradeTestService struct {
	settings    *OrangeSettingsService
	tests       *AccountTestService
	groups      GroupRepository
	concurrency *ConcurrencyService
	location    *time.Location

	cronMu  sync.Mutex
	cron    *cron.Cron
	nextRun time.Time
	runMu   sync.Mutex
}

func NewOrangeDowngradeTestService(settings *OrangeSettingsService, tests *AccountTestService, groups GroupRepository, concurrency *ConcurrencyService, cfg *config.Config) *OrangeDowngradeTestService {
	loc := time.Local
	if cfg != nil {
		if parsed, err := time.LoadLocation(cfg.Timezone); err == nil && parsed != nil {
			loc = parsed
		}
	}
	return &OrangeDowngradeTestService{settings: settings, tests: tests, groups: groups, concurrency: concurrency, location: loc}
}

func (s *OrangeDowngradeTestService) Config(ctx context.Context) (*OrangeDowngradeConfig, error) {
	var value OrangeDowngradeConfig
	if err := s.settings.ReadDocument(ctx, orangeDowngradeConfigKey, &value); err != nil {
		return nil, err
	}
	if strings.TrimSpace(value.CronExpression) == "" {
		value.CronExpression = "0 * * * *"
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
		value.CronExpression = "0 * * * *"
	}
	if _, err := cron.ParseStandard(value.CronExpression); err != nil {
		return nil, fmt.Errorf("invalid cron expression: %w", err)
	}
	if value.AccountID <= 0 || value.Model == "" || len(value.Model) > 200 || len(value.Questions) == 0 || len(value.Questions) > orangeDowngradeMaxQuestions {
		return nil, errors.New("select one account, a model, and 1-20 questions")
	}
	caps, err := GetOrangeIQTestCapabilities(ctx, s.tests, value.AccountID)
	if err != nil {
		return nil, err
	}
	if !caps.Supported {
		return nil, fmt.Errorf("selected account is not supported: %s", caps.Reason)
	}
	modelSupported := false
	for _, model := range caps.Models {
		if model.ID == value.Model {
			modelSupported = true
			if value.ReasoningEffort != "" {
				found := false
				for _, effort := range model.ReasoningEfforts {
					if effort == value.ReasoningEffort {
						found = true
						break
					}
				}
				if !found {
					return nil, errors.New("reasoning effort is not supported by selected model")
				}
			}
			break
		}
	}
	if !modelSupported {
		return nil, errors.New("selected model is not supported by account")
	}
	for i := range value.Questions {
		value.Questions[i].Prompt = strings.TrimSpace(value.Questions[i].Prompt)
		value.Questions[i].ExpectedAnswer = strings.TrimSpace(value.Questions[i].ExpectedAnswer)
		if value.Questions[i].MatchMode == "" {
			value.Questions[i].MatchMode = "integer"
		}
		if value.Questions[i].Prompt == "" || value.Questions[i].ExpectedAnswer == "" {
			return nil, fmt.Errorf("question %d requires a prompt and expected answer", i+1)
		}
		if value.Questions[i].MatchMode != "integer" && value.Questions[i].MatchMode != "text" {
			return nil, fmt.Errorf("question %d has an invalid match mode", i+1)
		}
		if _, err := orangeIQNormalizeInput(OrangeIQTestInput{AccountID: value.AccountID, Model: value.Model, ReasoningEffort: value.ReasoningEffort, Prompt: value.Questions[i].Prompt, ExpectedAnswer: value.Questions[i].ExpectedAnswer, MatchMode: value.Questions[i].MatchMode, AppendAnswerOnly: true}); err != nil {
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

func (s *OrangeDowngradeTestService) Capabilities(ctx context.Context, accountID int64) (*OrangeIQCapabilities, error) {
	return GetOrangeIQTestCapabilities(ctx, s.tests, accountID)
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

func (s *OrangeDowngradeTestService) PublicLatest(ctx context.Context) (*OrangeDowngradeLatest, error) {
	visible, err := s.settings.IsEnabled(ctx, OrangeSettingDowngradeTestVisibleEnabled)
	if err != nil && !visible {
		return nil, errors.New("downgrade detection is disabled")
	}
	if !visible {
		return nil, errors.New("downgrade detection is disabled")
	}
	return s.Latest(ctx)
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
	if _, err := c.AddFunc("* * * * *", s.tick); err != nil {
		return
	}
	s.cron = c
	expression := "0 * * * *"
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
	if err != nil || !enabled || cfg.AccountID <= 0 || cfg.Model == "" || len(cfg.Questions) == 0 {
		return
	}
	if !s.runMu.TryLock() {
		return
	}
	defer s.runMu.Unlock()
	if err := s.run(ctx, cfg); err != nil {
		// Persist a visible failed snapshot rather than silently leaving stale success data.
		failedAt := time.Now().UTC()
		_ = s.settings.WriteDocument(ctx, orangeDowngradeLatestKey, OrangeDowngradeLatest{LastRunAt: &failedAt, Results: []OrangeDowngradeResult{{Status: "failed", Verdict: OrangeIQVerdictUnknown, FinishedAt: failedAt}}}, 0)
	}
}

func (s *OrangeDowngradeTestService) run(ctx context.Context, cfg *OrangeDowngradeConfig) error {
	if cfg == nil {
		return errors.New("scheduled degradation test is not configured")
	}
	account, accountErr := s.tests.accountRepo.GetByID(ctx, cfg.AccountID)
	groupName := "未分组"
	if accountErr == nil && account != nil && len(account.GroupIDs) > 0 && s.groups != nil {
		if group, groupErr := s.groups.GetByID(ctx, account.GroupIDs[0]); groupErr == nil && group != nil {
			groupName = group.Name
		}
	}
	runStarted := time.Now().UTC()
	latest := OrangeDowngradeLatest{LastRunAt: &runStarted, Results: make([]OrangeDowngradeResult, 0, len(cfg.Questions))}
	for _, question := range cfg.Questions {
		result, runErr := RunOrangeIQTest(ctx, s.tests, s.concurrency, OrangeIQTestInput{
			AccountID: cfg.AccountID, Model: cfg.Model, ReasoningEffort: cfg.ReasoningEffort,
			Prompt: question.Prompt, ExpectedAnswer: question.ExpectedAnswer, MatchMode: question.MatchMode, AppendAnswerOnly: true,
		})
		row := OrangeDowngradeResult{GroupName: groupName, Prompt: question.Prompt, ExpectedAnswer: question.ExpectedAnswer, Verdict: OrangeIQVerdictUnknown, Status: "failed", FinishedAt: time.Now().UTC()}
		if runErr != nil {
			row.Answer = orangeDowngradePublicAnswer(runErr.Error())
		} else {
			row.Answer = orangeDowngradePublicAnswer(result.AnswerText)
			row.Verdict = result.Verdict
			row.Status = result.Status
			row.Passed = result.Verdict == OrangeIQVerdictCorrect
			row.FinishedAt = result.FinishedAt
		}
		latest.Results = append(latest.Results, row)
	}
	finished := time.Now().UTC()
	latest.LastRunAt = &finished
	return s.settings.WriteDocument(ctx, orangeDowngradeLatestKey, latest, 0)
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
