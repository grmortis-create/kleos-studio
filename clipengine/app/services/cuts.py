"""Exact cut points for clips (pure Python, no heavy imports).

Used by the engine worker (before a clip is rendered) and by the server (the
last check after the engine, and the editor). Every function here works on
host transcript words ``{"word", "start", "end"}`` in SOURCE seconds.

* :func:`refine_bounds` — a cut never starts or ends mid-word, prefers
  sentence edges and pauses, keeps 0.15-0.35 s of air around the speech and
  starts the first word within ``max_lead`` seconds of the clip start.
  It is idempotent: refining a refined cut changes nothing.
* :func:`dedupe` — overlapping clips of one job: the higher score stays.
* :func:`replay_overlap` — how much of a "Most replayed" peak a clip covers.
"""
from __future__ import annotations

import math
from typing import Iterable

SENTENCE_END = (".", "!", "?", "…", ";", "。", "؟")
_CLOSERS = "\"')]»”’"

# Words a sentence cannot end on, even before a long pause ("…older and greater He").
DANGLING = {"a", "an", "the", "and", "or", "but", "so", "because", "if", "when", "that", "than", "of",
            "to", "in", "on", "at", "for", "with", "from", "he", "she", "they", "we", "i", "you",
            "it's", "my", "his", "her", "their", "our", "your", "is", "are", "was", "were", "like",
            # Greek articles / conjunctions / prepositions
            "και", "ή", "αλλά", "ο", "η", "το", "οι", "τα", "τον", "την", "του", "της", "των", "τους",
            "σε", "στο", "στη", "στην", "στον", "στα", "στους", "στις", "με", "για", "από", "ότι",
            "που", "αν", "να", "θα", "δεν", "μην", "ένα", "μια", "μία", "έναν", "πως", "γιατί"}

# Air kept around the speech (seconds).
MIN_AIR = 0.15
LEAD_AIR = 0.25           # before the first word, when the pause allows it
TAIL_AIR = 0.30           # after the last word (Whisper word ends run early)
MAX_AIR = 0.35
MAX_LEAD = 0.6            # the first word starts within this of the clip start
ONSET_GUARD = 0.04        # never include the start of the next / previous word


def ends_sentence(word: str) -> bool:
    return str(word or "").strip().rstrip(_CLOSERS).endswith(SENTENCE_END)


def _bare(word: str) -> str:
    return str(word or "").strip().strip(",;:-—\"'«»“”‘’.!?…").lower()


def clean_words(words: Iterable[dict] | None) -> list[dict]:
    """Words with valid timings, in time order."""
    out = []
    for w in words or []:
        try:
            s, e = float(w["start"]), float(w["end"])
        except (KeyError, TypeError, ValueError):
            continue
        if not (math.isfinite(s) and math.isfinite(e)) or not str(w.get("word", "")).strip():
            continue
        out.append({**w, "start": s, "end": max(s, e)})
    out.sort(key=lambda w: (w["start"], w["end"]))
    return out


def _mid(w: dict) -> float:
    return (w["start"] + w["end"]) / 2


