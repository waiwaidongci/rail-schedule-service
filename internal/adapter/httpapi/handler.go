package httpapi

import (
	"fmt"
	"net/http"
	"time"

	networkapp "github.com/example/rail-schedule-service/internal/application/network"
	scheduleapp "github.com/example/rail-schedule-service/internal/application/schedule"
	simulationapp "github.com/example/rail-schedule-service/internal/application/simulation"
	"github.com/example/rail-schedule-service/internal/domain/constraint"
	"github.com/example/rail-schedule-service/internal/domain/network"
	"github.com/example/rail-schedule-service/internal/domain/schedule"
	"github.com/example/rail-schedule-service/internal/domain/simulation"
	"github.com/example/rail-schedule-service/internal/platform/observability"
)

type Handler struct {
	network    *networkapp.Service
	schedule   *scheduleapp.Service
	simulation *simulationapp.Service
	metrics    *observability.Metrics
	startedAt  time.Time
}

func New(networkService *networkapp.Service, scheduleService *scheduleapp.Service, simulationService *simulationapp.Service, metrics *observability.Metrics) *Handler {
	return &Handler{network: networkService, schedule: scheduleService, simulation: simulationService, metrics: metrics, startedAt: time.Now().UTC()}
}

func (handler *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handler.health)
	mux.HandleFunc("GET /readyz", handler.ready)
	mux.HandleFunc("GET /metrics", handler.prometheus)
	mux.HandleFunc("POST /api/v1/lines", handler.createLine)
	mux.HandleFunc("GET /api/v1/lines", handler.listLines)
	mux.HandleFunc("GET /api/v1/lines/{lineID}", handler.getLine)
	mux.HandleFunc("POST /api/v1/lines/{lineID}/stations", handler.createStation)
	mux.HandleFunc("GET /api/v1/lines/{lineID}/stations", handler.listStations)
	mux.HandleFunc("POST /api/v1/lines/{lineID}/sections", handler.createSection)
	mux.HandleFunc("GET /api/v1/lines/{lineID}/sections", handler.listSections)
	mux.HandleFunc("POST /api/v1/versions", handler.createVersion)
	mux.HandleFunc("GET /api/v1/versions", handler.listVersions)
	mux.HandleFunc("GET /api/v1/versions/{versionID}", handler.getVersion)
	mux.HandleFunc("POST /api/v1/versions/{versionID}/publish", handler.publishVersion)
	mux.HandleFunc("POST /api/v1/versions/{versionID}/plans", handler.createPlan)
	mux.HandleFunc("GET /api/v1/versions/{versionID}/plans", handler.listPlans)
	mux.HandleFunc("POST /api/v1/plans/{planID}/segments", handler.createSegment)
	mux.HandleFunc("GET /api/v1/plans/{planID}/segments", handler.listSegments)
	mux.HandleFunc("POST /api/v1/versions/{versionID}/windows", handler.createWindow)
	mux.HandleFunc("GET /api/v1/versions/{versionID}/windows", handler.listWindows)
	mux.HandleFunc("POST /api/v1/versions/{versionID}/rules", handler.createRule)
	mux.HandleFunc("GET /api/v1/versions/{versionID}/rules", handler.listRules)
	mux.HandleFunc("POST /api/v1/simulations", handler.submitSimulation)
	mux.HandleFunc("GET /api/v1/simulations", handler.listSimulations)
	mux.HandleFunc("GET /api/v1/simulations/{simulationID}", handler.getSimulation)
	mux.HandleFunc("POST /api/v1/simulations/{simulationID}/cancel", handler.cancelSimulation)
	mux.HandleFunc("POST /api/v1/simulations/{simulationID}/retry", handler.retrySimulation)
	mux.HandleFunc("GET /api/v1/simulations/{simulationID}/conflicts", handler.listConflicts)
	mux.HandleFunc("GET /api/v1/simulations/{simulationID}/snapshots", handler.listSnapshots)
	return mux
}

func (handler *Handler) health(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{"status": "ok", "service": "rail-schedule-service", "uptime_seconds": int(time.Since(handler.startedAt).Seconds())})
}

