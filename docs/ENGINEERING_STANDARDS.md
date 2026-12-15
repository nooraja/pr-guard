# Engineering Standards & AI Agent Review Criteria

These standards govern both human contributors and AI agents reviewing or generating code in PR Guard.

## 1. Security Boundaries (Blocking)
- **No hardcoded secrets:** API keys, tokens, private keys, and credentials must come from environment variables or a secrets manager.
- **Parameterized queries only:** Never concatenate untrusted input into SQL statements.
- **SSRF protection:** Outbound HTTP requests triggered by user input must enforce strict host allowlists (e.g., `github.com`, `api.github.com`) and reject private/loopback IP ranges.
- **Webhook authenticity:** Always verify `X-Hub-Signature-256` using constant-time HMAC-SHA256 comparison (`hmac.Equal`) before processing webhook payloads.
- **Bounded inputs:** Enforce request body size limits (`http.MaxBytesReader`) and rate limiting on public endpoints.

## 2. Reliability & Messaging
- **Idempotency:** Queue consumers must handle duplicate deliveries safely without corrupting state.
- **Retry & Dead-Letter Queue (DLQ):** Failed review jobs retry with bounded attempts before moving to `pr.review.dlq` for inspection.
- **Graceful shutdown:** Services must drain in-flight HTTP requests and queue workers on `SIGINT`/`SIGTERM`.

## 3. Data & Performance
- **Indexed access paths:** Every frequent filter/sort query must be backed by an explicit index and verified with `EXPLAIN ANALYZE`.
- **Read-through caching:** Hot read endpoints (e.g., active rules, dashboard metrics) should cache in Redis with short TTL and explicit invalidation on write.
- **No N+1 queries:** Fetch related findings and metrics in bounded queries.

## 4. Code Quality & AI-Generated Code Gate
- Every PR must pass automated lint, static security analysis (`gosec`, `bandit`), secret scanning (`gitleaks`), and unit tests.
- AI-generated code and review suggestions must be grounded in actual diff lines and include reproducible test cases where applicable.
