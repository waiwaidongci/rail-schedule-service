package engine

import (
	"fmt"
	"time"

	"github.com/example/rail-schedule-service/internal/domain/constraint"
	"github.com/example/rail-schedule-service/internal/domain/schedule"
	"github.com/example/rail-schedule-service/internal/domain/simulation"
)

func (engine *Engine) detectSectionOverlap(job simulation.Job, rule constraint.Rule, values []occupiedSegment) []simulation.Conflict {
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
			if first.segment.Track != second.segment.Track {
				continue
			}
			start, end := intersection(first.segment.ArrivalAt, first.segment.DepartureAt, second.segment.ArrivalAt, second.segment.DepartureAt)
			conflicts = append(conflicts, simulation.Conflict{
				SimulationID: job.ID, VersionID: job.VersionID, Type: simulation.ConflictSectionOverlap,
				Severity: string(rule.Severity), RuleID: rule.ID, ResourceID: first.segment.ResourceID,
				PrimaryPlanID: first.plan.ID, SecondaryPlanID: second.plan.ID,
				StartAt: start, EndAt: end,
				Message:   fmt.Sprintf("trains %s and %s occupy track %d simultaneously", first.plan.TrainNumber, second.plan.TrainNumber, first.segment.Track),
				Details:   map[string]any{"track": first.segment.Track, "first_segment": first.segment.ID, "second_segment": second.segment.ID},
				CreatedAt: time.Now().UTC(),
			})
		}
	}
	return conflicts
}

func (engine *Engine) detectHeadway(job simulation.Job, rule constraint.Rule, values []occupiedSegment) []simulation.Conflict {
	conflicts := make([]simulation.Conflict, 0)
	threshold := time.Duration(rule.Threshold) * time.Second
	for index := 1; index < len(values); index++ {
		first, second := values[index-1], values[index]
		if first.segment.Kind != schedule.SegmentSection || second.segment.Kind != schedule.SegmentSection {
			continue
		}
		if first.plan.ID == second.plan.ID || first.segment.Track != second.segment.Track {
			continue
		}
		gap := second.segment.ArrivalAt.Sub(first.segment.ArrivalAt)
		if gap >= threshold {
			continue
		}
		conflicts = append(conflicts, simulation.Conflict{
			SimulationID: job.ID, VersionID: job.VersionID, Type: simulation.ConflictHeadway,
			Severity: string(rule.Severity), RuleID: rule.ID, ResourceID: first.segment.ResourceID,
			PrimaryPlanID: first.plan.ID, SecondaryPlanID: second.plan.ID,
			StartAt: first.segment.ArrivalAt, EndAt: second.segment.ArrivalAt,
			Message: fmt.Sprintf("headway between %s and %s is %s, below %s", first.plan.TrainNumber, second.plan.TrainNumber, gap, threshold),
			Details: map[string]any{"actual_seconds": int(gap.Seconds()), "required_seconds": rule.Threshold}, CreatedAt: time.Now().UTC(),
		})
	}
	return conflicts
}
