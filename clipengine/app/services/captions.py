"""Caption files for a rendered clip (pure Python).

The words come from the render itself (the exact words that were burned in,
on the clip's own timeline after cuts and speed), so ``captions.srt`` /
``.vtt`` / ``.json`` say the same as the video. Cues are short for a 9:16
frame: at most two lines of ``LINE_CHARS`` characters, at most ``MAX_CUE_S``
on screen, broken at sentence ends and pauses. Text keeps its natural case
(the burned-in style may be upper case; uploaded subtitles should not shout).
"""
from __future__ import annotations

import json
import re
import unicodedata

LINE_CHARS = 24           # a 9:16 frame fits about 24 characters per line
MAX_LINES = 2
MAX_CUE_S = 3.2
PAUSE_BREAK_S = 0.55
LINGER_S = 0.35
MIN_CUE_S = 0.25
SENTENCE_END = ".!?…;"

# Pictographs, dingbats, flags, variation selectors, ZWJ, keycaps, skin tones.
_EMOJI = re.compile(
    "[\U0001F000-\U0001FAFF\U00002600-\U000027BF\U0001F1E6-\U0001F1FF\U00002B00-\U00002BFF"
    "\U0000FE00-\U0000FE0F\U0000200D\U000020E3\U0001F3FB-\U0001F3FF\U00002190-\U000021FF"
    "\U00002300-\U000023FF\U00003030\U0000303D\U00003297\U00003299]+")


def strip_emoji(text: str) -> str:
    return " ".join(_EMOJI.sub("", str(text or "")).split())


def clean_text(text: str) -> str:
    """One caption token: no line breaks, no ASS override braces / backslashes."""
    return " ".join(str(text or "").replace("{", "").replace("}", "").replace("\\", "").split())


def build_cues(words: list[dict], *, line_chars: int = LINE_CHARS, max_lines: int = MAX_LINES,
               max_cue_s: float = MAX_CUE_S, pause_s: float = PAUSE_BREAK_S,
               duration: float | None = None) -> list[dict]:
    """Words ``{"word", "start", "end"}`` (clip seconds) → cues
    ``{"start", "end", "text", "lines", "words": [index…]}``."""
    ws = [(i, w) for i, w in enumerate(words or []) if clean_text(w.get("word"))]
    limit = line_chars * max_lines
    groups: list[list[tuple[int, dict]]] = []
    cur: list[tuple[int, dict]] = []
    for i, w in ws:
        if cur:
            text = " ".join(clean_text(x["word"]) for _, x in cur + [(i, w)])
            if (len(text) > limit or float(w["end"]) - float(cur[0][1]["start"]) > max_cue_s
                    or float(w["start"]) - float(cur[-1][1]["end"]) > pause_s):
                groups.append(cur)
                cur = []
        cur.append((i, w))
        tok = clean_text(w["word"])
        if tok and tok.rstrip("\"')]»”’")[-1:] in SENTENCE_END and len(cur) >= 2:
            groups.append(cur)
            cur = []
    if cur:
        groups.append(cur)
    cues = []
    for k, g in enumerate(groups):
        start = max(0.0, float(g[0][1]["start"]))
        end = max(float(g[-1][1]["end"]) + LINGER_S, start + MIN_CUE_S)
        if k + 1 < len(groups):
            end = min(end, float(groups[k + 1][0][1]["start"]))
        if duration is not None:
            end = min(end, float(duration))
        if end <= start:
            continue
        text = " ".join(clean_text(w["word"]) for _, w in g)
        lines = wrap(text, line_chars, max_lines)
        cues.append({"start": round(start, 3), "end": round(end, 3), "text": text, "lines": lines,
                     "words": [i for i, _ in g]})
    return cues


def wrap(text: str, line_chars: int = LINE_CHARS, max_lines: int = MAX_LINES) -> list[str]:
    """Balanced line breaks (two lines of similar length when one is too long)."""
    if len(text) <= line_chars or max_lines < 2:
        return [text]
    words = text.split()
    best, best_cost = [text], None
    for i in range(1, len(words)):
        top, bottom = " ".join(words[:i]), " ".join(words[i:])
        cost = max(len(top), len(bottom)) * 10 + abs(len(top) - len(bottom))
        if best_cost is None or cost < best_cost:
            best, best_cost = [top, bottom], cost
    return best


def _stamp(sec: float, sep: str) -> str:
    ms = max(0, int(round(float(sec) * 1000)))
    return f"{ms // 3_600_000:02d}:{ms // 60_000 % 60:02d}:{ms // 1000 % 60:02d}{sep}{ms % 1000:03d}"


def to_srt(cues: list[dict]) -> str:
    blocks = [f"{n}\n{_stamp(c['start'], ',')} --> {_stamp(c['end'], ',')}\n" + "\n".join(c["lines"])
              for n, c in enumerate(cues, 1)]
    return "\n\n".join(blocks) + ("\n" if blocks else "")


def to_vtt(cues: list[dict], *, line_pct: float | None = None) -> str:
    """WebVTT; ``line_pct`` (0-100) places cues at the burned-in caption height."""
    setting = f" line:{line_pct:.0f}% align:center" if line_pct is not None else ""
    blocks = ["WEBVTT", ""]
    for c in cues:
        text = "\n".join(c["lines"]).replace("-->", "→").replace("&", "&amp;").replace("<", "&lt;")
        blocks.append(f"{_stamp(c['start'], '.')} --> {_stamp(c['end'], '.')}{setting}\n{text}\n")
    return "\n".join(blocks)


def to_json(words: list[dict], cues: list[dict], **extra) -> str:
    data = {"version": 1, **extra,
            "words": [{k: w[k] for k in ("i", "word", "start", "end", "src_start", "src_end") if k in w}
                      for w in words],
            "cues": cues}
    return json.dumps(data, ensure_ascii=False)


def fold(text: str) -> str:
    """Lower case without accents (Greek tonos included) for pattern matching."""
    nfd = unicodedata.normalize("NFD", str(text or "").lower())
    return "".join(ch for ch in nfd if unicodedata.category(ch) != "Mn").replace("ς", "σ")
