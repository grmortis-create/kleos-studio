"""Clip files on disk: versions, variants, caption files, features, editor media.

Layout below ``<KCE_DATA_DIR>/clips/clip_<id>/``::

    v<N>/captioned.mp4   the clip as posted (captions, title card, hook text)
    v<N>/clean.mp4       same cut and framing, nothing burned in (not for previews)
    v<N>/captions.srt|.vtt|.json   the burned-in words on the clip's clock
    v<N>/render.json     what the render did (window, kept ranges, words, shots, faces)
    v<N>/edit.json       the edit state this version was rendered from
    v<N>/features.json   measured features
    analysis.json        shots + faces seen by the layout analysis (source time)
    media/               editor proxy, waveform, filmstrip (per padded window)
    package_v<N>.zip     download bundle of version N

``Clip.out_path`` always points at the current version's ``captioned.mp4``
(clips made by engine 1.0 keep their single file as "version 0").
"""
from __future__ import annotations

import json
import logging
import math
import os
import re
import shutil
import subprocess
import threading
import zipfile
from datetime import datetime
from pathlib import Path

from ..config import CLIPS_DIR
from ..db import session_scope
from ..models import Clip
from . import captions as capfiles
from . import cuts, editor, features, ffmpeg

log = logging.getLogger("clipstore")

PAD_SEC = 15.0                # editor media cover the clip ± this
PROXY_HEIGHT = 480
WAVE_STEP = 0.02              # waveform: one peak per 20 ms
STRIP_TILE_W = 160
_LOCKS: dict[str, threading.Lock] = {}
_LOCKS_GUARD = threading.Lock()


def _lock(name: str) -> threading.Lock:
    with _LOCKS_GUARD:
        return _LOCKS.setdefault(name, threading.Lock())


def clip_dir(cid: int) -> Path:
    return CLIPS_DIR / f"clip_{cid}"


def version_dir(cid: int, vid: int) -> Path:
    return clip_dir(cid) / f"v{int(vid)}"


def get_clip(cid: int) -> dict | None:
    with session_scope() as s:
        c = s.get(Clip, cid)
        return c.model_dump() if c else None


def update_clip(cid: int, **fields) -> dict:
    """Set fields (``meta`` is merged key by key) and return the row."""
    with session_scope() as s:
        c = s.get(Clip, cid)
        if not c:
            raise KeyError(cid)
        meta = fields.pop("meta", None)
        for k, v in fields.items():
            setattr(c, k, v)
        if meta:
            c.meta = {**(c.meta or {}), **meta}
        c.updated_at = datetime.utcnow()
        s.add(c)
        s.flush()
        s.refresh(c)
        return c.model_dump()


def versions(clip: dict) -> list[dict]:
    out = list((clip.get("meta") or {}).get("versions") or [])
    if not out and clip.get("out_path") and Path(clip["out_path"]).is_file():
        out = [{"id": 0, "kind": "legacy", "preview": False, "created_at": clip.get("created_at"),
                "summary": "rendered by engine 1.0 (captioned only)", "variants": ["captioned"]}]
    return out


def new_version(cid: int) -> tuple[int, Path]:
    d = clip_dir(cid)
    d.mkdir(parents=True, exist_ok=True)
    with _lock(f"ver{cid}"):
        n = 1 + max([int(p.name[1:]) for p in d.glob("v*") if p.name[1:].isdigit()] or [0])
        vd = version_dir(cid, n)
        vd.mkdir(parents=True, exist_ok=False)
    return n, vd


def version_file(clip: dict, vid: int | None, name: str) -> Path | None:
    """A file of a version (``captioned.mp4``, ``clean.mp4``, ``captions.srt``…);
    vid None = the current version. Legacy clips only have their captioned file."""
    meta = clip.get("meta") or {}
    if vid is None:
        vid = meta.get("current_version")
    if vid in (None, 0):
        if name == "captioned.mp4" and clip.get("out_path") and Path(clip["out_path"]).is_file():
            return _inside(Path(clip["out_path"]))
        return None
    p = version_dir(clip["id"], int(vid)) / name
    return _inside(p) if p.is_file() else None


