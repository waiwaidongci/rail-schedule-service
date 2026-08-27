package network

import (
	"context"
	"fmt"
	"strings"
	"time"

	domain "github.com/example/rail-schedule-service/internal/domain/network"
)

type Clock interface {
	Now() time.Time
}

type Service struct {
	repository domain.Repository
	clock      Clock
}

type CreateLineCommand struct {
	Code        string
	Name        string
	Description string
}

type CreateStationCommand struct {
	LineID           string
	Code             string
	Name             string
	Kilometer        float64
	PlatformCapacity int
}

type CreateSectionCommand struct {
	LineID               string
	Code                 string
	Name                 string
	FromStationID        string
	ToStationID          string
	Direction            domain.Direction
	TrackCount           int
	MinimumHeadwaySecond int
	TravelTimeSecond     int
}

func NewService(repository domain.Repository, clock Clock) *Service {
	return &Service{repository: repository, clock: clock}
}

func (service *Service) CreateLine(ctx context.Context, command CreateLineCommand) (domain.Line, error) {
	now := service.clock.Now().UTC()
	line := domain.Line{
		Code:        strings.TrimSpace(command.Code),
		Name:        strings.TrimSpace(command.Name),
		Description: strings.TrimSpace(command.Description),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := domain.ValidateLine(line); err != nil {
		return domain.Line{}, fmt.Errorf("validate line: %w", err)
	}
	created, err := service.repository.CreateLine(ctx, line)
	if err != nil {
		return domain.Line{}, fmt.Errorf("create line: %w", err)
	}
	return created, nil
}

func (service *Service) GetLine(ctx context.Context, id string) (domain.Line, error) {
	line, err := service.repository.GetLine(ctx, id)
	if err != nil {
		return domain.Line{}, fmt.Errorf("get line %s: %w", id, err)
	}
	return line, nil
}

func (service *Service) ListLines(ctx context.Context, offset, limit int) ([]domain.Line, int, error) {
	if offset < 0 {
		offset = 0
	}
	if limit < 1 || limit > 200 {
		limit = 50
	}
	lines, total, err := service.repository.ListLines(ctx, offset, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("list lines: %w", err)
	}
	return lines, total, nil
}

func (service *Service) CreateStation(ctx context.Context, command CreateStationCommand) (domain.Station, error) {
	if _, err := service.repository.GetLine(ctx, command.LineID); err != nil {
		return domain.Station{}, fmt.Errorf("resolve station line: %w", err)
	}
	now := service.clock.Now().UTC()
	station := domain.Station{
		LineID:           command.LineID,
		Code:             strings.TrimSpace(command.Code),
		Name:             strings.TrimSpace(command.Name),
		Kilometer:        command.Kilometer,
		PlatformCapacity: command.PlatformCapacity,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := domain.ValidateStation(station); err != nil {
		return domain.Station{}, fmt.Errorf("validate station: %w", err)
	}
	created, err := service.repository.CreateStation(ctx, station)
	if err != nil {
		return domain.Station{}, fmt.Errorf("create station: %w", err)
	}
	return created, nil
}

func (service *Service) ListStations(ctx context.Context, lineID string) ([]domain.Station, error) {
	stations, err := service.repository.ListStations(ctx, lineID)
	if err != nil {
		return nil, fmt.Errorf("list stations: %w", err)
	}
	domain.SortStations(stations)
	return stations, nil
}

func (service *Service) CreateSection(ctx context.Context, command CreateSectionCommand) (domain.Section, error) {
	if _, err := service.repository.GetLine(ctx, command.LineID); err != nil {
		return domain.Section{}, fmt.Errorf("resolve section line: %w", err)
	}
	from, err := service.repository.GetStation(ctx, command.FromStationID)
	if err != nil {
		return domain.Section{}, fmt.Errorf("resolve from station: %w", err)
	}
	to, err := service.repository.GetStation(ctx, command.ToStationID)
	if err != nil {
		return domain.Section{}, fmt.Errorf("resolve to station: %w", err)
	}
	if from.LineID != command.LineID || to.LineID != command.LineID {
		return domain.Section{}, fmt.Errorf("validate endpoints: %w: stations must belong to line", domain.ErrInvalid)
	}
	now := service.clock.Now().UTC()
	section := domain.Section{
		LineID:               command.LineID,
		Code:                 strings.TrimSpace(command.Code),
		Name:                 strings.TrimSpace(command.Name),
		FromStationID:        command.FromStationID,
		ToStationID:          command.ToStationID,
		Direction:            command.Direction,
		TrackCount:           command.TrackCount,
		MinimumHeadwaySecond: command.MinimumHeadwaySecond,
		TravelTimeSecond:     command.TravelTimeSecond,
		CreatedAt:            now,
		UpdatedAt:            now,
	}
	if err := domain.ValidateSection(section); err != nil {
		return domain.Section{}, fmt.Errorf("validate section: %w", err)
	}
	created, err := service.repository.CreateSection(ctx, section)
	if err != nil {
		return domain.Section{}, fmt.Errorf("create section: %w", err)
	}
	return created, nil
}

func (service *Service) ListSections(ctx context.Context, lineID string) ([]domain.Section, error) {
	sections, err := service.repository.ListSections(ctx, lineID)
	if err != nil {
		return nil, fmt.Errorf("list sections: %w", err)
	}
	return sections, nil
}
