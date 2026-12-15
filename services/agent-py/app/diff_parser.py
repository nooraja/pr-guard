from __future__ import annotations

import re
from dataclasses import dataclass
from typing import List


@dataclass(frozen=True)
class AddedLine:
    file_path: str
    line_number: int
    content: str


_HUNK_RE = re.compile(r"^@@ -\d+(?:,\d+)? \+(\d+)(?:,\d+)? @@")


def parse_added_lines(diff_text: str) -> List[AddedLine]:
    """Parse a unified git diff (or raw '+' snippet) into added lines with file & line metadata."""
    results: List[AddedLine] = []
    current_file = "snippet"
    current_line = 0

    for raw in diff_text.splitlines():
        if raw.startswith("+++ b/"):
            current_file = raw[6:].strip()
            continue
        if raw.startswith("+++ "):
            candidate = raw[4:].strip()
            if candidate != "/dev/null":
                current_file = candidate.lstrip("b/")
            continue

        hunk_match = _HUNK_RE.match(raw)
        if hunk_match:
            current_line = int(hunk_match.group(1))
            continue

        if raw.startswith("+") and not raw.startswith("+++"):
            if current_line == 0:
                current_line = 1
            results.append(
                AddedLine(
                    file_path=current_file,
                    line_number=current_line,
                    content=raw[1:],
                )
            )
            current_line += 1
        elif raw.startswith(" ") and current_line > 0:
            current_line += 1

    # If user pasted raw code without '+' diff markers, analyze each line as added.
    if not results and diff_text.strip():
        for idx, line in enumerate(diff_text.splitlines(), start=1):
            if line.strip():
                results.append(AddedLine(file_path="snippet", line_number=idx, content=line))

    return results