def _inside(p: Path) -> Path | None:
    p = p.resolve()
    try:
        p.relative_to(CLIPS_DIR.resolve())
    except ValueError:
        return None
    return p


# ── source media ───────────────────────────────────────────────────────────
def probe_source(path: str) -> dict:
    exe = ffmpeg.ffprobe_path()
    info = {"duration": 0.0, "width": 0, "height": 0, "fps": 30.0, "has_audio": False}
    if not exe or not Path(path).is_file():
        return info
    try:
        p = subprocess.run([exe, "-v", "error", "-show_entries",
                            "format=duration:stream=codec_type,width,height,avg_frame_rate", "-of", "json", path],
                           capture_output=True, text=True, timeout=60)
        data = json.loads(p.stdout or "{}")
    except Exception:  # noqa: BLE001
        return info
    info["duration"] = round(float((data.get("format") or {}).get("duration") or 0.0), 3)
    for st in data.get("streams") or []:
        if st.get("codec_type") == "video" and not info["width"]:
            info["width"], info["height"] = int(st.get("width") or 0), int(st.get("height") or 0)
            num, _, den = str(st.get("avg_frame_rate") or "30/1").partition("/")
            try:
                info["fps"] = round(float(num) / float(den or 1), 3) if float(den or 1) else 30.0
            except ValueError:
                pass
        if st.get("codec_type") == "audio":
            info["has_audio"] = True
    return info


def source_info(clip: dict) -> dict:
    meta = clip.get("meta") or {}
    cached = meta.get("source_media")
    if cached and cached.get("path") == clip.get("source_path") and cached.get("width"):
        return cached
    info = {**probe_source(clip.get("source_path") or ""), "path": clip.get("source_path")}
    if info["width"]:
        update_clip(clip["id"], meta={"source_media": info})
    return info


def ensure_source(clip: dict, *, emit=None, cancelled=None) -> str:
    """The full-resolution source of a clip; downloaded again (same yt-dlp
    path as the first time) when the file was removed."""
    src = clip.get("source_path") or ""
    if src and Path(src).is_file():
        return src
    meta = clip.get("meta") or {}
    url = meta.get("source_url")
    if not url:
        raise FileNotFoundError("the source video is gone and its link is unknown")
    from . import moments, sources
    if emit:
        emit(level="info", stage="download", message="Source video missing — downloading it again…")
    side = meta.get("source") or {}
    if meta.get("fast") and side.get("section_start") is not None:
        info = sources.probe(url)
        stem = re.sub(r"[^A-Za-z0-9_.-]+", "_", f"{info.get('platform', 'web')}_{info.get('id') or 'src'}")[:70]
        w = {"start": float(side["section_start"]), "end": float(side["section_end"]), "heat": 0, "peaks": []}
        part = moments._fetch_one(url, info, stem, w, cancelled)
        if not part:
            raise FileNotFoundError("the source part could not be downloaded again")
        new = part["path"]
    else:
        new = sources.fetch(url, emit=emit, cancelled=cancelled)["path"]
    update_clip(clip["id"], source_path=str(new))
    return str(new)


def transcript(clip: dict) -> dict:
    """The source's word-level transcript (cached by the clip job)."""
    from . import transcribe
    src = clip.get("source_path") or ""
    tr = transcribe.cached(src) if src else None
    if tr is None and src and Path(src).is_file():
        tr = transcribe.transcribe(src)
    tr = tr or {"words": [], "segments": [], "language": "", "duration": 0}
    return tr


def indexed_words(tr: dict) -> list[dict]:
    return [{"i": i, "word": w["word"], "start": float(w["start"]), "end": float(w["end"])}
            for i, w in enumerate(tr.get("words") or [])]


