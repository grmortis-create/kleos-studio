"""Smart clips — the BridgeClip engine, driven from the studio.

The engine (vendored under ``app/vendor/clip_engine``, MIT) is what makes a cut
look edited instead of chopped:

* **complete moments** — an LLM reads the whole transcript with the engine's
  rubric (hook, setup → payoff, no dangling references) and the edges snap to
  real sentence starts/ends;
* **smart 9:16 framing** — local face tracking per shot: speaker close-up,
  two-person split, screen + webcam, or whole frame when nothing fits;
* **pro captions** — 13 layered caption styles that stay off faces;
* **tight pacing** — dead air and filler words cut, laughter protected.

It runs in a worker process (:mod:`app.services.engine_worker`) so "Stop" can
kill FFmpeg too (the worker's whole process tree on Windows, its process group
elsewhere). Transcription happens HERE first (GPU when available, cached), so
the worker only reads the cache.
"""
from __future__ import annotations

import json
import logging
import os
import queue
import random
import shutil
import signal
import subprocess
import sys
import threading
import time
from pathlib import Path
from typing import Callable

from ..config import CLIPS_DIR, ENGINE_DIR, LOGS_DIR, ROOT, settings
from ..db import session_scope
from ..models import Clip

log = logging.getLogger("smartclip")

VENDOR = ROOT / "app" / "vendor"

DEFAULT_PRESET = "pop"

# The message Kleos shows when the LLM chain had nobody to answer.
NO_AI_MESSAGE = "No AI answered: set up an AI provider in Kleos → AI hub"


class EngineError(RuntimeError):
    pass


class Cancelled(EngineError):
    pass


class NoAIError(EngineError):
    """No LLM in the chain answered (planning cannot run without one)."""


# ── availability + catalogue ───────────────────────────────────────────────
def missing() -> list[str]:
    """What the smart engine still needs here ([] = ready)."""
    out: list[str] = []
    if not (VENDOR / "clip_engine").is_dir():
        out.append("the clip engine source (app/vendor/clip_engine)")
    if not shutil.which("ffmpeg"):
        out.append("ffmpeg (not found on PATH)")
    if not shutil.which("ffprobe"):
        out.append("ffprobe (not found on PATH)")
    for mod, pkg in (("cv2", "opencv-python"), ("pydantic_settings", "pydantic-settings"),
                     ("faster_whisper", "faster-whisper"), ("yt_dlp", "yt-dlp")):
        try:
            __import__(mod)
        except Exception as e:  # noqa: BLE001
            out.append(f"python package {mod} ({pkg}: {e.__class__.__name__})")
    return out


def available() -> tuple[bool, str]:
    """Can the smart engine run here? (False, reason) names the missing piece(s)."""
    miss = missing()
    if miss:
        return False, "missing: " + "; ".join(miss)
    return True, ""


def _vendor_on_path() -> None:
    if str(VENDOR) not in sys.path:
        sys.path.insert(0, str(VENDOR))


def caption_presets(with_style: bool = False) -> list[dict]:
    """The engine's caption styles for the style picker ([] if unavailable).
    ``with_style`` adds each preset's CaptionStyle values (font, size, colours,
    words per line…) so an editor can draw a matching live preview."""
    try:
        _vendor_on_path()
        os.environ.setdefault("BRIDGECLIP_WORK_ROOT", str(ENGINE_DIR / "work"))
        from clip_engine.config import get_available_presets
        presets = get_available_presets()
    except Exception as e:  # noqa: BLE001
        log.debug("caption presets unavailable: %s", e)
        return []
    if with_style:
        presets = [{**p, "style": preset_style(p["id"])} for p in presets]
    return presets


def layout_styles() -> list[dict]:
    return [
        {"id": "auto", "name": "Smart", "description": "Follows faces, splits two people, keeps screens readable."},
        {"id": "fill", "name": "Full frame", "description": "Always fills 9:16 and follows the speaker."},
        {"id": "fit", "name": "Whole frame", "description": "The full original frame over a blurred copy."},
    ]


