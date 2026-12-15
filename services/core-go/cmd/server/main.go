package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/pr-guard/core-go/internal/agentclient"
	"github.com/pr-guard/core-go/internal/api"
	"github.com/pr-guard/core-go/internal/config"
	"github.com/pr-guard/core-go/internal/events"
	"github.com/pr-guard/core-go/internal/middleware"
	"github.com/pr-guard/core-go/internal/queue"
	"github.com/pr-guard/core-go/internal/store"
	"github.com/pr-guard/core-go/internal/worker"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := config.Load()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Initialize storage (PostgreSQL when configured, otherwise in-memory for local dev).
	var repo store.Repository
	if cfg.DatabaseURL != "" {
		pgRepo, err := store.NewPostgresRepository(ctx, cfg.DatabaseURL)
		if err != nil {
			logger.Warn("postgres_unavailable_falling_back_to_memory", "error", err)
			repo = store.NewMemoryRepository()
		} else {
			repo = pgRepo
		}
	} else {
		repo = store.NewMemoryRepository()
	}
	defer repo.Close()

	// Initialize message broker (Redis Streams when configured, otherwise in-memory channel).
	var broker queue.Broker
	if cfg.RedisAddr != "" {
		redisBroker, err := queue.NewRedisStreamBroker(ctx, cfg.RedisAddr, cfg.RedisPassword, cfg.RedisTLS)
		if err != nil {
			logger.Warn("redis_unavailable_falling_back_to_memory", "error", err)
			broker = queue.NewMemoryBroker(128)
		} else {
			broker = redisBroker
		}
	} else {
		broker = queue.NewMemoryBroker(128)
	}
	defer func() { _ = broker.Close() }()

	hub := events.NewHub()
	agent := agentclient.NewHTTPClient(cfg.AgentPyURL, cfg.AgentSharedToken)

	// Start background review worker.
	w := worker.New(repo, broker, agent, hub, logger, cfg.GitHubToken, cfg.MaxDiffBytes)
	go func() {
		if err := w.Run(ctx, "worker-1"); err != nil && !errors.Is(err, context.Canceled) {
			logger.Error("worker_stopped", "error", err)
		}
	}()

	// Wire HTTP routes + middleware stack.
	h := api.NewHandler(repo, broker, hub, cfg.GitHubWebhookSecret, cfg.MaxDiffBytes)
	var root http.Handler = h.Routes()
	root = middleware.RateLimit(cfg.RateLimitRPM)(root)
	root = middleware.CORS(cfg.CORSAllowedOrigins)(root)
	root = middleware.SecurityHeaders(root)
	root = middleware.Logger(logger)(root)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           root,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      0, // Required for long-lived SSE connections
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		logger.Info("server_started", "port", cfg.Port, "storage", repo.Mode(), "broker", broker.Mode())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server_error", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("server_shutting_down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
