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


def caption_presets() -> list[dict]:
    """The engine's caption styles for the style picker ([] if unavailable)."""
    try:
        _vendor_on_path()
        os.environ.setdefault("BRIDGECLIP_WORK_ROOT", str(ENGINE_DIR / "work"))
        from clip_engine.config import get_available_presets
        return get_available_presets()
    except Exception as e:  # noqa: BLE001
        log.debug("caption presets unavailable: %s", e)
        return []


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
        tr = transcribe.transcribe(source_path, emit=emit, cancelled=cancelled)
    except transcribe.TranscribeCancelled as e:
        raise Cancelled("stopped") from e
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
        res = _run_worker(req, emit=emit, cancelled=cancelled)
    out = res.get("output") or {}
    info = sources.sidecar(source_path)
    made: list[dict] = []
    for art in sorted(out.get("clips") or [], key=lambda a: -(a.get("virality_score") or 0)):
        src_file = _local(art.get("s3_url", ""))
        if not src_file or not Path(src_file).exists():
            continue
        a, b = art["start_time_ms"] / 1000.0, art["end_time_ms"] / 1000.0
        words = transcribe.words_in(tr["words"], a, b)
        with session_scope() as s:
            c = Clip(source_video_id=source_video_id, source_path=str(source_path), origin=origin,
                     title=(art.get("summary") or "")[:120], caption=art.get("description") or art.get("summary") or "",
                     hashtags=[t for t in (art.get("tags") or []) if t][:8],
                     start_sec=round(a, 2), end_sec=round(b, 2), aspect=aspect, status="ready",
                     score=round(100 * float(art.get("virality_score") or 0), 1), auto=True,
                     words=words,
                     options={"engine": "smart", "caption_preset": preset, "layout": req["layout"],
                              "pacing": req["pacing"], "title_card": req["title_card"]},
                     meta={**(meta or {}), "engine": {"layout_type": art.get("layout_type"),
                                                      "render_fallback": art.get("render_fallback"),
                                                      "chapters": art.get("chapters"),
                                                      "duration_ms": art.get("duration_ms"),
                                                      "job_id": req["job_id"]},
                           "source": info, "seconds": round((art.get("duration_ms") or 0) / 1000, 1)})
            s.add(c)
            s.flush()
            s.refresh(c)
            cid = c.id
        dest_dir = CLIPS_DIR / f"clip_{cid}"
        dest_dir.mkdir(parents=True, exist_ok=True)
        dest = dest_dir / f"clip_{cid}_{aspect.replace(':', 'x')}.mp4"
        shutil.move(src_file, dest)
        with session_scope() as s:
            c = s.get(Clip, cid)
            c.out_path = str(dest)
            s.add(c)
            s.flush()
            made.append(c.model_dump())
    shutil.rmtree(ENGINE_DIR / "out" / req["job_id"], ignore_errors=True)
    if not made:
        raise EngineError("the engine finished but no clip file came back")
    made = [_polish(c, tr["words"], emit) for c in made]       # always: it only re-renders a bad cut
    return made


def _polish(clip: dict, words: list[dict], emit: Callable | None) -> dict:
    """Last safety net after the engine: a clip that starts or ends mid-sentence
    gets its cut moved to the sentence edge and is rendered again."""
    fix = polish_bounds(words, clip["start_sec"], clip["end_sec"])
    if not fix:
        return clip
    from . import clipper, transcribe
    a, b = fix
    with session_scope() as s:
        c = s.get(Clip, clip["id"])
        c.start_sec, c.end_sec = a, b
        c.words = transcribe.words_in(words, a, b)
        c.meta = {**(c.meta or {}), "polished": {"from": [clip["start_sec"], clip["end_sec"]], "to": [a, b]}}
        s.add(c)
    if emit:
        emit(level="info", stage="clip",
             message=f"Clip #{clip['id']}: cut moved to the sentence edge ({clip['start_sec']:.1f}–{clip['end_sec']:.1f}s → {a:.1f}–{b:.1f}s)")
    try:
        clipper.render_clip(clip["id"], emit=emit)
    except Exception as e:  # noqa: BLE001 — keep the engine's render if the fix fails
        log.warning("polish render failed for clip %s: %s", clip["id"], e)
        with session_scope() as s:          # the file on disk still holds the engine's cut
            c = s.get(Clip, clip["id"])
            c.start_sec, c.end_sec = clip["start_sec"], clip["end_sec"]
            c.words = clip.get("words") or []
            c.status = "ready"
            meta = dict(c.meta or {})
            meta.pop("polished", None)
            c.meta = {**meta, "polish_failed": str(e)[:200]}
            s.add(c)
    with session_scope() as s:
        return s.get(Clip, clip["id"]).model_dump()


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