def use_smart() -> bool:
    return str(settings.get("clip_engine", "smart")).lower() == "smart" and available()[0]


# ── worker process ─────────────────────────────────────────────────────────
def _kill_tree(proc: subprocess.Popen) -> None:
    """Stop the worker and everything it started (FFmpeg renders included).

    Windows: ``taskkill /T`` on the worker's PID (its tree only). Elsewhere the
    worker leads its own session / process group, so the whole group gets
    SIGTERM, then SIGKILL after a short grace period (FFmpeg children die even
    when the worker itself already exited)."""
    if os.name == "nt":
        if proc.poll() is not None:
            return
        try:
            subprocess.run(["taskkill", "/PID", str(proc.pid), "/T", "/F"],
                           capture_output=True, timeout=20)
        except Exception:  # noqa: BLE001
            try:
                proc.kill()
            except Exception:  # noqa: BLE001
                pass
        return
    pgid = proc.pid                      # start_new_session=True: the worker leads its group
    try:
        os.killpg(pgid, signal.SIGTERM)
    except (ProcessLookupError, PermissionError):
        return
    deadline = time.time() + 3.0
    while time.time() < deadline:
        try:
            os.killpg(pgid, 0)            # anyone left in the group?
        except (ProcessLookupError, PermissionError):
            break
        if proc.poll() is None:
            try:
                proc.wait(timeout=0.2)
            except subprocess.TimeoutExpired:
                pass
        else:
            time.sleep(0.2)
    else:
        try:
            os.killpg(pgid, signal.SIGKILL)
        except (ProcessLookupError, PermissionError):
            pass


def _run_worker(req: dict, *, emit: Callable | None = None,
                cancelled: Callable[[], bool] | None = None,
                timeout: float = 4 * 3600, stage: str = "engine") -> dict:
    ENGINE_DIR.mkdir(parents=True, exist_ok=True)
    req = {"work_root": str(ENGINE_DIR / "work"), "output_dir": str(ENGINE_DIR / "out"), **req}
    Path(req["work_root"]).mkdir(parents=True, exist_ok=True)
    Path(req["output_dir"]).mkdir(parents=True, exist_ok=True)
    LOGS_DIR.mkdir(parents=True, exist_ok=True)
    log_path = LOGS_DIR / f"engine_{req.get('job_id', 'x')}.log"
    env = {**os.environ, "PYTHONIOENCODING": "utf-8", "PYTHONUNBUFFERED": "1"}
    popen_kw: dict = {}
    if os.name == "nt":
        popen_kw["creationflags"] = subprocess.CREATE_NEW_PROCESS_GROUP | getattr(subprocess, "CREATE_NO_WINDOW", 0)
    else:
        popen_kw["start_new_session"] = True      # own process group: Stop kills the whole group
    with open(log_path, "w", encoding="utf-8", errors="replace") as errlog:
        proc = subprocess.Popen([sys.executable, "-m", "app.services.engine_worker"], cwd=str(ROOT),
                                stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=errlog,
                                text=True, encoding="utf-8", errors="replace",
                                env=env, **popen_kw)
        assert proc.stdin and proc.stdout
        proc.stdin.write(json.dumps(req))
        proc.stdin.close()
        lines: queue.Queue = queue.Queue()

        def pump() -> None:
            for line in proc.stdout:  # type: ignore[union-attr]
                lines.put(line)
            lines.put(None)

        threading.Thread(target=pump, daemon=True).start()
        deadline = time.time() + timeout
        result: dict | None = None
        last_step = ""
        while True:
            if cancelled and cancelled():
                _kill_tree(proc)
                raise Cancelled("stopped")
            if time.time() > deadline:
                _kill_tree(proc)
                raise EngineError("the clip engine took too long")
            try:
                line = lines.get(timeout=0.5)
            except queue.Empty:
                continue
            if line is None:
                break
            line = line.strip()
            if not line.startswith("{"):
                continue
            try:
                msg = json.loads(line)
            except ValueError:
                continue
            kind = msg.get("type")
            if kind == "progress":
                step = str(msg.get("step") or "")
                if emit and step and step != last_step:
                    last_step = step
                    pct = msg.get("percent")
                    # only the whole-source run owns the job's progress bar; a
                    # single-window render runs inside a bigger job (remix, …)
                    prog = (0.1 + 0.88 * max(0.0, min(100.0, float(pct))) / 100.0
                            if stage == "engine" and isinstance(pct, (int, float)) else None)
                    emit(level="info", stage=stage, message=step, data={"percent": pct}, progress=prog)
            elif kind == "ai":            # an AI call inside the engine: keep it in the AI call log
                from . import agentlog
                agentlog.ingest(msg.get("data") or {})
            elif kind in ("result", "error"):
                result = msg
        proc.wait(timeout=30)
    if not result:
        tail = log_path.read_text("utf-8", errors="replace")[-800:] if log_path.exists() else ""
        raise EngineError(f"the clip engine stopped without an answer (exit {proc.returncode}). {tail}")
    if result.get("type") == "error":
        if result.get("trace"):
            with open(log_path, "a", encoding="utf-8", errors="replace") as f:
                f.write("\n--- worker traceback ---\n" + result["trace"])
        if result.get("kind") == "NoAIError":
            raise NoAIError(result.get("message") or NO_AI_MESSAGE)
        msg = result.get("friendly") or result.get("message") or "clip engine failed"
        detail = result.get("message") or ""
        if msg == "Processing failed" and detail:
            msg = detail
        raise EngineError(msg if not detail or detail in msg else f"{msg} — {detail}")
    return result


