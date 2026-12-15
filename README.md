# PR Guard — AI Code Review, Security Gate & Engineering Standards Platform

> **Live Interactive Demo:** https://pr-guard.pages.dev *(runs automatically in Interactive Demo Mode without a backend; connects live to `core-go` + `agent-py` when `VITE_API_BASE_URL` is configured)*

A lightweight, event-driven microservices platform built with **Golang**, **Python**, and **Vue 3** that automates Pull Request code reviews, enforces customizable team engineering standards, detects security/performance defects, and generates focused unit tests — designed to run for **$0** locally or on free-tier cloud infrastructure.

## Architecture

```mermaid
flowchart LR
    GH["GitHub Webhook / Manual PR URL"] --> GO["Go Core API\n(Chi/net/http, HMAC, Anti-SSRF, Rate Limit)"]
    VUE["Vue 3 + TS Dashboard\n(Live SSE, Inspector, Policy Editor)"] <--> GO
    GO <--> PG[("PostgreSQL\n(Indexed Reviews, Findings, Rules)")]
    GO <--> REDIS[("Redis\n(Cache + Redis Streams)")]
    REDIS -- "stream: pr.review.jobs" --> WORKER["Go Worker\n(Retry + DLQ)"]
    WORKER -- "POST /internal/analyze" --> PY["Python AI Agent (FastAPI)\n(Static Security Scan + LLM + Test Gen)"]
    PY --> WORKER
    WORKER --> PG
    WORKER -- "SSE events" --> GO
```

## Tech Stack
- **Core API & Queue Worker (`services/core-go`)**: Go 1.26, `net/http`, `pgx/v5`, `go-redis/v9` (Redis Streams consumer groups + Dead-Letter Queue), Server-Sent Events (SSE), per-IP token-bucket rate limiter.
- **AI Agent & Static Analyzer (`services/agent-py`)**: Python, FastAPI, Pydantic v2, deterministic static/security analyzer (`SEC-001`..`REL-001`), pluggable zero-cost LLM providers (`mock`, Google Gemini Free Tier, Groq Free Tier, local Ollama).
- **Web Dashboard (`apps/web-vue`)**: Vue 3, TypeScript, Vite, real-time SSE feed, PR/diff submission with 1-click sample diffs, and live Engineering Standards policy editor.
- **CI & Security Gate (`.github/workflows/ci.yml`)**: Gitleaks secret scanning, `go vet`, `go test -race`, `gosec`, `ruff`, `bandit`, `pytest`, and `npm audit`.

## Security Controls Built In
- **GitHub Webhook Authenticity**: Constant-time HMAC-SHA256 verification (`X-Hub-Signature-256`).
- **SSRF Protection**: Strict allowlist parser permitting only `https://github.com/<owner>/<repo>/pull/<number>`.
- **Internal Service Auth**: Constant-time `X-Agent-Token` verification between `core-go` and `agent-py`.
- **Input & Resource Bounds**: `http.MaxBytesReader` payload caps, per-IP rate limiting, strict CORS allowlist, and parameterized SQL queries.

## Quick Start (Local — No Docker Required)
Both `core-go` and `agent-py` automatically fall back to in-memory storage/queue and deterministic mock AI when Postgres/Redis/LLM keys are not set, so you can run the full 3-service stack locally in under a minute:

```bash
# 1. Start Python AI Agent (port 8000)
cd services/agent-py
python3 -m venv .venv && source .venv/bin/activate
pip install -r requirements.txt
uvicorn app.main:app --port 8000

# 2. Start Go Core API & Worker (port 8080)
cd services/core-go
go run ./cmd/server

# 3. Start Vue 3 Dashboard (port 5173)
cd apps/web-vue
npm install && npm run dev
```

### Or Run Everything with Docker Compose
```bash
cp .env.example .env
docker compose up --build
```

## Zero-Cost ($0) Cloud Deployment Guide
- **Frontend (`apps/web-vue`)**: Deploy `dist/` to **Cloudflare Pages** (set `VITE_API_BASE_URL` to your backend URL).
- **Database**: **Neon** or **Supabase** free-tier PostgreSQL (run `infra/postgres/migrations/001_init.sql` & `002_seed_rules.sql`).
- **Message Broker & Cache**: **Upstash** free-tier Redis (supports Redis Streams with `REDIS_TLS=true`).
- **Backend Services (`core-go` & `agent-py`)**: Deploy containers to **Render** or **Koyeb** free tier, using `LLM_PROVIDER=gemini` (Gemini Free Tier) or `LLM_PROVIDER=groq`.

## Testing & Verification
```bash
# Go tests with race detector
cd services/core-go && go vet ./... && go test -race -v ./...

# Python unit & security tests
cd services/agent-py && .venv/bin/pytest -v

# Vue strict TypeScript check & production build
cd apps/web-vue && npm run build
```

See also:
- [Engineering Standards & AI Agent Criteria](docs/ENGINEERING_STANDARDS.md)
- [Performance Tuning & Load Testing (`k6`)](docs/PERFORMANCE_TUNING.md)
