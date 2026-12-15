-- 001_init.sql
-- Core schema for PR Guard with composite & partial indexes for high-volume queries.

CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE TABLE IF NOT EXISTS engineering_rules (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code        VARCHAR(64) NOT NULL UNIQUE,
    title       VARCHAR(160) NOT NULL,
    category    VARCHAR(32) NOT NULL CHECK (category IN ('security', 'performance', 'reliability', 'maintainability')),
    severity    VARCHAR(16) NOT NULL CHECK (severity IN ('critical', 'high', 'medium', 'low')),
    description TEXT NOT NULL,
    enabled     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_engineering_rules_enabled
    ON engineering_rules (category, severity)
    WHERE enabled = TRUE;

CREATE TABLE IF NOT EXISTS pr_reviews (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source_type          VARCHAR(24) NOT NULL CHECK (source_type IN ('webhook', 'manual_url', 'manual_diff')),
    repo_full_name       VARCHAR(255) NOT NULL DEFAULT '',
    pr_number            INT NOT NULL DEFAULT 0,
    pr_url               TEXT NOT NULL DEFAULT '',
    title                VARCHAR(255) NOT NULL DEFAULT 'Untitled PR',
    diff_hash            CHAR(64) NOT NULL,
    diff_content         TEXT NOT NULL,
    status               VARCHAR(24) NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'processing', 'completed', 'failed')),
    quality_score        INT CHECK (quality_score BETWEEN 0 AND 100),
    summary              TEXT NOT NULL DEFAULT '',
    suggested_tests_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    error_message        TEXT NOT NULL DEFAULT '',
    retry_count          INT NOT NULL DEFAULT 0,
    processing_ms        INT NOT NULL DEFAULT 0,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at         TIMESTAMPTZ
);

-- Optimized for dashboard listing & status filtering
CREATE INDEX IF NOT EXISTS idx_pr_reviews_status_created
    ON pr_reviews (status, created_at DESC);

-- Optimized for repository PR history
CREATE INDEX IF NOT EXISTS idx_pr_reviews_repo_pr
    ON pr_reviews (repo_full_name, pr_number, created_at DESC)
    WHERE repo_full_name <> '';

-- Optimized for diff deduplication & cache lookup
CREATE INDEX IF NOT EXISTS idx_pr_reviews_diff_hash
    ON pr_reviews (diff_hash);

CREATE TABLE IF NOT EXISTS review_findings (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    review_id   UUID NOT NULL REFERENCES pr_reviews(id) ON DELETE CASCADE,
    rule_code   VARCHAR(64) NOT NULL,
    severity    VARCHAR(16) NOT NULL CHECK (severity IN ('critical', 'high', 'medium', 'low')),
    category    VARCHAR(32) NOT NULL CHECK (category IN ('security', 'performance', 'reliability', 'maintainability')),
    file_path   VARCHAR(512) NOT NULL DEFAULT '',
    line_number INT NOT NULL DEFAULT 0,
    message     TEXT NOT NULL,
    suggestion  TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_review_findings_review_id
    ON review_findings (review_id);

CREATE INDEX IF NOT EXISTS idx_review_findings_severity_created
    ON review_findings (severity, created_at DESC);
