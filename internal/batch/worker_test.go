package batch

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWorkerFlushesBySizeAndOnClose(t *testing.T) {
	var batches [][]int
	worker, err := New(Config{QueueSize: 4, BatchSize: 2, FlushInterval: time.Hour}, func(items []int) {
		batches = append(batches, items)
	})
	require.NoError(t, err)
	t.Cleanup(worker.Close)
	require.NoError(t, worker.Enqueue(t.Context(), []int{1, 1, 2, 3, 4, 5}))
	worker.Close()
	require.Equal(t, [][]int{{1, 2}, {3, 4}, {5}}, batches)
	require.ErrorIs(t, worker.Enqueue(t.Context(), []int{6}), ErrClosed)
}

func TestWorkerFlushesOnTimer(t *testing.T) {
	calls := make(chan []int, 1)
	worker, err := New(Config{QueueSize: 4, BatchSize: 10, FlushInterval: 10 * time.Millisecond}, func(items []int) {
		calls <- items
	})
	require.NoError(t, err)
	t.Cleanup(worker.Close)
	require.NoError(t, worker.Enqueue(t.Context(), []int{1}))
	select {
	case items := <-calls:
		require.Equal(t, []int{1}, items)
	case <-time.After(time.Second):
		t.Fatal("timer did not flush batch")
	}
}

func TestWorkerBackpressureAndCopiesInput(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var batches [][]int
	worker, err := New(Config{QueueSize: 1, BatchSize: 1, FlushInterval: time.Hour}, func(items []int) {
		if len(batches) == 0 {
			close(started)
			<-release
		}
		batches = append(batches, items)
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		close(release)
		worker.Close()
		require.Equal(t, [][]int{{1}, {2}}, batches)
	})
	require.NoError(t, worker.Enqueue(t.Context(), []int{1}))
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("processor did not start")
	}
	items := []int{2}
	require.NoError(t, worker.Enqueue(t.Context(), items))
	items[0] = 99
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, worker.Enqueue(ctx, []int{3}), context.DeadlineExceeded)
}

func TestWorkerConcurrentClose(t *testing.T) {
	var processed []int
	worker, err := New(Config{QueueSize: 2, BatchSize: 3, FlushInterval: time.Hour}, func(items []int) {
		processed = append(processed, items...)
	})
	require.NoError(t, err)
	t.Cleanup(worker.Close)
	accepted := make(chan int, 100)
	var producers sync.WaitGroup
	for i := range 100 {
		producers.Go(func() {
			if err := worker.Enqueue(t.Context(), []int{i}); err == nil {
				accepted <- i
			} else {
				assert.ErrorIs(t, err, ErrClosed)
			}
		})
	}
	worker.Close()
	producers.Wait()
	close(accepted)
	var expected []int
	for item := range accepted {
		expected = append(expected, item)
	}
	require.ElementsMatch(t, expected, processed)
}

func TestWorkerValidatesConfig(t *testing.T) {
	for _, config := range []Config{
		{QueueSize: 0, BatchSize: 1, FlushInterval: time.Second},
		{QueueSize: 1, BatchSize: 0, FlushInterval: time.Second},
		{QueueSize: 1, BatchSize: 1, FlushInterval: 0},
	} {
		_, err := New(config, func([]int) {})
		require.Error(t, err)
	}
}