def _job_id(prefix: str) -> str:
    return f"{prefix}{int(time.time())}{random.randint(100, 999)}"


def _local(path_or_url: str) -> str:
    p = path_or_url or ""
    if p.startswith("file://"):
        p = p[7:]
        if os.name == "nt" and p.startswith("/") and len(p) > 2 and p[2] == ":":
            p = p[1:]
    return p


def _spelling_ask(system: str, prompt: str) -> str:
    """One AI answer for the spelling step: the Kleos bridge first, never the
    offline template writer."""
    from app.providers import llm
    errors = []
    for p in llm.prefer(llm.chain(include_template=False), llm.clip_llm()):
        kw = {"task": "other"} if p.name == "kleos" else {}
        try:
            text = p.complete(system, prompt, max_tokens=4000, temperature=0.2, want_json=True, **kw)
        except Exception as e:  # noqa: BLE001
            errors.append(f"{p.name}: {' '.join(str(e).split())[:160]}")
            continue
        if text and text.strip():
            return text
        errors.append(f"{p.name}: empty answer")
    raise RuntimeError("no AI answered: " + " | ".join(errors[:3]))


def _correct_spelling(source_path: str, tr: dict, terms: list[str], emit: Callable | None) -> dict:
    """English words and names of a Greek transcript in their real spelling
    («σίναμον ρολ» → cinnamon roll). The corrected words go back to the saved
    transcript, so the captions, the planner and the editor all use them, and a
    video is corrected only one time for the same names."""
    from . import spelling, transcribe
    if tr.get("spelling_version") == spelling.VERSION or not str(tr.get("language") or "").startswith("el"):
        return tr
    if emit:
        emit(level="info", stage="transcribe", message="Correcting the spelling of names and English words…")
    words, applied = spelling.correct(tr.get("words") or [], _spelling_ask, names=terms,
                                      title=transcribe.source_title(source_path), language=tr.get("language"))
    if applied is None:
        return tr                                  # no AI: keep the words, try again next time
    tr = {**tr, "words": words, "spelling": applied, "spelling_version": spelling.VERSION}
    transcribe.store(source_path, None, tr)
    if emit and applied:
        shown = ", ".join(a["write"] for a in applied[:6])
        emit(level="info", stage="transcribe",
             message=f"Spelling: {len(applied)} names and English words corrected ({shown})")
    return tr


