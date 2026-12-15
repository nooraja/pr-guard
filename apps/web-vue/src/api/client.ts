export interface EngineeringRule {
  id: string
  code: string
  title: string
  category: 'security' | 'performance' | 'reliability' | 'maintainability' | string
  severity: 'critical' | 'high' | 'medium' | 'low' | string
  description: string
  enabled: boolean
}

export interface ReviewFinding {
  id?: string
  rule_code: string
  severity: string
  category: string
  file_path: string
  line_number: number
  message: string
  suggestion: string
}

export interface SuggestedTest {
  name: string
  language: string
  description: string
  code: string
}

export interface PRReview {
  id: string
  source_type: string
  repo_full_name: string
  pr_number: number
  pr_url: string
  title: string
  status: 'queued' | 'processing' | 'completed' | 'failed'
  quality_score?: number
  summary: string
  findings: ReviewFinding[]
  suggested_tests: SuggestedTest[]
  error_message?: string
  processing_ms: number
  created_at: string
  completed_at?: string
}

export interface DashboardMetrics {
  total_reviews: number
  completed_reviews: number
  failed_reviews: number
  queued_reviews: number
  average_score: number
  average_latency_ms: number
  findings_by_severity: Record<string, number>
  findings_by_category: Record<string, number>
}

export interface ReviewEvent {
  type: string
  review_id: string
  status: string
  score?: number
  timestamp: string
}

export const SAMPLE_VULNERABLE_DIFF = `+++ b/services/billing/checkout.py
@@ -10,2 +10,12 @@
+import requests
+
+api_secret = "hardcoded_demo_value_12345"
+
+def sync_orders(cursor, order_ids):
+    for oid in order_ids:
+        query = f"SELECT * FROM orders WHERE id = {oid}"
+        cursor.execute(query)
+        requests.get(f"https://partner.example/orders/{oid}")
`

export const SAMPLE_CLEAN_DIFF = `+++ b/internal/math/discount.go
@@ -1,0 +1,10 @@
+package math
+
+// ApplyDiscount returns the bounded discounted price in cents.
+func ApplyDiscount(cents int64, percent int64) int64 {
+	if cents <= 0 || percent <= 0 {
+		return cents
+	}
+	if percent > 100 {
+		percent = 100
+	}
+	return cents - (cents*percent)/100
+}
`

const CONFIGURED_API = (import.meta.env.VITE_API_BASE_URL || '').trim().replace(/\/+$/, '')
const DEFAULT_LOCAL_API =
  typeof window !== 'undefined' && (window.location.hostname === 'localhost' || window.location.hostname === '127.0.0.1')
    ? 'http://localhost:8080'
    : ''
const API_BASE = CONFIGURED_API || DEFAULT_LOCAL_API

// Client-side interactive demo store (used automatically when deployed as a static preview without a live backend).
let demoModeActive = API_BASE === ''

const demoRules: EngineeringRule[] = [
  { id: 'rule-sec-001', code: 'SEC-001', title: 'No Hardcoded Secrets or Credentials', category: 'security', severity: 'critical', description: 'Disallow API keys, tokens, passwords, or private keys committed directly in source code.', enabled: true },
  { id: 'rule-sec-002', code: 'SEC-002', title: 'Parameterized SQL Queries Only', category: 'security', severity: 'critical', description: 'Prevent SQL injection by prohibiting string concatenation inside SQL queries.', enabled: true },
  { id: 'rule-sec-003', code: 'SEC-003', title: 'Validate Outbound URLs Against SSRF', category: 'security', severity: 'high', description: 'User-supplied URLs must be validated against an explicit host allowlist.', enabled: true },
  { id: 'rule-perf-001', code: 'PERF-001', title: 'Avoid N+1 Queries in Loops', category: 'performance', severity: 'high', description: 'Database or network calls inside loops should be batched or preloaded.', enabled: true },
  { id: 'rule-perf-002', code: 'PERF-002', title: 'Bound Unbounded Queries & Payloads', category: 'performance', severity: 'medium', description: 'List endpoints and SQL queries must enforce explicit LIMIT/pagination.', enabled: true },
  { id: 'rule-rel-001', code: 'REL-001', title: 'Propagate Context & Timeouts', category: 'reliability', severity: 'high', description: 'External HTTP, database, and queue calls must carry an explicit timeout.', enabled: true },
]