func (handler *Handler) ready(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{"status": "ready", "checks": map[string]string{"repository": "ok", "worker_queue": "ok"}})
}

func (handler *Handler) prometheus(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Content-Type", "text/plain; version=0.0.4")
	_, _ = fmt.Fprintf(writer, "# HELP rail_schedule_http_requests_total Total HTTP requests.\n# TYPE rail_schedule_http_requests_total counter\nrail_schedule_http_requests_total %d\n", handler.metrics.Requests())
	_, _ = fmt.Fprintf(writer, "# HELP rail_schedule_http_errors_total Total HTTP server errors.\n# TYPE rail_schedule_http_errors_total counter\nrail_schedule_http_errors_total %d\n", handler.metrics.Errors())
	_, _ = fmt.Fprintf(writer, "# HELP rail_schedule_simulations_total Completed simulations.\n# TYPE rail_schedule_simulations_total counter\nrail_schedule_simulations_total %d\n", handler.metrics.Simulations())
	_, _ = fmt.Fprintf(writer, "# HELP rail_schedule_conflicts_total Detected timetable conflicts.\n# TYPE rail_schedule_conflicts_total counter\nrail_schedule_conflicts_total %d\n", handler.metrics.Conflicts())
}

type lineRequest struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (handler *Handler) createLine(writer http.ResponseWriter, request *http.Request) {
	var body lineRequest
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, err)
		return
	}
	line, err := handler.network.CreateLine(request.Context(), networkapp.CreateLineCommand{Code: body.Code, Name: body.Name, Description: body.Description})
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusCreated, line)
}

func (handler *Handler) listLines(writer http.ResponseWriter, request *http.Request) {
	offset, limit := pagination(request)
	lines, total, err := handler.network.ListLines(request.Context(), offset, limit)
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"items": lines, "total": total, "offset": offset, "limit": limit})
}

func (handler *Handler) getLine(writer http.ResponseWriter, request *http.Request) {
	line, err := handler.network.GetLine(request.Context(), request.PathValue("lineID"))
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, line)
}

type stationRequest struct {
	Code             string  `json:"code"`
	Name             string  `json:"name"`
	Kilometer        float64 `json:"kilometer"`
	PlatformCapacity int     `json:"platform_capacity"`
}

func (handler *Handler) createStation(writer http.ResponseWriter, request *http.Request) {
	var body stationRequest
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, err)
		return
	}
	station, err := handler.network.CreateStation(request.Context(), networkapp.CreateStationCommand{LineID: request.PathValue("lineID"), Code: body.Code, Name: body.Name, Kilometer: body.Kilometer, PlatformCapacity: body.PlatformCapacity})
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusCreated, station)
}

func (handler *Handler) listStations(writer http.ResponseWriter, request *http.Request) {
	stations, err := handler.network.ListStations(request.Context(), request.PathValue("lineID"))
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"items": stations, "total": len(stations)})
}

type sectionRequest struct {
	Code                  string            `json:"code"`
	Name                  string            `json:"name"`
	FromStationID         string            `json:"from_station_id"`
	ToStationID           string            `json:"to_station_id"`
	Direction             network.Direction `json:"direction"`
	TrackCount            int               `json:"track_count"`
	MinimumHeadwaySeconds int               `json:"minimum_headway_seconds"`
	TravelTimeSeconds     int               `json:"travel_time_seconds"`
}

func (handler *Handler) createSection(writer http.ResponseWriter, request *http.Request) {
	var body sectionRequest
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, err)
		return
	}
	section, err := handler.network.CreateSection(request.Context(), networkapp.CreateSectionCommand{LineID: request.PathValue("lineID"), Code: body.Code, Name: body.Name, FromStationID: body.FromStationID, ToStationID: body.ToStationID, Direction: body.Direction, TrackCount: body.TrackCount, MinimumHeadwaySecond: body.MinimumHeadwaySeconds, TravelTimeSecond: body.TravelTimeSeconds})
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusCreated, section)
}

