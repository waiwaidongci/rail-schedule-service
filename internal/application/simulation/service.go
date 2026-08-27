package simulation

import (
	"context"
	"fmt"
	"time"

	"github.com/example/rail-schedule-service/internal/domain/schedule"
	domain "github.com/example/rail-schedule-service/internal/domain/simulation"
	enginepkg "github.com/example/rail-schedule-service/internal/infrastructure/engine"
)

type Clock interface{ Now() time.Time }

type Dispatcher interface {
	Enqueue(context.Context, string) error
}

type Analyzer interface {
	Analyze(context.Context, domain.Job) (enginepkg.Result, error)
}

type Logger interface {
	Info(string, map[string]any)
	Error(string, map[string]any)
}

type Service struct {
	repository domain.Repository
	schedules  schedule.Repository
	dispatcher Dispatcher
	analyzer   Analyzer
	clock      Clock
	logger     Logger
}

type SubmitCommand struct {
	VersionID      string
	Scope          domain.Scope
	ResourceIDs    []string
	MaxAttempts    int
	IdempotencyKey string
}

func NewService(repository domain.Repository, schedules schedule.Repository, dispatcher Dispatcher, analyzer Analyzer, clock Clock, logger Logger) *Service {
	return &Service{repository: repository, schedules: schedules, dispatcher: dispatcher, analyzer: analyzer, clock: clock, logger: logger}
}