# ── public API ─────────────────────────────────────────────────────────────
def auto_clips(source_path: str, *, count: int | None = None, ranges: list[str] | None = None,
               aspect: str = "9:16", layout: str | None = None, pacing: str | None = None,
               caption_preset: str | None = None, title_card: bool | None = None,
               clip_request: str | None = None, keyterms: list[str] | None = None,
               origin: str = "import", source_video_id: int | None = None, meta: dict | None = None,
               emit: Callable | None = None, cancelled: Callable[[], bool] | None = None) -> list[dict]:
    """Find the best moments in ``source_path`` and render them. Returns the new
    Clip rows (status ``ready``), best first."""
    ok, why = available()
    if not ok:
        raise EngineError(f"the smart clip engine cannot run — {why}")
    from . import sources, transcribe
    if emit:
        emit(level="info", stage="transcribe", message="Reading every word (local Whisper)…")
    try:
        tr = transcribe.transcribe(source_path, emit=emit, cancelled=cancelled, terms=keyterms or [])
    except transcribe.TranscribeCancelled as e:
        raise Cancelled("stopped") from e
    tr = _correct_spelling(source_path, tr, keyterms or [], emit)
    if emit:
        emit(level="info", stage="transcribe",
             message=f"Transcript ready — {len(tr['words'])} words ({tr.get('device')}, {tr.get('model')})")
    preset = caption_preset or settings.get("clip_caption_preset", DEFAULT_PRESET)
    req = {"action": "auto", "job_id": _job_id("auto"), "source_path": str(source_path),
           "count": count, "ranges": ranges or ["short"], "aspect": aspect,
           "layout": layout or settings.get("clip_layout", "auto"),
           "pacing": pacing or settings.get("clip_pacing", "tight"),
           "caption_preset": preset,
           "title_card": settings.get("clip_title_card", True) if title_card is None else title_card,
           "clip_request": clip_request, "keyterms": keyterms,
           "caption_custom": default_caption_custom(), "caption_y": settings.get("clip_caption_y"),
           # the engine's cut review: clean start, complete point, no sponsor reads
           "review": bool(settings.get("clip_cut_check", True))}
    req["variants_dir"] = str(ENGINE_DIR / "out" / (req["job_id"] + "-variants"))
    try:
        res = _run_worker(req, emit=emit, cancelled=cancelled)
    except (Cancelled, NoAIError):
        raise
    except EngineError as e:
        # The cut check could not run (free AI keys busy or rate-limited) — that is
        # not a verdict on the moments. Plan them without it rather than lose them;
        # the sentence-edge check below still runs.
        if not req["review"] or "could not finish" not in str(e).lower():
            raise
        if emit:
            emit(level="warn", stage="clip", message="AI cut check unavailable right now — planning without it")
        req = {**req, "review": False, "job_id": _job_id("auto")}
        req["variants_dir"] = str(ENGINE_DIR / "out" / (req["job_id"] + "-variants"))
        res = _run_worker(req, emit=emit, cancelled=cancelled)
    out = res.get("output") or {}
    notes = res.get("notes") or {}
    vdir = Path(res.get("variants_dir") or (ENGINE_DIR / "out" / (req["job_id"] + "-variants")))
    info = sources.sidecar(source_path)
    all_words = tr.get("words") or []
    made: list[dict] = []
    for art in sorted(out.get("clips") or [], key=lambda a: -(a.get("virality_score") or 0)):
        src_file = _local(art.get("s3_url", ""))
        if not src_file or not Path(src_file).exists():
            continue
        key = f"{art['start_time_ms']}-{art['end_time_ms']}"
        side, clean = vdir / f"{key}.json", vdir / f"{key}.clean.mp4"
        try:
            render = json.loads(side.read_text("utf-8")) if side.is_file() else {}
        except ValueError:
            render = {}
        win = render.get("window") or {}
        a = float(win.get("start", art["start_time_ms"] / 1000.0))
        b = float(win.get("end", art["end_time_ms"] / 1000.0))
        planner = (notes.get("plan") or {}).get(" ".join(str(art.get("summary") or "").lower().split())) or {}
        cut_meta = {"final": [round(a, 3), round(b, 3)], "planned": planner.get("planned"),
                    "plan_stage": planner.get("plan_cut"), "render_stage": (notes.get("cuts") or {}).get(key)}
        with session_scope() as s:
            c = Clip(source_video_id=source_video_id, source_path=str(source_path), origin=origin,
                     title=(art.get("summary") or "")[:120], caption=art.get("description") or art.get("summary") or "",
                     hashtags=[t for t in (art.get("tags") or []) if t][:8],
                     start_sec=round(a, 2), end_sec=round(b, 2), aspect=aspect, status="rendering",
                     score=round(100 * float(art.get("virality_score") or 0), 1), auto=True,
                     words=transcribe.words_in(all_words, a, b),
                     options={"engine": "smart", "caption_preset": preset, "layout": req["layout"],
                              "pacing": req["pacing"], "title_card": req["title_card"]},
                     meta={**(meta or {}), "engine": {"layout_type": art.get("layout_type"),
                                                      "render_fallback": art.get("render_fallback"),
                                                      "chapters": art.get("chapters"),
                                                      "duration_ms": art.get("duration_ms"),
                                                      "job_id": req["job_id"]},
                           "source": info, "seconds": round((art.get("duration_ms") or 0) / 1000, 1),
                           "source_path_kind": "part" if (meta or {}).get("fast") else "full",
                           "planner": {k: planner.get(k) for k in ("virality_score", "scores", "topic", "reason",
                                                                   "emphasis")} if planner else {},
                           "cut": cut_meta})
            s.add(c)
            s.flush()
            s.refresh(c)
            cid = c.id
            row = c.model_dump()
        from . import clipstore, editor
        state = editor.state_from_render(row, render, all_words, preset=preset,
                                         title_card=bool(req["title_card"]))
        state["captions"]["position"] = req.get("caption_y")
        vid, vd = clipstore.new_version(cid)
        try:
            clipstore.finalize(cid, vid, vd, captioned=src_file, clean=str(clean) if clean.is_file() else None,
                               sidecar=str(side) if side.is_file() else None, state=state, kind="auto",
                               summary="engine render", cancelled=cancelled)
        except Exception as e:  # noqa: BLE001
            log.warning("clip %s: could not store its files: %s", cid, e)
            _drop_clip(cid)
            continue
        made.append(clipstore.get_clip(cid))
    shutil.rmtree(ENGINE_DIR / "out" / req["job_id"], ignore_errors=True)
    shutil.rmtree(vdir, ignore_errors=True)
    if emit:
        for d in notes.get("dropped") or []:
            emit(level="info", stage="clip", data=d,
                 message=f"Planned clip “{d.get('title') or '?'}” ({d['window'][0]:.1f}-{d['window'][1]:.1f}s) "
                         "not rendered: it overlaps a higher-scored clip")
    if not made:
        raise EngineError("the engine finished but no clip file came back")
    made = dedupe_clips(made, emit)
    made = [_polish(c, all_words, emit, cancelled) for c in made]   # only re-renders a bad cut
    return made


