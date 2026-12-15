package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/pr-guard/core-go/internal/events"
	"github.com/pr-guard/core-go/internal/model"
	"github.com/pr-guard/core-go/internal/queue"
	"github.com/pr-guard/core-go/internal/security"
	"github.com/pr-guard/core-go/internal/store"
)

type Handler struct {
	repo          store.Repository
	broker        queue.Broker
	hub           *events.Hub
	webhookSecret string
	maxDiffBytes  int64
}

func NewHandler(repo store.Repository, broker queue.Broker, hub *events.Hub, webhookSecret string, maxDiffBytes int64) *Handler {
	if maxDiffBytes <= 0 {
		maxDiffBytes = 262144
	}
	return &Handler{
		repo:          repo,
		broker:        broker,
		hub:           hub,
		webhookSecret: webhookSecret,
		maxDiffBytes:  maxDiffBytes,
	}
}

func (h *Handler) Routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.handleHealth)
	mux.HandleFunc("POST /api/v1/reviews", h.handleCreateReview)
	mux.HandleFunc("GET /api/v1/reviews", h.handleListReviews)
	mux.HandleFunc("GET /api/v1/reviews/{id}", h.handleGetReview)
	mux.HandleFunc("POST /api/v1/webhooks/github", h.handleGitHubWebhook)
	mux.HandleFunc("GET /api/v1/rules", h.handleListRules)
	mux.HandleFunc("POST /api/v1/rules", h.handleCreateRule)
	mux.HandleFunc("PATCH /api/v1/rules/{id}", h.handleToggleRule)
	mux.HandleFunc("GET /api/v1/metrics", h.handleMetrics)
	mux.HandleFunc("GET /api/v1/events", h.handleSSE)
	return mux
}

func (h *Handler) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"storage": h.repo.Mode(),
		"broker":  h.broker.Mode(),
		"time":    time.Now().UTC().Format(time.RFC3339),
	})
}

type createReviewRequest struct {
	Title string `json:"title"`
	PRURL string `json:"pr_url"`
	Diff  string `json:"diff"`
}

func (h *Handler) handleCreateReview(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, h.maxDiffBytes+16384)
	var req createReviewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload or body too large")
		return
	}

	req.PRURL = strings.TrimSpace(req.PRURL)
	req.Title = strings.TrimSpace(req.Title)

	if req.PRURL == "" && strings.TrimSpace(req.Diff) == "" {
		writeError(w, http.StatusBadRequest, "either pr_url or diff is required")
		return
	}

	rev := model.PRReview{
		Title:  req.Title,
		Status: model.StatusQueued,
	}

	if req.PRURL != "" {
		ref, err := security.ParseGitHubPRURL(req.PRURL)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		rev.SourceType = model.SourceManualURL
		rev.RepoFullName = ref.FullName()
		rev.PRNumber = ref.Number
		rev.PRURL = req.PRURL
		if rev.Title == "" {
			rev.Title = fmt.Sprintf("%s #%d", ref.FullName(), ref.Number)
		}
		sum := sha256.Sum256([]byte(req.PRURL))
		rev.DiffHash = hex.EncodeToString(sum[:])
	} else {
		if int64(len(req.Diff)) > h.maxDiffBytes {
			writeError(w, http.StatusRequestEntityTooLarge, "diff exceeds maximum allowed size")
			return
		}
		rev.SourceType = model.SourceManualDiff
		rev.DiffContent = req.Diff
		if rev.Title == "" {
			rev.Title = "Manual Diff Review"
		}
		sum := sha256.Sum256([]byte(req.Diff))
		rev.DiffHash = hex.EncodeToString(sum[:])
	}

	created, err := h.repo.CreateReview(r.Context(), rev)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create review")
		return
	}

	job := model.ReviewJob{
		ReviewID:     created.ID,
		SourceType:   created.SourceType,
		RepoFullName: created.RepoFullName,
		PRNumber:     created.PRNumber,
		Attempt:      0,
	}
	if err := h.broker.Publish(r.Context(), job); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to enqueue review job")
		return
	}

	h.hub.Publish(events.Event{
		Type:     "review.queued",
		ReviewID: created.ID,
		Status:   string(created.Status),
	})

	created.DiffContent = ""
	writeJSON(w, http.StatusAccepted, created)
}

type githubWebhookPayload struct {
	Action      string `json:"action"`
	Number      int    `json:"number"`
	PullRequest struct {
		Title   string `json:"title"`
		HTMLURL string `json:"html_url"`
	} `json:"pull_request"`
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
}

