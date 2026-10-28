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


@router.get("/health")
def health():
    return {"ok": True, "app": settings.get("app_name"), "engine": "kleos-clip-engine",
            "version": version(), "ts": datetime.utcnow().isoformat() + "Z"}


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
