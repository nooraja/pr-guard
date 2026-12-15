package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pr-guard/core-go/internal/model"
)

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(ctx context.Context, databaseURL string) (*PostgresRepository, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.MaxConns = 15
	cfg.MinConns = 2
	cfg.MaxConnLifetime = 30 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return &PostgresRepository{pool: pool}, nil
}

func (p *PostgresRepository) Mode() string { return "postgres" }
func (p *PostgresRepository) Close()       { p.pool.Close() }

func (p *PostgresRepository) CreateReview(ctx context.Context, rev model.PRReview) (model.PRReview, error) {
	if rev.Status == "" {
		rev.Status = model.StatusQueued
	}
	const q = `
		INSERT INTO pr_reviews (source_type, repo_full_name, pr_number, pr_url, title, diff_hash, diff_content, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, created_at, updated_at`

	err := p.pool.QueryRow(ctx, q,
		string(rev.SourceType), rev.RepoFullName, rev.PRNumber, rev.PRURL,
		rev.Title, rev.DiffHash, rev.DiffContent, string(rev.Status),
	).Scan(&rev.ID, &rev.CreatedAt, &rev.UpdatedAt)
	if err != nil {
		return model.PRReview{}, err
	}
	rev.Findings = []model.ReviewFinding{}
	rev.SuggestedTests = []model.SuggestedTest{}
	return rev, nil
}

func (p *PostgresRepository) GetReview(ctx context.Context, id string) (model.PRReview, error) {
	const q = `
		SELECT id, source_type, repo_full_name, pr_number, pr_url, title, diff_hash, diff_content,
		       status, quality_score, summary, suggested_tests_json, error_message, retry_count,
		       processing_ms, created_at, updated_at, completed_at
		FROM pr_reviews
		WHERE id = $1`

	var rev model.PRReview
	var testsRaw []byte
	err := p.pool.QueryRow(ctx, q, id).Scan(
		&rev.ID, &rev.SourceType, &rev.RepoFullName, &rev.PRNumber, &rev.PRURL, &rev.Title,
		&rev.DiffHash, &rev.DiffContent, &rev.Status, &rev.QualityScore, &rev.Summary,
		&testsRaw, &rev.ErrorMessage, &rev.RetryCount, &rev.ProcessingMs,
		&rev.CreatedAt, &rev.UpdatedAt, &rev.CompletedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.PRReview{}, ErrNotFound
	}
	if err != nil {
		return model.PRReview{}, err
	}
	_ = json.Unmarshal(testsRaw, &rev.SuggestedTests)
	if rev.SuggestedTests == nil {
		rev.SuggestedTests = []model.SuggestedTest{}
	}

	const fq = `
		SELECT id, review_id, rule_code, severity, category, file_path, line_number, message, suggestion, created_at
		FROM review_findings
		WHERE review_id = $1
		ORDER BY created_at ASC`
	rows, err := p.pool.Query(ctx, fq, id)
	if err != nil {
		return model.PRReview{}, err
	}
	defer rows.Close()

	rev.Findings = []model.ReviewFinding{}
	for rows.Next() {
		var f model.ReviewFinding
		if err := rows.Scan(&f.ID, &f.ReviewID, &f.RuleCode, &f.Severity, &f.Category, &f.FilePath, &f.LineNumber, &f.Message, &f.Suggestion, &f.CreatedAt); err != nil {
			return model.PRReview{}, err
		}
		rev.Findings = append(rev.Findings, f)
	}
	return rev, rows.Err()
}