# ── analysis (shots, faces) ────────────────────────────────────────────────
def merge_analysis(cid: int, render: dict) -> dict:
    path = clip_dir(cid) / "analysis.json"
    try:
        old = json.loads(path.read_text("utf-8")) if path.is_file() else {}
    except ValueError:
        old = {}
    if render.get("manual") or not (render.get("faces") or render.get("shots")):
        return old
    win = render.get("window") or {}
    a, b = float(win.get("start", 0)), float(win.get("end", 0))
    faces = [f for f in old.get("faces") or [] if not (a <= f[0] <= b)] + list(render.get("faces") or [])
    shots = [s for s in old.get("shots") or [] if s["end"] <= a or s["start"] >= b] + [
        {k: s.get(k) for k in ("start", "end", "layout", "source", "people", "cam_box", "screen_box",
                               "content_box", "views")} for s in render.get("shots") or []]
    ranges = sorted([r for r in old.get("ranges") or [] if r[1] <= a or r[0] >= b] + [[a, b]])
    data = {"ranges": ranges, "faces": sorted(faces, key=lambda f: f[0]),
            "shots": sorted(shots, key=lambda s: s["start"])}
    path.write_text(json.dumps(data, separators=(",", ":")), "utf-8")
    return data


def analysis(cid: int) -> dict:
    path = clip_dir(cid) / "analysis.json"
    try:
        return json.loads(path.read_text("utf-8")) if path.is_file() else {}
    except ValueError:
        return {}


def suggested_tracks(info: dict, ana: dict, start: float, end: float) -> dict:
    """Editable starting crops for the UI from what the analysis saw: a 9:16
    track following the shots' single-panel crops, and a split pair."""
    W, H = info.get("width") or 1920, info.get("height") or 1080
    single = []
    for shot in ana.get("shots") or []:
        if shot["end"] < start or shot["start"] > end:
            continue
        for v in shot.get("views") or []:
            panels = v.get("panels") or []
            t = float(v["t"])
            if not (start - 0.5 <= t <= end + 0.5):
                continue
            if len(panels) == 1 and abs((panels[0][2] * W) / max(1e-6, panels[0][3] * H) - 9 / 16) < 0.03:
                box = panels[0]
            else:
                people = shot.get("people") or []
                p = max(people, key=lambda b: b[2] * b[3]) if people else None
                box = editor.center_box(W, H, p[0] + p[2] / 2 if p else 0.5, 0.5)
            single.append({"t": round(t, 3), "x": round(box[0], 5), "y": round(box[1], 5), "w": round(box[2], 5),
                           "h": round(box[3], 5), "ease": "ease_in_out"})
    single.sort(key=lambda k: k["t"])
    dedup = []
    for k in single:
        if dedup and k["t"] - dedup[-1]["t"] < 0.05:
            continue
        dedup.append(k)
    if not dedup:
        b = editor.center_box(W, H)
        dedup = [{"t": round(start, 3), "x": round(b[0], 5), "y": round(b[1], 5), "w": round(b[2], 5),
                  "h": round(b[3], 5), "ease": "hold"}]
    people = next((s.get("people") for s in ana.get("shots") or [] if len(s.get("people") or []) >= 2), None)
    split = editor.default_split(W, H, people)
    for tr in split:
        tr[0]["t"] = round(start, 3)
    return {"single": dedup[:editor.MAX_KEYFRAMES], "split": split}


# ── caption files ──────────────────────────────────────────────────────────
def write_caption_files(vd: Path, render: dict, src_words: list[dict]) -> dict:
    words = [dict(w) for w in render.get("words") or []]
    tm = editor.TimeMap([tuple(k) for k in render.get("keeps") or []], render.get("speed") or 1.0)
    starts = sorted(((w["start"], w["i"]) for w in src_words), key=lambda x: x[0])
    import bisect
    keys = [s for s, _ in starts]
    for w in words:
        if not tm.keeps:
            break
        src = tm.to_source(float(w["start"]))
        w["src_start"] = round(src, 3)
        j = bisect.bisect_left(keys, src - 0.06)
        if j < len(keys) and abs(keys[j] - src) <= 0.06:
            w["i"] = starts[j][1]
    duration = float(render.get("duration") or (words[-1]["end"] if words else 0))
    cues = capfiles.build_cues(words, duration=duration)
    cy = render.get("caption_y")
    (vd / "captions.srt").write_text(capfiles.to_srt(cues), "utf-8")
    (vd / "captions.vtt").write_text(capfiles.to_vtt(cues, line_pct=None if cy is None else 100 * float(cy)), "utf-8")
    (vd / "captions.json").write_text(capfiles.to_json(words, cues, duration=duration,
                                                       speed=render.get("speed") or 1.0,
                                                       captions_burned=bool(render.get("captions_burned"))),
                                      "utf-8")
    return {"cues": len(cues), "words": len(words)}


