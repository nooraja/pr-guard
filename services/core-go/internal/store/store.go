package store

import (
	"context"
	"errors"

	"github.com/pr-guard/core-go/internal/model"
)

var ErrNotFound = errors.New("record not found")

type Repository interface {
	Mode() string
	CreateReview(ctx context.Context, rev model.PRReview) (model.PRReview, error)
	GetReview(ctx context.Context, id string) (model.PRReview, error)
	ListReviews(ctx context.Context, status string, limit int) ([]model.PRReview, error)
	UpdateReviewProcessing(ctx context.Context, id string, diffContent string, diffHash string) error
	CompleteReview(ctx context.Context, id string, score int, summary string, findings []model.ReviewFinding, tests []model.SuggestedTest, processingMs int) error
	FailReview(ctx context.Context, id string, errMsg string, retryCount int) error

	ListRules(ctx context.Context, onlyEnabled bool) ([]model.EngineeringRule, error)
	CreateRule(ctx context.Context, rule model.EngineeringRule) (model.EngineeringRule, error)
	ToggleRule(ctx context.Context, id string, enabled bool) (model.EngineeringRule, error)

	GetMetrics(ctx context.Context) (model.DashboardMetrics, error)
	Close()
}
