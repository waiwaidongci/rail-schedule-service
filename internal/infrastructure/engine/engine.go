package engine

import (
	"context"
	"fmt"
	"sort"

	"github.com/example/rail-schedule-service/internal/domain/constraint"
	"github.com/example/rail-schedule-service/internal/domain/network"
	"github.com/example/rail-schedule-service/internal/domain/schedule"
	"github.com/example/rail-schedule-service/internal/domain/simulation"
)

type Result struct {
	Conflicts    []simulation.Conflict
	PlanCount    int
	SegmentCount int
}

type Engine struct {
	schedules schedule.Repository
	network   network.Repository
	rules     constraint.Repository
}

type occupiedSegment struct {
	plan    schedule.TrainPlan
	segment schedule.TimeSegment
}

func New(schedules schedule.Repository, networks network.Repository, rules constraint.Repository) *Engine {
	return &Engine{schedules: schedules, network: networks, rules: rules}
}

func (engine *Engine) Analyze(ctx context.Context, job simulation.Job) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	version, err := engine.schedules.GetVersion(ctx, job.VersionID)
	if err != nil {
		return Result{}, fmt.Errorf("load simulation version: %w", err)
	}
	if version.Status != schedule.VersionPublished {
		return Result{}, fmt.Errorf("analyze timetable: %w: version must be published", schedule.ErrInvalidState)
	}
	plans, err := engine.schedules.ListPlans(ctx, job.VersionID)
	if err != nil {
		return Result{}, fmt.Errorf("load plans: %w", err)
	}
	windows, err := engine.schedules.ListWindows(ctx, job.VersionID)
	if err != nil {
		return Result{}, fmt.Errorf("load resource windows: %w", err)
	}
	rules, err := engine.rules.ListRules(ctx, job.VersionID)
	if err != nil {
		return Result{}, fmt.Errorf("load rules: %w", err)
	}
	selected := make(map[string]bool)
	for _, resourceID := range job.ResourceIDs {
		selected[resourceID] = true
	}
	occupancies := make([]occupiedSegment, 0)
	segmentCount := 0
	for _, plan := range plans {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		segments, listErr := engine.schedules.ListSegments(ctx, plan.ID)
		if listErr != nil {
			return Result{}, fmt.Errorf("load plan %s segments: %w", plan.ID, listErr)
		}
		for _, segment := range segments {
			if job.Scope == simulation.ScopePartial && !selected[segment.ResourceID] {
				continue
			}
			occupancies = append(occupancies, occupiedSegment{plan: plan, segment: segment})
			segmentCount++
		}
	}
	byResource := make(map[string][]occupiedSegment)
	for _, occupancy := range occupancies {
		byResource[occupancy.segment.ResourceID] = append(byResource[occupancy.segment.ResourceID], occupancy)
	}
	conflicts := make([]simulation.Conflict, 0)
	for _, rule := range rules {
		if !rule.Enabled {
			continue
		}
		for resourceID, resourceOccupancies := range byResource {
			if err := ctx.Err(); err != nil {
				return Result{}, err
			}
			if !constraint.AppliesTo(rule, resourceID) {
				continue
			}
			sort.Slice(resourceOccupancies, func(i, j int) bool {
				return resourceOccupancies[i].segment.ArrivalAt.Before(resourceOccupancies[j].segment.ArrivalAt)
			})
			switch rule.Type {
			case constraint.RuleSectionOccupancy:
				conflicts = append(conflicts, engine.detectSectionOverlap(job, rule, resourceOccupancies)...)
			case constraint.RuleHeadway:
				conflicts = append(conflicts, engine.detectHeadway(job, rule, resourceOccupancies)...)
			case constraint.RulePlatformCapacity:
				conflicts = append(conflicts, engine.detectPlatformCapacity(ctx, job, rule, resourceOccupancies)...)
			case constraint.RuleDirection:
				conflicts = append(conflicts, engine.detectDirection(job, rule, resourceOccupancies)...)
			case constraint.RuleResourceWindow:
				conflicts = append(conflicts, engine.detectWindows(job, rule, resourceOccupancies, windows)...)
			}
		}
	}
	simulation.SortConflicts(conflicts)
	return Result{Conflicts: conflicts, PlanCount: len(plans), SegmentCount: segmentCount}, nil
}
