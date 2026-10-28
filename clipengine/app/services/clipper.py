"""The clip job: a video link in, rendered vertical Shorts out.

``run_clip_job`` (action ``fetch``):

1. long YouTube videos (8 min and more) with a "Most replayed" graph — or
   Twitch broadcasts with viewer clips — download ONLY the peak parts and let
   the smart engine find the complete moment inside each part (fast path);
2. everything else is downloaded whole and handed to the smart engine.

Both paths need the smart engine (vendored BridgeClip, face-tracked framing,
pro captions). When it cannot run, the job fails and names what is missing —
there is no unrendered "draft" fallback.
"""
from __future__ import annotations

import os
from datetime import datetime
from pathlib import Path

from ..config import CLIPS_DIR, settings
from ..db import session_scope
from ..models import Clip
from . import ffmpeg


# ══════════════════════════════════════════════════════════════════════════
# re-render one clip (used when a cut is moved to the sentence edge)
# ══════════════════════════════════════════════════════════════════════════
def render_clip(clip_id: int, *, emit=None) -> dict:
    """Render this clip's [start, end] window again with the smart engine.

    Renders next to the current file and swaps it in only on success, so a
    failed render keeps the previous video intact."""
    from . import smartclip
    with session_scope() as s:
        c = s.get(Clip, clip_id)
        if not c:
            raise ValueError(f"clip {clip_id} not found")
        clip = c.model_dump()
    src = clip["source_path"]
    if not src or not Path(src).exists():
        _set_clip(clip_id, meta_err="source missing")
        raise ValueError("source video missing")
    aspect = clip.get("aspect") or "9:16"
    wd = CLIPS_DIR / f"clip_{clip_id}"
    wd.mkdir(parents=True, exist_ok=True)
    out = wd / f"clip_{clip_id}_{aspect.replace(':', 'x')}.mp4"
    tmp = wd / f"clip_{clip_id}_{aspect.replace(':', 'x')}.render.mp4"
    start = max(0.0, float(clip["start_sec"]))
    dur = max(1.0, float(clip["end_sec"]) - start)
    opts = clip.get("options") or {}
    if emit:
        emit(level="info", stage="clip", message=f"Smart render {dur:.1f}s @ {aspect}…")
    res = smartclip.render_window(
        src, start, start + dur, str(tmp),
        title=(opts.get("heading") or clip.get("title") or ""),
        aspect=aspect, layout=opts.get("layout"),
        pacing=opts.get("pacing") or settings.get("clip_pacing", "tight"),
        caption_preset=opts.get("caption_preset") or settings.get("clip_caption_preset", "pop"),
        captions=bool(opts.get("captions", True)),
        title_card=opts.get("title_card"), emit=emit)
    rendered = Path(res.get("output_path") or tmp)
    if not rendered.exists() or rendered.stat().st_size == 0:
        raise RuntimeError("the engine returned no video")
    os.replace(rendered, out)
    out.with_suffix(".jpg").unlink(missing_ok=True)          # the cached thumbnail is stale now
    secs = round(ffmpeg.media_duration(str(out)), 1)
    _set_clip(clip_id, status="ready", out_path=str(out), seconds=secs)
    if emit:
        emit(level="success", stage="clip", message=f"Clip ready ({secs}s) → {out.name}")
    return {"clip_id": clip_id, "out_path": str(out), "seconds": secs, "engine": "smart"}


def _set_clip(clip_id: int, *, status=None, out_path=None, seconds=None, meta_err=None):
    with session_scope() as s:
        c = s.get(Clip, clip_id)
        if not c:
            return
        if status:
            c.status = status
        if out_path:
            c.out_path = out_path
        if seconds is not None:
            c.meta = {**(c.meta or {}), "seconds": seconds}
        if meta_err:
            c.meta = {**(c.meta or {}), "error": meta_err}
        c.updated_at = datetime.utcnow()
        s.add(c)


# ══════════════════════════════════════════════════════════════════════════
# fast path for long videos: only the most replayed parts
# ══════════════════════════════════════════════════════════════════════════
def _engine_args(params: dict) -> dict:
    return dict(ranges=params.get("ranges"),
                aspect=params.get("aspect") or settings.get("clip_aspect", "9:16"),
                layout=params.get("layout"), pacing=params.get("pacing"),
                caption_preset=params.get("caption_preset"), title_card=params.get("title_card"),
                clip_request=params.get("clip_request"), keyterms=params.get("keyterms"))