# ── features ───────────────────────────────────────────────────────────────
def compute_features(clip: dict, vd: Path, render: dict, src_words: list[dict], state: dict) -> dict:
    duration = float(render.get("duration") or 0) or ffmpeg.media_duration(str(vd / "captioned.mp4"))
    words = render.get("words") or []
    keeps = [tuple(k) for k in render.get("keeps") or []]
    tm = editor.TimeMap(keeps, render.get("speed") or 1.0)
    kept_src = [w for w in src_words if any(min(b, w["end"]) - max(a, w["start"]) > 0 for a, b in keeps)]
    speech = sum(max(0.0, min(b, w["end"]) - max(a, w["start"])) for w in kept_src for a, b in keeps) / tm.speed
    last_src_end = max((w["end"] for w in kept_src), default=None)
    nxt = min((w["start"] for w in src_words if last_src_end is not None and w["start"] >= last_src_end - 1e-3
               and w["end"] > last_src_end + 1e-3), default=None)
    gap = (nxt - last_src_end) if (nxt is not None and last_src_end is not None) else None
    feats = features.word_features(words, duration, next_source_gap=gap, speech_sec=speech,
                                   captioned=bool(render.get("captions_burned")))
    target = vd / "clean.mp4" if (vd / "clean.mp4").is_file() else vd / "captioned.mp4"
    feats.update(features.measure(str(target), duration))
    if "silence_ratio" not in feats:                     # no FFmpeg numbers: word gaps instead
        feats["silence_ratio"] = feats.get("speech_gap_ratio")
        feats["longest_silence_sec"] = feats.get("longest_gap_sec")
        feats["silence_source"] = "words"
    else:
        feats["silence_source"] = "ffmpeg"
    if not feats.get("scene_cuts") and render.get("shots"):
        feats["scene_cuts_from_shots"] = max(0, len(render["shots"]) - 1)
    feats["edit_cuts"] = max(0, len(keeps) - 1)
    fm = render.get("face_metrics") or {}
    feats["face_coverage"] = fm.get("coverage")
    feats["face_size"] = fm.get("size")
    feats["face_center_offset"] = fm.get("center_offset")
    meta = clip.get("meta") or {}
    win = (float(meta.get("offset") or 0) + float(state["start_sec"]), float(meta.get("offset") or 0) + float(state["end_sec"]))
    peaks = replay_peaks(clip)
    if peaks is None:
        feats["replay_peak_overlap"] = None
        feats["replay_peaks_in_clip"] = []
    else:
        feats["replay_peak_overlap"], feats["replay_peaks_in_clip"] = cuts.replay_overlap(win, peaks)
    frame_sim = features.frame_similarity(str(target))
    feats["loop_frame_similarity"] = frame_sim
    feats["loop_hint"] = features.loop_hint(feats.get("loop_word_similarity") or 0.0, frame_sim)
    planner = meta.get("planner") or {}
    feats["virality_score"] = clip.get("score")
    feats["virality_reason"] = planner.get("reason") or None
    feats["planner_scores"] = planner.get("scores") or None
    feats["speed"] = render.get("speed") or 1.0
    return feats


def replay_peaks(clip: dict) -> list[float] | None:
    """"Most replayed" peaks of the source video (full-video seconds), or None."""
    meta = clip.get("meta") or {}
    if meta.get("replay_peaks"):
        return [float(p) for p in meta["replay_peaks"]]
    info = meta.get("source") or {}
    if info.get("heatmap") and info.get("duration"):
        from . import moments
        found = moments.peaks(info["heatmap"], float(info["duration"]), count=8, min_gap=30)
        return [p["at"] for p in found]
    return None


