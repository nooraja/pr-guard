import http from 'k6/http';
import { check, sleep } from 'k6';

export const options = {
  stages: [
    { duration: '15s', target: 10 },
    { duration: '30s', target: 30 },
    { duration: '15s', target: 0 },
  ],
  thresholds: {
    http_req_failed: ['rate<0.01'],
    http_req_duration: ['p(95)<250', 'p(99)<500'],
  },
};

const BASE_URL = __ENV.API_BASE_URL || 'http://localhost:8080';

const SAMPLE_DIFF = `+++ b/internal/service/order.go
@@ -1,0 +1,6 @@
+package service
+func Sum(a, b int) int { return a + b }
`;

export default function () {
  const submitRes = http.post(
    `${BASE_URL}/api/v1/reviews`,
    JSON.stringify({ title: 'k6 benchmark review', diff: SAMPLE_DIFF }),
    { headers: { 'Content-Type': 'application/json' } },
  );

  check(submitRes, {
    'submit accepted (202)': (r) => r.status === 202,
  });

  const metricsRes = http.get(`${BASE_URL}/api/v1/metrics`);
  check(metricsRes, {
    'metrics ok (200)': (r) => r.status === 200,
  });

  sleep(0.2);
}
