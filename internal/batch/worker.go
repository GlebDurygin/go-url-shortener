package batch

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"
)

var ErrClosed = errors.New("batch worker is closed")

type Config struct {
	QueueSize     int
	BatchSize     int
	FlushInterval time.Duration
}

type Worker[T comparable] struct {
	queue chan []T
	done  chan struct{}
	mutex sync.RWMutex
}

func New[T comparable](config Config, process func([]T)) (*Worker[T], error) {
	if config.QueueSize <= 0 || config.BatchSize <= 0 || config.FlushInterval <= 0 {
		return nil, errors.New("queue size, batch size and flush interval must be positive")
	}

	if process == nil {
		return nil, errors.New("batch processor is required")
	}

	w := &Worker[T]{queue: make(chan []T, config.QueueSize), done: make(chan struct{})}
	go w.run(w.queue, config, process)
	return w, nil
}

func (w *Worker[T]) Enqueue(ctx context.Context, items []T) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	w.mutex.RLock()
	defer w.mutex.RUnlock()
	if w.queue == nil {
		return ErrClosed
	}
	if len(items) == 0 {
		return nil
	}
	select {
	case w.queue <- slices.Clone(items):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (w *Worker[T]) Close() {
	w.mutex.Lock()

	if w.queue != nil {
		close(w.queue)
		w.queue = nil
	}

	w.mutex.Unlock()
	<-w.done
}

func (w *Worker[T]) run(queue <-chan []T, config Config, process func([]T)) {
	defer close(w.done)

	ticker := time.NewTicker(config.FlushInterval)
	defer ticker.Stop()

	batch := make([]T, 0, config.BatchSize)
	seen := make(map[T]struct{})
	flush := func() {
		if len(batch) == 0 {
			return
		}
		process(batch)
		batch = make([]T, 0, config.BatchSize)
		clear(seen)
	}

	for {
		select {
		case items, ok := <-queue:
			if !ok {
				flush()
				return
			}

			for _, item := range items {
				if _, exists := seen[item]; exists {
					continue
				}
				seen[item] = struct{}{}
				batch = append(batch, item)
				if len(batch) == config.BatchSize {
					flush()
				}
			}

		case <-ticker.C:
			flush()
		}
	}
}
