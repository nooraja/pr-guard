package store

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/pr-guard/core-go/internal/model"
)

// MemoryRepository provides a thread-safe in-memory implementation for unit tests
// and zero-dependency local execution when PostgreSQL is not running.
type MemoryRepository struct {
	mu      sync.RWMutex
	reviews map[string]model.PRReview
	rules   map[string]model.EngineeringRule
}

func NewMemoryRepository() *MemoryRepository {
	now := time.Now().UTC()
	defaults := []model.EngineeringRule{
		{ID: uuid.NewString(), Code: "SEC-001", Title: "No Hardcoded Secrets or Credentials", Category: "security", Severity: "critical", Description: "Disallow API keys, tokens, passwords, or private keys committed directly in source code.", Enabled: true, CreatedAt: now, UpdatedAt: now},
		{ID: uuid.NewString(), Code: "SEC-002", Title: "Parameterized SQL Queries Only", Category: "security", Severity: "critical", Description: "Prevent SQL injection by prohibiting string concatenation inside SQL queries.", Enabled: true, CreatedAt: now, UpdatedAt: now},
		{ID: uuid.NewString(), Code: "SEC-003", Title: "Validate Outbound URLs Against SSRF", Category: "security", Severity: "high", Description: "User-supplied URLs must be validated against an explicit host allowlist.", Enabled: true, CreatedAt: now, UpdatedAt: now},
		{ID: uuid.NewString(), Code: "PERF-001", Title: "Avoid N+1 Queries in Loops", Category: "performance", Severity: "high", Description: "Database or network calls inside loops should be batched or preloaded.", Enabled: true, CreatedAt: now, UpdatedAt: now},
		{ID: uuid.NewString(), Code: "REL-001", Title: "Propagate Context & Timeouts", Category: "reliability", Severity: "high", Description: "External HTTP, database, and queue calls must carry a context with explicit timeout.", Enabled: true, CreatedAt: now, UpdatedAt: now},
		{ID: uuid.NewString(), Code: "MAINT-001", Title: "Add Unit Tests for Behavioral Changes", Category: "maintainability", Severity: "medium", Description: "New business logic or bug fixes should include focused unit tests.", Enabled: true, CreatedAt: now, UpdatedAt: now},
	}

	rulesMap := make(map[string]model.EngineeringRule, len(defaults))
	for _, r := range defaults {
		rulesMap[r.ID] = r
	}

	return &MemoryRepository{
		reviews: make(map[string]model.PRReview),
		rules:   rulesMap,
	}
}

func (m *MemoryRepository) Mode() string { return "memory" }
func (m *MemoryRepository) Close()       {}

func (m *MemoryRepository) CreateReview(_ context.Context, rev model.PRReview) (model.PRReview, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	if rev.ID == "" {
		rev.ID = uuid.NewString()
	}
	if rev.Status == "" {
		rev.Status = model.StatusQueued
	}
	if rev.Findings == nil {
		rev.Findings = []model.ReviewFinding{}
	}
	if rev.SuggestedTests == nil {
		rev.SuggestedTests = []model.SuggestedTest{}
	}
	rev.CreatedAt = now
	rev.UpdatedAt = now
	m.reviews[rev.ID] = rev
	return rev, nil
}

func (m *MemoryRepository) GetReview(_ context.Context, id string) (model.PRReview, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	rev, ok := m.reviews[id]
	if !ok {
		return model.PRReview{}, ErrNotFound
	}
	return rev, nil
}

