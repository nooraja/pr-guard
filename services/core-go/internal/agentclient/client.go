package agentclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/pr-guard/core-go/internal/model"
)

type AnalyzeRequest struct {
	ReviewID     string                  `json:"review_id"`
	RepoFullName string                  `json:"repo_full_name"`
	Title        string                  `json:"title"`
	Diff         string                  `json:"diff"`
	Rules        []model.EngineeringRule `json:"rules"`
}

type AnalyzeResponse struct {
	QualityScore   int                   `json:"quality_score"`
	Summary        string                `json:"summary"`
	Findings       []model.ReviewFinding `json:"findings"`
	SuggestedTests []model.SuggestedTest `json:"suggested_tests"`
}

type Analyzer interface {
	Analyze(ctx context.Context, req AnalyzeRequest) (AnalyzeResponse, error)
}

type HTTPClient struct {
	baseURL     string
	sharedToken string
	httpClient  *http.Client
}

func NewHTTPClient(baseURL, sharedToken string) *HTTPClient {
	return &HTTPClient{
		baseURL:     baseURL,
		sharedToken: sharedToken,
		httpClient: &http.Client{
			Timeout: 45 * time.Second,
		},
	}
}

func (c *HTTPClient) Analyze(ctx context.Context, req AnalyzeRequest) (AnalyzeResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return AnalyzeResponse{}, fmt.Errorf("marshal analyze request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/internal/analyze", bytes.NewReader(body))
	if err != nil {
		return AnalyzeResponse{}, fmt.Errorf("create analyze request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if c.sharedToken != "" {
		httpReq.Header.Set("X-Agent-Token", c.sharedToken)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return AnalyzeResponse{}, fmt.Errorf("call agent-py: %w", err)
	}
	defer resp.Body.Close()

	limited := io.LimitReader(resp.Body, 2<<20) // 2 MiB cap
	respBytes, err := io.ReadAll(limited)
	if err != nil {
		return AnalyzeResponse{}, fmt.Errorf("read agent-py response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return AnalyzeResponse{}, fmt.Errorf("agent-py returned status %d", resp.StatusCode)
	}

	var out AnalyzeResponse
	if err := json.Unmarshal(respBytes, &out); err != nil {
		return AnalyzeResponse{}, fmt.Errorf("decode agent-py response: %w", err)
	}
	return out, nil
}
