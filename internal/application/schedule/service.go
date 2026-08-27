package schedule

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/example/rail-schedule-service/internal/domain/constraint"
	"github.com/example/rail-schedule-service/internal/domain/network"
	domain "github.com/example/rail-schedule-service/internal/domain/schedule"
)

type Clock interface {
	Now() time.Time
}

type Service struct {
	repository        domain.Repository
	networkRepository network.Repository
	ruleRepository    constraint.Repository
	clock             Clock
}

type CreateVersionCommand struct {
	Name        string
	Description string
}

type CreatePlanCommand struct {
	VersionID   string
	TrainNumber string
	Name        string
	Direction   string
	Priority    int
}

type CreateSegmentCommand struct {
	PlanID      string
	Sequence    int
	Kind        domain.SegmentKind
	ResourceID  string
	Direction   string
	Track       int
	Platform    int
	ArrivalAt   time.Time
	DepartureAt time.Time
}

type CreateWindowCommand struct {
	VersionID  string
	ResourceID string
	Kind       string
	StartAt    time.Time
	EndAt      time.Time
	Capacity   int
	Reason     string
}

type CreateRuleCommand struct {
	VersionID      string
	Name           string
	Type           constraint.RuleType
	Severity       constraint.Severity
	Enabled        bool
	Threshold      int
	ResourceFilter []string
	Parameters     map[string]int
}

func NewService(repository domain.Repository, networkRepository network.Repository, ruleRepository constraint.Repository, clock Clock) *Service {
	return &Service{repository: repository, networkRepository: networkRepository, ruleRepository: ruleRepository, clock: clock}
}

