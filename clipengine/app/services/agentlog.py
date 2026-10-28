"""AI activity — a record of every call any AI makes.

Each call to a language model (the Kleos bridge, Groq, Gemini, …) is recorded:
which engine step asked (clip planner, cut check, cut repair), which AI and
model answered, how long it took, what was sent and what came back. Records
go to ``<KCE_DATA_DIR>/logs/ai_calls.jsonl``.

How calls are caught: every LLM provider's ``complete`` is wrapped once at
registration (``wrap``), so no call site can be missed. The clip engine runs
in its own process; there the records are written to the worker's protocol
stream and the parent stores them (``ingest``).

Prompts can hold transcripts; they stay on this PC. API keys are never part
of a record.
"""
from __future__ import annotations

import contextvars
import json
import sys
import threading
import time
import uuid
from collections import deque
from contextlib import contextmanager
from datetime import datetime, timezone
from typing import Any, Callable

from ..config import LOGS_DIR

MAX_KEEP = 400
LOG_FILE = LOGS_DIR / "ai_calls.jsonl"
_RING: deque[dict] = deque(maxlen=MAX_KEEP)
_INDEX: dict[str, dict] = {}
_LOCK = threading.Lock()
_PURPOSE: contextvars.ContextVar[str] = contextvars.ContextVar("ai_purpose", default="")
_JOB: contextvars.ContextVar[int | None] = contextvars.ContextVar("ai_job", default=None)
SINK: Callable[[dict], None] | None = None      # set in the engine worker: records go to the parent
_loaded = [False]

# who asked, by the module that made the call (when no purpose was set)
_LABELS = {
    "app.services.engine_worker": "Clip engine",
}


@contextmanager
def purpose(name: str):
    """Label the AI calls made inside this block ("Cut check", "Hunt research"…)."""
    tok = _PURPOSE.set(name)
    try:
        yield
    finally:
        _PURPOSE.reset(tok)


def set_purpose(name: str) -> None:
    _PURPOSE.set(name)


def set_job(job_id: int | None) -> None:
    """Calls made from now on in this task / thread belong to this job."""
    _JOB.set(job_id)


def _caller_label() -> str:
    """The part of the studio that made the call, from the call stack (cheap:
    frame objects only, no source lines)."""
    fr = sys._getframe(2)
    for _ in range(20):
        if fr is None:
            break
        mod = fr.f_globals.get("__name__", "")
        if mod.startswith("app.") and not mod.startswith(("app.providers", "app.services.agentlog")):
            return _LABELS.get(mod) or mod.rsplit(".", 1)[-1].replace("_", " ").title()
        fr = fr.f_back
    return "AI call"


def _clip(text: str, limit: int) -> str:
    text = str(text or "")
    if len(text) <= limit:
        return text
    head = int(limit * 0.8)
    return text[:head] + f"\n\n… [{len(text) - limit:,} characters left out] …\n\n" + text[-(limit - head):]


def _summary(rec: dict) -> dict:
    keep = ("id", "ts", "purpose", "provider", "model", "job_id", "status", "ms", "chars_in", "chars_out",
            "error", "preview", "answer_preview", "source")
    return {k: rec.get(k) for k in keep}


def _publish(rec: dict) -> None:
    if SINK is not None:
        try:
            SINK(dict(rec))
        except Exception:  # noqa: BLE001
            pass
        return
    try:
        from ..events import bus
        bus.publish({"type": "ai_call", "ts": rec.get("ts"), "data": _summary(rec)})
    except Exception:  # noqa: BLE001
        pass


def start(provider: str, model: str, system: str, prompt: str) -> str:
    _load_history()
    rec = {
        "id": uuid.uuid4().hex[:12], "ts": datetime.now(timezone.utc).isoformat(),
        "purpose": _PURPOSE.get() or _caller_label(), "provider": provider, "model": model,
        "job_id": _JOB.get(), "status": "running", "ms": None,
        "chars_in": len(system or "") + len(prompt or ""), "chars_out": 0,
        "system": _clip(system, 6000), "prompt": _clip(prompt, 16000), "answer": "",
        "preview": " ".join(str(prompt or "").split())[:180], "answer_preview": "", "error": None,
        "_t0": time.perf_counter(), "source": "server" if SINK is None else "engine",
    }
    with _LOCK:
        _RING.append(rec)
        _INDEX[rec["id"]] = rec
        while len(_INDEX) > MAX_KEEP * 2:
            _INDEX.pop(next(iter(_INDEX)))
    _publish({k: v for k, v in rec.items() if not k.startswith("_")})
    return rec["id"]


def finish(call_id: str, *, text: str | None = None, error: str | None = None) -> None:
    rec = _INDEX.get(call_id)
    if not rec:
        return
    rec["ms"] = round((time.perf_counter() - rec.pop("_t0", time.perf_counter())) * 1000)
    if error:
        rec["status"], rec["error"] = "error", str(error)[:600]
    else:
        rec["status"] = "ok"
        rec["answer"] = _clip(text or "", 8000)
        rec["chars_out"] = len(text or "")
        rec["answer_preview"] = " ".join(str(text or "").split())[:180]
    clean = {k: v for k, v in rec.items() if not k.startswith("_")}
    _publish(clean)
    if SINK is None:
        _persist(clean)


