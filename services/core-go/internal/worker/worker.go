package worker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/pr-guard/core-go/internal/agentclient"
	"github.com/pr-guard/core-go/internal/events"
	"github.com/pr-guard/core-go/internal/model"
	"github.com/pr-guard/core-go/internal/queue"
	"github.com/pr-guard/core-go/internal/security"
	"github.com/pr-guard/core-go/internal/store"
)

const maxRetries = 3

type Worker struct {
	repo         store.Repository
	broker       queue.Broker
	analyzer     agentclient.Analyzer
	hub          *events.Hub
	logger       *slog.Logger
	githubToken  string
	maxDiffBytes int64
	httpClient   *http.Client
}

func New(repo store.Repository, broker queue.Broker, analyzer agentclient.Analyzer, hub *events.Hub, logger *slog.Logger, githubToken string, maxDiffBytes int64) *Worker {
	if maxDiffBytes <= 0 {
		maxDiffBytes = 262144
	}
	return &Worker{
		repo:         repo,
		broker:       broker,
		analyzer:     analyzer,
		hub:          hub,
		logger:       logger,
		githubToken:  githubToken,
		maxDiffBytes: maxDiffBytes,
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

func (w *Worker) Run(ctx context.Context, consumerName string) error {
	w.logger.Info("worker_started", "consumer", consumerName, "broker", w.broker.Mode())
	return w.broker.Consume(ctx, consumerName, w.HandleJob)
}

func (w *Worker) HandleJob(ctx context.Context, job model.ReviewJob) error {
	start := time.Now()
	rev, err := w.repo.GetReview(ctx, job.ReviewID)
	if err != nil {
		w.logger.Error("worker_get_review_failed", "review_id", job.ReviewID, "error", err)
		return err
	}

	diff := rev.DiffContent
	diffHash := rev.DiffHash

	// Fetch diff from GitHub API if not supplied inline (SSRF-safe URL parsing).
	if diff == "" && rev.PRURL != "" {
		fetched, fetchErr := w.fetchGitHubDiff(ctx, rev.PRURL)
		if fetchErr != nil {
			return w.handleFailure(ctx, job, fmt.Sprintf("fetch PR diff: %v", fetchErr))
		}
		diff = fetched
		sum := sha256.Sum256([]byte(diff))
		diffHash = hex.EncodeToString(sum[:])
	}

	if err := w.repo.UpdateReviewProcessing(ctx, job.ReviewID, diff, diffHash); err != nil {
		return w.handleFailure(ctx, job, fmt.Sprintf("mark processing: %v", err))
	}
	w.hub.Publish(events.Event{
		Type:     "review.processing",
		ReviewID: job.ReviewID,
		Status:   string(model.StatusProcessing),
	})

	rules, err := w.repo.ListRules(ctx, true)
	if err != nil {
		return w.handleFailure(ctx, job, fmt.Sprintf("load rules: %v", err))
	}

	result, err := w.analyzer.Analyze(ctx, agentclient.AnalyzeRequest{
		ReviewID:     rev.ID,
		RepoFullName: rev.RepoFullName,
		Title:        rev.Title,
		Diff:         diff,
		Rules:        rules,
	})
	if err != nil {
		return w.handleFailure(ctx, job, fmt.Sprintf("ai analysis failed: %v", err))
	}

	elapsedMs := int(time.Since(start).Milliseconds())
	if err := w.repo.CompleteReview(ctx, rev.ID, result.QualityScore, result.Summary, result.Findings, result.SuggestedTests, elapsedMs); err != nil {
		return w.handleFailure(ctx, job, fmt.Sprintf("save result: %v", err))
	}

	score := result.QualityScore
	w.hub.Publish(events.Event{
		Type:     "review.completed",
		ReviewID: rev.ID,
		Status:   string(model.StatusCompleted),
		Score:    &score,
	})
	w.logger.Info("review_completed", "review_id", rev.ID, "score", score, "findings", len(result.Findings), "duration_ms", elapsedMs)
	return nil
}

func (w *Worker) handleFailure(ctx context.Context, job model.ReviewJob, reason string) error {
	nextAttempt := job.Attempt + 1
	if nextAttempt < maxRetries {
		w.logger.Warn("review_retry_scheduled", "review_id", job.ReviewID, "attempt", nextAttempt, "reason", reason)
		job.Attempt = nextAttempt
		_ = w.broker.Publish(ctx, job)
		return nil
	}

	w.logger.Error("review_moved_to_dlq", "review_id", job.ReviewID, "attempts", nextAttempt, "reason", reason)
	_ = w.repo.FailReview(ctx, job.ReviewID, reason, nextAttempt)
	_ = w.broker.PublishDLQ(ctx, job, reason)
	w.hub.Publish(events.Event{
		Type:     "review.failed",
		ReviewID: job.ReviewID,
		Status:   string(model.StatusFailed),
	})
	return nil
}

func (w *Worker) fetchGitHubDiff(ctx context.Context, rawURL string) (string, error) {
	ref, err := security.ParseGitHubPRURL(rawURL)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ref.APIDiffURL(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github.v3.diff")
	req.Header.Set("User-Agent", "pr-guard-worker/1.0")
	if w.githubToken != "" {
		req.Header.Set("Authorization", "Bearer "+w.githubToken)
	}

	resp, err := w.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("github api returned status %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, w.maxDiffBytes))
	if err != nil {
		return "", err
	}
	return string(data), nil
}
