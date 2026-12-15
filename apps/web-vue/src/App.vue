<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import {
  api,
  SAMPLE_CLEAN_DIFF,
  SAMPLE_VULNERABLE_DIFF,
  type DashboardMetrics,
  type EngineeringRule,
  type PRReview,
} from './api/client'

const activeTab = ref<'reviews' | 'rules'>('reviews')
const sseConnected = ref(false)
const demoMode = ref(api.isDemoMode())
const loading = ref(false)
const submitting = ref(false)
const errorMsg = ref('')

const metrics = ref<DashboardMetrics>({
  total_reviews: 0,
  completed_reviews: 0,
  failed_reviews: 0,
  queued_reviews: 0,
  average_score: 0,
  average_latency_ms: 0,
  findings_by_severity: { critical: 0, high: 0, medium: 0, low: 0 },
  findings_by_category: { security: 0, performance: 0, reliability: 0, maintainability: 0 },
})

const reviews = ref<PRReview[]>([])
const selectedReview = ref<PRReview | null>(null)
const rules = ref<EngineeringRule[]>([])

// Submit form state
const formMode = ref<'diff' | 'url'>('diff')
const formTitle = ref('Sync orders & checkout security check')
const formPRURL = ref('')
const formDiff = ref(SAMPLE_VULNERABLE_DIFF)

// New rule form state
const newRule = ref({
  code: '',
  title: '',
  category: 'security',
  severity: 'high',
  description: '',
  enabled: true,
})

const criticalHighCount = computed(
  () => (metrics.value.findings_by_severity.critical || 0) + (metrics.value.findings_by_severity.high || 0),
)

let unsubscribeSSE: (() => void) | null = null

async function refreshAll() {
  loading.value = true
  errorMsg.value = ''
  try {
    const [m, revRes, rulesRes] = await Promise.all([
      api.getMetrics(),
      api.listReviews(30),
      api.listRules(),
    ])
    metrics.value = m
    reviews.value = revRes.items || []
    rules.value = rulesRes.items || []
    demoMode.value = api.isDemoMode()

    if (selectedReview.value) {
      selectedReview.value = await api.getReview(selectedReview.value.id)
    } else if (reviews.value.length > 0) {
      selectedReview.value = await api.getReview(reviews.value[0].id)
    }
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : 'Unable to reach Core Go API'
  } finally {
    loading.value = false
  }
}

async function selectReview(id: string) {
  try {
    selectedReview.value = await api.getReview(id)
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : 'Failed to load review details'
  }
}

async function submitReview() {
  submitting.value = true
  errorMsg.value = ''
  try {
    const payload =
      formMode.value === 'url'
        ? { title: formTitle.value, pr_url: formPRURL.value }
        : { title: formTitle.value, diff: formDiff.value }

    const created = await api.createReview(payload)
    if (api.isDemoMode()) {
      await refreshAll()
      selectedReview.value = created
    } else {
      reviews.value = [created, ...reviews.value]
      selectedReview.value = created
    }
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : 'Submission failed'
  } finally {
    submitting.value = false
  }
}

async function handleToggleRule(rule: EngineeringRule) {
  try {
    const updated = await api.toggleRule(rule.id, !rule.enabled)
    rules.value = rules.value.map((r) => (r.id === updated.id ? updated : r))
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : 'Failed to update rule'
  }
}

async function handleCreateRule() {
  errorMsg.value = ''
  try {
    const created = await api.createRule(newRule.value)
    rules.value = [...rules.value, created]
    newRule.value = { code: '', title: '', category: 'security', severity: 'high', description: '', enabled: true }
  } catch (err) {
    errorMsg.value = err instanceof Error ? err.message : 'Failed to create rule'
  }
}

function loadSample(type: 'vulnerable' | 'clean') {
  formMode.value = 'diff'
  if (type === 'vulnerable') {
    formTitle.value = 'Sync orders & checkout security check'
    formDiff.value = SAMPLE_VULNERABLE_DIFF
  } else {
    formTitle.value = 'Add bounded discount calculator'
    formDiff.value = SAMPLE_CLEAN_DIFF
  }
}

onMounted(() => {
  refreshAll()
  unsubscribeSSE = api.subscribeEvents(
    async (evt) => {
      await refreshAll()
      if (selectedReview.value?.id === evt.review_id) {
        selectedReview.value = await api.getReview(evt.review_id)
      }
    },
    (connected) => {
      sseConnected.value = connected
    },
  )
})

onUnmounted(() => {
  unsubscribeSSE?.()
})
</script>

