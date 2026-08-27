package observability

import (
	"encoding/json"
	"io"
	"log"
	"os"
	"sync/atomic"
	"time"
)

type Logger struct{ logger *log.Logger }

func NewLogger() *Logger { return NewLoggerTo(os.Stdout) }

func NewLoggerTo(writer io.Writer) *Logger { return &Logger{logger: log.New(writer, "", 0)} }

func (logger *Logger) Info(message string, fields map[string]any) {
	logger.write("info", message, fields)
}

func (logger *Logger) Error(message string, fields map[string]any) {
	logger.write("error", message, fields)
}

func (logger *Logger) write(level, message string, fields map[string]any) {
	record := map[string]any{"timestamp": time.Now().UTC().Format(time.RFC3339Nano), "level": level, "message": message}
	for key, value := range fields {
		record[key] = value
	}
	payload, err := json.Marshal(record)
	if err != nil {
		logger.logger.Printf(`{"level":"error","message":"log encoding failed"}`)
		return
	}
	logger.logger.Print(string(payload))
}

type Metrics struct {
	requests    atomic.Uint64
	errors      atomic.Uint64
	simulations atomic.Uint64
	conflicts   atomic.Uint64
}

func (metrics *Metrics) ObserveRequest(status int) {
	metrics.requests.Add(1)
	if status >= 500 {
		metrics.errors.Add(1)
	}
}
func (metrics *Metrics) ObserveSimulation(conflicts int) {
	metrics.simulations.Add(1)
	if conflicts > 0 {
		metrics.conflicts.Add(uint64(conflicts))
	}
}
func (metrics *Metrics) Requests() uint64    { return metrics.requests.Load() }
func (metrics *Metrics) Errors() uint64      { return metrics.errors.Load() }
func (metrics *Metrics) Simulations() uint64 { return metrics.simulations.Load() }
func (metrics *Metrics) Conflicts() uint64   { return metrics.conflicts.Load() }
