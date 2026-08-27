package queue

import (
	"context"
	"errors"
	"sync"
)

var ErrClosed = errors.New("simulation queue is closed")

type Queue struct {
	jobs chan string
	done chan struct{}
	once sync.Once
}

func New(capacity int) *Queue {
	if capacity < 1 {
		capacity = 100
	}
	return &Queue{jobs: make(chan string, capacity), done: make(chan struct{})}
}

func (queue *Queue) Enqueue(ctx context.Context, id string) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-queue.done:
		return ErrClosed
	case queue.jobs <- id:
		return nil
	}
}

func (queue *Queue) Receive(ctx context.Context) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-queue.done:
		return "", ErrClosed
	case id := <-queue.jobs:
		return id, nil
	}
}

func (queue *Queue) Close() { queue.once.Do(func() { close(queue.done) }) }
