package queue

import (
	"context"
	"sync"

	"github.com/pr-guard/core-go/internal/model"
)

type DLQEntry struct {
	Job    model.ReviewJob
	Reason string
}

// MemoryBroker is an in-process buffered channel broker used for tests and
// zero-dependency local runs when Redis is not available.
type MemoryBroker struct {
	jobs chan model.ReviewJob
	mu   sync.Mutex
	dlq  []DLQEntry
}

func NewMemoryBroker(buffer int) *MemoryBroker {
	if buffer <= 0 {
		buffer = 128
	}
	return &MemoryBroker{
		jobs: make(chan model.ReviewJob, buffer),
	}
}

func (m *MemoryBroker) Mode() string { return "memory" }

func (m *MemoryBroker) Publish(ctx context.Context, job model.ReviewJob) error {
	select {
	case m.jobs <- job:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *MemoryBroker) PublishDLQ(_ context.Context, job model.ReviewJob, reason string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dlq = append(m.dlq, DLQEntry{Job: job, Reason: reason})
	return nil
}

func (m *MemoryBroker) Consume(ctx context.Context, _ string, handler HandlerFunc) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case job := <-m.jobs:
			_ = handler(ctx, job)
		}
	}
}

func (m *MemoryBroker) DLQEntries() []DLQEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := make([]DLQEntry, len(m.dlq))
	copy(cp, m.dlq)
	return cp
}

func (m *MemoryBroker) Close() error { return nil }
