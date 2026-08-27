package simulation

import (
	"fmt"
	"sort"
)

func ValidateTransition(from, to Status) error {
	allowed := map[Status]map[Status]bool{
		StatusQueued:    {StatusRunning: true, StatusCancelled: true},
		StatusRunning:   {StatusCompleted: true, StatusFailed: true, StatusCancelled: true},
		StatusFailed:    {StatusQueued: true},
		StatusCancelled: {StatusQueued: true},
	}
	if !allowed[from][to] {
		return fmt.Errorf("%w: %s to %s", ErrInvalidState, from, to)
	}
	return nil
}

func SortConflicts(conflicts []Conflict) {
	weight := map[string]int{"critical": 0, "warning": 1, "info": 2}
	sort.Slice(conflicts, func(i, j int) bool {
		if weight[conflicts[i].Severity] != weight[conflicts[j].Severity] {
			return weight[conflicts[i].Severity] < weight[conflicts[j].Severity]
		}
		if conflicts[i].StartAt.Equal(conflicts[j].StartAt) {
			return conflicts[i].ResourceID < conflicts[j].ResourceID
		}
		return conflicts[i].StartAt.Before(conflicts[j].StartAt)
	})
}
