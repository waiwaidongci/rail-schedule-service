package simulation

import (
	"context"
	"errors"
	"sync"

	"github.com/example/rail-schedule-service/internal/infrastructure/queue"
)

type Worker struct {
	service     *Service
	queue       *queue.Queue
	concurrency int
	wait        sync.WaitGroup
}

func NewWorker(service *Service, workQueue *queue.Queue, concurrency int) *Worker {
	if concurrency < 1 {
		concurrency = 1
	}
	return &Worker{service: service, queue: workQueue, concurrency: concurrency}
}

func (worker *Worker) Start(ctx context.Context) {
	for index := 0; index < worker.concurrency; index++ {
		worker.wait.Add(1)
		go worker.run(context.Background(), index)
	}
}

func (worker *Worker) run(ctx context.Context, index int) {
	defer worker.wait.Done()
	for {
		id, err := worker.queue.Receive(ctx)
		if err != nil {
			if !errors.Is(err, context.Canceled) && !errors.Is(err, queue.ErrClosed) {
				worker.service.logger.Error("worker receive failed", map[string]any{"worker": index, "error": err.Error()})
			}
			return
		}
		if err := worker.service.Execute(ctx, id); err != nil {
			worker.service.logger.Error("worker execution failed", map[string]any{"worker": index, "simulation_id": id, "error": err.Error()})
		}
	}
}

func (worker *Worker) Stop() {
	worker.wait.Wait()
	worker.queue.Close()
}