func (handler *Handler) listSections(writer http.ResponseWriter, request *http.Request) {
	sections, err := handler.network.ListSections(request.Context(), request.PathValue("lineID"))
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"items": sections, "total": len(sections)})
}

type versionRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (handler *Handler) createVersion(writer http.ResponseWriter, request *http.Request) {
	var body versionRequest
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, err)
		return
	}
	version, err := handler.schedule.CreateVersion(request.Context(), scheduleapp.CreateVersionCommand{Name: body.Name, Description: body.Description})
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusCreated, version)
}

func (handler *Handler) listVersions(writer http.ResponseWriter, request *http.Request) {
	versions, err := handler.schedule.ListVersions(request.Context())
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"items": versions, "total": len(versions)})
}

func (handler *Handler) getVersion(writer http.ResponseWriter, request *http.Request) {
	version, err := handler.schedule.GetVersion(request.Context(), request.PathValue("versionID"))
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, version)
}

func (handler *Handler) publishVersion(writer http.ResponseWriter, request *http.Request) {
	version, err := handler.schedule.PublishVersion(request.Context(), request.PathValue("versionID"))
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, version)
}

type planRequest struct {
	TrainNumber string `json:"train_number"`
	Name        string `json:"name"`
	Direction   string `json:"direction"`
	Priority    int    `json:"priority"`
}

func (handler *Handler) createPlan(writer http.ResponseWriter, request *http.Request) {
	var body planRequest
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, err)
		return
	}
	plan, err := handler.schedule.CreatePlan(request.Context(), scheduleapp.CreatePlanCommand{VersionID: request.PathValue("versionID"), TrainNumber: body.TrainNumber, Name: body.Name, Direction: body.Direction, Priority: body.Priority})
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusCreated, plan)
}

func (handler *Handler) listPlans(writer http.ResponseWriter, request *http.Request) {
	plans, err := handler.schedule.ListPlans(request.Context(), request.PathValue("versionID"))
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"items": plans, "total": len(plans)})
}

type segmentRequest struct {
	Sequence    int                  `json:"sequence"`
	Kind        schedule.SegmentKind `json:"kind"`
	ResourceID  string               `json:"resource_id"`
	Direction   string               `json:"direction"`
	Track       int                  `json:"track"`
	Platform    int                  `json:"platform"`
	ArrivalAt   time.Time            `json:"arrival_at"`
	DepartureAt time.Time            `json:"departure_at"`
}

func (handler *Handler) createSegment(writer http.ResponseWriter, request *http.Request) {
	var body segmentRequest
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, err)
		return
	}
	segment, err := handler.schedule.CreateSegment(request.Context(), scheduleapp.CreateSegmentCommand{PlanID: request.PathValue("planID"), Sequence: body.Sequence, Kind: body.Kind, ResourceID: body.ResourceID, Direction: body.Direction, Track: body.Track, Platform: body.Platform, ArrivalAt: body.ArrivalAt, DepartureAt: body.DepartureAt})
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusCreated, segment)
}

func (handler *Handler) listSegments(writer http.ResponseWriter, request *http.Request) {
	segments, err := handler.schedule.ListSegments(request.Context(), request.PathValue("planID"))
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"items": segments, "total": len(segments)})
}

type windowRequest struct {
	ResourceID string    `json:"resource_id"`
	Kind       string    `json:"kind"`
	StartAt    time.Time `json:"start_at"`
	EndAt      time.Time `json:"end_at"`
	Capacity   int       `json:"capacity"`
	Reason     string    `json:"reason"`
}

func (handler *Handler) createWindow(writer http.ResponseWriter, request *http.Request) {
	var body windowRequest
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, err)
		return
	}
	window, err := handler.schedule.CreateWindow(request.Context(), scheduleapp.CreateWindowCommand{VersionID: request.PathValue("versionID"), ResourceID: body.ResourceID, Kind: body.Kind, StartAt: body.StartAt, EndAt: body.EndAt, Capacity: body.Capacity, Reason: body.Reason})
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusCreated, window)
}

func (handler *Handler) listWindows(writer http.ResponseWriter, request *http.Request) {
	windows, err := handler.schedule.ListWindows(request.Context(), request.PathValue("versionID"))
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"items": windows, "total": len(windows)})
}

