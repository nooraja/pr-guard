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

const API_BASE = (import.meta.env.VITE_API_BASE_URL || 'http://localhost:8080').replace(/\/+$/, '')

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const resp = await fetch(`${API_BASE}${path}`, {
    headers: { 'Content-Type': 'application/json', ...(init?.headers || {}) },
    ...init,
  })
  const data = await resp.json().catch(() => ({}))
  if (!resp.ok) {
    throw new Error(data.error || `Request failed (${resp.status})`)
  }
  return data as T
}

export const api = {
  getMetrics: () => request<DashboardMetrics>('/api/v1/metrics'),
  listReviews: (limit = 30) => request<{ items: PRReview[] }>(`/api/v1/reviews?limit=${limit}`),
  getReview: (id: string) => request<PRReview>(`/api/v1/reviews/${encodeURIComponent(id)}`),
  createReview: (payload: { title?: string; pr_url?: string; diff?: string }) =>
    request<PRReview>('/api/v1/reviews', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  listRules: () => request<{ items: EngineeringRule[] }>('/api/v1/rules'),
  createRule: (payload: Omit<EngineeringRule, 'id'>) =>
    request<EngineeringRule>('/api/v1/rules', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  toggleRule: (id: string, enabled: boolean) =>
    request<EngineeringRule>(`/api/v1/rules/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify({ enabled }),
    }),
  subscribeEvents: (onEvent: (evt: ReviewEvent) => void, onStatus: (connected: boolean) => void) => {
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
