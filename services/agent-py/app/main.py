from __future__ import annotations

import hmac
from typing import Optional

from fastapi import FastAPI, Header, HTTPException

from app.agent import PRReviewAgent
from app.config import Settings, load_settings
from app.llm_providers import build_provider
from app.schemas import AnalyzeRequest, AnalyzeResponse


def create_app(settings: Optional[Settings] = None) -> FastAPI:
    cfg = settings or load_settings()
    provider = build_provider(cfg)
    agent = PRReviewAgent(provider=provider)

    app = FastAPI(title="PR Guard AI Agent Service", version="0.1.0")

    @app.get("/healthz")
    async def healthz() -> dict:
        return {"status": "ok", "provider": provider.name}

    @app.post("/internal/analyze", response_model=AnalyzeResponse)
    async def analyze_pr(
        req: AnalyzeRequest,
        x_agent_token: Optional[str] = Header(default=None),
    ) -> AnalyzeResponse:
        if cfg.agent_shared_token and (
            not x_agent_token or not hmac.compare_digest(x_agent_token, cfg.agent_shared_token)
        ):
            raise HTTPException(status_code=401, detail="unauthorized internal token")
        return await agent.analyze(req)

    return app


app = create_app()
