"""Clip-engine worker — runs the vendored BridgeClip engine in its own process.

Started by :mod:`app.services.smartclip` as ``python -m app.services.engine_worker``
with ONE JSON request on stdin. It writes JSON lines on stdout and nothing else:

    {"type": "progress", "percent": 42.0, "step": "Planning viral clips..."}
    {"type": "result", ...}
    {"type": "error", "message": "..."}

Why a separate process: the engine runs FFmpeg from executor threads, so
cancelling an asyncio task would leave renders running. Killing this process
tree is the one reliable "stop".

What changes against the original engine (everything else is untouched):
  * speech-to-text → local faster-whisper (``LocalWhisper``), reading the
    transcript the parent already cached — no OpenRouter, no cost;
  * clip planning → the host LLM chain (``HostPlanner``: the Kleos AI bridge
    first when ``KCE_LLM_URL`` is set, then the fallbacks), with the engine's
    prompt, JSON schema, retries and sentence snapping;
  * the engine's cut review ("Jev": does the clip set itself up, does its
    point land, is it free of sponsor reads — and if not, move the cut) runs
    on the same chain (``HostJev``), when ``review`` is on;
  * paid extras (layout vision, web research) stay switched off — framing
    runs on the engine's local face tracking (YuNet).

Actions:
  ``auto``   — find the best moments in a source and render them (9:16 or 16:9),
               each with its clean variant and a render sidecar
  ``render`` — render one exact window (a polished cut, or a manual editor edit:
               exact kept ranges, crop keyframes, speed, hook text, preview)
"""
from __future__ import annotations

import asyncio
import json
import logging
import os
import sys
import time
import traceback
from dataclasses import asdict
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
VENDOR = ROOT / "app" / "vendor"

_STDOUT = sys.stdout

NO_AI_MESSAGE = "No AI answered: set up an AI provider in Kleos → AI hub"


class NoAIError(RuntimeError):
    """Nobody in the LLM chain answered."""


# The last "nobody answered" failure of the LLM chain in this process: [message, task] ("" = none).
_NO_AI: list[str] = ["", ""]


def _no_ai_failure() -> Exception | None:
    """The real reason behind the engine's generic failure when no AI answered.

    Nobody answered the clip planner → :class:`NoAIError` (the job fails).
    Nobody answered the cut check / cut repair → an error that says the review
    "could not finish": the parent then plans again without the review."""
    msg, task = _NO_AI
    if not msg:
        return None
    if task in ("cut_check", "cut_repair"):
        return RuntimeError(f"AI cut check could not finish — {msg}")
    return NoAIError(msg)


def _out(obj: dict) -> None:
    _STDOUT.write(json.dumps(obj, default=str) + "\n")
    _STDOUT.flush()


def _setup(work_root: str, output_dir: str) -> None:
    """Environment the engine reads at first import of its settings."""
    os.environ["BRIDGECLIP_WORK_ROOT"] = work_root
    os.environ["LOCAL_MODE"] = "true"
    os.environ["LOCAL_OUTPUT_DIR"] = output_dir
    os.environ["LAYOUT_VISION_ENABLED"] = "false"
    os.environ["JEV_ENABLED"] = "false"
    os.environ["JEV_VISUAL_CONTEXT"] = "false"
    os.environ["SOURCE_CONTEXT_WEB_RESEARCH"] = "false"
    os.environ["PLANNER_REASONING_EFFORT"] = "low"
    os.environ.setdefault("PLANNER_MAX_OUTPUT_TOKENS", "8000")
    os.environ.pop("OPENROUTER_API_KEY", None)
    # The engine calls bare `ffmpeg` / `ffprobe`: they must be on PATH.
    if str(VENDOR) not in sys.path:
        sys.path.insert(0, str(VENDOR))
    if str(ROOT) not in sys.path:
        sys.path.insert(0, str(ROOT))
    from app.config import ensure_dirs
    ensure_dirs()                       # temp files go below KCE_DATA_DIR too


