from __future__ import annotations

from typing import List
from pydantic import BaseModel, Field


class EngineeringRule(BaseModel):
    id: str = ""
    code: str
    title: str
    category: str = "maintainability"
    severity: str = "medium"
    description: str = ""
    enabled: bool = True


class AnalyzeRequest(BaseModel):
    review_id: str
    repo_full_name: str = ""
    title: str = "Untitled PR"
    diff: str = Field(..., max_length=300_000)
    rules: List[EngineeringRule] = Field(default_factory=list)


class ReviewFinding(BaseModel):
    rule_code: str
    severity: str
    category: str
    file_path: str = ""
    line_number: int = 0
    message: str
    suggestion: str = ""


class SuggestedTest(BaseModel):
    name: str
    language: str
    description: str
    code: str


class AnalyzeResponse(BaseModel):
    quality_score: int = Field(..., ge=0, le=100)
    summary: str
    findings: List[ReviewFinding] = Field(default_factory=list)
    suggested_tests: List[SuggestedTest] = Field(default_factory=list)
