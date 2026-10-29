"""Clip endpoints: engine status, clip a link, list / read clips, stream files,
and the editor API (project, re-render, versions, variants, caption files)."""
from __future__ import annotations

from pathlib import Path

from fastapi import APIRouter, HTTPException, Request
from fastapi.responses import FileResponse, JSONResponse
from sqlmodel import select

from ..config import CLIPS_DIR, settings
from ..db import session_scope
from ..jobs import manager
from ..models import Clip, JobType, dump
from ..services import ffmpeg

router = APIRouter(prefix="/api")

_PASS_THROUGH = ("count", "ranges", "aspect", "layout", "pacing", "caption_preset", "title_card",
                 "clip_request", "keyterms")
_VARIANTS = {"captioned": "captioned.mp4", "clean": "clean.mp4"}
_CAPTION_TYPES = {"srt": "application/x-subrip; charset=utf-8", "vtt": "text/vtt; charset=utf-8",
                  "json": "application/json"}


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


def _clip(cid: int) -> dict:
    with session_scope() as s:
        c = s.get(Clip, cid)
        if not c:
            raise HTTPException(404, "clip not found")
        return c.model_dump()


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


def _variant(variant: str | None) -> str:
    v = (variant or "captioned").lower()
    if v not in _VARIANTS:
        raise HTTPException(400, {"error": "variant must be captioned or clean", "field": "variant"})
    return v


def _version_file(cid: int, vid: int | None, name: str, what: str) -> Path:
    from ..services import clipstore
    clip = _clip(cid)
    if vid is not None and not any(v.get("id") == vid for v in clipstore.versions(clip)):
        raise HTTPException(404, "version not found")
    p = clipstore.version_file(clip, vid, name)
    if p is None:
        raise HTTPException(404, f"no {what} for this clip version (rendered by engine 1.0, or a preview)")
    return p


@router.get("/clips/{cid}")
def get_clip(cid: int):
    with session_scope() as s:
        c = s.get(Clip, cid)
        if not c:
            raise HTTPException(404, "clip not found")
        return dump(c)


@router.get("/clips/{cid}/file")
def clip_file(cid: int, variant: str | None = None):
    """The current version: ``variant=captioned`` (default, as posted) or ``clean``."""
    v = _variant(variant)
    if v == "captioned":
        path = _rendered(cid)
    else:
        path = _version_file(cid, None, _VARIANTS[v], "clean variant")
    return FileResponse(path, media_type="video/mp4", filename=f"clip_{cid}_{v}.mp4")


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


@router.get("/clips/{cid}/frame.jpg")
def clip_frame(cid: int, t: float = 0.0, variant: str | None = None, width: int = 540):
    """One frame of the current version at ``t`` seconds (for the AI review)."""
    v = _variant(variant)
    path = _rendered(cid) if v == "captioned" else _version_file(cid, None, _VARIANTS[v], "clean variant")
    t = max(0.0, min(float(t), max(0.0, ffmpeg.media_duration(str(path)) - 0.05)))
    width = max(160, min(int(width), 1080))
    out = path.parent / f"frame_{v}_{int(round(t * 1000))}_{width}.jpg"
    if not out.exists() or out.stat().st_mtime < path.stat().st_mtime:
        try:
            ffmpeg.run(["-ss", f"{t:.3f}", "-i", str(path), "-frames:v", "1", "-vf", f"scale={width}:-2",
                        "-q:v", "3", str(out)], timeout=60)
        except Exception as e:  # noqa: BLE001
            raise HTTPException(500, f"frame: {e}") from e
    if not out.exists():
        raise HTTPException(404, "no frame at that time")
    return FileResponse(out, media_type="image/jpeg")


# ── editor API ─────────────────────────────────────────────────────────────
@router.get("/clips/{cid}/captions.{ext}")
def clip_captions(cid: int, ext: str):
    """Caption files of the current version (clip-relative times)."""
    if ext not in _CAPTION_TYPES:
        raise HTTPException(404, "captions come as .srt, .vtt or .json")
    path = _version_file(cid, None, f"captions.{ext}", "caption file")
    return FileResponse(path, media_type=_CAPTION_TYPES[ext], filename=f"clip_{cid}.{ext}")


@router.get("/clips/{cid}/package.zip")
def clip_package(cid: int):
    """captioned.mp4, clean.mp4, captions.srt, captions.vtt, metadata.txt, thumb.jpg."""
    from ..services import clipstore
    clip = _clip(cid)
    try:
        path = clipstore.package(clip)
    except FileNotFoundError as e:
        raise HTTPException(404, str(e))
    return FileResponse(path, media_type="application/zip", filename=f"clip_{cid}.zip")


@router.get("/clips/{cid}/features")
def clip_features(cid: int):
    feats = (_clip(cid).get("meta") or {}).get("features")
    if not feats:
        raise HTTPException(404, "no features for this clip (rendered by engine 1.0)")
    return feats