# ── finalize a render into a version ───────────────────────────────────────
def finalize(cid: int, vid: int, vd: Path, *, captioned: str, clean: str | None, sidecar: str | None,
             state: dict, kind: str, summary: str, preview: bool = False, make_current: bool = True,
             extra_meta: dict | None = None, cancelled=None) -> dict:
    """Move a finished render into version ``vid`` and (unless it is a
    preview) write its caption files and features and make it current."""
    shutil.move(captioned, vd / "captioned.mp4")
    if clean and Path(clean).is_file():
        shutil.move(clean, vd / "clean.mp4")
    render = {}
    if sidecar and Path(sidecar).is_file():
        shutil.move(sidecar, vd / "render.json")
        try:
            render = json.loads((vd / "render.json").read_text("utf-8"))
        except ValueError:
            render = {}
    (vd / "edit.json").write_text(json.dumps(state, ensure_ascii=False), "utf-8")
    clip = get_clip(cid) or {}
    tr = transcript(clip)
    src_words = indexed_words(tr)
    if render.get("words") is not None:
        write_caption_files(vd, render, src_words)
    if extra_meta:
        clip = update_clip(cid, meta=extra_meta)
    feats = None
    if not preview and not (cancelled and cancelled()):
        try:
            feats = compute_features(clip, vd, render, src_words, state)
            (vd / "features.json").write_text(json.dumps(feats, ensure_ascii=False), "utf-8")
        except Exception as e:  # noqa: BLE001 — features never cost the clip
            log.warning("features failed for clip %s v%s: %s", cid, vid, e)
    if render and not preview:
        merge_analysis(cid, render)
    duration = float(render.get("duration") or 0) or ffmpeg.media_duration(str(vd / "captioned.mp4"))
    entry = {"id": vid, "kind": kind, "preview": preview, "created_at": datetime.utcnow().isoformat() + "Z",
             "summary": summary, "duration_sec": round(duration, 2),
             "variants": ["captioned"] + (["clean"] if (vd / "clean.mp4").is_file() else []),
             "window": [state["start_sec"], state["end_sec"]],
             "size_bytes": {n: (vd / n).stat().st_size for n in ("captioned.mp4", "clean.mp4") if (vd / n).is_file()}}
    with session_scope() as s:
        c = s.get(Clip, cid)
        meta = dict(c.meta or {})
        meta["versions"] = [v for v in meta.get("versions") or [] if v.get("id") != vid] + [entry]
        if make_current and not preview:
            from . import transcribe
            meta.update({"current_version": vid, "edit": state, "seconds": round(duration, 1)})
            if feats is not None:
                meta["features"] = feats
            c.out_path = str(vd / "captioned.mp4")
            c.start_sec, c.end_sec = state["start_sec"], state["end_sec"]
            c.words = transcribe.words_in(tr.get("words") or [], state["start_sec"], state["end_sec"])
            c.status = "ready"
            tc = state.get("title_card") or {}
            c.options = {**(c.options or {}), "caption_preset": (state.get("captions") or {}).get("preset"),
                         "title_card": bool(tc.get("enabled")), "layout": state.get("layout"),
                         "captions": bool((state.get("captions") or {}).get("enabled"))}
            if render.get("layout_type"):
                meta["engine"] = {**(meta.get("engine") or {}), "layout_type": render.get("layout_type"),
                                  "render_fallback": render.get("render_fallback")}
        c.meta = meta
        c.updated_at = datetime.utcnow()
        s.add(c)
    return {"version": vid, "preview": preview, "duration_sec": round(duration, 2), "features": feats}


def delete_clip_files(cid: int) -> None:
    shutil.rmtree(clip_dir(cid), ignore_errors=True)