<template>
  <div class="app-shell">
    <header class="topbar">
      <div class="brand">
        <h1>PR Guard</h1>
        <p>AI Code Review, Security Gate &amp; Engineering Standards Platform</p>
      </div>
      <div class="topbar-actions">
        <span class="pill">
          <span class="dot" :class="{ live: sseConnected || demoMode }"></span>
          {{ sseConnected ? 'Live SSE Connected' : demoMode ? 'Interactive Demo Mode' : 'Connecting...' }}
        </span>
        <button class="btn" :disabled="loading" @click="refreshAll">
          {{ loading ? 'Refreshing...' : 'Refresh' }}
        </button>
      </div>
    </header>

    <div v-if="errorMsg" class="alert error" style="margin-top: 16px">
      {{ errorMsg }}
    </div>

    <section class="metrics-grid" style="margin-top: 18px">
      <div class="card">
        <div class="metric-label">Total Reviews</div>
        <div class="metric-value">{{ metrics.total_reviews }}</div>
      </div>
      <div class="card">
        <div class="metric-label">Avg Quality Score</div>
        <div class="metric-value">{{ metrics.average_score.toFixed(1) }}</div>
      </div>
      <div class="card">
        <div class="metric-label">Critical / High Findings</div>
        <div class="metric-value" style="color: var(--warn)">{{ criticalHighCount }}</div>
      </div>
      <div class="card">
        <div class="metric-label">Avg Processing Latency</div>
        <div class="metric-value">{{ Math.round(metrics.average_latency_ms) }} ms</div>
      </div>
    </section>

    <nav class="tabs">
      <button class="tab-btn" :class="{ active: activeTab === 'reviews' }" @click="activeTab = 'reviews'">
        PR Reviews &amp; Live Queue
      </button>
      <button class="tab-btn" :class="{ active: activeTab === 'rules' }" @click="activeTab = 'rules'">
        Engineering Standards ({{ rules.filter((r) => r.enabled).length }} Active)
      </button>
    </nav>

    <main v-if="activeTab === 'reviews'" class="split-grid">
      <div style="display: flex; flex-direction: column; gap: 18px">
        <section class="card">
          <h2 class="section-title">Submit PR or Diff for AI + Security Review</h2>
          <div class="btn-row" style="margin-bottom: 12px">
            <button class="btn" :class="{ primary: formMode === 'diff' }" @click="formMode = 'diff'">Paste Diff</button>
            <button class="btn" :class="{ primary: formMode === 'url' }" @click="formMode = 'url'">Public GitHub PR URL</button>
            <button class="btn" @click="loadSample('vulnerable')">Sample Vulnerable Diff</button>
            <button class="btn" @click="loadSample('clean')">Sample Clean Go Diff</button>
          </div>

          <div class="field">
            <label>Title</label>
            <input v-model="formTitle" type="text" placeholder="e.g. Add checkout order sync" />
          </div>

          <div v-if="formMode === 'url'" class="field">
            <label>GitHub PR URL (HTTPS github.com allowlisted against SSRF)</label>
            <input v-model="formPRURL" type="text" placeholder="https://github.com/owner/repo/pull/123" />
          </div>

          <div v-else class="field">
            <label>Unified Diff / Code Snippet</label>
            <textarea v-model="formDiff" placeholder="Paste unified git diff here..."></textarea>
          </div>

          <button class="btn primary" :disabled="submitting" @click="submitReview">
            {{ submitting ? 'Enqueuing...' : 'Run Security & AI Review' }}
          </button>
        </section>

        <section class="card">
          <h2 class="section-title">Recent Reviews</h2>
          <div v-if="reviews.length === 0" class="review-meta">No reviews yet. Submit a sample diff above to test the pipeline.</div>
          <div class="review-list">
            <div
              v-for="rev in reviews"
              :key="rev.id"
              class="review-item"
              :class="{ selected: selectedReview?.id === rev.id }"
              @click="selectReview(rev.id)"
            >
              <div>
                <div style="font-weight: 600">{{ rev.title }}</div>
                <div class="review-meta">
                  {{ rev.repo_full_name || rev.source_type }} · {{ rev.processing_ms }} ms
                </div>
              </div>
              <div style="display: flex; align-items: center; gap: 8px">
                <strong v-if="rev.quality_score !== undefined">{{ rev.quality_score }}/100</strong>
                <span class="badge" :class="rev.status">{{ rev.status }}</span>
              </div>
            </div>
          </div>
        </section>
      </div>

      <section class="card">
        <h2 class="section-title">Review Inspector</h2>
        <div v-if="!selectedReview" class="review-meta">Select a review from the queue to inspect findings and suggested tests.</div>
        <div v-else>
          <div style="display: flex; justify-content: space-between; align-items: center; gap: 12px; margin-bottom: 10px">
            <div>
              <h3 style="margin: 0; font-size: 1.05rem">{{ selectedReview.title }}</h3>
              <div class="review-meta">ID: {{ selectedReview.id }}</div>
            </div>
            <div style="text-align: right">
              <div v-if="selectedReview.quality_score !== undefined" style="font-size: 1.5rem; font-weight: 700">
                {{ selectedReview.quality_score }}<span style="font-size: 0.85rem; color: var(--muted)">/100</span>
              </div>
              <span class="badge" :class="selectedReview.status">{{ selectedReview.status }}</span>
            </div>
          </div>

          <div v-if="selectedReview.summary" class="alert">
            {{ selectedReview.summary }}
          </div>
          <div v-if="selectedReview.error_message" class="alert error">
            {{ selectedReview.error_message }}
          </div>

          <h4 style="margin: 16px 0 8px">Findings ({{ selectedReview.findings?.length || 0 }})</h4>
          <div v-if="!selectedReview.findings?.length" class="review-meta">No violations detected.</div>
          <div v-for="(f, idx) in selectedReview.findings" :key="idx" class="finding-card">
            <div class="finding-head">
              <span class="badge" :class="f.severity">{{ f.severity }}</span>
              <strong>{{ f.rule_code }}</strong>
              <span class="review-meta">{{ f.category }} · {{ f.file_path }}:{{ f.line_number }}</span>
            </div>
            <div style="font-size: 0.88rem">{{ f.message }}</div>
            <div v-if="f.suggestion" class="review-meta" style="margin-top: 6px; color: #93c5fd">
              Fix: {{ f.suggestion }}
            </div>
          </div>

          <h4 style="margin: 18px 0 8px">Suggested Unit Tests ({{ selectedReview.suggested_tests?.length || 0 }})</h4>
          <div v-for="(t, idx) in selectedReview.suggested_tests" :key="idx" class="finding-card">
            <div class="finding-head">
              <strong>{{ t.name }}</strong>
              <span class="badge medium">{{ t.language }}</span>
            </div>
            <div class="review-meta">{{ t.description }}</div>
            <pre class="code-block"><code>{{ t.code }}</code></pre>
          </div>
        </div>
      </section>
    </main>

    <main v-else class="split-grid">
      <section class="card">
        <h2 class="section-title">Active Engineering Standards</h2>
        <div v-for="rule in rules" :key="rule.id" class="rule-row">
          <div>
            <div style="display: flex; align-items: center; gap: 8px">
              <strong>{{ rule.code }}</strong>
              <span class="badge" :class="rule.severity">{{ rule.severity }}</span>
              <span class="review-meta">{{ rule.category }}</span>
            </div>
            <div style="font-weight: 600; margin-top: 4px">{{ rule.title }}</div>
            <div class="review-meta">{{ rule.description }}</div>
          </div>
          <button class="btn" :class="{ primary: rule.enabled }" @click="handleToggleRule(rule)">
            {{ rule.enabled ? 'Enabled' : 'Disabled' }}
          </button>
        </div>
      </section>

      <section class="card">
        <h2 class="section-title">Add Custom Standard</h2>
        <div class="field">
          <label>Rule Code</label>
          <input v-model="newRule.code" type="text" placeholder="e.g. SEC-010" />
        </div>
        <div class="field">
          <label>Title</label>
          <input v-model="newRule.title" type="text" placeholder="e.g. Enforce Rate Limiting on Auth Routes" />
        </div>
        <div class="field">
          <label>Category</label>
          <select v-model="newRule.category">
            <option value="security">security</option>
            <option value="performance">performance</option>
            <option value="reliability">reliability</option>
            <option value="maintainability">maintainability</option>
          </select>
        </div>
        <div class="field">
          <label>Severity</label>
          <select v-model="newRule.severity">
            <option value="critical">critical</option>
            <option value="high">high</option>
            <option value="medium">medium</option>
            <option value="low">low</option>
          </select>
        </div>
        <div class="field">
          <label>Description</label>
          <textarea v-model="newRule.description" style="min-height: 90px" placeholder="Describe what the AI agent should enforce..."></textarea>
        </div>
        <button class="btn primary" @click="handleCreateRule">Save Engineering Rule</button>
      </section>
    </main>
  </div>
</template>
