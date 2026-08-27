package memory

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/example/rail-schedule-service/internal/domain/constraint"
	"github.com/example/rail-schedule-service/internal/domain/network"
	"github.com/example/rail-schedule-service/internal/domain/schedule"
	"github.com/example/rail-schedule-service/internal/domain/simulation"
)

type Store struct {
	mu           sync.RWMutex
	sequence     atomic.Uint64
	lines        map[string]network.Line
	lineCodes    map[string]string
	stations     map[string]network.Station
	stationCodes map[string]string
	sections     map[string]network.Section
	sectionCodes map[string]string
	versions     map[string]schedule.TimetableVersion
	plans        map[string]schedule.TrainPlan
	segments     map[string][]schedule.TimeSegment
	windows      map[string][]schedule.ResourceWindow
	rules        map[string]constraint.Rule
	jobs         map[string]simulation.Job
	idempotency  map[string]string
	conflicts    map[string][]simulation.Conflict
	snapshots    map[string][]simulation.Snapshot
}

func NewStore() *Store {
	return &Store{
		lines:        make(map[string]network.Line),
		lineCodes:    make(map[string]string),
		stations:     make(map[string]network.Station),
		stationCodes: make(map[string]string),
		sections:     make(map[string]network.Section),
		sectionCodes: make(map[string]string),
		versions:     make(map[string]schedule.TimetableVersion),
		plans:        make(map[string]schedule.TrainPlan),
		segments:     make(map[string][]schedule.TimeSegment),
		windows:      make(map[string][]schedule.ResourceWindow),
		rules:        make(map[string]constraint.Rule),
		jobs:         make(map[string]simulation.Job),
		idempotency:  make(map[string]string),
		conflicts:    make(map[string][]simulation.Conflict),
		snapshots:    make(map[string][]simulation.Snapshot),
	}
}

func (store *Store) nextID(prefix string) string {
	return fmt.Sprintf("%s-%08d", prefix, store.sequence.Add(1))
}

