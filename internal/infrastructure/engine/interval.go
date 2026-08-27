package engine

import "time"

func overlaps(firstStart, firstEnd, secondStart, secondEnd time.Time) bool {
	return firstStart.Before(secondEnd) && secondStart.Before(firstEnd)
}

func intersection(firstStart, firstEnd, secondStart, secondEnd time.Time) (time.Time, time.Time) {
	start := firstStart
	if secondStart.After(start) {
		start = secondStart
	}
	end := firstEnd
	if secondEnd.Before(end) {
		end = secondEnd
	}
	return start, end
}