# ── host-backed engine services ────────────────────────────────────────────
def _make_services():
    from clip_engine.services.intelligence_planner import (IntelligencePlannerService,
                                                           IntelligencePlanningError,
                                                           VisualPlanningUnsupportedError)
    from clip_engine.services.transcription_service import (TranscriptionResult,
                                                            TranscriptionService)

    class LocalWhisper(TranscriptionService):
        """The local faster-whisper transcript, in the engine's shapes."""

        async def transcribe(self, video_path, work_dir, language=None, translate_to_english=False,
                             keyterms=None, start_seconds=None, end_seconds=None):
            from app.services import transcribe as tr
            res = await asyncio.to_thread(tr.transcribe, video_path)
            out = words_to_result(self, res, start_seconds, end_seconds, TranscriptionResult)
            _STATE["segments"] = out.segments            # the render wrapper re-filters per clip
            _STATE["words"] = res.get("words") or []
            return out

    class HostPlanner(IntelligencePlannerService):
        """The engine's planner prompt + schema, answered by the host LLM chain."""

        async def plan_clips(self, *args, **kw):
            # With the cut review on, the planner is told "return no clips rather
            # than force one" — free models often take that literally and return
            # nothing. Then plan the normal way; the review still judges every cut.
            review_first = kw.get("jev_enabled") and kw.get("discovery_feedback") is None
            try:
                res = await super().plan_clips(*args, **kw)
                if res.segments or not review_first:
                    return _post_plan(res, kw)
            except Exception:  # noqa: BLE001
                if not review_first:
                    raise
            return _post_plan(await super().plan_clips(*args, **{**kw, "jev_enabled": False}), kw)

        async def _call_openrouter(self, model, messages, fallback_models=None):
            parts = messages[1]["content"]
            if isinstance(parts, str):
                parts = [{"type": "text", "text": parts}]
            if any(p.get("type") == "image_url" for p in parts):
                raise VisualPlanningUnsupportedError("Selected planner requires a video with speech")
            schema = self._build_request_payload(model, [], messages)["response_format"]["json_schema"]["schema"]
            system = (messages[0]["content"] + "\n\nReturn ONLY one JSON object (no prose, no code fences) "
                      "that validates against this JSON schema:\n" + json.dumps(schema))
            prompt = "\n\n".join(p.get("text", "") for p in parts if p.get("type") == "text")
            try:
                text, served = await asyncio.to_thread(_host_llm, system, prompt,
                                                       int(self.settings.planner_max_output_tokens),
                                                       (), "Clip planner", "clip_plan")
            except NoAIError as e:
                # Nobody to ask: retrying the plan cannot help.
                raise IntelligencePlanningError(str(e), retryable=False) from e
            except Exception as e:  # noqa: BLE001
                raise IntelligencePlanningError(f"host LLM failed: {e}", retryable=True) from e
            _remember_plan(text)
            return ({"model": f"host/{served}",
                     "choices": [{"message": {"content": text}, "finish_reason": "stop"}]},
                    {"prompt_tokens": 0, "completion_tokens": 0, "total_tokens": 0, "cost": 0.0})

    return LocalWhisper, HostPlanner


def _host_llm(system: str, prompt: str, max_tokens: int, prefer: tuple[str, ...] = (),
              purpose: str = "Clip planner", task: str = "other") -> tuple[str, str]:
    """Walk the REAL LLM chain (never the offline template writer).

    The Kleos bridge leads whenever it is configured; ``prefer`` moves other
    providers forward after it — the cut review sends long transcripts, and
    Gemini's free plan allows far more text per minute than Groq's. ``task``
    (clip_plan | cut_check | cut_repair | other) tells the Kleos bridge what
    the call is for. Raises :class:`NoAIError` when nobody answered."""
    from app.providers import llm
    from app.services import agentlog
    agentlog.set_purpose(purpose)          # the AI call log shows which engine step asked
    providers = llm.prefer(llm.chain(include_template=False), llm.clip_llm() + list(prefer))
    if not providers:
        _NO_AI[:] = [NO_AI_MESSAGE, task]
        raise NoAIError(NO_AI_MESSAGE)
    errors = []
    for p in providers:
        kw = {"task": task} if p.name == "kleos" else {}
        try:
            text = p.complete(system, prompt, max_tokens=max_tokens, temperature=0.4, want_json=True, **kw)
        except Exception as e:  # noqa: BLE001
            errors.append(f"{p.name}: {' '.join(str(e).split())[:200]}")
            continue
        if text and text.strip():
            if _NO_AI[1] == task:
                _NO_AI[:] = ["", ""]
            served = getattr(p, "last_served", "") if p.name == "kleos" else ""
            return text, (f"kleos:{served}" if served else p.name)
        errors.append(f"{p.name}: empty answer")
    msg = f"{NO_AI_MESSAGE} (tried: {' | '.join(errors)})"[:700]
    _NO_AI[:] = [msg, task]
    raise NoAIError(msg)


# ── exact cuts, de-duplication, planner notes ──────────────────────────────
# Per-process state of one ``auto`` run: the transcript (for re-filtering a
# clip's words after its cut moved), what the planner said about each clip,
# and why each cut sits where it does. Returned to the parent as ``notes``.
_STATE: dict = {"segments": [], "words": [], "raw": [], "insights": "", "plan": {}, "cuts": {}, "dropped": [],
                "durations": (None, None), "review": False}


