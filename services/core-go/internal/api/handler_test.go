package api_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/pr-guard/core-go/internal/agentclient"
	"github.com/pr-guard/core-go/internal/api"
	"github.com/pr-guard/core-go/internal/events"
	"github.com/pr-guard/core-go/internal/model"
	"github.com/pr-guard/core-go/internal/queue"
	"github.com/pr-guard/core-go/internal/store"
	"github.com/pr-guard/core-go/internal/worker"
)

type stubAnalyzer struct {
	resp agentclient.AnalyzeResponse
	err  error
}

func (s *stubAnalyzer) Analyze(_ context.Context, _ agentclient.AnalyzeRequest) (agentclient.AnalyzeResponse, error) {
	return s.resp, s.err
}

func TestCreateReviewAndWorkerCompletion(t *testing.T) {
	repo := store.NewMemoryRepository()
	broker := queue.NewMemoryBroker(16)
	hub := events.NewHub()
	h := api.NewHandler(repo, broker, hub, "hook-secret", 262144)

	body := `{"title":"Add payment handler","diff":"+ const apiKey = \"secret\""}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/reviews", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()
	h.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d: %s", rec.Code, rec.Body.String())
	}

	var created model.PRReview
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	// Process the job via worker with a stub AI analyzer.
	analyzer := &stubAnalyzer{
		resp: agentclient.AnalyzeResponse{
			QualityScore: 62,
			Summary:      "Detected potential hardcoded secret.",
			Findings: []model.ReviewFinding{
				{RuleCode: "SEC-001", Severity: "critical", Category: "security", FilePath: "payment.ts", LineNumber: 1, Message: "Hardcoded secret detected"},
			},
		},
	}
	w := worker.New(repo, broker, analyzer, hub, slog.New(slog.NewTextHandler(io.Discard, nil)), "", 262144)
	if err := w.HandleJob(context.Background(), model.ReviewJob{ReviewID: created.ID}); err != nil {
		t.Fatalf("worker failed: %v", err)
	}

	// Fetch updated review via API.
	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/reviews/"+created.ID, nil)
	getRec := httptest.NewRecorder()
	h.Routes().ServeHTTP(getRec, getReq)

	if getRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", getRec.Code)
	}
	var fetched model.PRReview
	if err := json.Unmarshal(getRec.Body.Bytes(), &fetched); err != nil {
		t.Fatalf("decode fetched review: %v", err)
	}
	if fetched.Status != model.StatusCompleted || fetched.QualityScore == nil || *fetched.QualityScore != 62 {
		t.Fatalf("unexpected review state: %+v", fetched)
	}
	if len(fetched.Findings) != 1 || fetched.Findings[0].RuleCode != "SEC-001" {
		t.Fatalf("unexpected findings: %+v", fetched.Findings)
	}
}

func TestCreateReviewRejectsSSRFURL(t *testing.T) {
	h := api.NewHandler(store.NewMemoryRepository(), queue.NewMemoryBroker(8), events.NewHub(), "", 262144)

	body := `{"pr_url":"http://169.254.169.254/latest/meta-data/"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/reviews", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()
	h.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for SSRF URL, got %d", rec.Code)
	}
}

func TestGitHubWebhookSignatureVerification(t *testing.T) {
	secret := "super-secret-test"
	h := api.NewHandler(store.NewMemoryRepository(), queue.NewMemoryBroker(8), events.NewHub(), secret, 262144)

	payload := []byte(`{"action":"opened","number":7,"pull_request":{"title":"Fix race","html_url":"https://github.com/acme/api/pull/7"},"repository":{"full_name":"acme/api"}}`)

	// 1. Invalid signature must be rejected with 401.
	badReq := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/github", bytes.NewReader(payload))
	badReq.Header.Set("X-GitHub-Event", "pull_request")
	badReq.Header.Set("X-Hub-Signature-256", "sha256=0000")
	badRec := httptest.NewRecorder()
	h.Routes().ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", badRec.Code)
	}

	// 2. Valid HMAC-SHA256 signature must be accepted with 202.
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	goodReq := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/github", bytes.NewReader(payload))
	goodReq.Header.Set("X-GitHub-Event", "pull_request")
	goodReq.Header.Set("X-Hub-Signature-256", sig)
	goodRec := httptest.NewRecorder()
	h.Routes().ServeHTTP(goodRec, goodReq)
	if goodRec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d: %s", goodRec.Code, goodRec.Body.String())
	}
}
