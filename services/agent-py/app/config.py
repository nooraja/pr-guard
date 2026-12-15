from __future__ import annotations

import os
from dataclasses import dataclass


@dataclass(frozen=True)
class Settings:
    port: int
    llm_provider: str
    gemini_api_key: str
    groq_api_key: str
    ollama_base_url: str
    ollama_model: str
    agent_shared_token: str


def load_settings() -> Settings:
    return Settings(
        port=int(os.getenv("AGENT_PY_PORT", "8000")),
        llm_provider=os.getenv("LLM_PROVIDER", "mock").strip().lower(),
        gemini_api_key=os.getenv("GEMINI_API_KEY", "").strip(),
        groq_api_key=os.getenv("GROQ_API_KEY", "").strip(),
        ollama_base_url=os.getenv("OLLAMA_BASE_URL", "http://localhost:11434").rstrip("/"),
        ollama_model=os.getenv("OLLAMA_MODEL", "qwen2.5-coder:7b").strip(),
        agent_shared_token=os.getenv("AGENT_SHARED_TOKEN", "").strip(),
    )