def ingest(rec: dict, job_id: int | None = None) -> None:
    """A record from the clip-engine process: keep it and show it live."""
    rec = dict(rec)
    rec["job_id"] = rec.get("job_id") or job_id or _JOB.get()
    rec["source"] = "engine"
    with _LOCK:
        old = _INDEX.get(rec["id"])
        if old:
            old.update(rec)
            rec = old
        else:
            _RING.append(rec)
            _INDEX[rec["id"]] = rec
    _publish(rec)
    if rec.get("status") in ("ok", "error"):
        _persist(rec)


def wrap(provider) -> None:
    """Record every ``complete`` call of an LLM provider (done once per provider)."""
    if getattr(provider, "_agentlog", False):
        return
    inner = provider.complete

    def complete(system: str, prompt: str, *args, **kw):
        try:
            model = provider._model() if hasattr(provider, "_model") else getattr(provider, "_MODEL", "")
        except Exception:  # noqa: BLE001
            model = ""
        cid = start(provider.name, str(model or ""), system, prompt)
        try:
            text = inner(system, prompt, *args, **kw)
        except Exception as e:
            finish(cid, error=str(e))
            raise
        finish(cid, text=text)
        return text

    provider.complete = complete
    provider._agentlog = True


def recent(limit: int = 200, *, purpose_: str = "", provider: str = "", status: str = "",
           job_id: int | None = None) -> list[dict]:
    _load_history()
    with _LOCK:
        rows = list(_RING)
    out = []
    for r in reversed(rows):
        if purpose_ and r.get("purpose") != purpose_:
            continue
        if provider and r.get("provider") != provider:
            continue
        if status and r.get("status") != status:
            continue
        if job_id and r.get("job_id") != job_id:
            continue
        out.append(_summary(r))
        if len(out) >= limit:
            break
    return out


def get(call_id: str) -> dict | None:
    _load_history()
    r = _INDEX.get(call_id)
    return {k: v for k, v in r.items() if not k.startswith("_")} if r else None


def stats(hours: float = 1.0) -> dict:
    """Per-AI numbers for the last ``hours``: calls, errors, average answer time."""
    _load_history()
    cutoff = time.time() - hours * 3600
    per: dict[str, dict[str, Any]] = {}
    running = 0
    with _LOCK:
        rows = list(_RING)
    for r in rows:
        try:
            t = datetime.fromisoformat(r["ts"]).timestamp()
        except Exception:  # noqa: BLE001
            continue
        if r.get("status") == "running":
            running += 1
        if t < cutoff:
            continue
        p = per.setdefault(r.get("provider") or "?", {"calls": 0, "errors": 0, "ms": []})
        p["calls"] += 1
        if r.get("status") == "error":
            p["errors"] += 1
        if r.get("ms"):
            p["ms"].append(r["ms"])
    out = {name: {"calls": v["calls"], "errors": v["errors"],
                  "avg_ms": round(sum(v["ms"]) / len(v["ms"])) if v["ms"] else None} for name, v in per.items()}
    return {"hours": hours, "running": running, "providers": out,
            "calls": sum(v["calls"] for v in out.values()), "errors": sum(v["errors"] for v in out.values()),
            "purposes": sorted({r.get("purpose") for r in rows if r.get("purpose")})}


def _persist(rec: dict) -> None:
    try:
        LOGS_DIR.mkdir(parents=True, exist_ok=True)
        with open(LOG_FILE, "a", encoding="utf-8") as f:
            f.write(json.dumps(rec, ensure_ascii=False, default=str) + "\n")
        if LOG_FILE.stat().st_size > 25_000_000:          # keep the newest half
            lines = LOG_FILE.read_text("utf-8", errors="replace").splitlines()
            LOG_FILE.write_text("\n".join(lines[len(lines) // 2:]) + "\n", "utf-8")
    except Exception:  # noqa: BLE001
        pass


def _load_history() -> None:
    """The last calls from earlier runs, so the page is not empty after a restart."""
    if _loaded[0] or SINK is not None:
        return
    _loaded[0] = True
    try:
        if not LOG_FILE.exists():
            return
        with open(LOG_FILE, "rb") as f:
            f.seek(0, 2)
            f.seek(max(0, f.tell() - 3_000_000))
            tail = f.read().decode("utf-8", errors="replace").splitlines()[1:]
        rows = []
        for line in tail[-MAX_KEEP:]:
            try:
                rows.append(json.loads(line))
            except ValueError:
                continue
        with _LOCK:
            for r in rows:
                if r.get("id") not in _INDEX:
                    _RING.append(r)
                    _INDEX[r["id"]] = r
    except Exception:  # noqa: BLE001
        pass
