package engine

import (
	"context"
	"fmt"
	"time"

	"github.com/example/rail-schedule-service/internal/domain/constraint"
	"github.com/example/rail-schedule-service/internal/domain/schedule"
	"github.com/example/rail-schedule-service/internal/domain/simulation"
)

func (engine *Engine) detectPlatformCapacity(ctx context.Context, job simulation.Job, rule constraint.Rule, values []occupiedSegment) []simulation.Conflict {
	station, err := engine.network.GetStation(ctx, values[0].segment.ResourceID)
	if err != nil {
		return nil
	}
	capacity := station.PlatformCapacity
	if rule.Threshold > 0 {
		capacity = rule.Threshold
	}
	conflicts := make([]simulation.Conflict, 0)
	for index, current := range values {
		if current.segment.Kind != schedule.SegmentStation {
			continue
		}
		active := make([]occupiedSegment, 0)
		for candidateIndex := 0; candidateIndex <= index; candidateIndex++ {
			candidate := values[candidateIndex]
			if candidate.segment.Kind == schedule.SegmentStation && overlaps(candidate.segment.ArrivalAt, candidate.segment.DepartureAt, current.segment.ArrivalAt, current.segment.DepartureAt) {
				active = append(active, candidate)
			}
		}
		if len(active) <= capacity {
			continue
		}
		secondary := ""
		if len(active) > 1 {
			secondary = active[0].plan.ID
		}
		conflicts = append(conflicts, simulation.Conflict{
			SimulationID: job.ID, VersionID: job.VersionID, Type: simulation.ConflictPlatform,
			Severity: string(rule.Severity), RuleID: rule.ID, ResourceID: current.segment.ResourceID,
			PrimaryPlanID: current.plan.ID, SecondaryPlanID: secondary,
			StartAt: current.segment.ArrivalAt, EndAt: current.segment.DepartureAt,
			Message: fmt.Sprintf("station capacity %d exceeded by %d simultaneous trains", capacity, len(active)),
			Details: map[string]any{"capacity": capacity, "occupancy": len(active)}, CreatedAt: time.Now().UTC(),
		})
	}
	return conflicts
}