def _norm_title(text) -> str:
    return " ".join(str(text or "").lower().split())


def _remember_plan(text: str) -> None:
    """Keep the planner's own rubric scores + topic per clip (the engine only
    keeps the combined score)."""
    import re as _re
    try:
        m = _re.search(r"\{.*\}", text or "", _re.S)
        data = json.loads(m.group(0)) if m else {}
    except ValueError:
        return
    if isinstance(data.get("insights"), str):
        _STATE["insights"] = data["insights"][:1500]
    for c in data.get("clips") or []:
        if isinstance(c, dict):
            _STATE["raw"].append(c)


def _segment_words(segments) -> list[dict]:
    return [{"word": w.word, "start": w.start_time_ms / 1000, "end": w.end_time_ms / 1000}
            for s in segments or [] for w in (s.words or [])]


def _post_plan(res, kw: dict):
    """Planned clips → exact cuts (sentence + word edges, air, no dead air at
    the start) and no two overlapping clips (the higher score stays)."""
    from app.services import cuts
    try:
        from clip_engine.config import resolve_clip_duration_bounds
        lo, hi = resolve_clip_duration_bounds(kw.get("duration_ranges"), kw.get("min_duration_seconds"),
                                              kw.get("max_duration_seconds"))
    except Exception:  # noqa: BLE001
        lo, hi = None, None
    _STATE["durations"] = (lo, hi)
    tr = kw.get("transcript_result")
    words = _segment_words(getattr(tr, "segments", None)) or _STATE["words"]
    segs = list(res.segments or [])
    for seg in segs:
        a, b = seg.start_time_ms / 1000, seg.end_time_ms / 1000
        na, nb, why = cuts.refine_bounds(words, a, b, min_dur=lo, max_dur=hi)
        if hi and nb - na > hi + 1:            # never longer than the planner's limit
            na, nb, why = cuts.refine_bounds(words, a, b, sentence=False)
        seg.start_time_ms, seg.end_time_ms = int(round(na * 1000)), int(round(nb * 1000))
        raw = next((c for c in _STATE["raw"] if _norm_title(c.get("summary")) == _norm_title(seg.summary)), {})
        moment = raw.get("moment") if isinstance(raw.get("moment"), dict) else {}
        scores = raw.get("scores") if isinstance(raw.get("scores"), dict) else {}
        reason = ", ".join(f"{k} {v:g}" for k, v in scores.items() if isinstance(v, (int, float)))
        if moment.get("topic"):
            reason = f"{moment['topic']}" + (f" ({reason})" if reason else "")
        _STATE["plan"][_norm_title(seg.summary)] = {
            "virality_score": round(float(seg.virality_score or 0), 4), "scores": scores,
            "topic": moment.get("topic"), "reason": reason[:600], "emphasis": list(seg.emphasis_words or []),
            "planned": [round(a, 3), round(b, 3)], "plan_cut": why}
    kept, dropped = cuts.dedupe(segs, window=lambda s: (s.start_time_ms / 1000, s.end_time_ms / 1000),
                                score=lambda s: s.virality_score)
    for s in dropped:
        logging.getLogger("kce.cuts").info("planned clip %r (%.1f-%.1fs) dropped: overlaps a higher-scored clip",
                                           s.summary, s.start_time_ms / 1000, s.end_time_ms / 1000)
        _STATE["dropped"].append({"title": s.summary, "window": [s.start_time_ms / 1000, s.end_time_ms / 1000],
                                  "score": round(float(s.virality_score or 0), 4), "reason": "overlaps a higher-scored clip"})
    res.segments = kept
    res.total_clips = len(kept)
    return res