def _drop_clip(cid: int) -> None:
    from . import clipstore
    with session_scope() as s:
        c = s.get(Clip, cid)
        if c:
            s.delete(c)
    clipstore.delete_clip_files(cid)


def dedupe_clips(clips: list[dict], emit: Callable | None = None) -> list[dict]:
    """Overlapping clips of one job (same video, windows in full-video time):
    the higher score stays, the other is deleted."""
    from . import cuts

    def window(c):
        off = float((c.get("meta") or {}).get("offset") or 0)
        return off + float(c["start_sec"]), off + float(c["end_sec"])

    kept, dropped = cuts.dedupe(clips, window=window, score=lambda c: c.get("score") or 0)
    for c in dropped:
        _drop_clip(c["id"])
        if emit:
            emit(level="info", stage="clip",
                 message=f"Clip #{c['id']} dropped: it overlaps a higher-scored clip ({window(c)[0]:.1f}-{window(c)[1]:.1f}s)")
    return kept


def _polish(clip: dict, words: list[dict], emit: Callable | None, cancelled: Callable | None = None) -> dict:
    """Last safety net after the engine: a clip that starts or ends
    mid-sentence gets its cut moved to the sentence edge and is rendered again
    (as a new version; the engine's render stays as version 1)."""
    from . import clipstore, cuts, editor
    st = (clip.get("meta") or {}).get("edit")
    if not st:
        return clip
    na, nb, why = cuts.refine_bounds(words, st["start_sec"], st["end_sec"])
    if abs(na - st["start_sec"]) < 0.3 and abs(nb - st["end_sec"]) < 0.3:
        return clip
    try:
        ctx = edit_context(clip)
        new = editor.apply_edit(st, {"start_sec": na, "end_sec": nb}, ctx)
    except editor.EditError as e:
        log.info("polish skipped for clip %s: %s", clip["id"], e)
        return clip
    if emit:
        emit(level="info", stage="clip",
             message=f"Clip #{clip['id']}: cut moved to the sentence edge ({st['start_sec']:.1f}–{st['end_sec']:.1f}s → {na:.1f}–{nb:.1f}s)")
    try:
        render_version(clip["id"], new, kind="polish", summary="cut moved to the sentence edge",
                       emit=emit, cancelled=cancelled)
        clipstore.update_clip(clip["id"], meta={"polished": {"from": [st["start_sec"], st["end_sec"]], "to": [na, nb],
                                                             "why": why}})
    except Cancelled:
        raise
    except Exception as e:  # noqa: BLE001 — keep the engine's render if the fix fails
        log.warning("polish render failed for clip %s: %s", clip["id"], e)
        clipstore.update_clip(clip["id"], status="ready", meta={"polish_failed": str(e)[:200]})
    return clipstore.get_clip(clip["id"])


