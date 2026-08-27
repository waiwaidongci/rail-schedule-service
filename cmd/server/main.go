package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/example/rail-schedule-service/internal/adapter/httpapi"
	networkapp "github.com/example/rail-schedule-service/internal/application/network"
	scheduleapp "github.com/example/rail-schedule-service/internal/application/schedule"
	simulationapp "github.com/example/rail-schedule-service/internal/application/simulation"
	"github.com/example/rail-schedule-service/internal/infrastructure/engine"
	"github.com/example/rail-schedule-service/internal/infrastructure/memory"
	"github.com/example/rail-schedule-service/internal/infrastructure/queue"
	"github.com/example/rail-schedule-service/internal/platform/config"
	"github.com/example/rail-schedule-service/internal/platform/httpx"
	"github.com/example/rail-schedule-service/internal/platform/observability"
)

func main() {
	logger := observability.NewLogger()
	settings, err := config.Load("configs/config.yaml")
	if err != nil {
		logger.Error("configuration failed", map[string]any{"error": err.Error()})
		os.Exit(1)
	}
	store := memory.NewStore()
	clock := memory.Clock{}
	metrics := &observability.Metrics{}
	workQueue := queue.New(settings.QueueCapacity)
	networkService := networkapp.NewService(store, clock)
	scheduleService := scheduleapp.NewService(store, store, store, clock)
	analyzer := engine.New(store, store, store)
	simulationService := simulationapp.NewService(store, store, workQueue, analyzer, clock, logger)
	workerContext, cancelWorkers := context.WithCancel(context.Background())
	worker := simulationapp.NewWorker(simulationService, workQueue, settings.WorkerCount)
	worker.Start(workerContext)
	api := httpapi.New(networkService, scheduleService, simulationService, metrics)
	limiter := httpx.NewLimiter(settings.RatePerSecond)
	var handler http.Handler = api.Routes()
	handler = httpx.LimitBody(settings.MaxBodyBytes, handler)
	handler = httpx.Timeout(settings.RequestTimeout, handler)
	handler = limiter.Handler(handler)
	handler = httpx.Recover(logger, handler)
	handler = httpx.AccessLog(logger, metrics, handler)
	handler = httpx.RequestID(handler)
	server := &http.Server{Addr: settings.Address, Handler: handler, ReadTimeout: settings.ReadTimeout, WriteTimeout: settings.WriteTimeout, IdleTimeout: settings.IdleTimeout}
	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("server started", map[string]any{"address": settings.Address, "workers": settings.WorkerCount})
		serverErrors <- server.ListenAndServe()
	}()
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	select {
	case signal := <-signals:
		logger.Info("shutdown signal received", map[string]any{"signal": signal.String()})
	case serveErr := <-serverErrors:
		if !errors.Is(serveErr, http.ErrServerClosed) {
			logger.Error("server failed", map[string]any{"error": serveErr.Error()})
		}
	}
	shutdownContext, cancelShutdown := context.WithTimeout(context.Background(), settings.ShutdownTimeout)
	defer cancelShutdown()
	if err := server.Shutdown(shutdownContext); err != nil {
		logger.Error("http shutdown failed", map[string]any{"error": err.Error()})
	}
	cancelWorkers()
	worker.Stop()
	logger.Info("server stopped", nil)
}
