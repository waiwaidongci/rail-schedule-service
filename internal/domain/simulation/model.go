package simulation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrNotFound     = errors.New("simulation not found")
	ErrInvalid      = errors.New("invalid simulation")
	ErrInvalidState = errors.New("invalid simulation state transition")
)

type Status string

const (
	StatusQueued    Status = "queued"
	StatusRunning   Status = "running"
	StatusCompleted Status = "completed"
	StatusFailed    Status = "failed"
	StatusCancelled Status = "cancelled"
)

type Scope string

const (
	ScopeFull    Scope = "full"
	ScopePartial Scope = "partial"
)

type ConflictType string

const (
	ConflictSectionOverlap ConflictType = "section_overlap"
	ConflictHeadway        ConflictType = "headway"
	ConflictPlatform       ConflictType = "platform_capacity"
	ConflictDirection      ConflictType = "direction"
	ConflictWindow         ConflictType = "resource_window"
)

type Job struct {
	ID             string     `json:"id"`
	VersionID      string     `json:"version_id"`
	Scope          Scope      `json:"scope"`
	ResourceIDs    []string   `json:"resource_ids,omitempty"`
	Status         Status     `json:"status"`
	Attempt        int        `json:"attempt"`
	MaxAttempts    int        `json:"max_attempts"`
	IdempotencyKey string     `json:"idempotency_key,omitempty"`
	ConflictCount  int        `json:"conflict_count"`
	Error          string     `json:"error,omitempty"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

type Conflict struct {
	ID              string         `json:"id"`
	SimulationID    string         `json:"simulation_id"`
	VersionID       string         `json:"version_id"`
	Type            ConflictType   `json:"type"`
	Severity        string         `json:"severity"`
	RuleID          string         `json:"rule_id,omitempty"`
	ResourceID      string         `json:"resource_id"`
	PrimaryPlanID   string         `json:"primary_plan_id"`
	SecondaryPlanID string         `json:"secondary_plan_id,omitempty"`
	StartAt         time.Time      `json:"start_at"`
	EndAt           time.Time      `json:"end_at"`
	Message         string         `json:"message"`
	Details         map[string]any `json:"details,omitempty"`
	CreatedAt       time.Time      `json:"created_at"`
}

type Snapshot struct {
	ID            string         `json:"id"`
	SimulationID  string         `json:"simulation_id"`
	VersionID     string         `json:"version_id"`
	Attempt       int            `json:"attempt"`
	PlanCount     int            `json:"plan_count"`
	SegmentCount  int            `json:"segment_count"`
	ConflictCount int            `json:"conflict_count"`
	SeverityCount map[string]int `json:"severity_count"`
	Digest        string         `json:"digest"`
	CreatedAt     time.Time      `json:"created_at"`
}

type Query struct {
	Severity   string
	Type       ConflictType
	ResourceID string
	Offset     int
	Limit      int
}

type Repository interface {
	CreateJob(context.Context, Job) (Job, bool, error)
	GetJob(context.Context, string) (Job, error)
	ListJobs(context.Context, string) ([]Job, error)
	UpdateJob(context.Context, Job) error
	AddConflicts(context.Context, string, []Conflict) error
	ListConflicts(context.Context, string, Query) ([]Conflict, int, error)
	DeleteConflicts(context.Context, string) error
	CreateSnapshot(context.Context, Snapshot) (Snapshot, error)
	ListSnapshots(context.Context, string) ([]Snapshot, error)
}

func ValidateJob(job Job) error {
	if strings.TrimSpace(job.VersionID) == "" {
		return fmt.Errorf("%w: version is required", ErrInvalid)
	}
	if job.Scope != ScopeFull && job.Scope != ScopePartial {
		return fmt.Errorf("%w: unsupported scope", ErrInvalid)
	}
	if job.Scope == ScopePartial && len(job.ResourceIDs) == 0 {
		return fmt.Errorf("%w: partial simulation requires resource ids", ErrInvalid)
	}
	if job.MaxAttempts < 1 || job.MaxAttempts > 10 {
		return fmt.Errorf("%w: max attempts must be between 1 and 10", ErrInvalid)
	}
	return nil
}

func (job Job) Terminal() bool {
	return job.Status == StatusCompleted || job.Status == StatusFailed || job.Status == StatusCancelled
}

func (job Job) CanCancel() bool {
	return job.Status == StatusQueued || job.Status == StatusRunning
}

func (job Job) CanRetry() bool {
	return job.Status == StatusFailed || job.Status == StatusCancelled
}

func (job Job) Detached() Job {
	return job
}
