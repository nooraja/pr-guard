from __future__ import annotations

from fastapi.testclient import TestClient

from app.config import Settings
from app.main import create_app


def _make_client(shared_token: str = "internal-test-token") -> TestClient:
    settings = Settings(
        port=8000,
        llm_provider="mock",
        gemini_api_key="",
        groq_api_key="",
        ollama_base_url="http://localhost:11434",
        ollama_model="qwen2.5-coder:7b",
        agent_shared_token=shared_token,
    )
    return TestClient(create_app(settings=settings))


def test_healthz():
    client = _make_client()
    resp = client.get("/healthz")
    assert resp.status_code == 200
    assert resp.json()["provider"] == "mock"


def test_internal_analyze_rejects_invalid_token():
    client = _make_client(shared_token="secret-token")
    resp = client.post(
        "/internal/analyze",
        json={"review_id": "r-1", "title": "Test", "diff": "+ print('hi')", "rules": []},
        headers={"X-Agent-Token": "wrong"},
    )
    assert resp.status_code == 401


def test_detects_hardcoded_secret_and_sqli():
    client = _make_client(shared_token="secret-token")
    synthetic_token = "ghp" + "_" + "1234567890abcdefghijklmno"
    diff = (
        "+++ b/auth/login.py\n"
        "@@ -1,2 +1,6 @@\n"
        f'+api_key = "{synthetic_token}"\n'
        "+def get_user(cursor, user_id):\n"
        '+    query = f"SELECT * FROM users WHERE id = {user_id}"\n'
        "+    return cursor.execute(query)\n"
    )
    resp = client.post(
        "/internal/analyze",
        json={"review_id": "r-2", "title": "Add login", "diff": diff, "rules": []},
        headers={"X-Agent-Token": "secret-token"},
    )
    assert resp.status_code == 200
    data = resp.json()
    codes = {f["rule_code"] for f in data["findings"]}
    assert "SEC-001" in codes
    assert "SEC-002" in codes
    assert "PERF-002" in codes
    assert data["quality_score"] < 50
    assert len(data["suggested_tests"]) >= 1


def test_clean_diff_scores_100():
    client = _make_client(shared_token="")
    diff = """+++ b/math/add.go
@@ -1,0 +1,4 @@
+package math
+
+func Add(a, b int) int { return a + b }
"""
    resp = client.post(
        "/internal/analyze",
        json={"review_id": "r-3", "title": "Add helper", "diff": diff, "rules": []},
    )
    assert resp.status_code == 200
    data = resp.json()
    assert data["quality_score"] == 100
    assert data["findings"] == []
    assert data["suggested_tests"][0]["language"] == "go"