# ── editor renders ─────────────────────────────────────────────────────────
def preset_style(preset: str) -> dict:
    """A caption preset's CaptionStyle values ({} when the engine is missing)."""
    try:
        _vendor_on_path()
        os.environ.setdefault("BRIDGECLIP_WORK_ROOT", str(ENGINE_DIR / "work"))
        from clip_engine.config import CaptionStyle, get_caption_preset
        st = get_caption_preset(preset)
        keys = [k for k in getattr(CaptionStyle, "__annotations__", {})]
        return {k: getattr(st, k) for k in keys}
    except Exception:  # noqa: BLE001
        return {}


def edit_context(clip: dict) -> dict:
    """What :func:`app.services.editor.apply_edit` validates against."""
    from . import clipstore, editor
    info = clipstore.source_info(clip)
    tr = clipstore.transcript(clip)
    ana = clipstore.analysis(clip["id"])
    people = next((s.get("people") for s in ana.get("shots") or [] if len(s.get("people") or []) >= 2), None)
    split = editor.default_split(info.get("width") or 1920, info.get("height") or 1080, people)
    st = (clip.get("meta") or {}).get("edit") or {}
    for track in split:
        track[0]["t"] = float(st.get("start_sec", clip.get("start_sec") or 0))
    return {"duration": info.get("duration") or float(clip.get("end_sec") or 0) + 1,
            "width": info.get("width") or 1920, "height": info.get("height") or 1080,
            "words": clipstore.indexed_words(tr), "presets": [p["id"] for p in caption_presets()] or ["pop"],
            "default_split": split, "aspect": clip.get("aspect") or "9:16"}