def _install_variant_renders(pipe, variants_dir: str, review: bool) -> None:
    """Every clip the pipeline renders also gets its clean variant and a
    sidecar (``<key>.clean.mp4``, ``<key>.json`` in ``variants_dir``; key =
    the planned ``<start_ms>-<end_ms>`` the artifact reports). The cut gets a
    last word-edge check (with the cut review on, its reviewed sentence edges
    stay; only the air around the words is set)."""
    from app.services import cuts
    os.makedirs(variants_dir, exist_ok=True)
    render = pipe.rendering_service.render_clip

    async def render_with_variants(rr):
        key = f"{rr.start_time_ms}-{rr.end_time_ms}"
        words = _segment_words(_STATE["segments"]) or _STATE["words"]
        a, b = rr.start_time_ms / 1000, rr.end_time_ms / 1000
        lo, hi = _STATE["durations"]
        na, nb, why = cuts.refine_bounds(words, a, b, sentence=not review, min_dur=lo, max_dur=hi)
        if hi and nb - na > hi + 1:
            na, nb, why = cuts.refine_bounds(words, a, b, sentence=False)
        rr.start_time_ms, rr.end_time_ms = int(round(na * 1000)), int(round(nb * 1000))
        rr.apply_padding = False                 # the air is part of the cut now
        if _STATE["segments"]:
            rr.transcript_segments = [s for s in _STATE["segments"]
                                      if s.end_time_ms > rr.start_time_ms and s.start_time_ms < rr.end_time_ms]
        rr.clean_output_path = os.path.join(variants_dir, f"{key}.clean.mp4")
        rr.sidecar_path = os.path.join(variants_dir, f"{key}.json")
        _STATE["cuts"][key] = why
        return await render(rr)

    pipe.rendering_service.render_clip = render_with_variants


# ── the engine's cut review on the host LLM chain ─────────────────────────
_JUDGE_SYSTEM = (
    "You are a strict, evidence-based editor judging ONE excerpt that would be cut from a longer video and "
    "posted on its own as a short clip. Judge ONLY from the transcript evidence in STATE (the excerpt and "
    "what comes before and after it). A new viewer sees only the excerpt.\n"
    "Answer EVERY question in QUESTIONS by its key:\n"
    "- type \"noul\": {\"type\": \"noul\", \"noul\": p} where p (0..1) is the probability that the TRUE "
    "criterion holds (criteria.true) rather than the FALSE one (criteria.false). Be calibrated: 0.9+ only "
    "when the evidence clearly supports it.\n"
    "- type \"choice\": {\"type\": \"choice\", \"choice\": key, \"probabilities\": {every key: p}} with "
    "probabilities summing to 1 and the chosen key the most likely.\n"
    "- type \"score\": {\"type\": \"score\", \"score\": n} with n from 0 to the number of levels minus 1.\n"
    "Return ONLY one JSON object: {\"answers\": {key: judgment, ...}}.")