func (m *MemoryRepository) ListReviews(_ context.Context, status string, limit int) ([]model.PRReview, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	out := make([]model.PRReview, 0, len(m.reviews))
	for _, rev := range m.reviews {
		if status != "" && string(rev.Status) != status {
			continue
		}
		rev.DiffContent = "" // Omit large diff payloads in list responses.
		out = append(out, rev)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *MemoryRepository) UpdateReviewProcessing(_ context.Context, id string, diffContent string, diffHash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rev, ok := m.reviews[id]
	if !ok {
		return ErrNotFound
	}
	rev.Status = model.StatusProcessing
	if diffContent != "" {
		rev.DiffContent = diffContent
	}
	if diffHash != "" {
		rev.DiffHash = diffHash
	}
	rev.UpdatedAt = time.Now().UTC()
	m.reviews[id] = rev
	return nil
}

func (m *MemoryRepository) CompleteReview(_ context.Context, id string, score int, summary string, findings []model.ReviewFinding, tests []model.SuggestedTest, processingMs int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rev, ok := m.reviews[id]
	if !ok {
		return ErrNotFound
	}
	now := time.Now().UTC()
	rev.Status = model.StatusCompleted
	rev.QualityScore = &score
	rev.Summary = summary
	if findings == nil {
		findings = []model.ReviewFinding{}
	}
	for i := range findings {
		if findings[i].ID == "" {
			findings[i].ID = uuid.NewString()
		}
		findings[i].ReviewID = id
		findings[i].CreatedAt = now
	}
	if tests == nil {
		tests = []model.SuggestedTest{}
	}
	rev.Findings = findings
	rev.SuggestedTests = tests
	rev.ProcessingMs = processingMs
	rev.ErrorMessage = ""
	rev.UpdatedAt = now
	rev.CompletedAt = &now
	m.reviews[id] = rev
	return nil
}

func (m *MemoryRepository) FailReview(_ context.Context, id string, errMsg string, retryCount int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rev, ok := m.reviews[id]
	if !ok {
		return ErrNotFound
	}
	rev.Status = model.StatusFailed
	rev.ErrorMessage = errMsg
	rev.RetryCount = retryCount
	rev.UpdatedAt = time.Now().UTC()
	m.reviews[id] = rev
	return nil
}

func (m *MemoryRepository) ListRules(_ context.Context, onlyEnabled bool) ([]model.EngineeringRule, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]model.EngineeringRule, 0, len(m.rules))
	for _, r := range m.rules {
		if onlyEnabled && !r.Enabled {
			continue
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Code < out[j].Code
	})
	return out, nil
}

func (m *MemoryRepository) CreateRule(_ context.Context, rule model.EngineeringRule) (model.EngineeringRule, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	rule.ID = uuid.NewString()
	rule.CreatedAt = now
	rule.UpdatedAt = now
	m.rules[rule.ID] = rule
	return rule, nil
}

func (m *MemoryRepository) ToggleRule(_ context.Context, id string, enabled bool) (model.EngineeringRule, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rule, ok := m.rules[id]
	if !ok {
		return model.EngineeringRule{}, ErrNotFound
	}
	rule.Enabled = enabled
	rule.UpdatedAt = time.Now().UTC()
	m.rules[id] = rule
	return rule, nil
}

func (m *MemoryRepository) GetMetrics(_ context.Context) (model.DashboardMetrics, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	metrics := model.DashboardMetrics{
		FindingsBySeverity: map[string]int{"critical": 0, "high": 0, "medium": 0, "low": 0},
		FindingsByCategory: map[string]int{"security": 0, "performance": 0, "reliability": 0, "maintainability": 0},
	}

	var scoreSum, latencySum int
	var scoredCount int
	for _, rev := range m.reviews {
		metrics.TotalReviews++
		switch rev.Status {
		case model.StatusCompleted:
			metrics.CompletedReviews++
			if rev.QualityScore != nil {
				scoreSum += *rev.QualityScore
				scoredCount++
			}
			latencySum += rev.ProcessingMs
		case model.StatusFailed:
			metrics.FailedReviews++
		case model.StatusQueued, model.StatusProcessing:
			metrics.QueuedReviews++
		}
		for _, f := range rev.Findings {
			metrics.FindingsBySeverity[f.Severity]++
			metrics.FindingsByCategory[f.Category]++
		}
	}
	if scoredCount > 0 {
		metrics.AverageScore = float64(scoreSum) / float64(scoredCount)
		metrics.AverageLatencyMs = float64(latencySum) / float64(scoredCount)
	}
	return metrics, nil
}
