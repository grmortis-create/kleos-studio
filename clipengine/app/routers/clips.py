"""Clip endpoints: engine status, clip a link, list / read clips, stream files."""
from __future__ import annotations

from pathlib import Path

from fastapi import APIRouter, HTTPException
from fastapi.responses import FileResponse
from sqlmodel import select

from ..config import CLIPS_DIR, settings
from ..db import session_scope
from ..jobs import manager
from ..models import Clip, JobType, dump
from ..services import ffmpeg

router = APIRouter(prefix="/api")

_PASS_THROUGH = ("count", "ranges", "aspect", "layout", "pacing", "caption_preset", "title_card",
                 "clip_request", "keyterms")


@router.get("/clips/engine")
def engine_status():
    """Is the smart engine ready, and what can the style pickers offer?"""
    from ..services import smartclip, sources, transcribe
    ok, why = smartclip.available()
    return {"available": ok, "reason": why, "mode": settings.get("clip_engine", "smart"),
            "caption_presets": smartclip.caption_presets(), "layouts": smartclip.layout_styles(),
            "defaults": {"caption_preset": settings.get("clip_caption_preset", "pop"),
                         "layout": settings.get("clip_layout", "auto"),
                         "pacing": settings.get("clip_pacing", "tight"),
                         "title_card": settings.get("clip_title_card", True)},
            "whisper": transcribe.status(),
            "js_runtime": sources.js_runtime()}


@router.post("/clips/fetch")
def fetch_url(payload: dict):
    """Clip a link (YouTube, Twitch/Kick VOD or clip, TikTok, X…): download it
    and let the AI cut and render the best moments. Returns ``{"job_id": N}``."""
    url = str(payload.get("url") or "").strip()
    if not url.startswith(("http://", "https://")):
        raise HTTPException(400, "paste a full video link (https://…)")
    params = {"action": "fetch", "url": url, "auto": payload.get("auto", True) is not False,
              "fast": payload.get("fast", True) is not False}
    for k in _PASS_THROUGH:
        if payload.get(k) not in (None, ""):
            params[k] = payload[k]
    if "count" in params:
        try:
            params["count"] = max(1, min(30, int(params["count"])))
        except (TypeError, ValueError):
            raise HTTPException(400, "count must be a number")
    jid = manager.submit(JobType.CLIP, title="Clips from link", params=params)
    return {"job_id": jid}


@router.get("/clips")
def list_clips(status: str | None = None, limit: int = 200):
    limit = max(1, min(1000, limit))
    with session_scope() as s:
        q = select(Clip).order_by(Clip.id.desc())
        if status:
            q = q.where(Clip.status == status)
        return [dump(c) for c in s.exec(q.limit(limit)).all()]


def _rendered(cid: int) -> Path:
    with session_scope() as s:
        c = s.get(Clip, cid)
        if not c:
            raise HTTPException(404, "clip not found")
        out = c.out_path
    if not out or not Path(out).is_file():
        raise HTTPException(404, "clip not rendered yet")
    p = Path(out).resolve()
    try:
        p.relative_to(CLIPS_DIR.resolve())
    except ValueError:
        raise HTTPException(403, "clip file outside the clips folder")
    return p


@router.get("/clips/{cid}")
def get_clip(cid: int):
    with session_scope() as s:
        c = s.get(Clip, cid)
        if not c:
            raise HTTPException(404, "clip not found")
        return dump(c)


@router.get("/clips/{cid}/file")
def clip_file(cid: int):
    path = _rendered(cid)
    return FileResponse(path, media_type="video/mp4", filename=path.name)


@router.get("/clips/{cid}/thumb")
def clip_thumb(cid: int):
    """A still from the rendered clip (cached next to it)."""
    path = _rendered(cid)
    thumb = path.with_suffix(".jpg")
    for at in ("1.0", "0"):                       # a clip shorter than 1 s has no frame at 1.0
        if thumb.exists():
            break
        try:
            ffmpeg.run(["-ss", at, "-i", str(path), "-frames:v", "1", "-vf", "scale=360:-2",
                        "-q:v", "3", str(thumb)], timeout=60)
        except Exception:  # noqa: BLE001
            continue
    if not thumb.exists():
        raise HTTPException(404, "no thumbnail")
    return FileResponse(thumb, media_type="image/jpeg")