def _judge(state: dict, questions: dict) -> dict:
    """One Jev request answered by the host LLM chain, in the Decisions API shape."""
    from clip_engine.services import jev_service
    prompt = json.dumps({"STATE": state, "QUESTIONS": questions}, ensure_ascii=False)
    text, _served = _host_llm(_JUDGE_SYSTEM, prompt, 2000, prefer=("gemini",), purpose="Cut check",
                              task="cut_check")
    import re as _re
    m = _re.search(r"\{.*\}", text or "", _re.S)
    data = json.loads(m.group(0)) if m else {}
    raw = data.get("answers") if isinstance(data.get("answers"), dict) else data
    answers = {}
    for key, q in questions.items():
        a = raw.get(key) if isinstance(raw, dict) else None
        a = a if isinstance(a, dict) else {}
        kind = q["type"]
        if kind == "noul":
            try:
                p = float(a.get("noul", a.get("p", 0.0)))
            except (TypeError, ValueError):
                p = 0.0
            answers[key] = {"type": "noul", "noul": min(1.0, max(0.0, p))}
        elif kind == "choice":
            opts = list(q["criteria"])
            probs = a.get("probabilities") if isinstance(a.get("probabilities"), dict) else {}
            clean = {}
            for o in opts:
                try:
                    clean[o] = max(0.0, float(probs.get(o, 0.0)))
                except (TypeError, ValueError):
                    clean[o] = 0.0
            pick = a.get("choice") if a.get("choice") in opts else None
            total = sum(clean.values())
            if total <= 0:
                pick = pick or opts[-1]
                clean = {o: (1.0 if o == pick else 0.0) for o in opts}
            else:
                clean = {o: v / total for o, v in clean.items()}
                pick = max(clean, key=clean.get)       # the choice is the most likely option
            answers[key] = {"type": "choice", "choice": pick, "probabilities": clean}
        else:
            levels = len(q["criteria"])
            try:
                n = float(a.get("score", 0))
            except (TypeError, ValueError):
                n = 0.0
            answers[key] = {"type": "score", "score": min(levels - 1, max(0, round(n)))}
    return {"model": jev_service.MODEL,
            "usage": {"input_tokens": len(prompt) // 4, "output_tokens": len(text or "") // 4},
            "answers": answers}


def _install_host_review() -> None:
    """Point the engine's Jev review (judgments + boundary repairs) at the host LLM chain."""
    from clip_engine.services import ai_clipping_pipeline, coherence_review, jev_service

    class HostJev(jev_service.JevService):
        def __init__(self, api_key="", **kw):
            kw.pop("transport", None)
            super().__init__("host", **kw)

        async def _post_with_retries(self, encoded, record):
            payload = json.loads(encoded)
            return await asyncio.to_thread(_judge, payload.get("state") or {}, payload.get("questions") or {})

    async def host_chat(client, payload):
        msgs = payload.get("messages") or []
        system = next((m["content"] for m in msgs if m.get("role") == "system"), "")
        user = "\n\n".join(m["content"] if isinstance(m.get("content"), str) else json.dumps(m.get("content"))
                            for m in msgs if m.get("role") != "system")
        schema = ((payload.get("response_format") or {}).get("json_schema") or {}).get("schema")
        if schema:
            system += ("\n\nReturn ONLY one JSON object (no prose, no code fences) that validates against this "
                       "JSON schema:\n" + json.dumps(schema))
        text, served = await asyncio.to_thread(_host_llm, system, user, int(payload.get("max_tokens") or 4096),
                                               ("gemini",), "Cut repair", "cut_repair")
        usage = {"prompt_tokens": 0, "completion_tokens": 0, "total_tokens": 0, "cost": 0.0}
        return ({"model": f"host/{served}", "usage": usage,
                 "choices": [{"message": {"content": text}, "finish_reason": "stop"}]}, usage)

    ai_clipping_pipeline.JevService = HostJev
    coherence_review.chat_completion = host_chat


# CaptionStyle fields that may be overridden on top of a preset (YTA_CLIP_CAPTION_CUSTOM).
STYLE_FIELDS = {
    "font_name": str, "font_size": int, "uppercase": bool, "max_words_per_line": int,
    "primary_color": str, "highlight_color": str, "outline_color": str, "outline_width": int,
    "highlight_box_color": str, "glow_color": str, "line_box_color": str, "emphasis_color": str,
    "shadow_opacity": float, "future_words": str, "karaoke_fill": bool, "entrance_pop": bool,
    "word_by_word_highlight": bool,
    # pixel sizes the editor's caption scale changes together with font_size
    "shadow_blur": int, "shadow_offset": int, "shadow_spread": int, "highlight_box_padding": int,
    "glow_radius": int, "glow_blur": int, "line_box_padding": int,
}


def make_style(preset, custom):
    """A preset CaptionStyle with the user's overrides applied (unknown keys ignored;
    an empty string clears an optional colour such as the highlight pill)."""
    from clip_engine.config import get_caption_preset
    style = get_caption_preset(preset or "pop")
    for key, val in (custom or {}).items():
        kind = STYLE_FIELDS.get(key)
        if kind is None or val is None:
            continue
        try:
            if kind is str:
                val = str(val).strip() or None
                if val is None and key in ("font_name", "primary_color", "outline_color", "future_words"):
                    continue
            elif kind is bool:
                val = bool(val)
            else:
                val = kind(val)
            setattr(style, key, val)
        except (TypeError, ValueError):
            continue
    return style


def manual_plan(framing, start_ms, end_ms, width, height):
    """The editor's scenes -> the engine's manual ClipLayoutPlan.

    framing = {"scenes": [{"at": s_from_clip_start, "layout": "fill"|"split"|"fit",
                           "crops": [[x, y, w, h], ...] (0-1 of the source), "move": s}]}
    A scene with "move" pans smoothly from the previous crop instead of cutting."""
    from clip_engine.services.layout_analyzer import ClipLayoutPlan, LayoutType, ShotLayout
    kinds = {"fill": LayoutType.TALKING_HEAD, "split": LayoutType.TWO_SHOT, "fit": LayoutType.SCREEN}
    scenes = sorted((framing or {}).get("scenes") or [], key=lambda x: float(x.get("at") or 0))
    if not scenes:
        return None
    scenes[0] = {**scenes[0], "at": 0}
    shots, prev = [], None
    for i, sc in enumerate(scenes):
        layout = sc.get("layout") if sc.get("layout") in kinds else "fill"
        crops = [] if layout == "fit" else [[max(0.0, min(1.0, float(v))) for v in c][:4]
                                            for c in (sc.get("crops") or [])]
        if layout != "fit" and len(crops) != (2 if layout == "split" else 1):
            layout, crops = "fit", []
        at = start_ms + int(round(float(sc.get("at") or 0) * 1000))
        nxt = (start_ms + int(round(float(scenes[i + 1].get("at") or 0) * 1000))
               if i + 1 < len(scenes) else end_ms)
        a, b = max(start_ms, at), min(end_ms, nxt)
        if a >= b:
            continue
        move = int(round(float(sc.get("move") or 0) * 1000))
        if move and prev and prev["layout"] == layout and layout != "fit":
            m_end = min(b, at + move)
            if a < m_end:
                shots.append(ShotLayout(a - start_ms, m_end - start_ms, kinds[layout], source="manual",
                                        manual_crops=crops, manual_from_crops=prev["crops"],
                                        manual_transition_start_ms=at - start_ms, manual_transition_ms=move))
                a = m_end
        if a < b:
            shots.append(ShotLayout(a - start_ms, b - start_ms, kinds[layout], source="manual", manual_crops=crops))
        prev = {"layout": layout, "crops": crops}
    return ClipLayoutPlan(shots, width, height) if shots else None


def words_to_result(svc, res: dict, start_s, end_s, result_cls):
    """Host transcript {words:[{word,start,end}]} → engine TranscriptionResult."""
    duration = float(res.get("duration") or 0.0)
    words = res.get("words") or []
    if start_s is not None or end_s is not None:
        lo = (start_s or 0.0) - 5.0
        hi = (end_s if end_s is not None else 1e12) + 5.0
        words = [w for w in words if lo <= w["start"] <= hi]
    if duration <= 0 and words:
        duration = max(w["end"] for w in words)
    clean = []
    for w in words:
        txt = " ".join(str(w.get("word", "")).split())
        if not txt:
            continue
        s = max(0.0, float(w["start"]))
        e = min(max(s, float(w["end"])), duration + 0.9)
        clean.append({"word": txt, "start": s, "end": e})
    if not clean:
        return result_cls(segments=[], full_text="", language=res.get("language"),
                          duration_seconds=duration, provider="local", model=str(res.get("model", "")))
    r = svc._parse_openrouter_response({"text": " ".join(w["word"] for w in clean), "words": clean,
                                        "language": res.get("language") or None},
                                       duration, "local/faster-whisper")
    r.provider = "local"
    r.api_costs = None
    return r


# ── actions ────────────────────────────────────────────────────────────────
async def action_auto(req: dict) -> dict:
    from clip_engine.config import get_caption_preset
    from clip_engine.services.ai_clipping_pipeline import AIClippingPipeline, ClippingJobRequest

    LocalWhisper, HostPlanner = _make_services()
    if req.get("review"):
        _install_host_review()
    last = [0.0]

    def progress(p) -> None:
        now = time.time()
        if now - last[0] < 0.7 and p.progress_percent < 100:
            return
        last[0] = now
        _out({"type": "progress", "percent": round(float(p.progress_percent or 0), 1),
              "step": p.current_step, "clips_done": p.clips_completed, "clips_total": p.total_clips})

    pipe = AIClippingPipeline(progress_callback=progress)
    pipe.transcription_service = LocalWhisper()
    pipe.intelligence_planner = HostPlanner()
    variants_dir = req.get("variants_dir") or os.path.join(req["output_dir"], req["job_id"] + "-variants")
    _STATE["review"] = bool(req.get("review"))
    _install_variant_renders(pipe, variants_dir, bool(req.get("review")))
    preset = req.get("caption_preset") or "pop"
    count = req.get("count")
    job = ClippingJobRequest(
        video_url=req["source_path"], job_id=req["job_id"],
        max_clips=int(count) if count else None, auto_clip_count=not count,
        duration_ranges=req.get("ranges") or ["short"],
        target_platform=req.get("platform") or "tiktok",
        include_captions=bool(req.get("captions", True)),
        caption_style=make_style(preset, req.get("caption_custom")), caption_preset=preset,
        include_title=bool(req.get("title_card", True)),
        aspect_ratio=req.get("aspect") or "9:16",
        layout_style=req.get("layout") or "auto",
        pacing=req.get("pacing") or "tight",
        clip_request=req.get("clip_request") or None,
        keyterms=req.get("keyterms") or None,
        start_time_seconds=req.get("start"), end_time_seconds=req.get("end"),
        workflow="automatic",
        caption_y=float(req["caption_y"]) if req.get("caption_y") not in (None, "") else None,
    )
    result = await pipe.process_video(job)
    if result.output is None:
        err = result.error or "the engine produced no clips"
        # The engine reports a generic "Processing failed"; when the reason was
        # that no AI answered, say so (a review that "could not finish" is
        # retried by the parent without the review, so keep that message).
        why = _no_ai_failure()
        if (why is not None and getattr(result, "failure_stage", None) == "planning"
                and "could not finish" not in err.lower()):
            raise why
        raise RuntimeError(err)
    return {"type": "result", "status": str(getattr(result.status, "value", result.status)),
            "output": asdict(result.output), "seconds": round(result.processing_time_seconds, 1),
            "variants_dir": variants_dir,
            "notes": {"plan": _STATE["plan"], "cuts": _STATE["cuts"], "dropped": _STATE["dropped"],
                      "insights": _STATE["insights"]}}


def segments_plan(segments, start_ms, end_ms, width, height):
    """Editor crop segments (SOURCE seconds) → the engine's manual ClipLayoutPlan.

    segments = [{"start", "end", "panels": [{"from": box, "to": box, "t0", "t1",
                 "ease": "hold" | "linear" | "smooth"}]}] with boxes [x, y, w, h]
    (0-1 of the source); one panel = single 9:16 crop, two = split (top, bottom).
    A moving panel runs over its keyframe span [t0, t1]; the segment shows its part."""
    from clip_engine.services.layout_analyzer import ClipLayoutPlan, LayoutType, ShotLayout

    def box(v):
        x, y, w, h = (max(0.0, min(1.0, float(c))) for c in v[:4])
        w, h = max(0.01, min(w, 1 - x)), max(0.01, min(h, 1 - y))
        return [x, y, w, h]

    shots = []
    for seg in segments or []:
        a = max(start_ms, int(round(float(seg["start"]) * 1000)))
        b = min(end_ms, int(round(float(seg["end"]) * 1000)))
        panels = seg.get("panels") or []
        if b <= a or len(panels) not in (1, 2):
            continue
        crops, motion = [], []
        for p in panels:
            src, dst = box(p["from"]), box(p["to"])
            if p.get("ease") == "hold" or src == dst:
                crops.append(src)
                motion.append(None)
            else:
                t0 = int(round(float(p["t0"]) * 1000)) - start_ms
                t1 = int(round(float(p["t1"]) * 1000)) - start_ms
                crops.append(dst)
                motion.append((src, dst, t0, max(1, t1 - t0), "linear" if p.get("ease") == "linear" else "smooth"))
        kind = LayoutType.TWO_SHOT if len(panels) == 2 else LayoutType.TALKING_HEAD
        shots.append(ShotLayout(a - start_ms, b - start_ms, kind, source="manual", manual_crops=crops,
                                manual_motion=motion if any(motion) else []))
    if not shots:
        return None
    shots[0].start_ms = 0
    shots[-1].end_ms = end_ms - start_ms
    return ClipLayoutPlan(shots, width, height)


async def action_render(req: dict) -> dict:
    """Render one window [start, end] of a source with smart framing + captions.

    Optional editor fields: ``ranges`` (kept SOURCE seconds — exact cuts, no
    pacing), ``segments`` (editor crops, see :func:`segments_plan`), ``layout``
    auto | single | split | fit, ``speed``, ``hook``, ``preview``,
    ``clean_output_path`` + ``sidecar_path`` (variants), ``face_hint``
    ([[t source s, [[x, y, w, h]…]]…]: faces from an earlier analysis)."""
    from clip_engine.services.layout_analyzer import Box
    from clip_engine.services.rendering_service import RenderingService, RenderRequest
    from clip_engine.services.transcription_service import TranscriptionResult
    from clip_engine.services.video_downloader import VideoDownloaderService

    LocalWhisper, _ = _make_services()
    src = req["source_path"]
    meta = await VideoDownloaderService()._get_video_metadata_ffprobe(src)
    start_ms = int(round(float(req["start"]) * 1000))
    end_ms = int(round(float(req["end"]) * 1000))
    words = req.get("words")
    if words is None:
        from app.services import transcribe as tr
        res = await asyncio.to_thread(tr.transcribe, src)
    else:  # explicit words (a voice-over, or the editor's caption text) in SOURCE time
        res = {"words": words, "duration": meta.duration_seconds, "language": req.get("language")}
    tres = words_to_result(LocalWhisper(), res, None, None, TranscriptionResult)
    segs = [s for s in tres.segments if s.end_time_ms > start_ms and s.start_time_ms < end_ms]
    preset = req.get("caption_preset") or "pop"
    out = req["output_path"]
    Path(out).parent.mkdir(parents=True, exist_ok=True)
    last = [0.0]

    def progress(detail, percent=None) -> None:
        now = time.time()
        if now - last[0] < 0.7:
            return
        last[0] = now
        _out({"type": "progress", "percent": round(float(percent or 0), 1), "step": str(detail)})

    layout = req.get("layout") or "auto"
    style = {"single": "fill", "split": "auto"}.get(layout, layout)
    ranges = req.get("ranges")
    rr = RenderRequest(
        video_path=src, output_path=out, start_time_ms=start_ms, end_time_ms=end_ms,
        source_width=meta.width, source_height=meta.height,
        transcript_segments=segs, include_captions=bool(req.get("captions", True)) and bool(segs),
        caption_style=make_style(preset, req.get("caption_custom")),
        caption_y=float(req["caption_y"]) if req.get("caption_y") not in (None, "") else None,
        title_text=req.get("title") or None, include_title=bool(req.get("title_card", True)),
        emphasis_words=req.get("emphasis") or [],
        # The engine's channel banner doubles as the on-screen source credit.
        banner_platform="credit" if req.get("banner") else None,
        banner_channel_url=req.get("banner") or None,
        aspect_ratio=req.get("aspect") or "9:16", layout_style=style,
        pacing=req.get("pacing") or "natural", video_speed=float(req.get("speed") or 1.0),
        include_audio=True, apply_padding=bool(req.get("padding", True)) and not ranges,
        progress_callback=progress,
        clean_output_path=req.get("clean_output_path") or None, sidecar_path=req.get("sidecar_path") or None,
        hook_text=req.get("hook") or None, preview=bool(req.get("preview")),
    )
    if ranges:
        # exact editor cuts: the kept pieces as selected, no pacing
        kept = [(max(start_ms, int(round(float(a) * 1000))), min(end_ms, int(round(float(b) * 1000))))
                for a, b in ranges]
        rr.manual_ranges_ms = [(a, b) for a, b in kept if b > a]
        rr.pacing = "natural"
    plan = None
    if (req.get("aspect") or "9:16") == "9:16":
        if req.get("segments"):
            plan = segments_plan(req["segments"], start_ms, end_ms, meta.width, meta.height)
        elif req.get("framing"):
            plan = manual_plan(req.get("framing") or {}, start_ms, end_ms, meta.width, meta.height)
    if plan is not None:
        # exact editor framing: the engine renders these crops — no face tracking,
        # no padding, the window as selected (pacing cannot move the cuts)
        rr.manual_plan = plan
        if not rr.manual_ranges_ms:
            rr.manual_ranges_ms = [(start_ms, end_ms)]
        rr.apply_padding = False
        rr.face_hint = [(int(round(float(t) * 1000)) - start_ms, [Box(*[float(c) for c in b[:4]]) for b in boxes])
                        for t, boxes in (req.get("face_hint") or []) if start_ms <= float(t) * 1000 <= end_ms]
    r = await RenderingService().render_clip(rr)
    return {"type": "result", "output_path": r.output_path, "duration_ms": r.duration_ms,
            "layout_type": r.layout_type, "removed_ms": r.removed_ms,
            "render_fallback": r.render_fallback, "shots": r.layout_shots,
            "clean_output_path": rr.clean_output_path if rr.clean_output_path and not rr.preview else None,
            "sidecar_path": rr.sidecar_path}


def main() -> int:
    # Anything the engine (or a library) prints goes to stderr; stdout is the protocol.
    sys.stdout = sys.stderr
    logging.basicConfig(level=logging.INFO, stream=sys.stderr,
                        format="%(asctime)s %(levelname)s %(name)s: %(message)s")
    try:
        req = json.loads(sys.stdin.read() or "{}")
    except ValueError:
        _out({"type": "error", "message": "bad request"})
        return 1
    _setup(req["work_root"], req["output_dir"])
    from app.services import agentlog
    agentlog.SINK = lambda rec: _out({"type": "ai", "data": rec})    # the parent shows them live
    if req.get("review"):
        os.environ["JEV_ENABLED"] = "true"       # before the engine reads its settings
    action = req.get("action", "auto")
    try:
        fn = {"auto": action_auto, "render": action_render}[action]
        res = asyncio.run(fn(req))
        _out(res)
        return 0
    except KeyError:
        _out({"type": "error", "message": f"unknown action {action}"})
        return 1
    except Exception as e:  # noqa: BLE001
        msg = " ".join(str(e).split()) or e.__class__.__name__
        why = _no_ai_failure()
        if why is not None and not isinstance(e, NoAIError) and msg == "Processing failed":
            e, msg = why, str(why)
        try:
            from clip_engine.error_policy import safe_processing_error
            friendly = safe_processing_error(e)
        except Exception:  # noqa: BLE001
            friendly = ""
        _out({"type": "error", "message": msg[:600], "friendly": friendly,
              "kind": e.__class__.__name__, "trace": traceback.format_exc()[-2500:]})
        return 1


if __name__ == "__main__":
    sys.exit(main())
