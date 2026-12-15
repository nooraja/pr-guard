from __future__ import annotations

import json
import re
from abc import ABC, abstractmethod
from typing import Any, Dict, List

import httpx

from app.config import Settings
from app.diff_parser import AddedLine
from app.schemas import EngineeringRule, ReviewFinding, SuggestedTest


class LLMProvider(ABC):
    name: str = "base"

    @abstractmethod
    async def review_diff(
        self,
        title: str,
        diff: str,
        added_lines: List[AddedLine],
        rules: List[EngineeringRule],
        static_findings: List[ReviewFinding],
    ) -> Dict[str, Any]:
        """Return dict with keys: summary (str), findings (list), suggested_tests (list)."""


class MockLLMProvider(LLMProvider):
    """Zero-cost deterministic provider for CI, tests, and offline demos."""

    name = "mock"

    async def review_diff(
        self,
        title: str,
        diff: str,
        added_lines: List[AddedLine],
        rules: List[EngineeringRule],
        static_findings: List[ReviewFinding],
    ) -> Dict[str, Any]:
        files = sorted({line.file_path for line in added_lines})
        lang = _detect_language(files, diff)

        critical_cnt = sum(1 for f in static_findings if f.severity == "critical")
        high_cnt = sum(1 for f in static_findings if f.severity == "high")

        if critical_cnt > 0:
            summary = (
                f"PR '{title}' has {critical_cnt} critical security issue(s) across {len(files)} file(s). "
                "Block merge until secrets or injection flaws are remediated."
            )
        elif high_cnt > 0:
            summary = (
                f"PR '{title}' has {high_cnt} high-priority issue(s) across {len(files)} file(s). "
                "Address reliability/performance findings before merging."
            )
        elif static_findings:
            summary = (
                f"PR '{title}' looks mostly solid with {len(static_findings)} minor improvement(s) suggested."
            )
        else:
            summary = (
                f"PR '{title}' passed all enabled engineering standards across {len(added_lines)} added line(s) "
                "with no blocking security or performance issues detected."
            )

        tests = _generate_deterministic_tests(title, lang, static_findings)
        return {
            "summary": summary,
            "findings": [],
            "suggested_tests": [t.model_dump() for t in tests],
        }


class GeminiProvider(LLMProvider):
    """Google Gemini Free Tier REST adapter."""

    name = "gemini"

    def __init__(self, api_key: str) -> None:
        self.api_key = api_key

    async def review_diff(
        self,
        title: str,
        diff: str,
        added_lines: List[AddedLine],
        rules: List[EngineeringRule],
        static_findings: List[ReviewFinding],
    ) -> Dict[str, Any]:
        prompt = _build_review_prompt(title, diff, rules, static_findings)
        url = (
            "https://generativelanguage.googleapis.com/v1beta/models/"
            f"gemini-2.0-flash:generateContent?key={self.api_key}"
        )
        payload = {
            "contents": [{"parts": [{"text": prompt}]}],
            "generationConfig": {"responseMimeType": "application/json", "temperature": 0.2},
        }
        async with httpx.AsyncClient(timeout=25.0) as client:
            resp = await client.post(url, json=payload)
            resp.raise_for_status()
            data = resp.json()
            text = data["candidates"][0]["content"]["parts"][0]["text"]
            return _parse_json_object(text)


class GroqProvider(LLMProvider):
    """Groq Free Tier OpenAI-compatible adapter."""

    name = "groq"

    def __init__(self, api_key: str) -> None:
        self.api_key = api_key

    async def review_diff(
        self,
        title: str,
        diff: str,
        added_lines: List[AddedLine],
        rules: List[EngineeringRule],
        static_findings: List[ReviewFinding],
    ) -> Dict[str, Any]:
        prompt = _build_review_prompt(title, diff, rules, static_findings)
        payload = {
            "model": "llama-3.3-70b-versatile",
            "temperature": 0.2,
            "response_format": {"type": "json_object"},
            "messages": [
                {"role": "system", "content": "You are a strict senior code reviewer. Respond with valid JSON only."},
                {"role": "user", "content": prompt},
            ],
        }
        headers = {"Authorization": f"Bearer {self.api_key}"}
        async with httpx.AsyncClient(timeout=25.0) as client:
            resp = await client.post("https://api.groq.com/openai/v1/chat/completions", json=payload, headers=headers)
            resp.raise_for_status()
            text = resp.json()["choices"][0]["message"]["content"]
            return _parse_json_object(text)