def _fast_moments(params: dict, emit, cancelled) -> dict | None:
    """Clips from the "Most replayed" peaks of a long video, downloading only
    those parts. None = no replay graph (or a short video): use the full download.

    Every part that fails is listed in the result (``failed_parts``); when
    every downloaded part fails, the job fails."""
    from . import moments, smartclip, sources
    url = params["url"]
    if params.get("clip_request"):
        return None          # "find X": X may be anywhere, not only where viewers replayed
    try:
        info = sources.probe(url)
    except Exception:  # noqa: BLE001 — the full download reports the real error
        return None
    if info.get("live_status") in ("is_live", "is_upcoming"):
        return None
    want = int(params.get("count") or settings.get("clip_fast_count", 6) or 6)
    wins = moments.plan(info, count=want)
    if not wins:
        return None
    source = "Viewer clips" if not info.get("heatmap") else "Most replayed"
    emit(level="info", stage="moments", progress=0.05,
         message=f"{source}: {sum(len(w['peaks']) for w in wins)} peak(s) at "
                 + ", ".join(moments.stamp(a) for w in wins for a in w["peaks"]))
    made: list[dict] = []
    failed: list[dict] = []
    parts = 0
    # each part is clipped the moment it is downloaded; the rest keep downloading
    for i, part in enumerate(moments.iter_windows(url, info, wins, emit=emit, cancelled=cancelled)):
        if cancelled():
            break
        parts += 1
        label = f"{moments.stamp(part['start'])}–{moments.stamp(part['end'])}"
        emit(level="info", stage="clip", progress=0.15 + 0.8 * i / len(wins),
             message=f"Part {i + 1}/{len(wins)} ({label}) downloaded: finding the complete moment…")
        try:
            made += smartclip.auto_clips(
                part["path"], count=max(1, len(part["peaks"])), origin="url",
                meta={"source_url": url, "offset": part["offset"], "replay_peaks": part["peaks"],
                      "replay_heat": part["heat"], "source_duration": info.get("duration"), "fast": True},
                emit=emit, cancelled=cancelled, **_engine_args(params))
        except (smartclip.Cancelled, smartclip.NoAIError):
            raise                    # no AI: every other part would fail the same way
        except Exception as e:  # noqa: BLE001 — one weak part must not cost the others
            err = " ".join(str(e).split())[:300] or e.__class__.__name__
            failed.append({"part": i + 1, "start": part["start"], "end": part["end"], "error": err})
            emit(level="warn", stage="clip", message=f"part {i + 1} ({label}) failed: {err[:160]}")
    if cancelled():
        raise smartclip.Cancelled("stopped")
    if not parts:
        return None
    if not made:
        first = failed[0]["error"] if failed else "no clip came back"
        raise smartclip.EngineError(f"all {parts} part(s) of the most replayed moments failed — {first}")
    made.sort(key=lambda c: -(c.get("score") or 0))
    note = f" ({len(failed)} part(s) failed)" if failed else ""
    emit(level="success", stage="clip", progress=1.0,
         message=f"{len(made)} clip(s) from the most replayed moments — "
                 f"best score {max((c['score'] for c in made), default=0):.0f}{note}")
    return {"clips": [c["id"] for c in made], "count": len(made), "engine": "smart", "fast": True,
            "peaks": [a for w in wins for a in w["peaks"]], "parts": parts, "failed_parts": failed}


# ══════════════════════════════════════════════════════════════════════════
# JobType.CLIP handler
# ══════════════════════════════════════════════════════════════════════════
def run_clip_job(job_id: int, params: dict, emit, cancelled) -> dict:
    from . import smartclip, sources
    params = params or {}
    action = params.get("action", "fetch")
    if action != "fetch":
        raise ValueError(f"unsupported clip action {action!r} (this engine clips video links)")
    url = params.get("url") or ""
    if not url.startswith(("http://", "https://")):
        raise ValueError("no video link to clip")
    auto = params.get("auto", True) is not False
    if auto:
        ok, why = smartclip.available()
        if not ok:
            raise smartclip.EngineError(f"The smart clip engine cannot run here — {why}")
    if sources.platform_of(url) == "youtube" and not sources.js_runtime():
        emit(level="warn", stage="download",
             message="no JavaScript runtime (deno or node) on PATH — YouTube downloads may fail")

    emit(level="info", stage="download", message="Fetching the video…", progress=0.02)
    if auto and params.get("fast", True) is not False and settings.get("clip_fast_moments", True):
        fast = _fast_moments(params, emit, cancelled)
        if fast is not None:
            return fast
    limit_min = float(settings.get("clip_full_max_minutes", 240) or 240)
    got = sources.fetch(url, emit=emit, max_duration=limit_min * 60, cancelled=cancelled)
    src = got["path"]
    if not auto:
        emit(level="success", stage="download", message="Source downloaded", progress=1.0)
        return {"source_path": src, "info": got["info"]}
    if not Path(src).exists():
        raise ValueError("no source video to clip")
    emit(level="info", stage="clip", message="Finding the best moments…", progress=0.1)
    made = smartclip.auto_clips(src, count=params.get("count"), origin="url",
                                meta={"source_url": url}, emit=emit, cancelled=cancelled,
                                **_engine_args(params))
    emit(level="success", stage="clip",
         message=f"{len(made)} clip(s) ready — best score {max((c['score'] for c in made), default=0):.0f}",
         progress=1.0)
    return {"clips": [c["id"] for c in made], "count": len(made), "engine": "smart", "source_path": src}
