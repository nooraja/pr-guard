package queue

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pr-guard/core-go/internal/model"
	"github.com/redis/go-redis/v9"
)

type RedisStreamBroker struct {
	client *redis.Client
}

func NewRedisStreamBroker(ctx context.Context, addr, password string, useTLS bool) (*RedisStreamBroker, error) {
	opts := &redis.Options{
		Addr:         addr,
		Password:     password,
		DialTimeout:  3 * time.Second,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 5 * time.Second,
	}
	if useTLS {
		opts.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	client := redis.NewClient(opts)
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("ping redis: %w", err)
	}

	// Ensure consumer group exists (MKSTREAM creates stream if absent).
	err := client.XGroupCreateMkStream(ctx, StreamReviewJobs, ConsumerGroup, "$").Err()
	if err != nil && !strings.Contains(err.Error(), "BUSYGROUP") {
		_ = client.Close()
		return nil, fmt.Errorf("create redis consumer group: %w", err)
	}

	return &RedisStreamBroker{client: client}, nil
}

func (r *RedisStreamBroker) Mode() string { return "redis-streams" }

func (r *RedisStreamBroker) Client() *redis.Client { return r.client }

func (r *RedisStreamBroker) Publish(ctx context.Context, job model.ReviewJob) error {
	payload, err := json.Marshal(job)
	if err != nil {
		return err
	}
	return r.client.XAdd(ctx, &redis.XAddArgs{
		Stream: StreamReviewJobs,
		MaxLen: 10000,
		Approx: true,
		Values: map[string]any{"payload": string(payload)},
	}).Err()
}

func (r *RedisStreamBroker) PublishDLQ(ctx context.Context, job model.ReviewJob, reason string) error {
	payload, err := json.Marshal(job)
	if err != nil {
		return err
	}
	return r.client.XAdd(ctx, &redis.XAddArgs{
		Stream: StreamReviewDLQ,
		MaxLen: 5000,
		Approx: true,
		Values: map[string]any{
			"payload": string(payload),
			"reason":  reason,
			"ts":      time.Now().UTC().Format(time.RFC3339),
		},
	}).Err()
}

func (r *RedisStreamBroker) Consume(ctx context.Context, consumerName string, handler HandlerFunc) error {
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		streams, err := r.client.XReadGroup(ctx, &redis.XReadGroupArgs{
			Group:    ConsumerGroup,
			Consumer: consumerName,
			Streams:  []string{StreamReviewJobs, ">"},
			Count:    10,
			Block:    2 * time.Second,
		}).Result()
		if err != nil {
			if errors.Is(err, redis.Nil) || ctx.Err() != nil {
				continue
			}
			time.Sleep(500 * time.Millisecond)
			continue
		}

		for _, st := range streams {
			for _, msg := range st.Messages {
				raw, ok := msg.Values["payload"].(string)
				if !ok {
					_ = r.client.XAck(ctx, StreamReviewJobs, ConsumerGroup, msg.ID).Err()
					continue
				}
				var job model.ReviewJob
				if err := json.Unmarshal([]byte(raw), &job); err != nil {
					_ = r.client.XAck(ctx, StreamReviewJobs, ConsumerGroup, msg.ID).Err()
					continue
				}
				_ = handler(ctx, job)
				_ = r.client.XAck(ctx, StreamReviewJobs, ConsumerGroup, msg.ID).Err()
			}
		}
	}
}

func (r *RedisStreamBroker) Close() error {
	return r.client.Close()
}