func (service *Service) CreateVersion(ctx context.Context, command CreateVersionCommand) (domain.TimetableVersion, error) {
	now := service.clock.Now().UTC()
	version := domain.TimetableVersion{
		Name:        strings.TrimSpace(command.Name),
		Description: strings.TrimSpace(command.Description),
		Status:      domain.VersionDraft,
		Revision:    1,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := domain.ValidateVersion(version); err != nil {
		return domain.TimetableVersion{}, fmt.Errorf("validate version: %w", err)
	}
	created, err := service.repository.CreateVersion(ctx, version)
	if err != nil {
		return domain.TimetableVersion{}, fmt.Errorf("create version: %w", err)
	}
	return created, nil
}

func (service *Service) GetVersion(ctx context.Context, id string) (domain.TimetableVersion, error) {
	version, err := service.repository.GetVersion(ctx, id)
	if err != nil {
		return domain.TimetableVersion{}, fmt.Errorf("get version %s: %w", id, err)
	}
	return version, nil
}

func (service *Service) ListVersions(ctx context.Context) ([]domain.TimetableVersion, error) {
	versions, err := service.repository.ListVersions(ctx)
	if err != nil {
		return nil, fmt.Errorf("list versions: %w", err)
	}
	return versions, nil
}

func (service *Service) PublishVersion(ctx context.Context, id string) (domain.TimetableVersion, error) {
	version, err := service.repository.GetVersion(ctx, id)
	if err != nil {
		return domain.TimetableVersion{}, fmt.Errorf("resolve version: %w", err)
	}
	if version.Status != domain.VersionDraft {
		return domain.TimetableVersion{}, fmt.Errorf("publish version: %w: current status %s", domain.ErrInvalidState, version.Status)
	}
	plans, err := service.repository.ListPlans(ctx, id)
	if err != nil {
		return domain.TimetableVersion{}, fmt.Errorf("load plans before publish: %w", err)
	}
	if len(plans) == 0 {
		return domain.TimetableVersion{}, fmt.Errorf("publish version: %w: at least one plan is required", domain.ErrInvalid)
	}
	for _, plan := range plans {
		segments, listErr := service.repository.ListSegments(ctx, plan.ID)
		if listErr != nil {
			return domain.TimetableVersion{}, fmt.Errorf("load plan %s segments: %w", plan.ID, listErr)
		}
		if len(segments) == 0 {
			return domain.TimetableVersion{}, fmt.Errorf("publish version: %w: plan %s has no segments", domain.ErrInvalid, plan.ID)
		}
		if validationErr := domain.EnsureNoSelfOverlap(segments); validationErr != nil {
			return domain.TimetableVersion{}, fmt.Errorf("publish version: %w", validationErr)
		}
	}
	now := service.clock.Now().UTC()
	version.Status = domain.VersionPublished
	version.PublishedAt = &now
	version.UpdatedAt = now
	version.Revision++
	if err := service.repository.UpdateVersion(ctx, version); err != nil {
		return domain.TimetableVersion{}, fmt.Errorf("persist published version: %w", err)
	}
	return version, nil
}

func (service *Service) CreatePlan(ctx context.Context, command CreatePlanCommand) (domain.TrainPlan, error) {
	version, err := service.repository.GetVersion(ctx, command.VersionID)
	if err != nil {
		return domain.TrainPlan{}, fmt.Errorf("resolve plan version: %w", err)
	}
	if version.Status != domain.VersionDraft {
		return domain.TrainPlan{}, fmt.Errorf("create plan: %w", domain.ErrVersionFrozen)
	}
	now := service.clock.Now().UTC()
	plan := domain.TrainPlan{
		VersionID:   command.VersionID,
		TrainNumber: strings.TrimSpace(command.TrainNumber),
		Name:        strings.TrimSpace(command.Name),
		Direction:   command.Direction,
		Priority:    command.Priority,
		Status:      domain.PlanDraft,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := domain.ValidatePlan(plan); err != nil {
		return domain.TrainPlan{}, fmt.Errorf("validate plan: %w", err)
	}
	created, err := service.repository.CreatePlan(ctx, plan)
	if err != nil {
		return domain.TrainPlan{}, fmt.Errorf("create plan: %w", err)
	}
	return created, nil
}

func (service *Service) ListPlans(ctx context.Context, versionID string) ([]domain.TrainPlan, error) {
	plans, err := service.repository.ListPlans(ctx, versionID)
	if err != nil {
		return nil, fmt.Errorf("list plans: %w", err)
	}
	return plans, nil
}

func (service *Service) CreateSegment(ctx context.Context, command CreateSegmentCommand) (domain.TimeSegment, error) {
	plan, err := service.repository.GetPlan(ctx, command.PlanID)
	if err != nil {
		return domain.TimeSegment{}, fmt.Errorf("resolve segment plan: %w", err)
	}
	version, err := service.repository.GetVersion(ctx, plan.VersionID)
	if err != nil {
		return domain.TimeSegment{}, fmt.Errorf("resolve segment version: %w", err)
	}
	if version.Status != domain.VersionDraft {
		return domain.TimeSegment{}, fmt.Errorf("create segment: %w", domain.ErrVersionFrozen)
	}
	if command.Kind == domain.SegmentSection {
		section, sectionErr := service.networkRepository.GetSection(ctx, command.ResourceID)
		if sectionErr != nil {
			return domain.TimeSegment{}, fmt.Errorf("resolve section: %w", sectionErr)
		}
		if command.Track > section.TrackCount {
			return domain.TimeSegment{}, fmt.Errorf("validate track: %w: section has %d tracks", domain.ErrInvalid, section.TrackCount)
		}
	} else if command.Kind == domain.SegmentStation {
		station, stationErr := service.networkRepository.GetStation(ctx, command.ResourceID)
		if stationErr != nil {
			return domain.TimeSegment{}, fmt.Errorf("resolve station: %w", stationErr)
		}
		if command.Platform > station.PlatformCapacity {
			return domain.TimeSegment{}, fmt.Errorf("validate platform: %w: station has %d platforms", domain.ErrInvalid, station.PlatformCapacity)
		}
	}
	segment := domain.TimeSegment{
		PlanID: command.PlanID, Sequence: command.Sequence, Kind: command.Kind,
		ResourceID: command.ResourceID, Direction: command.Direction,
		Track: command.Track, Platform: command.Platform,
		ArrivalAt: command.ArrivalAt.UTC(), DepartureAt: command.DepartureAt.UTC(), CreatedAt: service.clock.Now().UTC(),
	}
	if err := domain.ValidateSegment(segment); err != nil {
		return domain.TimeSegment{}, fmt.Errorf("validate segment: %w", err)
	}
	existing, err := service.repository.ListSegments(ctx, command.PlanID)
	if err != nil {
		return domain.TimeSegment{}, fmt.Errorf("list existing segments: %w", err)
	}
	if err := domain.EnsureNoSelfOverlap(append(existing, segment)); err != nil {
		return domain.TimeSegment{}, fmt.Errorf("check plan timeline: %w", err)
	}
	created, err := service.repository.CreateSegment(ctx, segment)
	if err != nil {
		return domain.TimeSegment{}, fmt.Errorf("create segment: %w", err)
	}
	return created, nil
}

func (service *Service) ListSegments(ctx context.Context, planID string) ([]domain.TimeSegment, error) {
	segments, err := service.repository.ListSegments(ctx, planID)
	if err != nil {
		return nil, fmt.Errorf("list segments: %w", err)
	}
	domain.SortSegments(segments)
	return segments, nil
}

func (service *Service) CreateWindow(ctx context.Context, command CreateWindowCommand) (domain.ResourceWindow, error) {
	version, err := service.repository.GetVersion(ctx, command.VersionID)
	if err != nil {
		return domain.ResourceWindow{}, fmt.Errorf("resolve window version: %w", err)
	}
	if version.Status != domain.VersionDraft {
		return domain.ResourceWindow{}, fmt.Errorf("create window: %w", domain.ErrVersionFrozen)
	}
	window := domain.ResourceWindow{VersionID: command.VersionID, ResourceID: command.ResourceID, Kind: command.Kind, StartAt: command.StartAt.UTC(), EndAt: command.EndAt.UTC(), Capacity: command.Capacity, Reason: strings.TrimSpace(command.Reason), CreatedAt: service.clock.Now().UTC()}
	if err := domain.ValidateWindow(window); err != nil {
		return domain.ResourceWindow{}, fmt.Errorf("validate window: %w", err)
	}
	created, err := service.repository.CreateWindow(ctx, window)
	if err != nil {
		return domain.ResourceWindow{}, fmt.Errorf("create window: %w", err)
	}
	return created, nil
}

func (service *Service) ListWindows(ctx context.Context, versionID string) ([]domain.ResourceWindow, error) {
	windows, err := service.repository.ListWindows(ctx, versionID)
	if err != nil {
		return nil, fmt.Errorf("list windows: %w", err)
	}
	return windows, nil
}

func (service *Service) CreateRule(ctx context.Context, command CreateRuleCommand) (constraint.Rule, error) {
	version, err := service.repository.GetVersion(ctx, command.VersionID)
	if err != nil {
		return constraint.Rule{}, fmt.Errorf("resolve rule version: %w", err)
	}
	if version.Status != domain.VersionDraft {
		return constraint.Rule{}, fmt.Errorf("create rule: %w", domain.ErrVersionFrozen)
	}
	now := service.clock.Now().UTC()
	rule := constraint.Rule{VersionID: command.VersionID, Name: strings.TrimSpace(command.Name), Type: command.Type, Severity: command.Severity, Enabled: command.Enabled, Threshold: command.Threshold, ResourceFilter: append([]string(nil), command.ResourceFilter...), Parameters: command.Parameters, CreatedAt: now, UpdatedAt: now}
	if err := constraint.Validate(rule); err != nil {
		return constraint.Rule{}, fmt.Errorf("validate rule: %w", err)
	}
	created, err := service.ruleRepository.CreateRule(ctx, rule)
	if err != nil {
		return constraint.Rule{}, fmt.Errorf("create rule: %w", err)
	}
	return created, nil
}

func (service *Service) ListRules(ctx context.Context, versionID string) ([]constraint.Rule, error) {
	rules, err := service.ruleRepository.ListRules(ctx, versionID)
	if err != nil {
		return nil, fmt.Errorf("list rules: %w", err)
	}
	constraint.SortRules(rules)
	return rules, nil
}
