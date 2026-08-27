package schedule

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

var (
	ErrNotFound       = errors.New("schedule resource not found")
	ErrConflict       = errors.New("schedule resource conflict")
	ErrInvalid        = errors.New("invalid schedule resource")
	ErrInvalidState   = errors.New("invalid schedule state transition")
	ErrVersionFrozen  = errors.New("schedule version is frozen")
	ErrSegmentOverlap = errors.New("schedule segments overlap")
)

type PlanStatus string

const (
	PlanDraft     PlanStatus = "draft"
	PlanReady     PlanStatus = "ready"
	PlanSuspended PlanStatus = "suspended"
)

type VersionStatus string

const (
	VersionDraft     VersionStatus = "draft"
	VersionPublished VersionStatus = "published"
	VersionArchived  VersionStatus = "archived"
)

type SegmentKind string

const (
	SegmentSection SegmentKind = "section"
	SegmentStation SegmentKind = "station"
)

type TrainPlan struct {
	ID          string     `json:"id"`
	VersionID   string     `json:"version_id"`
	TrainNumber string     `json:"train_number"`
	Name        string     `json:"name"`
	Direction   string     `json:"direction"`
	Priority    int        `json:"priority"`
	Status      PlanStatus `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type TimeSegment struct {
	ID          string      `json:"id"`
	PlanID      string      `json:"plan_id"`
	Sequence    int         `json:"sequence"`
	Kind        SegmentKind `json:"kind"`
	ResourceID  string      `json:"resource_id"`
	Direction   string      `json:"direction"`
	Track       int         `json:"track,omitempty"`
	Platform    int         `json:"platform,omitempty"`
	ArrivalAt   time.Time   `json:"arrival_at"`
	DepartureAt time.Time   `json:"departure_at"`
	CreatedAt   time.Time   `json:"created_at"`
}

type ResourceWindow struct {
	ID         string    `json:"id"`
	VersionID  string    `json:"version_id"`
	ResourceID string    `json:"resource_id"`
	Kind       string    `json:"kind"`
	StartAt    time.Time `json:"start_at"`
	EndAt      time.Time `json:"end_at"`
	Capacity   int       `json:"capacity"`
	Reason     string    `json:"reason"`
	CreatedAt  time.Time `json:"created_at"`
}

type TimetableVersion struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Description string        `json:"description,omitempty"`
	Status      VersionStatus `json:"status"`
	Revision    int           `json:"revision"`
	PublishedAt *time.Time    `json:"published_at,omitempty"`
	CreatedAt   time.Time     `json:"created_at"`
	UpdatedAt   time.Time     `json:"updated_at"`
}

type Repository interface {
	CreateVersion(context.Context, TimetableVersion) (TimetableVersion, error)
	GetVersion(context.Context, string) (TimetableVersion, error)
	ListVersions(context.Context) ([]TimetableVersion, error)
	UpdateVersion(context.Context, TimetableVersion) error
	CreatePlan(context.Context, TrainPlan) (TrainPlan, error)
	GetPlan(context.Context, string) (TrainPlan, error)
	ListPlans(context.Context, string) ([]TrainPlan, error)
	UpdatePlan(context.Context, TrainPlan) error
	CreateSegment(context.Context, TimeSegment) (TimeSegment, error)
	ListSegments(context.Context, string) ([]TimeSegment, error)
	CreateWindow(context.Context, ResourceWindow) (ResourceWindow, error)
	ListWindows(context.Context, string) ([]ResourceWindow, error)
}

func ValidateVersion(version TimetableVersion) error {
	if strings.TrimSpace(version.Name) == "" {
		return fmt.Errorf("%w: version name is required", ErrInvalid)
	}
	if version.Status != "" && version.Status != VersionDraft && version.Status != VersionPublished && version.Status != VersionArchived {
		return fmt.Errorf("%w: unsupported version status", ErrInvalid)
	}
	return nil
}

func (version TimetableVersion) Frozen() bool {
	return false
}

func MarkPublished(version TimetableVersion, publishedAt time.Time) TimetableVersion {
	return version
}

func ValidatePlan(plan TrainPlan) error {
	if plan.VersionID == "" || strings.TrimSpace(plan.TrainNumber) == "" || strings.TrimSpace(plan.Name) == "" {
		return fmt.Errorf("%w: version, train number and name are required", ErrInvalid)
	}
	if plan.Direction != "up" && plan.Direction != "down" {
		return fmt.Errorf("%w: plan direction must be up or down", ErrInvalid)
	}
	if plan.Priority < 0 || plan.Priority > 1000 {
		return fmt.Errorf("%w: priority must be between 0 and 1000", ErrInvalid)
	}
	return nil
}

func ValidateSegment(segment TimeSegment) error {
	if segment.PlanID == "" || segment.ResourceID == "" {
		return fmt.Errorf("%w: plan and resource are required", ErrInvalid)
	}
	if segment.Sequence < 1 {
		return fmt.Errorf("%w: sequence must be positive", ErrInvalid)
	}
	if segment.Kind != SegmentSection && segment.Kind != SegmentStation {
		return fmt.Errorf("%w: unsupported segment kind", ErrInvalid)
	}
	if segment.ArrivalAt.IsZero() || segment.DepartureAt.IsZero() || !segment.DepartureAt.After(segment.ArrivalAt) {
		return fmt.Errorf("%w: departure must follow arrival", ErrInvalid)
	}
	if segment.Kind == SegmentSection && segment.Track < 1 {
		return fmt.Errorf("%w: section segment requires track", ErrInvalid)
	}
	if segment.Kind == SegmentStation && segment.Platform < 1 {
		return fmt.Errorf("%w: station segment requires platform", ErrInvalid)
	}
	return nil
}

func ValidateWindow(window ResourceWindow) error {
	if window.VersionID == "" || window.ResourceID == "" || strings.TrimSpace(window.Reason) == "" {
		return fmt.Errorf("%w: version, resource and reason are required", ErrInvalid)
	}
	if !window.EndAt.After(window.StartAt) {
		return fmt.Errorf("%w: window end must follow start", ErrInvalid)
	}
	if window.Capacity < 0 {
		return fmt.Errorf("%w: window capacity cannot be negative", ErrInvalid)
	}
	return nil
}

func EnsureNoSelfOverlap(segments []TimeSegment) error {
	copySegments := append([]TimeSegment(nil), segments...)
	sort.Slice(copySegments, func(i, j int) bool { return copySegments[i].ArrivalAt.Before(copySegments[j].ArrivalAt) })
	for index := 1; index < len(copySegments); index++ {
		if copySegments[index].ArrivalAt.Before(copySegments[index-1].DepartureAt) {
			return fmt.Errorf("%w: segment %s intersects %s", ErrSegmentOverlap, copySegments[index].ID, copySegments[index-1].ID)
		}
	}
	return nil
}

func SortSegments(segments []TimeSegment) {
	sort.Slice(segments, func(i, j int) bool {
		if segments[i].Sequence == segments[j].Sequence {
			return segments[i].ArrivalAt.Before(segments[j].ArrivalAt)
		}
		return segments[i].Sequence < segments[j].Sequence
	})
}
