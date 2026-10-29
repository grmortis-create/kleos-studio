"""Measurable clip features for a virality score.

Cheap by design: words and face metrics come from the render itself (its
sidecar); audio and picture are measured with ONE FFmpeg pass over the clean
variant (ebur128 loudness, silencedetect, scene changes) plus two one-frame
grabs for the loop check. Units are documented in README → "Editor API".
"""
from __future__ import annotations

import logging
import math
import re
import shutil
import subprocess

from .captions import fold
from .cuts import DANGLING, ends_sentence

log = logging.getLogger("features")

HOOK_SEC = 3.0
SILENCE_DB = -35
SILENCE_MIN = 0.3
SCENE_THRESHOLD = 0.3

_EN_CLAIM = re.compile(
    r"\b(never|always|nobody|no one|everyone|everybody|secret|truth|mistakes?|wrong|worst|best|biggest|"
    r"only|stop|don'?t|must|need to|have to|here'?s|the reason|nobody tells|won'?t believe|i bet|"
    r"guarantee|literally|insane|crazy|shocking|actually|the problem|warning|million|billion)\b")
_EN_LIST = re.compile(r"\b\d+\s+(ways|things|reasons|tips|mistakes|signs|steps|rules|secrets)\b")
_EN_OPEN = re.compile(r"^(why|how|what|who|when|did you|have you|do you|would you|imagine|what if|if you)\b")
# folded Greek (lower case, no accents, final sigma as σ)
_GR_CLAIM = re.compile(
    r"(ποτε|παντα|κανεισ|κανενασ|κανεναν|ολοι|μυστικο|αληθεια|λαθοσ|λαθη|χειροτερ|καλυτερ|μονο|σταματ|"
    r"πρεπει να|δεν θα πιστεψ|σασ λεω|σου λεω|ο λογοσ|γι αυτο|τρελο|απιστευτ|σοκ|εκατομμυρι|προσοχη|"
    r"το προβλημα|ειλικρινα|ουτε καν)")
_GR_OPEN = re.compile(r"^(γιατι|πωσ|τι |ποιοσ|ποια|ποιο|ξερεισ|ξερατε|φανταστειτε|αν |εχετε|εχεισ|μηπωσ)")


def hook_signals(text: str) -> list[str]:
    """Why a hook reads as a question or a strong claim ([] = it does not)."""
    raw = str(text or "")
    f = fold(raw)
    out = []
    if "?" in raw or ";" in raw or "\u037e" in raw:
        out.append("question_mark")
    for rx, name in ((_EN_OPEN, "question_opening"), (_GR_OPEN, "question_opening")):
        if rx.search(f) and "question_opening" not in out:
            out.append(name)
    for rx in (_EN_CLAIM, _EN_LIST, _GR_CLAIM):
        m = rx.search(f)
        if m:
            out.append("claim:" + m.group(0).strip())
    return out


def _tokens(words: list[dict]) -> list[str]:
    toks = []
    for w in words:
        t = re.sub(r"[^\w]", "", fold(w.get("word", "")))
        if t:
            toks.append(t)
    return toks


def word_features(words: list[dict], duration: float, *, next_source_gap: float | None = None,
                  speech_sec: float | None = None, captioned: bool = True) -> dict:
    """Features from the clip's own words (clip seconds, after cuts and speed).

    ``next_source_gap``: seconds from the last kept word to the next word of
    the source (None = unknown / end of the source); ``speech_sec``: speech
    time in the clip (for caption coverage; defaults to the words' time)."""
    ws = [w for w in words if str(w.get("word", "")).strip()]
    duration = max(0.001, float(duration))
    out: dict = {"duration_sec": round(duration, 3), "word_count": len(ws)}
    if not ws:
        out.update({"first_word_sec": None, "hook_text": "", "hook_words": 0, "words_per_sec": 0.0,
                    "words_per_sec_hook": 0.0, "ends_on_sentence": False, "end_gap_sec": round(duration, 3),
                    "speech_gap_ratio": 1.0, "longest_gap_sec": round(duration, 3), "caption_coverage": 0.0,
                    "question_or_claim_in_hook": False, "hook_signals": [], "loop_word_similarity": 0.0})
        return out
    hook = [w for w in ws if float(w["start"]) < HOOK_SEC]
    hook_text = " ".join(str(w["word"]).strip() for w in hook)
    last = ws[-1]
    bare = str(last["word"]).strip().strip(",;:-—\"'«»“”‘’").lower()
    ends = ends_sentence(last["word"]) or (
        bare not in DANGLING and (next_source_gap is None or next_source_gap >= 0.6))
    gaps = [max(0.0, float(ws[0]["start"]))]
    gaps += [max(0.0, float(b["start"]) - float(a["end"])) for a, b in zip(ws, ws[1:])]
    gaps.append(max(0.0, duration - float(last["end"])))
    silent = sum(g for g in gaps if g >= SILENCE_MIN)
    spoken = sum(max(0.0, float(w["end"]) - float(w["start"])) for w in ws)
    total_speech = speech_sec if speech_sec else spoken
    signals = hook_signals(hook_text)
    a, b = _tokens(ws[:6]), _tokens(ws[-6:])
    sim = len(set(a) & set(b)) / max(1, len(set(a) | set(b))) if a and b else 0.0
    out.update({
        "first_word_sec": round(float(ws[0]["start"]), 3),
        "hook_text": hook_text,
        "hook_words": len(hook),
        "words_per_sec": round(len(ws) / duration, 3),
        "words_per_sec_hook": round(len(hook) / min(HOOK_SEC, duration), 3),
        "ends_on_sentence": bool(ends),
        "end_gap_sec": round(max(0.0, duration - float(last["end"])), 3),
        "speech_gap_ratio": round(min(1.0, silent / duration), 3),
        "longest_gap_sec": round(max(gaps), 3),
        "caption_coverage": round(min(1.0, spoken / total_speech), 3) if captioned and total_speech > 0 else 0.0,
        "question_or_claim_in_hook": bool(signals),
        "hook_signals": signals,
        "loop_word_similarity": round(sim, 3),
    })
    return out


