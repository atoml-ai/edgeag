package codingagent

import (
	"context"
	"sync"
)

// ParallelExecutor 并行执行器
type ParallelExecutor struct {
	maxParallel int
	sem         chan struct{}
}

// NewParallelExecutor 创建并行执行器
func NewParallelExecutor(maxParallel int) *ParallelExecutor {
	if maxParallel <= 0 {
		maxParallel = 1
	}
	return &ParallelExecutor{
		maxParallel: maxParallel,
		sem:         make(chan struct{}, maxParallel),
	}
}

// Execute 并行执行任务
func (e *ParallelExecutor) Execute(ctx context.Context, tasks []func(context.Context) error) error {
	if len(tasks) == 0 {
		return nil
	}

	// 如果最大并行数为 1，则顺序执行
	if e.maxParallel == 1 {
		for _, task := range tasks {
			if err := task(ctx); err != nil {
				return err
			}
		}
		return nil
	}

	var wg sync.WaitGroup
	errCh := make(chan error, len(tasks))

	for _, task := range tasks {
		wg.Add(1)
		go func(t func(context.Context) error) {
			defer wg.Done()

			// 获取信号量
			select {
			case e.sem <- struct{}{}:
				defer func() { <-e.sem }()
			case <-ctx.Done():
				errCh <- ctx.Err()
				return
			}

			// 执行任务
			if err := t(ctx); err != nil {
				errCh <- err
			}
		}(task)
	}

	// 等待所有任务完成
	wg.Wait()
	close(errCh)

	// 收集错误
	var lastErr error
	for err := range errCh {
		lastErr = err
	}

	return lastErr
}

// ExecuteWithResults 并行执行任务并收集结果
func (e *ParallelExecutor) ExecuteWithResults(ctx context.Context, tasks []func(context.Context) (interface{}, error)) ([]interface{}, error) {
	if len(tasks) == 0 {
		return nil, nil
	}

	// 如果最大并行数为 1，则顺序执行
	if e.maxParallel == 1 {
		results := make([]interface{}, len(tasks))
		for i, task := range tasks {
			result, err := task(ctx)
			if err != nil {
				return nil, err
			}
			results[i] = result
		}
		return results, nil
	}

	var wg sync.WaitGroup
	results := make([]interface{}, len(tasks))
	errCh := make(chan error, len(tasks))

	for i, task := range tasks {
		wg.Add(1)
		go func(idx int, t func(context.Context) (interface{}, error)) {
			defer wg.Done()

			// 获取信号量
			select {
			case e.sem <- struct{}{}:
				defer func() { <-e.sem }()
			case <-ctx.Done():
				errCh <- ctx.Err()
				return
			}

			// 执行任务
			result, err := t(ctx)
			if err != nil {
				errCh <- err
				return
			}
			results[idx] = result
		}(i, task)
	}

	// 等待所有任务完成
	wg.Wait()
	close(errCh)

	// 收集错误
	var lastErr error
	for err := range errCh {
		lastErr = err
	}

	return results, lastErr
}
