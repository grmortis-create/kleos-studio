"""Configuration and filesystem paths of the Kleos Clip Engine.

There is no settings file. Values resolve in this order (highest first):
  1. a few ``KCE_*`` environment variables (see ``_KCE_ALIASES``)
  2. ``YTA_<NAME>`` environment variables (e.g. ``YTA_CLIP_FAST_COUNT=4``)
  3. the built-in defaults below

API keys come only from the environment (``YTA_<PROVIDER>_API_KEY``), through
``settings.key("groq")`` etc., so the rest of the code never knows where a
secret came from.

Everything the engine writes goes below ``KCE_DATA_DIR``. Importing this
module creates nothing; :func:`ensure_dirs` does, when the server or the
engine worker starts.
"""
from __future__ import annotations

import os
import sys
import tempfile
from functools import lru_cache
from pathlib import Path
from typing import Any

# ── Paths ────────────────────────────────────────────────────────────────
ROOT = Path(__file__).resolve().parent.parent          # the folder that contains app/
APP_DIR = ROOT / "app"
VERSION_FILE = ROOT / "VERSION"

_RAW_DATA_DIR = (os.environ.get("KCE_DATA_DIR") or "").strip()
DATA_DIR_SET = bool(_RAW_DATA_DIR)
# Without KCE_DATA_DIR the server refuses to start (see app.main); this
# placeholder only keeps imports side-effect free.
DATA_DIR = Path(_RAW_DATA_DIR).expanduser().resolve() if DATA_DIR_SET else ROOT / ".kce-data-unset"

DOWNLOADS_DIR = DATA_DIR / "downloads"        # downloaded source videos (+ .info.json sidecars)
TRANSCRIPTS_DIR = DATA_DIR / "transcripts"    # cached word-level transcripts
ENGINE_DIR = DATA_DIR / "engine"              # engine scratch (work/, out/)
CLIPS_DIR = DATA_DIR / "clips"                # clip_<id>/clip_<id>_9x16.mp4 (+ .jpg thumb)
LOGS_DIR = DATA_DIR / "logs"                  # engine worker logs, AI call log
TMP_DIR = DATA_DIR / "tmp"                    # TEMP/TMP for this process and its children
CACHE_DIR = DATA_DIR / "cache"                # yt-dlp cache, bytecode cache
DB_PATH = DATA_DIR / "db.sqlite"

# Kept for code that still says "uploads": the downloads folder.
UPLOADS_DIR = DOWNLOADS_DIR

_ALL_DIRS = (DATA_DIR, DOWNLOADS_DIR, TRANSCRIPTS_DIR, ENGINE_DIR, CLIPS_DIR, LOGS_DIR, TMP_DIR, CACHE_DIR)


def ensure_dirs() -> None:
    """Create the data folders and point temp files into the data folder."""
    for d in _ALL_DIRS:
        d.mkdir(parents=True, exist_ok=True)
    tmp = str(TMP_DIR)
    for var in ("TMP", "TEMP", "TMPDIR"):
        os.environ[var] = tmp
    tempfile.tempdir = tmp
    # Bytecode of this package goes to the data folder, not next to the source.
    pyc = str(CACHE_DIR / "pycache")
    os.environ.setdefault("PYTHONPYCACHEPREFIX", pyc)
    if getattr(sys, "pycache_prefix", None) is None:
        sys.pycache_prefix = pyc


def version() -> str:
    try:
        return VERSION_FILE.read_text("utf-8").strip() or "0.0.0"
    except OSError:
        return "0.0.0"