# ── FFmpeg measurements ────────────────────────────────────────────────────
_M = re.compile(r"\bt:\s*([\d.]+)\s+TARGET:.*?\bM:\s*(-?[\d.]+|-inf)")
_I = re.compile(r"Integrated loudness:\s*\n?\s*I:\s*(-?[\d.]+|-inf)\s*LUFS")
_SIL_START = re.compile(r"silence_start:\s*(-?[\d.]+)")
_SIL_END = re.compile(r"silence_end:\s*(-?[\d.]+)\s*\|\s*silence_duration:\s*([\d.]+)")
_SCENE = re.compile(r"Parsed_showinfo.*?pts_time:\s*([\d.]+)")


def parse_ffmpeg_report(text: str, duration: float) -> dict:
    """ebur128 + silencedetect + showinfo(scene) stderr → numbers."""
    out: dict = {}
    m = _I.search(text)
    if m and m.group(1) != "-inf":
        out["loudness_lufs"] = round(float(m.group(1)), 2)
    # momentary loudness needs 0.4 s of audio before it means anything
    moments = [(float(t), max(-70.0, float(v))) for t, v in _M.findall(text) if v != "-inf" and float(t) >= 0.4]
    if moments:
        # 2 s windows of the 100 ms momentary loudness (energy average)
        energies = [10 ** (v / 10) for _, v in moments]
        win = 20
        if len(energies) >= win:
            sums = [sum(energies[i:i + win]) / win for i in range(0, len(energies) - win + 1)]
        else:
            sums = [sum(energies) / len(energies)]
        loud = max(sums)
        med = sorted(sums)[len(sums) // 2]
        if med > 0 and loud > 0:
            lu = 10 * math.log10(loud / med)
            out["loudness_peak_lu"] = round(lu, 2)
            out["loudness_peak_ratio"] = round(10 ** (lu / 20), 3)
    starts = [float(x) for x in _SIL_START.findall(text)]
    ends = [(float(e), float(d)) for e, d in _SIL_END.findall(text)]
    spans = [d for _, d in ends]
    if len(starts) > len(ends):                       # silence running to the end
        spans.append(max(0.0, duration - starts[-1]))
    if duration > 0:
        out["silence_ratio"] = round(min(1.0, sum(spans) / duration), 3)
        out["longest_silence_sec"] = round(max(spans), 3) if spans else 0.0
    cuts = sorted({round(float(t), 2) for t in _SCENE.findall(text) if float(t) > 0.15})
    out["scene_cut_times"] = cuts[:200]
    out["scene_cuts"] = len(cuts)
    out["cuts_per_10s"] = round(10 * len(cuts) / duration, 3) if duration > 0 else 0.0
    return out


def measure(path: str, duration: float) -> dict:
    """One FFmpeg pass over a rendered clip (clean variant preferred)."""
    exe = shutil.which("ffmpeg")
    if not exe:
        return {}
    cmd = [exe, "-hide_banner", "-nostdin", "-nostats", "-i", path,
           "-af", f"ebur128=framelog=info,silencedetect=noise={SILENCE_DB}dB:d={SILENCE_MIN}",
           "-vf", f"scale=160:-2,select='gt(scene,{SCENE_THRESHOLD})',showinfo",
           "-f", "null", "-"]
    try:
        p = subprocess.run(cmd, capture_output=True, text=True, encoding="utf-8", errors="replace", timeout=600)
    except Exception as e:  # noqa: BLE001
        log.warning("feature pass failed: %s", e)
        return {}
    return parse_ffmpeg_report(p.stderr or "", duration)


def _gray(path: str, at: str, sseof: bool) -> bytes:
    exe = shutil.which("ffmpeg")
    if not exe:
        return b""
    pos = ["-sseof", at] if sseof else ["-ss", at]
    try:
        p = subprocess.run([exe, "-hide_banner", "-nostdin", "-v", "error", *pos, "-i", path, "-frames:v", "1",
                            "-vf", "scale=32:56,format=gray", "-f", "rawvideo", "-"],
                           capture_output=True, timeout=60)
        return p.stdout or b""
    except Exception:  # noqa: BLE001
        return b""


def frame_similarity(path: str) -> float | None:
    """1 - mean absolute difference of the first and last frame (tiny grey)."""
    a, b = _gray(path, "0", False), _gray(path, "-0.25", True)
    if not a or len(a) != len(b):
        return None
    return round(1 - sum(abs(x - y) for x, y in zip(a, b)) / (255 * len(a)), 3)


def loop_hint(word_sim: float, frame_sim: float | None) -> float:
    """0-1: how well the end could loop into the start (heuristic: 40 % words,
    60 % picture; words only when the picture is unknown)."""
    if frame_sim is None:
        return round(word_sim, 3)
    # identical static shots score high on pixels alone; scale 0.7..1 to 0..1
    pic = max(0.0, min(1.0, (frame_sim - 0.7) / 0.3))
    return round(0.4 * word_sim + 0.6 * pic, 3)