func (h *Handler) handleGitHubWebhook(w http.ResponseWriter, r *http.Request) {
	if h.webhookSecret == "" {
		writeError(w, http.StatusServiceUnavailable, "webhook secret is not configured")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 1 MiB cap
	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read webhook payload")
		return
	}

	sig := r.Header.Get("X-Hub-Signature-256")
	if !security.VerifyGitHubSignature(h.webhookSecret, rawBody, sig) {
		writeError(w, http.StatusUnauthorized, "invalid webhook signature")
		return
	}

	if r.Header.Get("X-GitHub-Event") != "pull_request" {
		writeJSON(w, http.StatusOK, map[string]string{"ignored": "unsupported event"})
		return
	}

	var payload githubWebhookPayload
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid webhook json")
		return
	}

	if payload.Action != "opened" && payload.Action != "synchronize" && payload.Action != "reopened" {
		writeJSON(w, http.StatusOK, map[string]string{"ignored": "action not tracked"})
		return
	}

	ref, err := security.ParseGitHubPRURL(payload.PullRequest.HTMLURL)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	sum := sha256.Sum256([]byte(fmt.Sprintf("%s#%d@%d", ref.FullName(), ref.Number, time.Now().UnixNano())))
	created, err := h.repo.CreateReview(r.Context(), model.PRReview{
		SourceType:   model.SourceWebhook,
		RepoFullName: ref.FullName(),
		PRNumber:     ref.Number,
		PRURL:        payload.PullRequest.HTMLURL,
		Title:        payload.PullRequest.Title,
		DiffHash:     hex.EncodeToString(sum[:]),
		Status:       model.StatusQueued,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to persist webhook review")
		return
	}

	_ = h.broker.Publish(r.Context(), model.ReviewJob{
		ReviewID:     created.ID,
		SourceType:   created.SourceType,
		RepoFullName: created.RepoFullName,
		PRNumber:     created.PRNumber,
	})

	writeJSON(w, http.StatusAccepted, map[string]string{
		"review_id": created.ID,
		"status":    string(created.Status),
	})
}

func (h *Handler) handleListReviews(w http.ResponseWriter, r *http.Request) {
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := h.repo.ListReviews(r.Context(), status, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list reviews")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) handleGetReview(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	rev, err := h.repo.GetReview(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "review not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch review")
		return
	}
	writeJSON(w, http.StatusOK, rev)
}

func (h *Handler) handleListRules(w http.ResponseWriter, r *http.Request) {
	onlyEnabled := r.URL.Query().Get("enabled") == "true"
	rules, err := h.repo.ListRules(r.Context(), onlyEnabled)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list rules")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": rules})
}

type createRuleRequest struct {
	Code        string `json:"code"`
	Title       string `json:"title"`
	Category    string `json:"category"`
	Severity    string `json:"severity"`
	Description string `json:"description"`
	Enabled     *bool  `json:"enabled"`
}

func (h *Handler) handleCreateRule(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16384)
	var req createRuleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	req.Code = strings.TrimSpace(strings.ToUpper(req.Code))
	req.Title = strings.TrimSpace(req.Title)
	if req.Code == "" || req.Title == "" || strings.TrimSpace(req.Description) == "" {
		writeError(w, http.StatusBadRequest, "code, title, and description are required")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	created, err := h.repo.CreateRule(r.Context(), model.EngineeringRule{
		Code:        req.Code,
		Title:       req.Title,
		Category:    defaultIfEmpty(req.Category, "maintainability"),
		Severity:    defaultIfEmpty(req.Severity, "medium"),
		Description: strings.TrimSpace(req.Description),
		Enabled:     enabled,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create rule")
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

type toggleRuleRequest struct {
	Enabled bool `json:"enabled"`
}

func (h *Handler) handleToggleRule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req toggleRuleRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	updated, err := h.repo.ToggleRule(r.Context(), id, req.Enabled)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "rule not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update rule")
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) handleMetrics(w http.ResponseWriter, r *http.Request) {
	metrics, err := h.repo.GetMetrics(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load metrics")
		return
	}
	writeJSON(w, http.StatusOK, metrics)
}

func (h *Handler) handleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch, unsub := h.hub.Subscribe()
	defer unsub()

	_, _ = fmt.Fprintf(w, "event: connected\ndata: {\"status\":\"connected\"}\n\n")
	flusher.Flush()

	keepalive := time.NewTicker(20 * time.Second)
	defer keepalive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case msg, open := <-ch:
			if !open {
				return
			}
			_, _ = fmt.Fprintf(w, "event: review\ndata: %s\n\n", msg)
			flusher.Flush()
		case <-keepalive.C:
			_, _ = fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func defaultIfEmpty(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return strings.TrimSpace(strings.ToLower(v))
}