class OllamaProvider(LLMProvider):
    """Local offline Ollama adapter ($0, no API key required)."""

    name = "ollama"

    def __init__(self, base_url: str, model: str) -> None:
        self.base_url = base_url
        self.model = model

    async def review_diff(
        self,
        title: str,
        diff: str,
        added_lines: List[AddedLine],
        rules: List[EngineeringRule],
        static_findings: List[ReviewFinding],
    ) -> Dict[str, Any]:
        prompt = _build_review_prompt(title, diff, rules, static_findings)
        payload = {
            "model": self.model,
            "prompt": prompt,
            "format": "json",
            "stream": False,
        }
        async with httpx.AsyncClient(timeout=35.0) as client:
            resp = await client.post(f"{self.base_url}/api/generate", json=payload)
            resp.raise_for_status()
            return _parse_json_object(resp.json().get("response", "{}"))


def build_provider(settings: Settings) -> LLMProvider:
    if settings.llm_provider == "gemini" and settings.gemini_api_key:
        return GeminiProvider(settings.gemini_api_key)
    if settings.llm_provider == "groq" and settings.groq_api_key:
        return GroqProvider(settings.groq_api_key)
    if settings.llm_provider == "ollama":
        return OllamaProvider(settings.ollama_base_url, settings.ollama_model)
    return MockLLMProvider()


def _build_review_prompt(
    title: str,
    diff: str,
    rules: List[EngineeringRule],
    static_findings: List[ReviewFinding],
) -> str:
    rules_text = "\n".join(f"- [{r.code}] ({r.severity}/{r.category}) {r.title}: {r.description}" for r in rules if r.enabled)
    static_text = "\n".join(f"- {f.rule_code} at {f.file_path}:{f.line_number}: {f.message}" for f in static_findings) or "None"
    truncated_diff = diff[:12000]
    return (
        "Review this Pull Request diff against the team's Engineering Standards.\n"
        f"Title: {title}\n\n"
        f"Active Standards:\n{rules_text}\n\n"
        f"Static Analyzer Findings (already detected):\n{static_text}\n\n"
        f"Diff:\n```diff\n{truncated_diff}\n```\n\n"
        "Return strict JSON with keys:\n"
        '  "summary": string (2-3 concise sentences),\n'
        '  "findings": list of {rule_code, severity, category, file_path, line_number, message, suggestion},\n'
        '  "suggested_tests": list of {name, language, description, code} (1-2 focused unit tests).\n'
    )


def _parse_json_object(raw: str) -> Dict[str, Any]:
    cleaned = raw.strip()
    fence = re.search(r"```(?:json)?\s*(\{.*\})\s*```", cleaned, re.DOTALL)
    if fence:
        cleaned = fence.group(1)
    parsed = json.loads(cleaned)
    return parsed if isinstance(parsed, dict) else {}


def _detect_language(files: List[str], diff: str) -> str:
    joined = " ".join(files).lower()
    if ".go" in joined or "func " in diff:
        return "go"
    if ".py" in joined or "def " in diff:
        return "python"
    if ".ts" in joined or ".vue" in joined or ".js" in joined:
        return "typescript"
    return "python"


def _generate_deterministic_tests(
    title: str,
    lang: str,
    findings: List[ReviewFinding],
) -> List[SuggestedTest]:
    has_security = any(f.category == "security" for f in findings)
    if lang == "go":
        return [
            SuggestedTest(
                name="TestHandlerInputValidation",
                language="go",
                description="Verify handler rejects untrusted input and enforces security boundaries.",
                code=(
                    "func TestHandlerInputValidation(t *testing.T) {\n"
                    "\t// Arrange invalid / adversarial payload for: " + title + "\n"
                    "\treq := httptest.NewRequest(http.MethodPost, \"/api/v1/resource\", strings.NewReader(`{\"input\":\"' OR 1=1 --\"}`))\n"
                    "\trec := httptest.NewRecorder()\n"
                    "\thandler.ServeHTTP(rec, req)\n"
                    "\tif rec.Code != http.StatusBadRequest {\n"
                    "\t\tt.Fatalf(\"expected 400, got %d\", rec.Code)\n"
                    "\t}\n"
                    "}"
                ),
            )
        ]
    if lang == "typescript":
        return [
            SuggestedTest(
                name="rejects invalid input safely",
                language="typescript",
                description="Ensure boundary validation and error handling behave deterministically.",
                code=(
                    "import { describe, it, expect } from 'vitest';\n\n"
                    "describe('" + title.replace("'", "") + "', () => {\n"
                    "  it('handles malformed input without leaking secrets', () => {\n"
                    "    expect(() => parseInput('')).toThrow();\n"
                    "  });\n"
                    "});"
                ),
            )
        ]
    desc = (
        "Regression test confirming security controls block unsafe payloads."
        if has_security
        else "Unit test verifying happy path and edge-case handling."
    )
    return [
        SuggestedTest(
            name="test_pr_regression_guard",
            language="python",
            description=desc,
            code=(
                "def test_pr_regression_guard():\n"
                f"    # Regression check for: {title}\n"
                "    result = run_target_function('safe-input')\n"
                "    assert result is not None\n"
            ),
        )
    ]