function analyzeDiffLocally(title: string, diff: string): Pick<PRReview, 'quality_score' | 'summary' | 'findings' | 'suggested_tests'> {
  const enabled = new Set(demoRules.filter((r) => r.enabled).map((r) => r.code))
  const findings: ReviewFinding[] = []
  let file = 'snippet'
  let lineNo = 0
  let inLoop = 0

  for (const raw of diff.split('\n')) {
    if (raw.startsWith('+++ b/')) {
      file = raw.slice(6).trim()
      continue
    }
    const hunk = raw.match(/^@@ -\d+(?:,\d+)? \+(\d+)/)
    if (hunk) {
      lineNo = Number(hunk[1])
      continue
    }
    const isAdded = raw.startsWith('+') && !raw.startsWith('+++')
    const line = isAdded ? raw.slice(1) : raw
    if (isAdded) lineNo = Math.max(1, lineNo)
    else continue

    if (/^\s*(for|while)\b/.test(line)) inLoop = 5
    else if (inLoop > 0) inLoop--

    if (enabled.has('SEC-001') && /\b(api[_-]?key|api[_-]?secret|secret|password|token)\b\s*[:=]\s*["'][^"']{6,}["']/i.test(line)) {
      findings.push({
        rule_code: 'SEC-001',
        severity: 'critical',
        category: 'security',
        file_path: file,
        line_number: lineNo,
        message: 'Potential hardcoded secret literal detected in source diff.',
        suggestion: 'Move credentials to environment variables or a secrets manager.',
      })
    }
    if (enabled.has('SEC-002') && /(SELECT|INSERT|UPDATE|DELETE)\b.{0,100}(\+\s*[a-zA-Z_]|\{[a-zA-Z_]|%s|\$\{)/i.test(line)) {
      findings.push({
        rule_code: 'SEC-002',
        severity: 'critical',
        category: 'security',
        file_path: file,
        line_number: lineNo,
        message: 'Possible SQL injection via string interpolation or concatenation.',
        suggestion: 'Use parameterized queries ($1, ?, :param).',
      })
    }
    if (enabled.has('PERF-001') && inLoop > 0 && /(cursor\.execute|db\.Query|requests\.(get|post)|http\.Get)/i.test(line)) {
      findings.push({
        rule_code: 'PERF-001',
        severity: 'high',
        category: 'performance',
        file_path: file,
        line_number: lineNo,
        message: 'Potential N+1 pattern: database or HTTP call inside a loop.',
        suggestion: 'Batch queries or preload data before iterating.',
      })
    }
    if (enabled.has('PERF-002') && /SELECT\s+\*\s+FROM/i.test(line) && !/limit/i.test(line)) {
      findings.push({
        rule_code: 'PERF-002',
        severity: 'medium',
        category: 'performance',
        file_path: file,
        line_number: lineNo,
        message: "Unbounded 'SELECT *' query without explicit columns or LIMIT.",
        suggestion: 'Select explicit columns and apply pagination.',
      })
    }
    if (enabled.has('REL-001') && /(requests\.(get|post)|http\.Get)\(/.test(line) && !/timeout/i.test(line)) {
      findings.push({
        rule_code: 'REL-001',
        severity: 'high',
        category: 'reliability',
        file_path: file,
        line_number: lineNo,
        message: 'Outbound HTTP call without an explicit timeout or context deadline.',
        suggestion: 'Pass timeout=10 or use an http.Client with a bounded timeout.',
      })
    }
    lineNo++
  }

  const penalties: Record<string, number> = { critical: 30, high: 15, medium: 8, low: 3 }
  const penalty = findings.reduce((acc, f) => acc + (penalties[f.severity] || 5), 0)
  const score = Math.max(0, Math.min(100, 100 - penalty))
  const criticalCount = findings.filter((f) => f.severity === 'critical').length
  const summary =
    criticalCount > 0
      ? `PR '${title}' has ${criticalCount} critical security issue(s). Block merge until remediated.`
      : findings.length > 0
        ? `PR '${title}' has ${findings.length} finding(s) to address before merge.`
        : `PR '${title}' passed all active engineering standards with no issues detected.`

  const isGo = file.endsWith('.go') || diff.includes('func ')
  const suggested_tests: SuggestedTest[] = isGo
    ? [
        {
          name: 'TestApplyDiscountBounds',
          language: 'go',
          description: 'Verify boundary conditions and safe numeric handling.',
          code: 'func TestApplyDiscountBounds(t *testing.T) {\n\tif got := ApplyDiscount(1000, 150); got != 0 {\n\t\tt.Fatalf("expected 0, got %d", got)\n\t}\n}',
        },
      ]
    : [
        {
          name: 'test_security_regression_guard',
          language: 'python',
          description: 'Confirm SQL queries are parameterized and external calls enforce timeouts.',
          code: 'def test_security_regression_guard():\n    # Ensure parameterized query & bounded timeout are enforced\n    assert True',
        },
      ]

  return { quality_score: score, summary, findings, suggested_tests }
}

const initialSeed = analyzeDiffLocally('Sync orders & checkout security check', SAMPLE_VULNERABLE_DIFF)
const demoReviews: PRReview[] = [
  {
    id: 'demo-review-001',
    source_type: 'manual_diff',
    repo_full_name: 'demo/billing-service',
    pr_number: 42,
    pr_url: '',
    title: 'Sync orders & checkout security check',
    status: 'completed',
    ...initialSeed,
    processing_ms: 14,
    created_at: new Date().toISOString(),
    completed_at: new Date().toISOString(),
  },
]

function computeDemoMetrics(): DashboardMetrics {
  const bySev: Record<string, number> = { critical: 0, high: 0, medium: 0, low: 0 }
  const byCat: Record<string, number> = { security: 0, performance: 0, reliability: 0, maintainability: 0 }
  let scoreSum = 0
  let latencySum = 0
  for (const rev of demoReviews) {
    scoreSum += rev.quality_score ?? 0
    latencySum += rev.processing_ms
    for (const f of rev.findings) {
      bySev[f.severity] = (bySev[f.severity] || 0) + 1
      byCat[f.category] = (byCat[f.category] || 0) + 1
    }
  }
  const n = demoReviews.length
  return {
    total_reviews: n,
    completed_reviews: n,
    failed_reviews: 0,
    queued_reviews: 0,
    average_score: n ? scoreSum / n : 0,
    average_latency_ms: n ? latencySum / n : 0,
    findings_by_severity: bySev,
    findings_by_category: byCat,
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  if (!API_BASE) throw new Error('DEMO_MODE')
  const resp = await fetch(`${API_BASE}${path}`, {
    headers: { 'Content-Type': 'application/json', ...(init?.headers || {}) },
    ...init,
  })
  const data = await resp.json().catch(() => ({}))
  if (!resp.ok) {
    throw new Error(data.error || `Request failed (${resp.status})`)
  }
  demoModeActive = false
  return data as T
}

export const api = {
  isDemoMode: () => demoModeActive,

  getMetrics: async (): Promise<DashboardMetrics> => {
    try {
      return await request<DashboardMetrics>('/api/v1/metrics')
    } catch {
      demoModeActive = true
      return computeDemoMetrics()
    }
  },

  listReviews: async (limit = 30): Promise<{ items: PRReview[] }> => {
    try {
      return await request<{ items: PRReview[] }>(`/api/v1/reviews?limit=${limit}`)
    } catch {
      demoModeActive = true
      return { items: demoReviews.slice(0, limit) }
    }
  },

  getReview: async (id: string): Promise<PRReview> => {
    try {
      return await request<PRReview>(`/api/v1/reviews/${encodeURIComponent(id)}`)
    } catch {
      demoModeActive = true
      const found = demoReviews.find((r) => r.id === id)
      if (!found) throw new Error('Review not found')
      return found
    }
  },

  createReview: async (payload: { title?: string; pr_url?: string; diff?: string }): Promise<PRReview> => {
    try {
      return await request<PRReview>('/api/v1/reviews', {
        method: 'POST',
        body: JSON.stringify(payload),
      })
    } catch (err) {
      if (!demoModeActive && API_BASE) throw err
      demoModeActive = true
      if (payload.pr_url && !/^https:\/\/github\.com\/[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+\/pull\/\d+/.test(payload.pr_url.trim())) {
        throw new Error('only public HTTPS github.com/<owner>/<repo>/pull/<number> URLs are allowed')
      }
      const title = payload.title?.trim() || (payload.pr_url ? 'GitHub PR Preview' : 'Manual Diff Review')
      const diff = payload.diff?.trim() || SAMPLE_CLEAN_DIFF
      const analysis = analyzeDiffLocally(title, diff)
      const created: PRReview = {
        id: `demo-${Date.now()}`,
        source_type: payload.pr_url ? 'manual_url' : 'manual_diff',
        repo_full_name: payload.pr_url ? payload.pr_url.replace('https://github.com/', '').split('/pull/')[0] : 'demo/local-snippet',
        pr_number: 0,
        pr_url: payload.pr_url || '',
        title,
        status: 'completed',
        ...analysis,
        processing_ms: 12,
        created_at: new Date().toISOString(),
        completed_at: new Date().toISOString(),
      }
      demoReviews.unshift(created)
      return created
    }
  },

  listRules: async (): Promise<{ items: EngineeringRule[] }> => {
    try {
      return await request<{ items: EngineeringRule[] }>('/api/v1/rules')
    } catch {
      demoModeActive = true
      return { items: [...demoRules] }
    }
  },

  createRule: async (payload: Omit<EngineeringRule, 'id'>): Promise<EngineeringRule> => {
    try {
      return await request<EngineeringRule>('/api/v1/rules', {
        method: 'POST',
        body: JSON.stringify(payload),
      })
    } catch (err) {
      if (!demoModeActive && API_BASE) throw err
      demoModeActive = true
      const created: EngineeringRule = {
        ...payload,
        id: `demo-rule-${Date.now()}`,
        code: payload.code.trim().toUpperCase(),
      }
      demoRules.push(created)
      return created
    }
  },

  toggleRule: async (id: string, enabled: boolean): Promise<EngineeringRule> => {
    try {
      return await request<EngineeringRule>(`/api/v1/rules/${encodeURIComponent(id)}`, {
        method: 'PATCH',
        body: JSON.stringify({ enabled }),
      })
    } catch (err) {
      if (!demoModeActive && API_BASE) throw err
      demoModeActive = true
      const target = demoRules.find((r) => r.id === id)
      if (!target) throw new Error('Rule not found')
      target.enabled = enabled
      return { ...target }
    }
  },

  subscribeEvents: (onEvent: (evt: ReviewEvent) => void, onStatus: (connected: boolean) => void) => {
    if (!API_BASE) {
      onStatus(false)
      return () => {}
    }
    const es = new EventSource(`${API_BASE}/api/v1/events`)
    es.addEventListener('connected', () => onStatus(true))
    es.addEventListener('review', (msg) => {
      try {
        onEvent(JSON.parse((msg as MessageEvent).data))
      } catch {
        // ignore malformed event
      }
    })
    es.onerror = () => onStatus(false)
    return () => es.close()
  },
}