# ── Built-in defaults ────────────────────────────────────────────────────
DEFAULTS: dict[str, Any] = {
    "app_name": "Kleos Clip Engine",
    "max_concurrent_jobs": 2,
    # LLM chain (the Kleos bridge is put first whenever KCE_LLM_URL is set).
    # Template is never used for clip work (the engine needs real answers).
    "llm_priority": ["groq", "deepseek", "gemini", "ollama", "openai", "anthropic", "pollinations", "template"],
    "clip_llm": "auto",                     # who answers clip planning first: auto = Kleos, else DeepSeek if keyed
    "ollama_url": "http://127.0.0.1:11434",
    "ollama_model": "llama3.1",
    "deepseek_base_url": "https://api.deepseek.com/v1",
    "deepseek_model": "deepseek-chat",
    "groq_model": "openai/gpt-oss-120b",
    "groq_reasoning_effort": "low",
    "groq_retries": 5,
    "gemini_model": "gemini-3.6-flash",
    "anthropic_model": "claude-haiku-4-5-20251001",
    "pollinations_text_model": "openai",
    "kleos_llm_timeout": 300,               # seconds; CLI models behind the bridge can be slow
    # Clip engine
    "clip_engine": "smart",
    "clip_aspect": "9:16",                  # 9:16 | 16:9
    "clip_caption_preset": "pop",           # pop|spotlight|impact|glow|boxed|sweep|editorial|hype|punch|neon|headline|paper|subtle
    "clip_layout": "auto",                  # auto (faces/splits/screens) | fill | fit
    "clip_pacing": "tight",                 # tight cuts dead air + filler words; natural keeps timing
    "clip_title_card": True,                # hook title card at the top of each clip
    "clip_caption_custom": {},              # overrides on the preset: font, colours, size, words per line…
    "clip_caption_y": None,                 # caption height 0.1 (top) – 0.9 (bottom); None = the engine decides
    "clip_cut_check": True,                 # the engine's AI cut review
    "clip_fast_moments": True,              # long videos: only the "Most replayed" peaks
    "clip_fast_count": 6,                   # peaks to clip from a long video
    "clip_full_max_minutes": 240,           # longer videos without peak data are not downloaded whole
    # Speech-to-text (faster-whisper, local). GPU first, CPU fallback.
    "whisper_device": "auto",               # auto | cuda | cpu
    "whisper_model_gpu": "large-v3-turbo",
    "whisper_model_cpu": "small",
    "whisper_compute_cuda": "int8_float16",
    "whisper_compute_cpu": "int8",
    # Source downloads (yt-dlp)
    "source_max_height": 1080,
}

# Settings that also answer to a KCE_* variable (checked before YTA_*).
_KCE_ALIASES = {
    "whisper_device": "KCE_WHISPER_DEVICE",
}

# Provider key name -> environment variable that may hold it.
ENV_KEYS = {
    "openai": "YTA_OPENAI_API_KEY",
    "anthropic": "YTA_ANTHROPIC_API_KEY",
    "gemini": "YTA_GEMINI_API_KEY",
    "groq": "YTA_GROQ_API_KEY",
    "deepseek": "YTA_DEEPSEEK_API_KEY",
    "twitch": "YTA_TWITCH_CLIENT_ID",
    "twitch_secret": "YTA_TWITCH_CLIENT_SECRET",
}


class Settings:
    """Defaults in code with environment overrides (no file)."""

    def get(self, name: str, default: Any = None) -> Any:
        alias = _KCE_ALIASES.get(name)
        if alias and (os.environ.get(alias) or "").strip():
            return _coerce(os.environ[alias].strip())
        env_name = f"YTA_{name.upper()}"
        if env_name in os.environ:
            return _coerce(os.environ[env_name])
        if name in DEFAULTS:
            return DEFAULTS[name]
        return default

    def key(self, provider: str) -> str | None:
        """An API key for a provider, from the environment only."""
        env = ENV_KEYS.get(provider) or f"YTA_{provider.upper()}_API_KEY"
        val = (os.environ.get(env) or "").strip()
        return val or None


def _coerce(v: str) -> Any:
    low = v.strip().lower()
    if low in ("true", "false"):
        return low == "true"
    if low in ("none", "null"):
        return None
    if v.strip().startswith(("[", "{")):
        import json
        try:
            return json.loads(v)
        except ValueError:
            pass
    if "," in v and " " not in v.strip():
        return [x for x in v.split(",") if x]       # YTA_LLM_PRIORITY=groq,gemini
    try:
        if "." in v:
            return float(v)
        return int(v)
    except ValueError:
        return v


@lru_cache
def get_settings() -> Settings:
    return Settings()


settings = get_settings()


# ── Kleos LLM bridge ─────────────────────────────────────────────────────
def kleos_llm_url() -> str:
    return (os.environ.get("KCE_LLM_URL") or "").strip()


def kleos_llm_token() -> str:
    return (os.environ.get("KCE_LLM_TOKEN") or "").strip()
