# PR Guard — AI Code Review, Security Gate & Engineering Standards Platform

[![CI & Security Gate](https://github.com/nooraja/pr-guard/actions/workflows/ci.yml/badge.svg)](https://github.com/nooraja/pr-guard/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)
![Python](https://img.shields.io/badge/Python-FastAPI-3776AB?logo=python&logoColor=white)
![Vue 3](https://img.shields.io/badge/Vue-3%20%2B%20TypeScript-4FC08D?logo=vuedotjs&logoColor=white)
![Cloudflare Pages](https://img.shields.io/badge/Demo-Cloudflare%20Pages-F38020?logo=cloudflare&logoColor=white)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

> **Live Interactive Demo:** https://pr-guard.pages.dev  
> *(Runs automatically in browser-based Interactive Demo Mode when no live backend is attached; seamlessly switches to live SSE + API mode when `VITE_API_BASE_URL` points to `core-go`.)*

---

## Overview

**PR Guard** is an event-driven microservices platform that automates Pull Request code reviews, enforces customizable team engineering standards, catches security and performance defects early, and generates focused regression unit tests.

It demonstrates a production-style polyglot architecture (**Golang + Python + Vue 3**) designed to run for **$0** both locally and on free-tier cloud infrastructure:

- **High-throughput ingestion & messaging in Go:** receives GitHub webhooks and manual PR/diff submissions, enforces security boundaries (HMAC-SHA256, anti-SSRF allowlist, rate limiting), queues review jobs in **Redis Streams** with retries and a Dead-Letter Queue (`pr.review.dlq`), persists indexed metrics in **PostgreSQL**, and streams real-time status updates via **Server-Sent Events (SSE)**.
- **AI Agent & static analysis in Python:** parses unified diffs, runs deterministic security/performance/reliability rules (`SEC-001`..`REL-001`), orchestrates an AI review + unit-test generation pipeline with pluggable zero-cost LLM adapters (**Mock**, **Google Gemini Free Tier**, **Groq Free Tier**, **local Ollama**), and applies output guardrails to compute a `0–100` quality score.
- **Real-time dashboard in Vue 3 + TypeScript:** lets developers submit public GitHub PR URLs or raw diffs (including 1-click sample diffs), inspect findings and suggested unit tests live, and manage active Engineering Standards without redeploying.

---

## Architecture

```mermaid
flowchart LR
    GH["GitHub Webhook / Manual PR URL"] --> GO["Go Core API\n(net/http, HMAC, Anti-SSRF, Rate Limit)"]
    VUE["Vue 3 + TS Dashboard\n(Live SSE, Inspector, Policy Editor)"] <--> GO
    GO <--> PG[("PostgreSQL 16\n(Indexed Reviews, Findings, Rules)")]
    GO <--> REDIS[("Redis 7\n(Cache + Redis Streams)")]
    REDIS -- "stream: pr.review.jobs" --> WORKER["Go Worker\n(Retry + DLQ)"]
    WORKER -- "POST /internal/analyze" --> PY["Python AI Agent (FastAPI)\n(Static Security Scan + LLM + Test Gen)"]
    PY --> WORKER
    WORKER --> PG
    WORKER -- "SSE events" --> GO
```

---

## Key Engineering Highlights

| Area | Implementation |
|---|---|
| **Microservices & Messaging** | Decoupled ingestion (`202 Accepted`) via **Redis Streams** consumer groups (`prguard-workers`), 3-attempt retry, and Dead-Letter Queue (`pr.review.dlq`), with automatic in-memory fallback for zero-dependency local runs. |
| **AI Agent & Static Guardrails** | Multi-step pipeline (`parse diff` → `deterministic security/perf scan` → `LLM review & test gen` → `normalization & scoring`) supporting Gemini, Groq, Ollama, and deterministic Mock mode. |
| **Security Controls** | Constant-time GitHub Webhook HMAC-SHA256 (`X-Hub-Signature-256`), strict `https://github.com/<owner>/<repo>/pull/<number>` anti-SSRF allowlist, constant-time `X-Agent-Token` internal auth, parameterized SQL (`pgx/v5`), payload size caps (`http.MaxBytesReader`), per-IP rate limiting, and non-root container images. |
| **Database & Performance** | Composite and partial PostgreSQL indexes (`001_init.sql`) tuned for dashboard feeds, active rule lookups, and SHA-256 diff deduplication, accompanied by `k6` load testing (`infra/k6/load_test.js`). |
| **CI & Automated Security Gate** | GitHub Actions workflow (`.github/workflows/ci.yml`) running **Gitleaks** (secret scan), `go vet`, `go test -race`, **gosec**, **ruff**, **Bandit**, `pytest`, `vue-tsc`, and `npm audit`. |

---

## Repository Structure

```text
pr-guard/
├── apps/web-vue/                 # Vue 3 + Vite + TypeScript dashboard
├── services/
│   ├── core-go/                  # Go Core API, SSE hub, Postgres repo, Redis Streams worker
│   └── agent-py/                 # FastAPI AI agent, unified diff parser, static analyzer, LLM adapters
├── infra/
│   ├── postgres/migrations/      # Indexed PostgreSQL schema & default engineering rules seed
│   └── k6/                       # Load test script (p95/p99 latency SLO checks)
├── docs/
│   ├── ENGINEERING_STANDARDS.md  # Review standards for human contributors & AI agents
│   └── PERFORMANCE_TUNING.md     # Indexing strategy, EXPLAIN ANALYZE, Redis Streams backpressure
├── .github/workflows/ci.yml      # Automated CI + Gitleaks + Gosec + Bandit + npm audit
└── docker-compose.yml            # Full 5-container local stack
```

---

## Quick Start

### Option 1: Run Locally Without Docker (Fastest — $0)
Both `core-go` and `agent-py` fall back cleanly to in-memory storage/queue and deterministic Mock AI when external services are unset:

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

### Option 2: Run Full Stack with Docker Compose
```bash
cp .env.example .env
# Edit .env with strong local values before starting
docker compose up --build
```

---

## Zero-Cost ($0) Cloud Deployment Architecture
- **Frontend (`apps/web-vue`)**: **Cloudflare Pages** (live at https://pr-guard.pages.dev).
- **Database**: **Neon** or **Supabase** free-tier PostgreSQL (`infra/postgres/migrations/`).
- **Message Broker & Cache**: **Upstash** free-tier Redis (Redis Streams with `REDIS_TLS=true`).
- **Backend (`core-go` & `agent-py`)**: **Render** or **Koyeb** free tier with `LLM_PROVIDER=gemini` or `groq`.

---

## Verification & Tests

```bash
# Go vet & race-enabled unit/security tests
cd services/core-go && go vet ./... && go test -race -v ./...

# Python lint, Bandit security scan & pytest
cd services/agent-py && .venv/bin/ruff check . && .venv/bin/bandit -r app -ll && .venv/bin/pytest -v

# Vue strict TypeScript check & production build
cd apps/web-vue && npm run build
```

---

## Documentation
- [Engineering Standards & AI Agent Criteria](docs/ENGINEERING_STANDARDS.md)
- [Performance Tuning & Load Testing (`k6`)](docs/PERFORMANCE_TUNING.md)

---

## License
Distributed under the **MIT License**. See [LICENSE](LICENSE) for more information.