type ruleRequest struct {
	Name           string              `json:"name"`
	Type           constraint.RuleType `json:"type"`
	Severity       constraint.Severity `json:"severity"`
	Enabled        bool                `json:"enabled"`
	Threshold      int                 `json:"threshold"`
	ResourceFilter []string            `json:"resource_filter"`
	Parameters     map[string]int      `json:"parameters"`
}

func (handler *Handler) createRule(writer http.ResponseWriter, request *http.Request) {
	var body ruleRequest
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, err)
		return
	}
	rule, err := handler.schedule.CreateRule(request.Context(), scheduleapp.CreateRuleCommand{VersionID: request.PathValue("versionID"), Name: body.Name, Type: body.Type, Severity: body.Severity, Enabled: body.Enabled, Threshold: body.Threshold, ResourceFilter: body.ResourceFilter, Parameters: body.Parameters})
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusCreated, rule)
}

func (handler *Handler) listRules(writer http.ResponseWriter, request *http.Request) {
	rules, err := handler.schedule.ListRules(request.Context(), request.PathValue("versionID"))
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"items": rules, "total": len(rules)})
}

type simulationRequest struct {
	VersionID      string           `json:"version_id"`
	Scope          simulation.Scope `json:"scope"`
	ResourceIDs    []string         `json:"resource_ids"`
	MaxAttempts    int              `json:"max_attempts"`
	IdempotencyKey string           `json:"idempotency_key"`
}

func (handler *Handler) submitSimulation(writer http.ResponseWriter, request *http.Request) {
	var body simulationRequest
	if err := decodeJSON(request, &body); err != nil {
		writeError(writer, err)
		return
	}
	if header := request.Header.Get("Idempotency-Key"); header != "" {
		body.IdempotencyKey = header
	}
	job, duplicate, err := handler.simulation.Submit(request.Context(), simulationapp.SubmitCommand{VersionID: body.VersionID, Scope: body.Scope, ResourceIDs: body.ResourceIDs, MaxAttempts: body.MaxAttempts, IdempotencyKey: body.IdempotencyKey})
	if err != nil {
		writeError(writer, err)
		return
	}
	status := http.StatusAccepted
	if duplicate {
		status = http.StatusOK
	}
	writeJSON(writer, status, map[string]any{"job": job, "duplicate": duplicate})
}

func (handler *Handler) listSimulations(writer http.ResponseWriter, request *http.Request) {
	jobs, err := handler.simulation.List(request.Context(), request.URL.Query().Get("version_id"))
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"items": jobs, "total": len(jobs)})
}

func (handler *Handler) getSimulation(writer http.ResponseWriter, request *http.Request) {
	job, err := handler.simulation.Get(request.Context(), request.PathValue("simulationID"))
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, job)
}

func (handler *Handler) cancelSimulation(writer http.ResponseWriter, request *http.Request) {
	job, err := handler.simulation.Cancel(request.Context(), request.PathValue("simulationID"))
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, job)
}

func (handler *Handler) retrySimulation(writer http.ResponseWriter, request *http.Request) {
	job, err := handler.simulation.Retry(request.Context(), request.PathValue("simulationID"))
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusAccepted, job)
}

func (handler *Handler) listConflicts(writer http.ResponseWriter, request *http.Request) {
	offset, limit := pagination(request)
	query := simulation.Query{Severity: request.URL.Query().Get("severity"), Type: simulation.ConflictType(request.URL.Query().Get("type")), ResourceID: request.URL.Query().Get("resource_id"), Offset: offset, Limit: limit}
	conflicts, total, err := handler.simulation.Conflicts(request.Context(), request.PathValue("simulationID"), query)
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"items": conflicts, "total": total, "offset": offset, "limit": limit})
}

func (handler *Handler) listSnapshots(writer http.ResponseWriter, request *http.Request) {
	snapshots, err := handler.simulation.Snapshots(request.Context(), request.PathValue("simulationID"))
	if err != nil {
		writeError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"items": snapshots, "total": len(snapshots)})
}
