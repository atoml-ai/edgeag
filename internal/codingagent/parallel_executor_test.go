package codingagent

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestParallel(t *testing.T) {
	// 测试顺序执行
	t.Run("Sequential", func(t *testing.T) {
		executor := NewParallelExecutor(1)
		ctx := context.Background()

		var counter int32
		tasks := make([]func(context.Context) error, 5)
		for i := 0; i < 5; i++ {
			tasks[i] = func(ctx context.Context) error {
				atomic.AddInt32(&counter, 1)
				return nil
			}
		}

		if err := executor.Execute(ctx, tasks); err != nil {
			t.Fatalf("failed to execute: %v", err)
		}

		if atomic.LoadInt32(&counter) != 5 {
			t.Errorf("expected counter 5, got %d", counter)
		}
	})

	// 测试并行执行
	t.Run("Parallel", func(t *testing.T) {
		executor := NewParallelExecutor(3)
		ctx := context.Background()

		var counter int32
		tasks := make([]func(context.Context) error, 10)
		for i := 0; i < 10; i++ {
			tasks[i] = func(ctx context.Context) error {
				time.Sleep(10 * time.Millisecond)
				atomic.AddInt32(&counter, 1)
				return nil
			}
		}

		if err := executor.Execute(ctx, tasks); err != nil {
			t.Fatalf("failed to execute: %v", err)
		}

		if atomic.LoadInt32(&counter) != 10 {
			t.Errorf("expected counter 10, got %d", counter)
		}
	})

	// 测试错误处理
	t.Run("Error", func(t *testing.T) {
		executor := NewParallelExecutor(3)
		ctx := context.Background()

		tasks := []func(context.Context) error{
			func(ctx context.Context) error {
				return nil
			},
			func(ctx context.Context) error {
				return context.DeadlineExceeded
			},
			func(ctx context.Context) error {
				return nil
			},
		}

		err := executor.Execute(ctx, tasks)
		if err == nil {
			t.Error("expected error, got nil")
		}
	})

	// 测试空任务
	t.Run("Empty", func(t *testing.T) {
		executor := NewParallelExecutor(3)
		ctx := context.Background()

		if err := executor.Execute(ctx, nil); err != nil {
			t.Fatalf("failed to execute: %v", err)
		}
	})

	t.Log("Parallel test passed")
}

func TestExecuteWithResults(t *testing.T) {
	// 测试顺序执行
	t.Run("Sequential", func(t *testing.T) {
		executor := NewParallelExecutor(1)
		ctx := context.Background()

		tasks := make([]func(context.Context) (interface{}, error), 5)
		for i := 0; i < 5; i++ {
			idx := i
			tasks[i] = func(ctx context.Context) (interface{}, error) {
				return idx * 2, nil
			}
		}

		results, err := executor.ExecuteWithResults(ctx, tasks)
		if err != nil {
			t.Fatalf("failed to execute: %v", err)
		}

		if len(results) != 5 {
			t.Errorf("expected 5 results, got %d", len(results))
		}

		for i, result := range results {
			expected := i * 2
			if result != expected {
				t.Errorf("expected result[%d] = %d, got %v", i, expected, result)
			}
		}
	})

	// 测试并行执行
	t.Run("Parallel", func(t *testing.T) {
		executor := NewParallelExecutor(3)
		ctx := context.Background()

		var mu sync.Mutex
		results := make([]int, 10)
		tasks := make([]func(context.Context) (interface{}, error), 10)
		for i := 0; i < 10; i++ {
			idx := i
			tasks[i] = func(ctx context.Context) (interface{}, error) {
				time.Sleep(10 * time.Millisecond)
				mu.Lock()
				results[idx] = idx * 2
				mu.Unlock()
				return idx * 2, nil
			}
		}

		resultInterfaces, err := executor.ExecuteWithResults(ctx, tasks)
		if err != nil {
			t.Fatalf("failed to execute: %v", err)
		}

		if len(resultInterfaces) != 10 {
			t.Errorf("expected 10 results, got %d", len(resultInterfaces))
		}

		for i, result := range resultInterfaces {
			expected := i * 2
			if result != expected {
				t.Errorf("expected result[%d] = %d, got %v", i, expected, result)
			}
		}
	})

	t.Log("ExecuteWithResults test passed")
}
