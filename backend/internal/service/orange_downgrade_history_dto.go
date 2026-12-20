package service

import "time"

// OrangeDowngradeCheck 仅暴露分组级指标，禁止在此嵌入含账号与题目的原始结果。
type OrangeDowngradeCheck struct {
	GroupID    int64      `json:"group_id"`
	RoundAt    time.Time  `json:"round_at"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	Model      string     `json:"model"`
	Effort     string     `json:"effort"`
	Manual     bool       `json:"manual"`
	Total      int        `json:"total"`
	Passed     int        `json:"passed"`
	Errors     int        `json:"errors"`
}

type OrangeDowngradeHistory struct {
	RequestedStart *time.Time             `json:"requested_start,omitempty"`
	RequestedEnd   *time.Time             `json:"requested_end,omitempty"`
	Visible        bool                   `json:"visible"`
	Scheduled      bool                   `json:"scheduled"`
	GroupIDs       []int64                `json:"group_ids,omitempty"`
	Planned        []time.Time            `json:"planned,omitempty"`
	Checks         []OrangeDowngradeCheck `json:"checks,omitempty"`
}
