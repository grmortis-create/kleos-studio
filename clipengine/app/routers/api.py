"""Health and job endpoints."""
from __future__ import annotations

from datetime import datetime

from fastapi import APIRouter, HTTPException
from sqlmodel import select

from ..config import settings, version
from ..db import session_scope
from ..jobs import manager
from ..models import Job, JobEvent, dump

router = APIRouter(prefix="/api")

# Capability names Kleos can check before offering a feature (engine 1.1+).
FEATURES = [
    "variants",            # captioned + clean MP4 per render (?variant=clean)
    "caption_files",       # captions.srt / .vtt / .json
    "package_zip",         # /package.zip
    "editor_project",      # /project (+ source.mp4 proxy, waveform.json, filmstrip.jpg)
    "manual_render",       # POST /render: trim, cuts, crop keyframes, layouts, captions, title card
    "versions",            # /versions, /versions/{vid}/file
    "text_cuts",           # cuts / cut_words / remove_fillers / tighten_silences
    "crop_keyframes",      # keyframes with zoom + ease (linear, ease_in_out, hold)
    "layouts",             # auto | single | split | fit
    "speed",               # 0.75-1.5x, pitch kept
    "caption_styles",      # preset, position, scale, words per line, uppercase, highlight, emoji-free
    "hook_text",           # hook overlay, captioned variant only
    "preview_render",      # POST /render {"preview": true}: 540x960 quick check
    "waveform",
    "filmstrip",
    "features",            # /features (virality inputs)
    "exact_cuts",          # word/sentence-safe auto cuts, de-duplicated clips
    "frames",              # /frame.jpg?t=&variant= (stills of the rendered clip)
]


@router.get("/health")
def health():
    return {"ok": True, "app": settings.get("app_name"), "engine": "kleos-clip-engine",
            "version": version(), "features": FEATURES, "ts": datetime.utcnow().isoformat() + "Z"}


@router.get("/jobs")
def list_jobs(status: str | None = None, limit: int = 60):
    limit = max(1, min(500, limit))
    with session_scope() as s:
        q = select(Job).order_by(Job.id.desc())
        if status:
            q = q.where(Job.status == status)
        return [dump(j) for j in s.exec(q.limit(limit)).all()]


@router.get("/jobs/{jid}")
def get_job(jid: int):
    with session_scope() as s:
        j = s.get(Job, jid)
        if not j:
            raise HTTPException(404, "job not found")
        events = s.exec(select(JobEvent).where(JobEvent.job_id == jid)
                        .order_by(JobEvent.id.desc()).limit(400)).all()
        return {"job": dump(j), "events": [dump(e) for e in reversed(events)]}


@router.post("/jobs/{jid}/cancel")
def cancel_job(jid: int):
    """Stop a queued or running job (kills the engine worker and its FFmpeg
    children). ``ok`` is false when the job is not running in this process."""
    return {"ok": manager.cancel(jid)}
