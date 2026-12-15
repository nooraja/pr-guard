package model

import "time"

type ReviewStatus string

const (
	StatusQueued     ReviewStatus = "queued"
	StatusProcessing ReviewStatus = "processing"
	StatusCompleted  ReviewStatus = "completed"
	StatusFailed     ReviewStatus = "failed"
)

type SourceType string

const (
	SourceWebhook    SourceType = "webhook"
	SourceManualURL  SourceType = "manual_url"
	SourceManualDiff SourceType = "manual_diff"
)

type EngineeringRule struct {
	ID          string    `json:"id"`
	Code        string    `json:"code"`
	Title       string    `json:"title"`
	Category    string    `json:"category"`
	Severity    string    `json:"severity"`
	Description string    `json:"description"`
	Enabled     bool      `json:"enabled"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type ReviewFinding struct {
	ID         string    `json:"id,omitempty"`
	ReviewID   string    `json:"review_id,omitempty"`
	RuleCode   string    `json:"rule_code"`
	Severity   string    `json:"severity"`
	Category   string    `json:"category"`
	FilePath   string    `json:"file_path"`
	LineNumber int       `json:"line_number"`
	Message    string    `json:"message"`
	Suggestion string    `json:"suggestion"`
	CreatedAt  time.Time `json:"created_at,omitempty"`
}

type SuggestedTest struct {
	Name        string `json:"name"`
	Language    string `json:"language"`
	Description string `json:"description"`
	Code        string `json:"code"`
}

type PRReview struct {
	ID             string          `json:"id"`
	SourceType     SourceType      `json:"source_type"`
	RepoFullName   string          `json:"repo_full_name"`
	PRNumber       int             `json:"pr_number"`
	PRURL          string          `json:"pr_url"`
	Title          string          `json:"title"`
	DiffHash       string          `json:"diff_hash"`
	DiffContent    string          `json:"diff_content,omitempty"`
	Status         ReviewStatus    `json:"status"`
	QualityScore   *int            `json:"quality_score,omitempty"`
	Summary        string          `json:"summary"`
	Findings       []ReviewFinding `json:"findings"`
	SuggestedTests []SuggestedTest `json:"suggested_tests"`
	ErrorMessage   string          `json:"error_message,omitempty"`
	RetryCount     int             `json:"retry_count"`
	ProcessingMs   int             `json:"processing_ms"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
	CompletedAt    *time.Time      `json:"completed_at,omitempty"`
}

type ReviewJob struct {
	ReviewID     string     `json:"review_id"`
	SourceType   SourceType `json:"source_type"`
	RepoFullName string     `json:"repo_full_name"`
	PRNumber     int        `json:"pr_number"`
	Attempt      int        `json:"attempt"`
}

type DashboardMetrics struct {
	TotalReviews       int            `json:"total_reviews"`
	CompletedReviews   int            `json:"completed_reviews"`
	FailedReviews      int            `json:"failed_reviews"`
	QueuedReviews      int            `json:"queued_reviews"`
	AverageScore       float64        `json:"average_score"`
	AverageLatencyMs   float64        `json:"average_latency_ms"`
	FindingsBySeverity map[string]int `json:"findings_by_severity"`
	FindingsByCategory map[string]int `json:"findings_by_category"`
}