@router.get("/clips/{cid}/versions")
def clip_versions(cid: int):
    from ..services import clipstore
    clip = _clip(cid)
    cur = (clip.get("meta") or {}).get("current_version")
    return {"current": cur if cur is not None else (0 if clip.get("out_path") else None),
            "versions": clipstore.versions(clip)}


@router.get("/clips/{cid}/versions/{vid}/file")
def clip_version_file(cid: int, vid: int, variant: str | None = None):
    v = _variant(variant)
    path = _version_file(cid, vid, _VARIANTS[v], f"{v} file")
    return FileResponse(path, media_type="video/mp4", filename=f"clip_{cid}_v{vid}_{v}.mp4")


@router.get("/clips/{cid}/versions/{vid}/captions.{ext}")
def clip_version_captions(cid: int, vid: int, ext: str):
    if ext not in _CAPTION_TYPES:
        raise HTTPException(404, "captions come as .srt, .vtt or .json")
    path = _version_file(cid, vid, f"captions.{ext}", "caption file")
    return FileResponse(path, media_type=_CAPTION_TYPES[ext], filename=f"clip_{cid}_v{vid}.{ext}")


@router.get("/clips/{cid}/source.mp4")
def clip_source_proxy(cid: int):
    """480p preview of the padded source window (clip ± 15 s; made on first
    request, cached). ``/project`` says which source seconds it covers."""
    from ..services import clipstore
    clip = _clip(cid)
    try:
        path, _win = clipstore.proxy(clip)
    except FileNotFoundError as e:
        raise HTTPException(404, str(e))
    except ffmpeg.FFmpegError as e:
        raise HTTPException(500, f"proxy failed: {str(e)[:300]}")
    return FileResponse(path, media_type="video/mp4")


@router.get("/clips/{cid}/waveform.json")
def clip_waveform(cid: int):
    from ..services import clipstore
    try:
        return clipstore.waveform(_clip(cid))
    except FileNotFoundError as e:
        raise HTTPException(404, str(e))


@router.get("/clips/{cid}/filmstrip.jpg")
def clip_filmstrip(cid: int):
    from ..services import clipstore
    try:
        path = clipstore.filmstrip(_clip(cid))
    except FileNotFoundError as e:
        raise HTTPException(404, str(e))
    except ffmpeg.FFmpegError as e:
        raise HTTPException(500, f"filmstrip failed: {str(e)[:300]}")
    return FileResponse(path, media_type="image/jpeg")


def _current_state(clip: dict, ctx: dict) -> dict:
    from ..services import editor
    st = (clip.get("meta") or {}).get("edit")
    if st:
        return st
    st = editor.default_state(clip, preset=settings.get("clip_caption_preset", "pop"),
                              title_card=bool(settings.get("clip_title_card", True)))
    try:      # a clip of engine 1.0: rebuild its pacing cuts from the transcript
        return editor.apply_edit(st, {"remove_fillers": st["remove_fillers"],
                                      "tighten_silences": st["tighten_silences"]["enabled"]}, ctx)
    except editor.EditError:
        return st


