from __future__ import annotations

import logging
from typing import List, Set, Tuple

from app.diff_parser import parse_added_lines
from app.llm_providers import LLMProvider, MockLLMProvider
from app.schemas import AnalyzeRequest, AnalyzeResponse, ReviewFinding, SuggestedTest
from app.static_analyzer import run_static_analysis

logger = logging.getLogger(__name__)

_ALLOWED_SEVERITIES = {"critical", "high", "medium", "low"}
_ALLOWED_CATEGORIES = {"security", "performance", "reliability", "maintainability"}
_SEVERITY_PENALTY = {"critical": 30, "high": 15, "medium": 8, "low": 3}


class PRReviewAgent:
    """Multi-step AI agent: parse diff -> static/security scan -> LLM review -> guardrail & scoring."""

    def __init__(self, provider: LLMProvider) -> None:
        self.provider = provider
        self.fallback = MockLLMProvider()

    async def analyze(self, req: AnalyzeRequest) -> AnalyzeResponse:
        # Step 1: Parse unified diff into structured added lines
        added_lines = parse_added_lines(req.diff)

        # Step 2: Deterministic static & security analysis
        static_findings = run_static_analysis(added_lines, req.rules)

        # Step 3: LLM review & unit test generation (with safe fallback on provider failure)
        try:
            llm_raw = await self.provider.review_diff(
                title=req.title,
                diff=req.diff,
                added_lines=added_lines,
                rules=req.rules,
                static_findings=static_findings,
            )
        except Exception as exc:  # noqa: BLE001
            logger.warning("LLM provider '%s' failed (%s); falling back to deterministic mock", self.provider.name, exc)
            llm_raw = await self.fallback.review_diff(
                title=req.title,
                diff=req.diff,
                added_lines=added_lines,
                rules=req.rules,
                static_findings=static_findings,
            )

        # Step 4: Guardrail — normalize, validate, and deduplicate AI findings against static findings
        merged_findings = _merge_findings(static_findings, llm_raw.get("findings", []))
        suggested_tests = _normalize_tests(llm_raw.get("suggested_tests", []))
        summary = str(llm_raw.get("summary") or "Review completed.").strip()
        score = _compute_quality_score(merged_findings)

        return AnalyzeResponse(
            quality_score=score,
            summary=summary,
            findings=merged_findings,
            suggested_tests=suggested_tests,
        )


def _merge_findings(static_findings: List[ReviewFinding], raw_llm_findings: object) -> List[ReviewFinding]:
    merged: List[ReviewFinding] = list(static_findings)
    seen: Set[Tuple[str, str, int]] = {(f.rule_code, f.file_path, f.line_number) for f in merged}

    if not isinstance(raw_llm_findings, list):
        return merged

    for item in raw_llm_findings:
        if not isinstance(item, dict):
            continue
        code = str(item.get("rule_code", "GEN-001")).strip().upper()[:64]
        severity = str(item.get("severity", "medium")).strip().lower()
        category = str(item.get("category", "maintainability")).strip().lower()
        if severity not in _ALLOWED_SEVERITIES:
            severity = "medium"
        if category not in _ALLOWED_CATEGORIES:
            category = "maintainability"
        file_path = str(item.get("file_path", "")).strip()[:512]
        try:
            line_number = max(0, int(item.get("line_number", 0)))
        except (TypeError, ValueError):
            line_number = 0
        message = str(item.get("message", "")).strip()
        if not message:
            continue
        key = (code, file_path, line_number)
        if key in seen:
            continue
        seen.add(key)
        merged.append(
            ReviewFinding(
                rule_code=code,
                severity=severity,
                category=category,
                file_path=file_path,
                line_number=line_number,
                message=message,
                suggestion=str(item.get("suggestion", "")).strip(),
            )
        )
    return merged


def _normalize_tests(raw_tests: object) -> List[SuggestedTest]:
    if not isinstance(raw_tests, list):
        return []
    out: List[SuggestedTest] = []
    for item in raw_tests[:3]:
        if not isinstance(item, dict):
            continue
        name = str(item.get("name", "")).strip()
        code = str(item.get("code", "")).strip()
        if not name or not code:
            continue
        out.append(
            SuggestedTest(
                name=name,
                language=str(item.get("language", "python")).strip().lower(),
                description=str(item.get("description", "")).strip(),
                code=code,
            )
        )
    return out


def _compute_quality_score(findings: List[ReviewFinding]) -> int:
    penalty = sum(_SEVERITY_PENALTY.get(f.severity, 5) for f in findings)
    return max(0, min(100, 100 - penalty))
