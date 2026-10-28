"""LLM provider contract + a small registry selected by priority."""
from __future__ import annotations

from typing import Any


class Provider:
    capability: str = ""
    name: str = "base"
    free: bool = True
    requires_key: str | None = None       # provider-key name, if any

    def available(self) -> tuple[bool, str]:
        """Return (is_available, human_reason)."""
        return True, ""

    def info(self) -> dict[str, Any]:
        ok, reason = self.available()
        return {"capability": self.capability, "name": self.name, "free": self.free,
                "requires_key": self.requires_key, "available": ok, "reason": reason}


class LLMProvider(Provider):
    capability = "llm"

    def complete(self, system: str, prompt: str, *,
                 max_tokens: int = 2048, temperature: float = 0.8,
                 want_json: bool = False) -> str:
        raise NotImplementedError


REGISTRY: dict[str, list[Provider]] = {"llm": []}


def register(p: Provider) -> Provider:
    REGISTRY.setdefault(p.capability, []).append(p)
    return p


def _by_name(cap: str, name: str) -> Provider | None:
    for p in REGISTRY.get(cap, []):
        if p.name == name:
            return p
    return None


def list_providers(capability: str | None = None) -> list[dict]:
    caps = [capability] if capability else list(REGISTRY.keys())
    return [p.info() for cap in caps for p in REGISTRY.get(cap, [])]