@router.get("/clips/{cid}/project")
def clip_project(cid: int):
    """Everything an editor UI needs for one clip (see README → Editor API)."""
    from ..services import clipstore, editor, smartclip
    clip = _clip(cid)
    meta = clip.get("meta") or {}
    info = clipstore.source_info(clip)
    ctx = smartclip.edit_context(clip)
    state = _current_state(clip, ctx)
    win = clipstore.media_window({**clip, "meta": {**meta, "edit": state}}, info)
    words = [w for w in ctx["words"] if w["end"] > win[0] and w["start"] < win[1]]
    tr = clipstore.transcript(clip)
    segs = [{"start": s["start"], "end": s["end"], "text": s["text"]} for s in tr.get("segments") or []
            if s["end"] > win[0] and s["start"] < win[1]]
    fillers = [w for w in words if editor.is_filler(w["word"])]
    spoken = [w for w in words if not editor.is_filler(w["word"])]
    silences = [{"start": round(p["end"], 3), "end": round(n["start"], 3), "duration": round(n["start"] - p["end"], 3)}
                for p, n in zip(spoken, spoken[1:]) if n["start"] - p["end"] >= 0.4]
    tm = editor.TimeMap(editor.keeps(state), state.get("speed") or 1.0)
    edits = (state.get("captions") or {}).get("word_edits") or {}
    out_words = editor.output_words(state, ctx["words"])
    for w in out_words:
        w["edited"] = str(w.get("i")) in edits
    ana = clipstore.analysis(cid)
    a, b = win
    proxy_files = list((clipstore.clip_dir(cid) / "media").glob(f"proxy_{int(a * 1000)}_{int(b * 1000)}.mp4"))
    cur = meta.get("current_version")
    return {
        "clip": {k: clip.get(k) for k in ("id", "title", "caption", "hashtags", "score", "status", "aspect",
                                          "start_sec", "end_sec")} | {"current_version": cur},
        "source": {"duration": info.get("duration"), "width": info.get("width"), "height": info.get("height"),
                   "fps": info.get("fps"), "has_audio": info.get("has_audio"),
                   "available": bool(clip.get("source_path") and Path(clip["source_path"]).is_file()),
                   "url": meta.get("source_url"), "offset_sec": float(meta.get("offset") or 0),
                   "kind": meta.get("source_path_kind") or ("part" if meta.get("fast") else "full")},
        "proxy": {"url": f"/api/clips/{cid}/source.mp4", "start_sec": a, "end_sec": b, "height": clipstore.PROXY_HEIGHT,
                  "ready": bool(proxy_files), "note": "proxy time 0 = source second start_sec"},
        "edit": state,
        "edit_map": {"keeps": tm.table(), "speed": tm.speed, "duration_sec": round(tm.duration, 3)},
        "transcript": {"start_sec": a, "end_sec": b, "language": tr.get("language"), "segments": segs,
                       "words": words},
        "fillers": fillers,
        "silences": silences,
        "captions": {"words": out_words, "edits": edits},
        "analysis": {"ranges": ana.get("ranges") or [], "shots": ana.get("shots") or [],
                     "faces": [f for f in ana.get("faces") or [] if a <= f[0] <= b]},
        "suggested": clipstore.suggested_tracks(info, ana, state["start_sec"], state["end_sec"]),
        "caption_presets": smartclip.caption_presets(with_style=True),
        "layouts": [{"id": "auto", "name": "Smart", "description": "The analyzer picks per shot (faces, splits, screens)."},
                    {"id": "single", "name": "Single", "description": "One 9:16 crop: your keyframes, or face tracking without them."},
                    {"id": "split", "name": "Split", "description": "Two 9:8 crops stacked top/bottom, each with keyframes."},
                    {"id": "fit", "name": "Fit", "description": "The whole frame over a blurred copy of itself."}],
        "eases": list(editor.EASES),
        "versions": clipstore.versions(clip),
        "features": meta.get("features"),
        "cut": meta.get("cut"),
        "waveform": {"url": f"/api/clips/{cid}/waveform.json", "interval_sec": clipstore.WAVE_STEP},
        "filmstrip": {"url": f"/api/clips/{cid}/filmstrip.jpg", **clipstore.filmstrip_layout(info, win)},
        "limits": {"min_duration_sec": editor.MIN_DURATION, "max_duration_sec": editor.MAX_DURATION,
                   "min_output_sec": editor.MIN_OUTPUT, "speed": list(editor.SPEED_RANGE),
                   "caption_scale": list(editor.SCALE_RANGE), "max_words_per_line": [1, 5],
                   "max_pause_sec": list(editor.PAUSE_RANGE), "max_keyframes": editor.MAX_KEYFRAMES,
                   "title_chars": editor.MAX_TITLE, "hook_chars": editor.MAX_HOOK,
                   "word_chars": editor.MAX_WORD_TEXT, "single_box_aspect": round(editor.OUT_W / editor.OUT_H, 5),
                   "split_box_aspect": round(editor.OUT_W / editor.SPLIT_PANEL_H, 5),
                   "aspect_tolerance": editor.ASPECT_TOLERANCE},
    }


@router.post("/clips/{cid}/render")
async def clip_render(cid: int, request: Request):
    """Render an edit of this clip as a new version. Body: any subset of the
    edit state (see README → Editor API) plus ``preview`` (bool). A bad value
    answers 400 ``{"detail": {"error", "field"}}``."""
    import asyncio

    from ..services import editor, smartclip
    try:
        body = await request.json()
    except ValueError:
        return JSONResponse({"detail": {"error": "body must be JSON", "field": "body"}}, status_code=400)
    if not isinstance(body, dict):
        return JSONResponse({"detail": {"error": "body must be a JSON object", "field": "body"}}, status_code=400)
    preview = body.get("preview", False)
    if type(preview) is not bool:
        return JSONResponse({"detail": {"error": "preview: must be true or false", "field": "preview"}}, status_code=400)

    def prepare():
        clip = _clip(cid)
        if clip.get("status") == "rendering" and not (clip.get("meta") or {}).get("edit"):
            raise HTTPException(409, "this clip is still being made")
        ctx = smartclip.edit_context(clip)
        state = _current_state(clip, ctx)
        new = editor.apply_edit(state, {k: v for k, v in body.items() if k != "preview"}, ctx)
        if (clip.get("aspect") or "9:16") != "9:16" and (new.get("layout") != "auto"):
            raise editor.EditError("layout", "crop layouts need a 9:16 clip")
        return state, new

    try:
        state, new = await asyncio.to_thread(prepare)
    except editor.EditError as e:
        return JSONResponse({"detail": {"error": str(e), "field": e.field}}, status_code=400)
    summary = editor.summary(state, new)
    jid = manager.submit(JobType.RENDER, title=f"{'Preview' if preview else 'Render'} clip {cid}",
                         params={"action": "edit", "clip_id": cid, "edit": new, "preview": preview,
                                 "summary": summary})
    return {"job_id": jid, "clip_id": cid, "preview": preview, "summary": summary,
            "duration_sec": round(editor.output_duration(new), 3)}