def render_version(cid: int, state: dict, *, kind: str = "edit", summary: str = "", preview: bool = False,
                   emit: Callable | None = None, cancelled: Callable[[], bool] | None = None) -> dict:
    """Render an edit state of a clip from its full-resolution source as a new
    version: both variants + caption files + features (a preview: a quick
    540x960 captioned file only)."""
    from . import clipstore, editor
    ok, why = available()
    if not ok:
        raise EngineError(f"the smart clip engine cannot run — {why}")
    clip = clipstore.get_clip(cid)
    if not clip:
        raise ValueError(f"clip {cid} not found")
    src = clipstore.ensure_source(clip, emit=emit, cancelled=cancelled)
    clip = clipstore.get_clip(cid)
    tr = clipstore.transcript(clip)
    words = clipstore.indexed_words(tr)
    cap = state.get("captions") or {}
    plan = editor.render_plan(state, words, preset_style=preset_style(cap.get("preset") or DEFAULT_PRESET),
                              base_custom=default_caption_custom())
    ana = clipstore.analysis(cid)
    a, b = float(state["start_sec"]), float(state["end_sec"])
    vid, vd = clipstore.new_version(cid)
    out = vd / "captioned.render.mp4"
    req = {"action": "render", "job_id": _job_id("edit"), "source_path": src, **plan,
           "aspect": clip.get("aspect") or "9:16", "pacing": "natural",
           "output_path": str(out), "clean_output_path": None if preview else str(vd / "clean.render.mp4"),
           "sidecar_path": str(vd / "render.part.json"), "preview": bool(preview),
           "face_hint": [f for f in ana.get("faces") or [] if a - 1 <= f[0] <= b + 1],
           "emphasis": ((clip.get("meta") or {}).get("planner") or {}).get("emphasis") or []}
    if emit:
        emit(level="info", stage="clip", message=("Preview render" if preview else "Rendering")
             + f" {editor.output_duration(state):.1f}s ({len(plan['ranges'])} piece(s), layout {plan['layout']})…")
    try:
        res = _run_worker(req, emit=emit, cancelled=cancelled, timeout=1800, stage="clip")
    except BaseException:
        shutil.rmtree(vd, ignore_errors=True)
        raise
    finally:
        for p in vd.glob("*.ass"):
            p.unlink(missing_ok=True)
        for p in vd.glob("*.png"):
            p.unlink(missing_ok=True)
    rendered = Path(res.get("output_path") or out)
    if not rendered.is_file() or rendered.stat().st_size == 0:
        shutil.rmtree(vd, ignore_errors=True)
        raise EngineError("the engine returned no video")
    done = clipstore.finalize(cid, vid, vd, captioned=str(rendered), clean=res.get("clean_output_path"),
                              sidecar=req["sidecar_path"], state=state, kind=kind,
                              summary=summary or ("preview" if preview else "edit"), preview=preview,
                              cancelled=cancelled)
    if emit:
        emit(level="success", stage="clip",
             message=f"Clip #{cid} version {vid} ready ({done['duration_sec']}s{', preview' if preview else ''})")
    return {"clip_id": cid, **done}


_SENT_END = (".", "!", "?", "…")


def _ends_sentence(w: dict) -> bool:
    return str(w.get("word", "")).strip().rstrip("\"')]»”’").endswith(_SENT_END)


# Words a sentence cannot end on, even before a long pause ("…older and greater He").
_DANGLING = {"a", "an", "the", "and", "or", "but", "so", "because", "if", "when", "that", "than", "of",
             "to", "in", "on", "at", "for", "with", "from", "he", "she", "they", "we", "i", "you",
             "it's", "my", "his", "her", "their", "our", "your", "is", "are", "was", "were", "like"}