# ── package ────────────────────────────────────────────────────────────────
def package(clip: dict) -> Path:
    vid = (clip.get("meta") or {}).get("current_version")
    if not vid:
        raise FileNotFoundError("this clip has no versioned render (made by engine 1.0)")
    vd = version_dir(clip["id"], vid)
    out = clip_dir(clip["id"]) / f"package_v{vid}.zip"
    with _lock(f"pkg{clip['id']}"):
        if out.is_file():
            return out
        thumb = vd / "thumb.jpg"
        if not thumb.is_file():
            for at in ("1.0", "0"):
                try:
                    ffmpeg.run(["-ss", at, "-i", str(vd / "captioned.mp4"), "-frames:v", "1", "-q:v", "3", str(thumb)],
                               timeout=60)
                    break
                except Exception:  # noqa: BLE001
                    continue
        tmp = out.with_suffix(".tmp")
        with zipfile.ZipFile(tmp, "w") as z:
            for name in ("captioned.mp4", "clean.mp4"):
                if (vd / name).is_file():
                    z.write(vd / name, name, compress_type=zipfile.ZIP_STORED)
            for name in ("captions.srt", "captions.vtt"):
                if (vd / name).is_file():
                    z.write(vd / name, name, compress_type=zipfile.ZIP_DEFLATED)
            if thumb.is_file():
                z.write(thumb, "thumb.jpg", compress_type=zipfile.ZIP_STORED)
            z.writestr("metadata.txt", metadata_text(clip), compress_type=zipfile.ZIP_DEFLATED)
        os.replace(tmp, out)
    return out


def metadata_text(clip: dict) -> str:
    meta = clip.get("meta") or {}
    src = meta.get("source") or {}
    tags = [("#" + str(t).lstrip("#").replace(" ", "")) for t in clip.get("hashtags") or [] if str(t).strip()]
    lines = ["Title:", clip.get("title") or "", "", "Description:", clip.get("caption") or "", "",
             "Hashtags:", " ".join(tags), ""]
    credit = src.get("creator") or src.get("uploader")
    if credit or meta.get("source_url"):
        lines += ["Source:", f"{credit or ''} {meta.get('source_url') or ''}".strip(), ""]
    off = float(meta.get("offset") or 0)
    lines += [f"Clip: {off + float(clip.get('start_sec') or 0):.2f}s - {off + float(clip.get('end_sec') or 0):.2f}s "
              f"of the source video", ""]
    return "\n".join(lines)


# ── editor media: proxy, waveform, filmstrip ───────────────────────────────
def media_window(clip: dict, info: dict) -> tuple[float, float]:
    """The padded window the editor media cover (clip ± PAD_SEC, reused while
    the clip stays well inside it)."""
    st = (clip.get("meta") or {}).get("edit") or {}
    a = float(st.get("start_sec", clip.get("start_sec") or 0))
    b = float(st.get("end_sec", clip.get("end_sec") or 0))
    dur = float(info.get("duration") or b + PAD_SEC)
    old = (clip.get("meta") or {}).get("media_window")
    if old and old[0] <= max(0.0, a - 3) + 1e-6 and old[1] >= min(dur, b + 3) - 1e-6:
        return float(old[0]), float(old[1])
    win = (round(max(0.0, a - PAD_SEC), 3), round(min(dur, b + PAD_SEC), 3))
    update_clip(clip["id"], meta={"media_window": list(win)})
    return win


def _media_path(cid: int, kind: str, win: tuple[float, float], ext: str) -> Path:
    d = clip_dir(cid) / "media"
    d.mkdir(parents=True, exist_ok=True)
    return d / f"{kind}_{int(win[0] * 1000)}_{int(win[1] * 1000)}.{ext}"


def _x264() -> bool:
    try:
        p = subprocess.run([ffmpeg.ffmpeg_path() or "ffmpeg", "-hide_banner", "-encoders"], capture_output=True,
                           text=True, timeout=20)
        return "libx264" in (p.stdout or "")
    except Exception:  # noqa: BLE001
        return False


