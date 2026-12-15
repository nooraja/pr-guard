# Performance Tuning & High-Volume Architecture Notes

## 1. PostgreSQL Indexing Strategy
All high-frequency access paths in [`001_init.sql`](../infra/postgres/migrations/001_init.sql) are backed by targeted composite and partial indexes:

| Query Pattern | Index | Why |
|---|---|---|
| Dashboard feed filtered by status & recency | `idx_pr_reviews_status_created (status, created_at DESC)` | Eliminates filesort on large review tables |
| Active engineering standards lookup per job | `idx_engineering_rules_enabled (category, severity) WHERE enabled = TRUE` | Partial index keeps working set tiny |
| PR history per repository | `idx_pr_reviews_repo_pr (repo_full_name, pr_number, created_at DESC) WHERE repo_full_name <> ''` | Avoids indexing manual diff snippets |
| Diff deduplication / cache checks | `idx_pr_reviews_diff_hash (diff_hash)` | O(log n) lookup by SHA-256 diff hash |
| Findings breakdown by severity | `idx_review_findings_severity_created (severity, created_at DESC)` | Fast aggregation for dashboard metrics |

### Verifying with `EXPLAIN ANALYZE`
```sql
EXPLAIN (ANALYZE, BUFFERS)
SELECT id, title, status, quality_score, created_at
FROM pr_reviews
WHERE status = 'completed'
ORDER BY created_at DESC
LIMIT 25;
```
Expected plan: **Index Scan Backward using `idx_pr_reviews_status_created`** (zero full-table sequential scans).

## 2. Asynchronous Ingestion & Backpressure (Redis Streams)
- `POST /api/v1/reviews` and `POST /api/v1/webhooks/github` decouple HTTP ingestion from AI inference by writing a compact job payload to `pr.review.jobs` (`XADD ... MAXLEN ~ 10000`) and returning `202 Accepted` immediately.
- Background Go workers consume via consumer group `prguard-workers` (`XREADGROUP` + `XACK`), retry transient failures up to 3 attempts, and route exhausted jobs to `pr.review.dlq` for safe inspection.

## 3. Running Load Tests (`k6`)
```bash
# Start core-go & agent-py locally, then run:
RATE_LIMIT_RPM=10000 k6 run infra/k6/load_test.js
```
Target SLOs enforced in `infra/k6/load_test.js`:
- HTTP error rate `< 1%`
- `p95` latency `< 250ms`
- `p99` latency `< 500ms`
