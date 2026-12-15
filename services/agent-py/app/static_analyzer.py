from __future__ import annotations

import re
from typing import List, Set

from app.diff_parser import AddedLine
from app.schemas import EngineeringRule, ReviewFinding

# Patterns for deterministic security, performance, and reliability checks.
_SECRET_ASSIGN_RE = re.compile(
    r"""(?i)\b(api[_-]?key|secret|password|passwd|access[_-]?token|auth[_-]?token|private[_-]?key)\b\s*[:=]\s*["']([^"'\n]{6,})["']"""
)
_KNOWN_TOKEN_RE = re.compile(
    r"""(AKIA[0-9A-Z]{16}|ghp_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|sk-[A-Za-z0-9]{20,}|-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----)"""
)
_SAFE_PLACEHOLDERS = (
    "change_me",
    "replace_with",
    "your_",
    "example",
    "dummy",
    "placeholder",
    "test-secret",
)

_SQLI_RE = re.compile(
    r"""(?i)(SELECT|INSERT|UPDATE|DELETE)\b.{0,120}(?:\+\s*[a-zA-Z_]|%s|\$\{[^}]+\}|\{[a-zA-Z_][a-zA-Z0-9_.]*\})"""
)
_UNSAFE_EXEC_RE = re.compile(r"""\b(eval|exec)\s*\(|shell\s*=\s*True""")
_SELECT_STAR_RE = re.compile(r"""(?i)\bSELECT\s+\*\s+FROM\b""")
_LOOP_RE = re.compile(r"""^\s*(for\b|while\b)""")
_DB_OR_HTTP_CALL_RE = re.compile(
    r"""(?i)\b(db\.Query|pool\.Query|cursor\.execute|session\.execute|requests\.(get|post)|fetch\(|http\.Get)\b"""
)
_HTTP_NO_TIMEOUT_RE = re.compile(r"""\b(requests\.(get|post|put|delete)\(|http\.Get\()""")


def run_static_analysis(
    added_lines: List[AddedLine],
    rules: List[EngineeringRule],
) -> List[ReviewFinding]:
    """Run deterministic security, performance, and reliability checks on added diff lines."""
    enabled_codes: Set[str] = {r.code.upper() for r in rules if r.enabled} if rules else set()

    def is_enabled(code: str) -> bool:
        return not enabled_codes or code in enabled_codes

    findings: List[ReviewFinding] = []
    in_loop_depth = 0

    for item in added_lines:
        line = item.content
        stripped = line.strip()
        if not stripped or stripped.startswith(("//", "#", "/*", "*")):
            continue

        # Track simple loop proximity for N+1 heuristic.
        if _LOOP_RE.search(line):
            in_loop_depth = 5
        elif in_loop_depth > 0:
            in_loop_depth -= 1

        # SEC-001: Hardcoded secrets or credentials
        if is_enabled("SEC-001"):
            token_match = _KNOWN_TOKEN_RE.search(line)
            assign_match = _SECRET_ASSIGN_RE.search(line)
            if token_match:
                findings.append(
                    ReviewFinding(
                        rule_code="SEC-001",
                        severity="critical",
                        category="security",
                        file_path=item.file_path,
                        line_number=item.line_number,
                        message="Detected a hardcoded credential or private key pattern in diff.",
                        suggestion="Remove the secret immediately, rotate it if exposed, and load it from an environment variable or secrets manager.",
                    )
                )
            elif assign_match:
                val = assign_match.group(2).lower()
                if not any(ph in val for ph in _SAFE_PLACEHOLDERS):
                    findings.append(
                        ReviewFinding(
                            rule_code="SEC-001",
                            severity="critical",
                            category="security",
                            file_path=item.file_path,
                            line_number=item.line_number,
                            message=f"Potential hardcoded secret assigned to '{assign_match.group(1)}'.",
                            suggestion="Read sensitive values from environment variables (e.g., os.getenv / os.Getenv) instead of hardcoding literals.",
                        )
                    )

        # SEC-002: SQL Injection via string concatenation / interpolation
        if is_enabled("SEC-002") and _SQLI_RE.search(line):
            findings.append(
                ReviewFinding(
                    rule_code="SEC-002",
                    severity="critical",
                    category="security",
                    file_path=item.file_path,
                    line_number=item.line_number,
                    message="Possible SQL injection: dynamic string interpolation or concatenation detected in SQL statement.",
                    suggestion="Use parameterized queries ($1, ?, :param) instead of concatenating variables into SQL strings.",
                )
            )

        # SEC-003: Unsafe dynamic code execution / shell=True
        if is_enabled("SEC-003") and _UNSAFE_EXEC_RE.search(line):
            findings.append(
                ReviewFinding(
                    rule_code="SEC-003",
                    severity="high",
                    category="security",
                    file_path=item.file_path,
                    line_number=item.line_number,
                    message="Unsafe dynamic execution (eval/exec or shell=True) detected.",
                    suggestion="Avoid eval/exec and pass argument lists with shell=False to subprocess calls.",
                )
            )

        # PERF-001: Potential N+1 DB or HTTP call inside a loop
        if is_enabled("PERF-001") and in_loop_depth > 0 and _DB_OR_HTTP_CALL_RE.search(line):
            findings.append(
                ReviewFinding(
                    rule_code="PERF-001",
                    severity="high",
                    category="performance",
                    file_path=item.file_path,
                    line_number=item.line_number,
                    message="Potential N+1 pattern: database or HTTP call executed inside a loop.",
                    suggestion="Batch queries using IN (...) / JOIN or preload data before iterating.",
                )
            )

        # PERF-002: Unbounded SELECT *
        if is_enabled("PERF-002") and _SELECT_STAR_RE.search(line) and "limit" not in line.lower():
            findings.append(
                ReviewFinding(
                    rule_code="PERF-002",
                    severity="medium",
                    category="performance",
                    file_path=item.file_path,
                    line_number=item.line_number,
                    message="Unbounded 'SELECT *' query without explicit columns or LIMIT.",
                    suggestion="Select only required columns and apply explicit pagination (LIMIT/OFFSET or keyset pagination).",
                )
            )

        # REL-001: Outbound HTTP call without explicit timeout
        if is_enabled("REL-001") and _HTTP_NO_TIMEOUT_RE.search(line) and "timeout" not in line.lower():
            findings.append(
                ReviewFinding(
                    rule_code="REL-001",
                    severity="high",
                    category="reliability",
                    file_path=item.file_path,
                    line_number=item.line_number,
                    message="Outbound HTTP call detected without an explicit timeout or context deadline.",
                    suggestion="Pass an explicit timeout (e.g., timeout=10 or http.Client{Timeout: ...} with context) to prevent goroutine/worker exhaustion.",
                )
            )

    return findings