def refine_bounds(words: list[dict], a: float, b: float, *, pause: float = 0.6,
                  max_shift: float = 4.0, max_extend: float = 7.0,
                  min_dur: float | None = None, max_dur: float | None = None,
                  sentence: bool = True) -> tuple[float, float, dict]:
    """Sentence- and word-safe cut points for the window [a, b] (seconds).

    1. The first/last word is the one whose middle is inside the window, so a
       cut never splits a word.
    2. With ``sentence``: a start on the tail of a sentence moves back to the
       sentence start (at most ``max_shift`` s) or forward to the next one; an
       end in the middle of a sentence moves forward to its end (at most
       ``max_extend`` s) or back to the previous sentence end. A pause of
       ``pause`` s counts as a sentence edge unless the word before it cannot
       end a sentence ("and", "the", "και"...).
    3. Air: up to LEAD_AIR before the first word and TAIL_AIR after the last
       one, never reaching into a neighbouring word (MIN_AIR..MAX_AIR when the
       pause allows; less when the speakers leave no gap).

    Returns ``(start, end, reasons)``; ``reasons`` says which rule moved each
    edge. Without words the window comes back unchanged.
    """
    ws = clean_words(words)
    a, b = float(a), float(b)
    reasons: dict = {"from": [round(a, 3), round(b, 3)], "start": [], "end": []}
    inside = [i for i, w in enumerate(ws) if a <= _mid(w) <= b]
    if not inside:
        reasons["note"] = "no speech in the window"
        return round(a, 3), round(b, 3), reasons
    first, last = inside[0], inside[-1]

    def edge_before(i: int) -> bool:           # a sentence starts at word i
        return i == 0 or ends_sentence(ws[i - 1]["word"]) or ws[i]["start"] - ws[i - 1]["end"] >= pause

    def edge_after(i: int) -> bool:            # a sentence ends at word i
        if i == len(ws) - 1 or ends_sentence(ws[i]["word"]):
            return True
        return _bare(ws[i]["word"]) not in DANGLING and ws[i + 1]["start"] - ws[i]["end"] >= pause

    f, l = first, last
    if sentence:
        if edge_before(f):
            reasons["start"].append("sentence_start" if (f == 0 or ends_sentence(ws[f - 1]["word"])) else "pause")
        else:
            j = f
            while j > 0 and not edge_before(j) and ws[f]["start"] - ws[j - 1]["start"] <= max_shift:
                j -= 1
            if edge_before(j):
                f = j
                reasons["start"].append("moved_back_to_sentence_start")
            else:
                k = f
                while k < l and not edge_before(k) and ws[k]["start"] - ws[f]["start"] <= max_shift:
                    k += 1
                if edge_before(k) and k < l:
                    f = k
                    reasons["start"].append("moved_forward_to_next_sentence")
                else:
                    reasons["start"].append("no_sentence_edge_near")
        if edge_after(l):
            reasons["end"].append("sentence_end" if (l == len(ws) - 1 or ends_sentence(ws[l]["word"])) else "pause")
        else:
            j = l
            while j < len(ws) - 1 and not edge_after(j) and ws[j + 1]["end"] - ws[l]["end"] <= max_extend:
                j += 1
            if edge_after(j):
                l = j
                reasons["end"].append("extended_to_sentence_end")
            else:
                k = l - 1
                while k > f and not edge_after(k) and ws[l]["end"] - ws[k]["end"] <= max_shift:
                    k -= 1
                if k > f and edge_after(k):
                    l = k
                    reasons["end"].append("moved_back_to_sentence_end")
                else:
                    reasons["end"].append("no_sentence_edge_near")
        dur = ws[l]["end"] - ws[f]["start"]
        if (min_dur and dur + 2 * MIN_AIR < min_dur) or (max_dur and dur > max_dur):
            # the sentence moves broke the planner's length limits: word edges only
            f, l = first, last
            reasons["start"].append("length_limit_kept_planned_start")
            reasons["end"].append("length_limit_kept_planned_end")

    # word edges + air
    gap_before = ws[f]["start"] - ws[f - 1]["end"] if f > 0 else ws[f]["start"]
    lead = max(0.0, min(LEAD_AIR, gap_before - ONSET_GUARD))
    na = max(0.0, ws[f]["start"] - lead)
    gap_after = ws[l + 1]["start"] - ws[l]["end"] if l + 1 < len(ws) else math.inf
    tail = max(0.0, min(TAIL_AIR, gap_after - ONSET_GUARD))
    nb = ws[l]["end"] + tail
    if a < ws[f]["start"] - MAX_LEAD and na > a:
        reasons["start"].append("dead_air_trimmed")
    if lead < MIN_AIR:
        reasons["start"].append("tight_gap_before_first_word")
    if tail < MIN_AIR:
        reasons["end"].append("tight_gap_after_last_word")
    reasons.update({
        "to": [round(na, 3), round(nb, 3)],
        "first_word": {"text": ws[f]["word"], "start": round(ws[f]["start"], 3)},
        "last_word": {"text": ws[l]["word"], "end": round(ws[l]["end"], 3)},
        "lead_air": round(ws[f]["start"] - na, 3), "tail_air": round(nb - ws[l]["end"], 3),
        "ends_on_sentence": ends_sentence(ws[l]["word"]),
    })
    return round(na, 3), round(nb, 3), reasons


def overlap(a: tuple[float, float], b: tuple[float, float]) -> float:
    """Seconds two windows share (0 when they do not touch)."""
    return max(0.0, min(a[1], b[1]) - max(a[0], b[0]))


def dedupe(items: list, *, window=lambda x: (x["start"], x["end"]), score=lambda x: x.get("score") or 0,
           min_overlap: float = 1.0) -> tuple[list, list]:
    """Overlapping clips: the higher score stays (ties: the earlier one).

    Two clips overlap when they share more than ``min_overlap`` seconds.
    Returns ``(kept, dropped)``; ``kept`` is in the input order."""
    order = sorted(range(len(items)), key=lambda i: (-float(score(items[i]) or 0), i))
    kept_idx: list[int] = []
    dropped: list = []
    for i in order:
        w = window(items[i])
        if any(overlap(w, window(items[k])) > min_overlap for k in kept_idx):
            dropped.append(items[i])
        else:
            kept_idx.append(i)
    keep = set(kept_idx)
    return [x for i, x in enumerate(items) if i in keep], dropped


PEAK_HALF = 7.5            # a replay peak counts as the 15 s around its highest point


def replay_overlap(window: tuple[float, float], peaks: Iterable[float]) -> tuple[float, list[float]]:
    """(0-1 share of the best covered peak zone, peaks that touch the window).

    ``window`` and ``peaks`` are in full-video seconds."""
    best, hit = 0.0, []
    for p in peaks or []:
        try:
            p = float(p)
        except (TypeError, ValueError):
            continue
        share = overlap(window, (p - PEAK_HALF, p + PEAK_HALF)) / (2 * PEAK_HALF)
        if share > 0:
            hit.append(round(p, 1))
        best = max(best, share)
    return round(best, 3), hit
