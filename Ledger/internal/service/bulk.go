package service

import (
	"context"
	"fmt"
	"sort"
	"sync"

	"Ledger/internal/domain"
)

type importJob struct {
	index    int
	tx       domain.Transaction
	previous <-chan struct{}
	done     chan struct{}
}

type ImportResult struct {
	Index int
	Err   error
}

type ImportSummary struct {
	Accepted int
	Rejected int
	Errors   []ImportResult
}

func (s *Ledger) ImportTransactions(ctx context.Context, transactions []domain.Transaction, workers int) (ImportSummary, error) {
	if workers <= 0 {
		workers = 4
	}

	jobs := make(chan importJob)
	results := make(chan ImportResult)
	var workersWG, collectorWG sync.WaitGroup
	var summary ImportSummary
	var mu sync.Mutex

	collectorWG.Go(func() {
		for result := range results {
			mu.Lock()
			if result.Err == nil {
				summary.Accepted++
			} else {
				summary.Rejected++
				summary.Errors = append(summary.Errors, result)
			}
			mu.Unlock()
		}
	})

	for range min(workers, len(transactions)) {
		workersWG.Go(func() {
			for job := range jobs {
				if job.previous != nil {
					select {
					case <-job.previous:
					case <-ctx.Done():
						return
					}
				}
				select {
				case <-ctx.Done():
					return
				default:
				}
				_, err := s.AddTransaction(ctx, job.tx)
				close(job.done)
				// Сохранённую запись учитываем даже при отмене, прерванную не считаем отклонённой.
				if err != nil && ctx.Err() != nil {
					return
				}
				results <- ImportResult{Index: job.index, Err: err}
			}
		})
	}

	// Внутри категории сохраняем порядок списаний из исходного массива.
	last := make(map[string]<-chan struct{})
sendJobs:
	for i, tx := range transactions {
		job := importJob{index: i, tx: tx, previous: last[tx.Category], done: make(chan struct{})}
		select {
		case jobs <- job:
			last[tx.Category] = job.done
		case <-ctx.Done():
			break sendJobs
		}
	}
	close(jobs)
	workersWG.Wait()
	close(results)
	collectorWG.Wait()

	sort.Slice(summary.Errors, func(i, j int) bool {
		return summary.Errors[i].Index < summary.Errors[j].Index
	})
	if err := ctx.Err(); err != nil {
		return summary, fmt.Errorf("импорт транзакций прерван: %w", err)
	}
	return summary, nil
}
