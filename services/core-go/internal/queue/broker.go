package queue

import (
	"context"

	"github.com/pr-guard/core-go/internal/model"
)

const (
	StreamReviewJobs = "pr.review.jobs"
	StreamReviewDLQ  = "pr.review.dlq"
	ConsumerGroup    = "prguard-workers"
)

type HandlerFunc func(ctx context.Context, job model.ReviewJob) error

type Broker interface {
	Mode() string
	Publish(ctx context.Context, job model.ReviewJob) error
	PublishDLQ(ctx context.Context, job model.ReviewJob, reason string) error
	Consume(ctx context.Context, consumerName string, handler HandlerFunc) error
	Close() error
}