func (store *Store) CreateLine(ctx context.Context, line network.Line) (network.Line, error) {
	if err := ctx.Err(); err != nil {
		return network.Line{}, err
	}
	if err := network.ValidateLine(line); err != nil {
		return network.Line{}, err
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if _, exists := store.lineCodes[line.Code]; exists {
		return network.Line{}, network.ErrConflict
	}
	line.ID = store.nextID("line")
	store.lines[line.ID] = line
	store.lineCodes[line.Code] = line.ID
	return line, nil
}

func (store *Store) GetLine(ctx context.Context, id string) (network.Line, error) {
	if err := ctx.Err(); err != nil {
		return network.Line{}, err
	}
	store.mu.RLock()
	defer store.mu.RUnlock()
	if resolved, exists := store.lineCodes[id]; exists {
		id = resolved
	}
	line, exists := store.lines[id]
	if !exists {
		return network.Line{}, network.ErrNotFound
	}
	return line, nil
}

func (store *Store) ListLines(ctx context.Context, offset, limit int) ([]network.Line, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	store.mu.RLock()
	defer store.mu.RUnlock()
	lines := make([]network.Line, 0, len(store.lines))
	for _, line := range store.lines {
		lines = append(lines, line)
	}
	sort.Slice(lines, func(i, j int) bool { return lines[i].Code < lines[j].Code })
	total := len(lines)
	if offset >= total {
		return []network.Line{}, total, nil
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return append([]network.Line(nil), lines[offset:end]...), total, nil
}

func (store *Store) CreateStation(ctx context.Context, station network.Station) (network.Station, error) {
	if err := ctx.Err(); err != nil {
		return network.Station{}, err
	}
	if err := network.ValidateStation(station); err != nil {
		return network.Station{}, err
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if _, exists := store.lines[station.LineID]; !exists {
		return network.Station{}, network.ErrNotFound
	}
	key := station.LineID + ":" + station.Code
	if _, exists := store.stationCodes[key]; exists {
		return network.Station{}, network.ErrConflict
	}
	station.ID = store.nextID("station")
	store.stations[station.ID] = station
	store.stationCodes[key] = station.ID
	return station, nil
}

func (store *Store) GetStation(ctx context.Context, id string) (network.Station, error) {
	if err := ctx.Err(); err != nil {
		return network.Station{}, err
	}
	store.mu.RLock()
	defer store.mu.RUnlock()
	station, exists := store.stations[id]
	if !exists {
		return network.Station{}, network.ErrNotFound
	}
	return station, nil
}

func (store *Store) ListStations(ctx context.Context, lineID string) ([]network.Station, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	store.mu.RLock()
	defer store.mu.RUnlock()
	stations := make([]network.Station, 0)
	for _, station := range store.stations {
		if lineID == "" || station.LineID == lineID {
			stations = append(stations, station)
		}
	}
	network.SortStations(stations)
	return stations, nil
}

func (store *Store) CreateSection(ctx context.Context, section network.Section) (network.Section, error) {
	if err := ctx.Err(); err != nil {
		return network.Section{}, err
	}
	if err := network.ValidateSection(section); err != nil {
		return network.Section{}, err
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if _, exists := store.lines[section.LineID]; !exists {
		return network.Section{}, network.ErrNotFound
	}
	if _, exists := store.stations[section.FromStationID]; !exists {
		return network.Section{}, network.ErrNotFound
	}
	if _, exists := store.stations[section.ToStationID]; !exists {
		return network.Section{}, network.ErrNotFound
	}
	key := section.LineID + ":" + section.Code
	if _, exists := store.sectionCodes[key]; exists {
		return network.Section{}, network.ErrConflict
	}
	section.ID = store.nextID("section")
	store.sections[section.ID] = section
	store.sectionCodes[key] = section.ID
	return section, nil
}

func (store *Store) GetSection(ctx context.Context, id string) (network.Section, error) {
	if err := ctx.Err(); err != nil {
		return network.Section{}, err
	}
	store.mu.RLock()
	defer store.mu.RUnlock()
	section, exists := store.sections[id]
	if !exists {
		return network.Section{}, network.ErrNotFound
	}
	return section, nil
}

func (store *Store) ListSections(ctx context.Context, lineID string) ([]network.Section, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	store.mu.RLock()
	defer store.mu.RUnlock()
	sections := make([]network.Section, 0)
	for _, section := range store.sections {
		if lineID == "" || section.LineID == lineID {
			sections = append(sections, section)
		}
	}
	sort.Slice(sections, func(i, j int) bool { return sections[i].Code < sections[j].Code })
	return sections, nil
}

func (store *Store) CreateVersion(ctx context.Context, version schedule.TimetableVersion) (schedule.TimetableVersion, error) {
	if err := ctx.Err(); err != nil {
		return schedule.TimetableVersion{}, err
	}
	if err := schedule.ValidateVersion(version); err != nil {
		return schedule.TimetableVersion{}, err
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	for _, existing := range store.versions {
		if existing.Name == version.Name {
			return schedule.TimetableVersion{}, schedule.ErrConflict
		}
	}
	version.ID = store.nextID("version")
	store.versions[version.ID] = version
	return version, nil
}

func (store *Store) GetVersion(ctx context.Context, id string) (schedule.TimetableVersion, error) {
	if err := ctx.Err(); err != nil {
		return schedule.TimetableVersion{}, err
	}
	store.mu.RLock()
	defer store.mu.RUnlock()
	version, exists := store.versions[id]
	if !exists {
		return schedule.TimetableVersion{}, schedule.ErrNotFound
	}
	return version, nil
}

func (store *Store) ListVersions(ctx context.Context) ([]schedule.TimetableVersion, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	store.mu.RLock()
	defer store.mu.RUnlock()
	versions := make([]schedule.TimetableVersion, 0, len(store.versions))
	for _, version := range store.versions {
		versions = append(versions, version)
	}
	sort.Slice(versions, func(i, j int) bool { return versions[i].CreatedAt.After(versions[j].CreatedAt) })
	return versions, nil
}

func (store *Store) UpdateVersion(ctx context.Context, version schedule.TimetableVersion) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if _, exists := store.versions[version.ID]; !exists {
		return schedule.ErrNotFound
	}
	store.versions[version.ID] = version
	return nil
}

func (store *Store) CreatePlan(ctx context.Context, plan schedule.TrainPlan) (schedule.TrainPlan, error) {
	if err := ctx.Err(); err != nil {
		return schedule.TrainPlan{}, err
	}
	if err := schedule.ValidatePlan(plan); err != nil {
		return schedule.TrainPlan{}, err
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if _, exists := store.versions[plan.VersionID]; !exists {
		return schedule.TrainPlan{}, schedule.ErrNotFound
	}
	for _, existing := range store.plans {
		if existing.VersionID == plan.VersionID && existing.TrainNumber == plan.TrainNumber {
			return schedule.TrainPlan{}, schedule.ErrConflict
		}
	}
	plan.ID = store.nextID("plan")
	store.plans[plan.ID] = plan
	return plan, nil
}

func (store *Store) GetPlan(ctx context.Context, id string) (schedule.TrainPlan, error) {
	if err := ctx.Err(); err != nil {
		return schedule.TrainPlan{}, err
	}
	store.mu.RLock()
	defer store.mu.RUnlock()
	plan, exists := store.plans[id]
	if !exists {
		return schedule.TrainPlan{}, schedule.ErrNotFound
	}
	return plan, nil
}

func (store *Store) ListPlans(ctx context.Context, versionID string) ([]schedule.TrainPlan, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	store.mu.RLock()
	defer store.mu.RUnlock()
	plans := make([]schedule.TrainPlan, 0)
	for _, plan := range store.plans {
		if versionID == "" || plan.VersionID == versionID {
			plans = append(plans, plan)
		}
	}
	sort.Slice(plans, func(i, j int) bool {
		if plans[i].Priority == plans[j].Priority {
			return plans[i].TrainNumber < plans[j].TrainNumber
		}
		return plans[i].Priority > plans[j].Priority
	})
	return plans, nil
}

func (store *Store) UpdatePlan(ctx context.Context, plan schedule.TrainPlan) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if _, exists := store.plans[plan.ID]; !exists {
		return schedule.ErrNotFound
	}
	store.plans[plan.ID] = plan
	return nil
}

func (store *Store) CreateSegment(ctx context.Context, segment schedule.TimeSegment) (schedule.TimeSegment, error) {
	if err := ctx.Err(); err != nil {
		return schedule.TimeSegment{}, err
	}
	if err := schedule.ValidateSegment(segment); err != nil {
		return schedule.TimeSegment{}, err
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if _, exists := store.plans[segment.PlanID]; !exists {
		return schedule.TimeSegment{}, schedule.ErrNotFound
	}
	for _, existing := range store.segments[segment.PlanID] {
		if existing.Sequence == segment.Sequence {
			return schedule.TimeSegment{}, schedule.ErrConflict
		}
	}
	segment.ID = store.nextID("segment")
	store.segments[segment.PlanID] = append(store.segments[segment.PlanID], segment)
	return segment, nil
}

func (store *Store) ListSegments(ctx context.Context, planID string) ([]schedule.TimeSegment, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	store.mu.RLock()
	defer store.mu.RUnlock()
	segments := append([]schedule.TimeSegment(nil), store.segments[planID]...)
	schedule.SortSegments(segments)
	return segments, nil
}

func (store *Store) CreateWindow(ctx context.Context, window schedule.ResourceWindow) (schedule.ResourceWindow, error) {
	if err := ctx.Err(); err != nil {
		return schedule.ResourceWindow{}, err
	}
	if err := schedule.ValidateWindow(window); err != nil {
		return schedule.ResourceWindow{}, err
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if _, exists := store.versions[window.VersionID]; !exists {
		return schedule.ResourceWindow{}, schedule.ErrNotFound
	}
	window.ID = store.nextID("window")
	store.windows[window.VersionID] = append(store.windows[window.VersionID], window)
	return window, nil
}

func (store *Store) ListWindows(ctx context.Context, versionID string) ([]schedule.ResourceWindow, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	store.mu.RLock()
	defer store.mu.RUnlock()
	return append([]schedule.ResourceWindow(nil), store.windows[versionID]...), nil
}

func (store *Store) CreateRule(ctx context.Context, rule constraint.Rule) (constraint.Rule, error) {
	if err := ctx.Err(); err != nil {
		return constraint.Rule{}, err
	}
	if err := constraint.Validate(rule); err != nil {
		return constraint.Rule{}, err
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if _, exists := store.versions[rule.VersionID]; !exists {
		return constraint.Rule{}, constraint.ErrNotFound
	}
	rule.ID = store.nextID("rule")
	store.rules[rule.ID] = rule
	return rule, nil
}

func (store *Store) GetRule(ctx context.Context, id string) (constraint.Rule, error) {
	if err := ctx.Err(); err != nil {
		return constraint.Rule{}, err
	}
	store.mu.RLock()
	defer store.mu.RUnlock()
	rule, exists := store.rules[id]
	if !exists {
		return constraint.Rule{}, constraint.ErrNotFound
	}
	return rule, nil
}

func (store *Store) ListRules(ctx context.Context, versionID string) ([]constraint.Rule, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	store.mu.RLock()
	defer store.mu.RUnlock()
	rules := make([]constraint.Rule, 0)
	for _, rule := range store.rules {
		if versionID == "" || rule.VersionID == versionID {
			rules = append(rules, rule)
		}
	}
	constraint.SortRules(rules)
	return rules, nil
}

func (store *Store) UpdateRule(ctx context.Context, rule constraint.Rule) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if _, exists := store.rules[rule.ID]; !exists {
		return constraint.ErrNotFound
	}
	store.rules[rule.ID] = rule
	return nil
}

func (store *Store) CreateJob(ctx context.Context, job simulation.Job) (simulation.Job, bool, error) {
	if err := ctx.Err(); err != nil {
		return simulation.Job{}, false, err
	}
	if err := simulation.ValidateJob(job); err != nil {
		return simulation.Job{}, false, err
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if job.IdempotencyKey != "" {
		if id, exists := store.idempotency[job.IdempotencyKey]; exists {
			return store.jobs[id], true, nil
		}
	}
	if _, exists := store.versions[job.VersionID]; !exists {
		return simulation.Job{}, false, simulation.ErrNotFound
	}
	job.ID = store.nextID("simulation")
	store.jobs[job.ID] = job
	if job.IdempotencyKey != "" {
		store.idempotency[job.IdempotencyKey] = job.ID
	}
	return job, false, nil
}

func (store *Store) GetJob(ctx context.Context, id string) (simulation.Job, error) {
	if err := ctx.Err(); err != nil {
		return simulation.Job{}, err
	}
	store.mu.RLock()
	defer store.mu.RUnlock()
	job, exists := store.jobs[id]
	if !exists {
		return simulation.Job{}, simulation.ErrNotFound
	}
	return job, nil
}

func (store *Store) ListJobs(ctx context.Context, versionID string) ([]simulation.Job, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	store.mu.RLock()
	defer store.mu.RUnlock()
	jobs := make([]simulation.Job, 0)
	for _, job := range store.jobs {
		if versionID == "" || job.VersionID == versionID {
			jobs = append(jobs, job)
		}
	}
	sort.Slice(jobs, func(i, j int) bool { return jobs[i].CreatedAt.After(jobs[j].CreatedAt) })
	return jobs, nil
}

func (store *Store) UpdateJob(ctx context.Context, job simulation.Job) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if _, exists := store.jobs[job.ID]; !exists {
		return simulation.ErrNotFound
	}
	store.jobs[job.ID] = job
	return nil
}

func (store *Store) AddConflicts(ctx context.Context, id string, conflicts []simulation.Conflict) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if _, exists := store.jobs[id]; !exists {
		return simulation.ErrNotFound
	}
	for index := range conflicts {
		if conflicts[index].ID == "" {
			conflicts[index].ID = store.nextID("conflict")
		}
	}
	store.conflicts[id] = append(store.conflicts[id], conflicts...)
	return nil
}

func (store *Store) ListConflicts(ctx context.Context, id string, query simulation.Query) ([]simulation.Conflict, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	store.mu.RLock()
	defer store.mu.RUnlock()
	if _, exists := store.jobs[id]; !exists {
		return nil, 0, simulation.ErrNotFound
	}
	filtered := make([]simulation.Conflict, 0)
	for _, conflict := range store.conflicts[id] {
		if query.Severity != "" && conflict.Severity != query.Severity {
			continue
		}
		if query.Type != "" && conflict.Type != query.Type {
			continue
		}
		if query.ResourceID != "" && conflict.ResourceID != query.ResourceID {
			continue
		}
		filtered = append(filtered, conflict)
	}
	simulation.SortConflicts(filtered)
	total := len(filtered)
	if query.Offset < 0 {
		query.Offset = 0
	}
	if query.Limit < 1 || query.Limit > 200 {
		query.Limit = 50
	}
	if query.Offset >= total {
		return []simulation.Conflict{}, total, nil
	}
	end := query.Offset + query.Limit
	if end > total {
		end = total
	}
	return append([]simulation.Conflict(nil), filtered[query.Offset:end]...), total, nil
}

func (store *Store) DeleteConflicts(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if _, exists := store.jobs[id]; !exists {
		return simulation.ErrNotFound
	}
	delete(store.conflicts, id)
	return nil
}

func (store *Store) CreateSnapshot(ctx context.Context, snapshot simulation.Snapshot) (simulation.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return simulation.Snapshot{}, err
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if _, exists := store.jobs[snapshot.SimulationID]; !exists {
		return simulation.Snapshot{}, simulation.ErrNotFound
	}
	snapshot.ID = store.nextID("snapshot")
	store.snapshots[snapshot.SimulationID] = append(store.snapshots[snapshot.SimulationID], snapshot)
	return snapshot, nil
}

func (store *Store) ListSnapshots(ctx context.Context, id string) ([]simulation.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	store.mu.RLock()
	defer store.mu.RUnlock()
	if _, exists := store.jobs[id]; !exists {
		return nil, simulation.ErrNotFound
	}
	return append([]simulation.Snapshot(nil), store.snapshots[id]...), nil
}

type Clock struct{}

func (Clock) Now() time.Time { return time.Now() }