def polish_bounds(words: list[dict], a: float, b: float, *, max_shift: float = 4.0,
                  pause: float = 0.6, max_extend: float = 7.0) -> tuple[float, float] | None:
    """Sentence-safe cut points: a clip must not start on the tail of a sentence
    ("…real? Yeah") or stop in the middle of one. Moves the start back to the
    sentence start (or forward to the next one) and the end forward to the
    sentence end — at most ``max_shift`` seconds for the start and ``max_extend``
    for the end (finishing the point matters most); when the end is too far,
    the cut moves back to the previous sentence end. A pause of ``pause``
    seconds counts as a sentence edge too, unless the word before it cannot end
    a sentence ("and", "the", "he"…). None = the cuts are fine."""
    ws = [w for w in words or [] if w.get("end") is not None]
    if not ws:
        return None
    first = next((i for i, w in enumerate(ws) if w["start"] >= a - 0.05), None)
    last = max((i for i, w in enumerate(ws) if w["end"] <= b + 0.05), default=None)
    if first is None or last is None or last < first:
        return None

    def edge_before(i: int) -> bool:          # a sentence starts at word i
        return i == 0 or _ends_sentence(ws[i - 1]) or ws[i]["start"] - ws[i - 1]["end"] >= pause

    def edge_after(i: int) -> bool:           # a sentence ends at word i
        if i == len(ws) - 1 or _ends_sentence(ws[i]):
            return True
        bare = str(ws[i].get("word", "")).strip().strip(",;:-—\"'").lower()
        return bare not in _DANGLING and ws[i + 1]["start"] - ws[i]["end"] >= pause

    na, nb = a, b
    if not edge_before(first):
        j = first
        while j > 0 and not edge_before(j) and a - ws[j - 1]["start"] <= max_shift:
            j -= 1
        if edge_before(j):
            na = ws[j]["start"]
        else:                                   # too far back: start at the next sentence instead
            k = first
            while k < last and not edge_before(k) and ws[k]["start"] - a <= max_shift:
                k += 1
            if edge_before(k) and k < last:
                na = ws[k]["start"]
    if not edge_after(last):
        j = last
        while j < len(ws) - 1 and not edge_after(j) and ws[j + 1]["end"] - b <= max_extend:
            j += 1
        if edge_after(j):
            nb = ws[j]["end"] + 0.15
        else:                                   # too far ahead: end at the previous sentence instead
            k = last - 1
            while k > first and not edge_after(k) and b - ws[k]["end"] <= max_shift:
                k -= 1
            if k > first and edge_after(k):
                nb = ws[k]["end"] + 0.15
    if abs(na - a) < 0.1 and abs(nb - b) < 0.1:
        return None
    return round(max(0.0, na - 0.05), 2), round(nb, 2)


def render_window(source_path: str, start: float, end: float, out_path: str, *,
                  title: str = "", aspect: str = "9:16", layout: str | None = None,
                  pacing: str = "natural", caption_preset: str | None = None,
                  captions: bool = True, title_card: bool | None = None,
                  words: list[dict] | None = None, banner: str = "",
                  caption_custom: dict | None = None, caption_y: float | None = None,
                  framing: dict | None = None,
                  emit: Callable | None = None,
                  cancelled: Callable[[], bool] | None = None) -> dict:
    """Render exactly [start, end] (seconds) of a source with smart framing and
    the engine's captions. ``words`` (SOURCE time) overrides the transcript —
    used for voice-overs. ``banner`` is a one-line on-screen credit."""
    ok, why = available()
    if not ok:
        raise EngineError(f"the smart clip engine cannot run — {why}")
    if words is None:
        from . import transcribe
        transcribe.transcribe(source_path, emit=emit)          # warm the cache for the worker
    req = {"action": "render", "job_id": _job_id("win"), "source_path": str(source_path),
           "start": float(start), "end": float(end), "output_path": str(out_path),
           "title": title, "aspect": aspect, "layout": layout or settings.get("clip_layout", "auto"),
           "pacing": pacing, "caption_preset": caption_preset or settings.get("clip_caption_preset", DEFAULT_PRESET),
           "captions": captions,
           "title_card": settings.get("clip_title_card", True) if title_card is None else title_card,
           "words": words, "banner": banner,
           "caption_custom": caption_custom if caption_custom is not None else default_caption_custom(),
           "caption_y": caption_y if caption_y is not None else settings.get("clip_caption_y"),
           "framing": framing if framing and (framing.get("mode") == "manual") else None}
    try:
        return _run_worker(req, emit=emit, cancelled=cancelled, timeout=1800, stage="clip")
    finally:
        # the engine leaves its caption / title / banner layers next to the output
        ms = f"{int(round(float(start) * 1000))}-{int(round(float(end) * 1000))}"
        for name in (f"clip-{ms}.ass", f"title-{ms}.png", f"banner-{ms}.png"):
            try:
                (Path(out_path).parent / name).unlink(missing_ok=True)
            except OSError:
                pass


# ── caption theme ──────────────────────────────────────────────────────────
def default_caption_custom() -> dict:
    """Overrides on top of the caption preset (env ``YTA_CLIP_CAPTION_CUSTOM`` as JSON)."""
    val = settings.get("clip_caption_custom") or {}
    return val if isinstance(val, dict) else {}