func (service *Service) Submit(ctx context.Context, command SubmitCommand) (domain.Job, bool, error) {
	version, err := service.schedules.GetVersion(ctx, command.VersionID)
	if err != nil {
		return domain.Job{}, false, fmt.Errorf("resolve simulation version: %w", err)
	}
	if version.Status != schedule.VersionPublished {
		return domain.Job{}, false, fmt.Errorf("submit simulation: %w: version is %s", schedule.ErrInvalidState, version.Status)
	}
	if command.MaxAttempts == 0 {
		command.MaxAttempts = 3
	}
	now := service.clock.Now().UTC()
	job := domain.Job{
		VersionID: command.VersionID, Scope: command.Scope,
		ResourceIDs: append([]string(nil), command.ResourceIDs...), Status: domain.StatusQueued,
		MaxAttempts: command.MaxAttempts, IdempotencyKey: command.IdempotencyKey,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := domain.ValidateJob(job); err != nil {
		return domain.Job{}, false, fmt.Errorf("validate simulation: %w", err)
	}
	created, duplicate, err := service.repository.CreateJob(ctx, job)
	if err != nil {
		return domain.Job{}, false, fmt.Errorf("create simulation: %w", err)
	}
	if duplicate {
		return created, true, nil
	}
	if err := service.dispatcher.Enqueue(ctx, created.ID); err != nil {
		created.Status = domain.StatusFailed
		created.Error = "queue unavailable"
		created.UpdatedAt = service.clock.Now().UTC()
		_ = service.repository.UpdateJob(context.Background(), created)
		return domain.Job{}, false, fmt.Errorf("enqueue simulation: %w", err)
	}
	service.logger.Info("simulation queued", map[string]any{"simulation_id": created.ID, "version_id": created.VersionID, "scope": created.Scope})
	return created, false, nil
}

func (service *Service) Get(ctx context.Context, id string) (domain.Job, error) {
	job, err := service.repository.GetJob(ctx, id)
	if err != nil {
		return domain.Job{}, fmt.Errorf("get simulation %s: %w", id, err)
	}
	return job, nil
}

func (service *Service) List(ctx context.Context, versionID string) ([]domain.Job, error) {
	jobs, err := service.repository.ListJobs(ctx, versionID)
	if err != nil {
		return nil, fmt.Errorf("list simulations: %w", err)
	}
	return jobs, nil
}

func (service *Service) Conflicts(ctx context.Context, id string, query domain.Query) ([]domain.Conflict, int, error) {
	conflicts, total, err := service.repository.ListConflicts(ctx, id, query)
	if err != nil {
		return nil, 0, fmt.Errorf("list conflicts: %w", err)
	}
	return conflicts, total, nil
}

func (service *Service) Snapshots(ctx context.Context, id string) ([]domain.Snapshot, error) {
	snapshots, err := service.repository.ListSnapshots(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("list snapshots: %w", err)
	}
	return snapshots, nil
}

func (service *Service) Cancel(ctx context.Context, id string) (domain.Job, error) {
	job, err := service.repository.GetJob(ctx, id)
	if err != nil {
		return domain.Job{}, fmt.Errorf("resolve simulation to cancel: %w", err)
	}
	if !job.CanCancel() {
		return domain.Job{}, fmt.Errorf("cancel simulation: %w: current status %s", domain.ErrInvalidState, job.Status)
	}
	if err := domain.ValidateTransition(job.Status, domain.StatusCancelled); err != nil {
		return domain.Job{}, err
	}
	now := service.clock.Now().UTC()
	job.Status = domain.StatusCancelled
	job.FinishedAt = &now
	job.UpdatedAt = now
	if err := service.repository.UpdateJob(ctx, job); err != nil {
		return domain.Job{}, fmt.Errorf("persist cancellation: %w", err)
	}
	service.logger.Info("simulation cancelled", map[string]any{"simulation_id": job.ID})
	return job, nil
}

func (service *Service) Retry(ctx context.Context, id string) (domain.Job, error) {
	job, err := service.repository.GetJob(ctx, id)
	if err != nil {
		return domain.Job{}, fmt.Errorf("resolve simulation to retry: %w", err)
	}
	if !job.CanRetry() {
		return domain.Job{}, fmt.Errorf("retry simulation: %w: current status %s", domain.ErrInvalidState, job.Status)
	}
	if job.Attempt >= job.MaxAttempts {
		return domain.Job{}, fmt.Errorf("retry simulation: %w: maximum attempts reached", domain.ErrInvalidState)
	}
	if err := domain.ValidateTransition(job.Status, domain.StatusQueued); err != nil {
		return domain.Job{}, err
	}
	job.Status = domain.StatusQueued
	job.Error = ""
	job.StartedAt = nil
	job.FinishedAt = nil
	job.UpdatedAt = service.clock.Now().UTC()
	if err := service.repository.DeleteConflicts(ctx, id); err != nil {
		return domain.Job{}, fmt.Errorf("clear prior conflicts: %w", err)
	}
	if err := service.repository.UpdateJob(ctx, job); err != nil {
		return domain.Job{}, fmt.Errorf("persist retry: %w", err)
	}
	if err := service.dispatcher.Enqueue(ctx, job.ID); err != nil {
		return domain.Job{}, fmt.Errorf("enqueue retry: %w", err)
	}
	return job, nil
}

func (service *Service) Execute(ctx context.Context, id string) error {
	job, err := service.repository.GetJob(ctx, id)
	if err != nil {
		return fmt.Errorf("load queued simulation: %w", err)
	}
	if job.Status != domain.StatusQueued {
		return nil
	}
	if err := domain.ValidateTransition(job.Status, domain.StatusRunning); err != nil {
		return err
	}
	now := service.clock.Now().UTC()
	job.Status = domain.StatusRunning
	job.Attempt++
	job.StartedAt = &now
	job.UpdatedAt = now
	if err := service.repository.UpdateJob(ctx, job); err != nil {
		return fmt.Errorf("mark simulation running: %w", err)
	}
	service.logger.Info("simulation started", map[string]any{"simulation_id": job.ID, "version_id": job.VersionID, "attempt": job.Attempt})
	result, analyzeErr := service.analyzer.Analyze(ctx, job)
	latest, getErr := service.repository.GetJob(context.Background(), id)
	if getErr == nil && latest.Status == domain.StatusCancelled {
		return nil
	}
	if analyzeErr != nil {
		return service.fail(job, analyzeErr)
	}
	if err := service.repository.AddConflicts(ctx, job.ID, result.Conflicts); err != nil {
		return service.fail(job, fmt.Errorf("save conflicts: %w", err))
	}
	severityCount := map[string]int{"critical": 0, "warning": 0, "info": 0}
	for _, conflict := range result.Conflicts {
		severityCount[conflict.Severity]++
	}
	snapshot := domain.Snapshot{
		SimulationID: job.ID, VersionID: job.VersionID, Attempt: job.Attempt,
		PlanCount: result.PlanCount, SegmentCount: result.SegmentCount, ConflictCount: len(result.Conflicts),
		SeverityCount: severityCount, Digest: digest(result.Conflicts), CreatedAt: service.clock.Now().UTC(),
	}
	if _, err := service.repository.CreateSnapshot(ctx, snapshot); err != nil {
		return service.fail(job, fmt.Errorf("save snapshot: %w", err))
	}
	finished := service.clock.Now().UTC()
	job.Status = domain.StatusCompleted
	job.ConflictCount = len(result.Conflicts)
	job.FinishedAt = &finished
	job.UpdatedAt = finished
	if err := service.repository.UpdateJob(ctx, job); err != nil {
		return fmt.Errorf("mark simulation completed: %w", err)
	}
	service.logger.Info("simulation completed", map[string]any{"simulation_id": job.ID, "conflict_count": len(result.Conflicts), "digest": snapshot.Digest})
	return nil
}

func (service *Service) fail(job domain.Job, cause error) error {
	finished := service.clock.Now().UTC()
	job.Status = domain.StatusFailed
	job.Error = cause.Error()
	job.FinishedAt = &finished
	job.UpdatedAt = finished
	if updateErr := service.repository.UpdateJob(context.Background(), job); updateErr != nil {
		service.logger.Error("simulation failed and status update failed", map[string]any{"simulation_id": job.ID, "error": cause.Error(), "update_error": updateErr.Error()})
		return fmt.Errorf("simulate: %w; update status: %v", cause, updateErr)
	}
	service.logger.Error("simulation failed", map[string]any{"simulation_id": job.ID, "error": cause.Error(), "attempt": job.Attempt})
	return fmt.Errorf("simulate: %w", cause)
}