def proxy(clip: dict) -> tuple[Path, tuple[float, float]]:
    """480p H.264 + AAC of the padded window (keyframe every 0.5 s for scrubbing)."""
    info = source_info(clip)
    win = media_window(clip, info)
    out = _media_path(clip["id"], "proxy", win, "mp4")
    with _lock(f"proxy{clip['id']}"):
        if out.is_file():
            return out, win
        src = ensure_source(clip)
        codec = (["-c:v", "libx264", "-preset", "veryfast", "-crf", "28"] if _x264()
                 else ["-c:v", "libopenh264", "-b:v", "1M"])
        fps = info.get("fps") or 30
        tmp = out.with_suffix(".part.mp4")
        ffmpeg.run(["-ss", f"{win[0]:.3f}", "-t", f"{win[1] - win[0]:.3f}", "-i", src,
                    "-map", "0:v:0", "-map", "0:a:0?", "-vf", f"scale=-2:{PROXY_HEIGHT},setsar=1",
                    *codec, "-g", str(max(1, round(float(fps) / 2))), "-pix_fmt", "yuv420p",
                    "-c:a", "aac", "-b:a", "96k", "-ac", "2", "-movflags", "+faststart", str(tmp)], timeout=1800)
        os.replace(tmp, out)
    return out, win


def waveform(clip: dict) -> dict:
    info = source_info(clip)
    win = media_window(clip, info)
    out = _media_path(clip["id"], "wave", win, "json")
    with _lock(f"wave{clip['id']}"):
        if out.is_file():
            return json.loads(out.read_text("utf-8"))
        src = ensure_source(clip)
        rate = 8000
        exe = ffmpeg.ffmpeg_path() or "ffmpeg"
        p = subprocess.run([exe, "-hide_banner", "-nostdin", "-v", "error", "-ss", f"{win[0]:.3f}",
                            "-t", f"{win[1] - win[0]:.3f}", "-i", src, "-vn", "-ac", "1", "-ar", str(rate),
                            "-f", "s16le", "-"], capture_output=True, timeout=600)
        import array
        samples = array.array("h")
        raw = p.stdout or b""
        samples.frombytes(raw[: len(raw) // 2 * 2])
        step = int(rate * WAVE_STEP)
        peaks = []
        for i in range(0, len(samples), step):
            chunk = samples[i:i + step]
            peaks.append(round(max(abs(min(chunk)), abs(max(chunk))) / 32768, 3) if chunk else 0.0)
        data = {"start_sec": win[0], "end_sec": win[1], "interval_sec": WAVE_STEP, "count": len(peaks),
                "peaks": peaks}
        out.write_text(json.dumps(data, separators=(",", ":")), "utf-8")
        return data


def filmstrip_layout(info: dict, win: tuple[float, float]) -> dict:
    dur = max(0.1, win[1] - win[0])
    n = int(max(20, min(40, round(dur / 3))))
    cols = 10
    rows = math.ceil(n / cols)
    W, H = info.get("width") or 16, info.get("height") or 9
    th = max(2, int(round(STRIP_TILE_W * H / W / 2)) * 2)
    step = dur / n
    return {"count": n, "columns": cols, "rows": rows, "tile_width": STRIP_TILE_W, "tile_height": th,
            "times": [round(win[0] + k * step, 3) for k in range(n)], "start_sec": win[0], "end_sec": win[1]}


def filmstrip(clip: dict) -> Path:
    info = source_info(clip)
    win = media_window(clip, info)
    lay = filmstrip_layout(info, win)
    out = _media_path(clip["id"], "strip", win, "jpg")
    with _lock(f"strip{clip['id']}"):
        if out.is_file():
            return out
        src = ensure_source(clip)
        dur = win[1] - win[0]
        ffmpeg.run(["-ss", f"{win[0]:.3f}", "-t", f"{dur:.3f}", "-i", src, "-an",
                    "-vf", f"fps={lay['count']}/{dur:.3f}:round=near,scale={lay['tile_width']}:{lay['tile_height']},"
                           f"tile={lay['columns']}x{lay['rows']}",
                    "-frames:v", "1", "-q:v", "4", str(out)], timeout=600)
    return out
