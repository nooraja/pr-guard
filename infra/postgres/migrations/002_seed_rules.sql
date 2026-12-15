-- 002_seed_rules.sql
-- Default engineering standards enforced by PR Guard AI Agent and static checks.

INSERT INTO engineering_rules (code, title, category, severity, description, enabled)
VALUES
    ('SEC-001', 'No Hardcoded Secrets or Credentials', 'security', 'critical',
     'Disallow API keys, tokens, passwords, or private keys committed directly in source code.', TRUE),
    ('SEC-002', 'Parameterized SQL Queries Only', 'security', 'critical',
     'Prevent SQL injection by prohibiting string concatenation or interpolation inside SQL queries.', TRUE),
    ('SEC-003', 'Validate Outbound URLs Against SSRF', 'security', 'high',
     'User-supplied URLs must be validated against an explicit host allowlist before making outbound HTTP requests.', TRUE),
    ('PERF-001', 'Avoid N+1 Queries in Loops', 'performance', 'high',
     'Database or network calls inside tight loops should be batched or preloaded to prevent latency spikes.', TRUE),
    ('PERF-002', 'Bound Unbounded Queries & Payloads', 'performance', 'medium',
     'List endpoints and SQL queries must enforce explicit LIMIT/pagination and payload size caps.', TRUE),
    ('REL-001', 'Propagate Context & Timeouts', 'reliability', 'high',
     'All external HTTP, database, and queue calls must carry a context with an explicit timeout.', TRUE),
    ('MAINT-001', 'Add Unit Tests for Behavioral Changes', 'maintainability', 'medium',
     'New business logic or bug fixes should include focused unit tests covering happy paths and edge cases.', TRUE)
ON CONFLICT (code) DO NOTHING;
