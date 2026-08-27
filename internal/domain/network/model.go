package network

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

var (
	ErrNotFound = errors.New("network resource not found")
	ErrConflict = errors.New("network resource conflict")
	ErrInvalid  = errors.New("invalid network resource")
)

type Direction string

const (
	DirectionUp            Direction = "up"
	DirectionDown          Direction = "down"
	DirectionBidirectional Direction = "bidirectional"
)

type Line struct {
	ID          string    `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Station struct {
	ID               string    `json:"id"`
	LineID           string    `json:"line_id"`
	Code             string    `json:"code"`
	Name             string    `json:"name"`
	Kilometer        float64   `json:"kilometer"`
	PlatformCapacity int       `json:"platform_capacity"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type Section struct {
	ID                   string    `json:"id"`
	LineID               string    `json:"line_id"`
	Code                 string    `json:"code"`
	Name                 string    `json:"name"`
	FromStationID        string    `json:"from_station_id"`
	ToStationID          string    `json:"to_station_id"`
	Direction            Direction `json:"direction"`
	TrackCount           int       `json:"track_count"`
	MinimumHeadwaySecond int       `json:"minimum_headway_seconds"`
	TravelTimeSecond     int       `json:"travel_time_seconds"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

type Repository interface {
	CreateLine(context.Context, Line) (Line, error)
	GetLine(context.Context, string) (Line, error)
	ListLines(context.Context, int, int) ([]Line, int, error)
	CreateStation(context.Context, Station) (Station, error)
	GetStation(context.Context, string) (Station, error)
	ListStations(context.Context, string) ([]Station, error)
	CreateSection(context.Context, Section) (Section, error)
	GetSection(context.Context, string) (Section, error)
	ListSections(context.Context, string) ([]Section, error)
}

func (d Direction) Valid() bool {
	return d == DirectionUp || d == DirectionDown || d == DirectionBidirectional
}

func ValidateLine(line Line) error {
	line.Code = strings.TrimSpace(line.Code)
	line.Name = strings.TrimSpace(line.Name)
	if line.Code == "" || line.Name == "" {
		return fmt.Errorf("%w: line code and name are required", ErrInvalid)
	}
	if len(line.Code) > 32 || len(line.Name) > 120 {
		return fmt.Errorf("%w: line code or name is too long", ErrInvalid)
	}
	return nil
}

func ValidateStation(station Station) error {
	if strings.TrimSpace(station.LineID) == "" || strings.TrimSpace(station.Code) == "" || strings.TrimSpace(station.Name) == "" {
		return fmt.Errorf("%w: station line, code and name are required", ErrInvalid)
	}
	if station.Kilometer < 0 {
		return fmt.Errorf("%w: station kilometer cannot be negative", ErrInvalid)
	}
	if station.PlatformCapacity < 1 || station.PlatformCapacity > 100 {
		return fmt.Errorf("%w: platform capacity must be between 1 and 100", ErrInvalid)
	}
	return nil
}

func ValidateSection(section Section) error {
	if strings.TrimSpace(section.LineID) == "" || strings.TrimSpace(section.Code) == "" || strings.TrimSpace(section.Name) == "" {
		return fmt.Errorf("%w: section line, code and name are required", ErrInvalid)
	}
	if section.FromStationID == "" || section.ToStationID == "" || section.FromStationID == section.ToStationID {
		return fmt.Errorf("%w: section endpoints must be distinct", ErrInvalid)
	}
	if !section.Direction.Valid() {
		return fmt.Errorf("%w: unsupported direction %q", ErrInvalid, section.Direction)
	}
	if section.TrackCount < 1 || section.TrackCount > 16 {
		return fmt.Errorf("%w: track count must be between 1 and 16", ErrInvalid)
	}
	if section.MinimumHeadwaySecond < 0 || section.MinimumHeadwaySecond > 86400 {
		return fmt.Errorf("%w: invalid minimum headway", ErrInvalid)
	}
	if section.TravelTimeSecond < 1 || section.TravelTimeSecond > 86400 {
		return fmt.Errorf("%w: invalid travel time", ErrInvalid)
	}
	return nil
}

func SortStations(stations []Station) {
	sort.Slice(stations, func(i, j int) bool {
		if stations[i].Kilometer == stations[j].Kilometer {
			return stations[i].Code < stations[j].Code
		}
		return stations[i].Kilometer < stations[j].Kilometer
	})
}