func (p *PostgresRepository) ListReviews(ctx context.Context, status string, limit int) ([]model.PRReview, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	const q = `
		SELECT id, source_type, repo_full_name, pr_number, pr_url, title, diff_hash,
		       status, quality_score, summary, error_message, retry_count,
		       processing_ms, created_at, updated_at, completed_at
		FROM pr_reviews
		WHERE ($1 = '' OR status = $1)
		ORDER BY created_at DESC
		LIMIT $2`

	rows, err := p.pool.Query(ctx, q, status, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []model.PRReview{}
	for rows.Next() {
		var rev model.PRReview
		if err := rows.Scan(
			&rev.ID, &rev.SourceType, &rev.RepoFullName, &rev.PRNumber, &rev.PRURL, &rev.Title,
			&rev.DiffHash, &rev.Status, &rev.QualityScore, &rev.Summary, &rev.ErrorMessage,
			&rev.RetryCount, &rev.ProcessingMs, &rev.CreatedAt, &rev.UpdatedAt, &rev.CompletedAt,
		); err != nil {
			return nil, err
		}
		rev.Findings = []model.ReviewFinding{}
		rev.SuggestedTests = []model.SuggestedTest{}
		out = append(out, rev)
	}
	return out, rows.Err()
}

func (p *PostgresRepository) UpdateReviewProcessing(ctx context.Context, id string, diffContent string, diffHash string) error {
	const q = `
		UPDATE pr_reviews
		SET status = 'processing',
		    diff_content = CASE WHEN $2 <> '' THEN $2 ELSE diff_content END,
		    diff_hash = CASE WHEN $3 <> '' THEN $3 ELSE diff_hash END,
		    updated_at = NOW()
		WHERE id = $1`
	tag, err := p.pool.Exec(ctx, q, id, diffContent, diffHash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *PostgresRepository) CompleteReview(ctx context.Context, id string, score int, summary string, findings []model.ReviewFinding, tests []model.SuggestedTest, processingMs int) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if tests == nil {
		tests = []model.SuggestedTest{}
	}
	testsJSON, err := json.Marshal(tests)
	if err != nil {
		return err
	}

	const uq = `
		UPDATE pr_reviews
		SET status = 'completed',
		    quality_score = $2,
		    summary = $3,
		    suggested_tests_json = $4::jsonb,
		    processing_ms = $5,
		    error_message = '',
		    updated_at = NOW(),
		    completed_at = NOW()
		WHERE id = $1`
	tag, err := tx.Exec(ctx, uq, id, score, summary, string(testsJSON), processingMs)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	if _, err := tx.Exec(ctx, `DELETE FROM review_findings WHERE review_id = $1`, id); err != nil {
		return err
	}

	const iq = `
		INSERT INTO review_findings (review_id, rule_code, severity, category, file_path, line_number, message, suggestion)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`
	for _, f := range findings {
		if _, err := tx.Exec(ctx, iq, id, f.RuleCode, f.Severity, f.Category, f.FilePath, f.LineNumber, f.Message, f.Suggestion); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

func (p *PostgresRepository) FailReview(ctx context.Context, id string, errMsg string, retryCount int) error {
	const q = `
		UPDATE pr_reviews
		SET status = 'failed', error_message = $2, retry_count = $3, updated_at = NOW()
		WHERE id = $1`
	_, err := p.pool.Exec(ctx, q, id, errMsg, retryCount)
	return err
}

func (p *PostgresRepository) ListRules(ctx context.Context, onlyEnabled bool) ([]model.EngineeringRule, error) {
	const q = `
		SELECT id, code, title, category, severity, description, enabled, created_at, updated_at
		FROM engineering_rules
		WHERE ($1 = FALSE OR enabled = TRUE)
		ORDER BY code ASC`
	rows, err := p.pool.Query(ctx, q, onlyEnabled)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []model.EngineeringRule{}
	for rows.Next() {
		var r model.EngineeringRule
		if err := rows.Scan(&r.ID, &r.Code, &r.Title, &r.Category, &r.Severity, &r.Description, &r.Enabled, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (p *PostgresRepository) CreateRule(ctx context.Context, rule model.EngineeringRule) (model.EngineeringRule, error) {
	const q = `
		INSERT INTO engineering_rules (code, title, category, severity, description, enabled)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, created_at, updated_at`
	err := p.pool.QueryRow(ctx, q, rule.Code, rule.Title, rule.Category, rule.Severity, rule.Description, rule.Enabled).
		Scan(&rule.ID, &rule.CreatedAt, &rule.UpdatedAt)
	return rule, err
}

func (p *PostgresRepository) ToggleRule(ctx context.Context, id string, enabled bool) (model.EngineeringRule, error) {
	const q = `
		UPDATE engineering_rules
		SET enabled = $2, updated_at = NOW()
		WHERE id = $1
		RETURNING id, code, title, category, severity, description, enabled, created_at, updated_at`
	var r model.EngineeringRule
	err := p.pool.QueryRow(ctx, q, id, enabled).Scan(
		&r.ID, &r.Code, &r.Title, &r.Category, &r.Severity, &r.Description, &r.Enabled, &r.CreatedAt, &r.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.EngineeringRule{}, ErrNotFound
	}
	return r, err
}

func (p *PostgresRepository) GetMetrics(ctx context.Context) (model.DashboardMetrics, error) {
	metrics := model.DashboardMetrics{
		FindingsBySeverity: map[string]int{"critical": 0, "high": 0, "medium": 0, "low": 0},
		FindingsByCategory: map[string]int{"security": 0, "performance": 0, "reliability": 0, "maintainability": 0},
	}

	const rq = `
		SELECT
			COUNT(*) AS total,
			COUNT(*) FILTER (WHERE status = 'completed') AS completed,
			COUNT(*) FILTER (WHERE status = 'failed') AS failed,
			COUNT(*) FILTER (WHERE status IN ('queued', 'processing')) AS queued,
			COALESCE(AVG(quality_score) FILTER (WHERE status = 'completed'), 0) AS avg_score,
			COALESCE(AVG(processing_ms) FILTER (WHERE status = 'completed'), 0) AS avg_latency
		FROM pr_reviews`
	if err := p.pool.QueryRow(ctx, rq).Scan(
		&metrics.TotalReviews, &metrics.CompletedReviews, &metrics.FailedReviews,
		&metrics.QueuedReviews, &metrics.AverageScore, &metrics.AverageLatencyMs,
	); err != nil {
		return metrics, err
	}

	sevRows, err := p.pool.Query(ctx, `SELECT severity, COUNT(*) FROM review_findings GROUP BY severity`)
	if err != nil {
		return metrics, err
	}
	defer sevRows.Close()
	for sevRows.Next() {
		var sev string
		var cnt int
		if err := sevRows.Scan(&sev, &cnt); err == nil {
			metrics.FindingsBySeverity[sev] = cnt
		}
	}

	catRows, err := p.pool.Query(ctx, `SELECT category, COUNT(*) FROM review_findings GROUP BY category`)
	if err != nil {
		return metrics, err
	}
	defer catRows.Close()
	for catRows.Next() {
		var cat string
		var cnt int
		if err := catRows.Scan(&cat, &cnt); err == nil {
			metrics.FindingsByCategory[cat] = cnt
		}
	}

	return metrics, nil
}
