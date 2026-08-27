package engine

import (
	"fmt"
	"time"

	"github.com/example/rail-schedule-service/internal/domain/constraint"
	"github.com/example/rail-schedule-service/internal/domain/schedule"
	"github.com/example/rail-schedule-service/internal/domain/simulation"
)

func (engine *Engine) detectDirection(job simulation.Job, rule constraint.Rule, values []occupiedSegment) []simulation.Conflict {
	conflicts := make([]simulation.Conflict, 0)
	for left := 0; left < len(values); left++ {
		first := values[left]
		if first.segment.Kind != schedule.SegmentSection {
			continue
		}
		for right := left + 1; right < len(values); right++ {
			second := values[right]
			if !second.segment.ArrivalAt.Before(first.segment.DepartureAt) {
				break
			}
			if second.segment.Kind != schedule.SegmentSection || first.plan.ID == second.plan.ID {
				continue
			}
			if first.segment.Track != second.segment.Track || first.segment.Direction == second.segment.Direction {
				continue
			}
			start, end := intersection(first.segment.ArrivalAt, first.segment.DepartureAt, second.segment.ArrivalAt, second.segment.DepartureAt)
			conflicts = append(conflicts, simulation.Conflict{
				SimulationID: job.ID, VersionID: job.VersionID, Type: simulation.ConflictDirection,
				Severity: string(rule.Severity), RuleID: rule.ID, ResourceID: first.segment.ResourceID,
				PrimaryPlanID: first.plan.ID, SecondaryPlanID: second.plan.ID,
				StartAt: start, EndAt: end,
				Message: fmt.Sprintf("opposing trains %s and %s share track %d", first.plan.TrainNumber, second.plan.TrainNumber, first.segment.Track),
				Details: map[string]any{"first_direction": first.segment.Direction, "second_direction": second.segment.Direction}, CreatedAt: time.Now().UTC(),
			})
		}
	}
	return conflicts
}

func (engine *Engine) detectWindows(job simulation.Job, rule constraint.Rule, values []occupiedSegment, windows []schedule.ResourceWindow) []simulation.Conflict {
	conflicts := make([]simulation.Conflict, 0)
	for _, occupancy := range values {
		for _, window := range windows {
			if window.ResourceID != occupancy.segment.ResourceID {
				continue
			}
			if !overlaps(occupancy.segment.ArrivalAt, occupancy.segment.DepartureAt, window.StartAt, window.EndAt) {
				continue
			}
			if window.Capacity > 0 {
				continue
			}
			start, end := intersection(occupancy.segment.ArrivalAt, occupancy.segment.DepartureAt, window.StartAt, window.EndAt)
			conflicts = append(conflicts, simulation.Conflict{
				SimulationID: job.ID, VersionID: job.VersionID, Type: simulation.ConflictWindow,
				Severity: string(rule.Severity), RuleID: rule.ID, ResourceID: occupancy.segment.ResourceID,
				PrimaryPlanID: occupancy.plan.ID, StartAt: start, EndAt: end,
				Message: fmt.Sprintf("train %s enters unavailable resource window: %s", occupancy.plan.TrainNumber, window.Reason),
				Details: map[string]any{"window_id": window.ID, "capacity": window.Capacity}, CreatedAt: time.Now().UTC(),
			})
		}
	}
	return conflicts
}
