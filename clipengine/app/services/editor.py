"""The manual editor's edit state (pure Python: validation, cut math, time map).

An *edit state* is everything that decides how one clip renders, in SOURCE
seconds (the downloaded file's own clock)::

    {"start_sec", "end_sec",                    # the window
     "cuts": [{"start", "end", "kind"}],        # removed inside it: user | filler | silence
     "remove_fillers": bool, "tighten_silences": {"enabled", "max_pause_sec"},
     "speed": 0.75-1.5,
     "layout": "auto" | "single" | "split" | "fit",
     "crop_keyframes": null | [{"t", "x", "y", "w", "h", "ease"}],        # single (9:16 box)
     "split_keyframes": null | [[{...}], [{...}]],                         # split (top, bottom; 9:8 boxes)
     "captions": {"enabled", "preset", "position", "scale", "max_words_per_line",
                  "uppercase", "highlight_color", "emoji_free", "word_edits": {"<word index>": "text"}},
     "title_card": {"enabled", "text"},
     "hook_text": {"enabled", "text", "start_sec", "end_sec", "position"}}

Boxes are normalized to the source frame (0-1). ``t`` is source seconds;
``ease`` is how the crop moves from this keyframe to the next one
(``linear`` | ``ease_in_out`` | ``hold``). Word indices are positions in the
source's transcript (``/project`` lists them).

:func:`apply_edit` merges a client edit (any subset of the fields) into the
current state and validates it strictly — a bad value raises
:class:`EditError` naming the field. :func:`render_plan` turns a state into
the engine worker's ``edit`` request.
"""
from __future__ import annotations

import copy
import math
import re

from .cuts import clean_words

LAYOUTS = ("auto", "single", "split", "fit")
EASES = ("linear", "ease_in_out", "hold")
MIN_DURATION, MAX_DURATION = 5.0, 180.0
MIN_OUTPUT = 3.0
SPEED_RANGE = (0.75, 1.5)
SCALE_RANGE = (0.5, 2.0)
PAUSE_RANGE = (0.2, 3.0)
DEFAULT_MAX_PAUSE = 0.7          # the engine's talking-head pause limit (tight pacing)
MAX_CUTS = 300
MAX_KEYFRAMES = 60
MAX_WORD_EDITS = 3000
MAX_TITLE = 120
MAX_HOOK = 80
MAX_WORD_TEXT = 40
ASPECT_TOLERANCE = 0.03
MIN_CROP_PX = 160                # a smaller crop would be enlarged into mush (>12x on 1920)
OUT_W, OUT_H = 1080, 1920
SPLIT_PANEL_H = 960

# Hesitation sounds (the engine's clip_editor.FILLER_WORDS) + Greek ones.
FILLER_WORDS = frozenset({"um", "uh", "uhm", "umm", "uhh", "erm", "er", "hmm", "hm", "mm", "mhm",
                          "εε", "εεε", "εμ", "εμμ", "μμ", "χμ", "ααα"})
KEEP_PAUSE = 0.26                # air kept when a pause is shortened (split over both sides)
LEAD_IN, TAIL = 0.12, 0.38
MIN_CUT = 0.1
MIN_PIECE = 0.2
FRAME = 1 / 30

_TOP_KEYS = {"start_sec", "end_sec", "cuts", "cut_words", "remove_fillers", "tighten_silences", "speed",
             "layout", "crop_keyframes", "split_keyframes", "captions", "title_card", "hook_text", "preview"}
_CAPTION_KEYS = {"enabled", "preset", "position", "scale", "max_words_per_line", "uppercase",
                 "highlight_color", "emoji_free", "word_edits"}
_HEX = re.compile(r"^#[0-9A-Fa-f]{6}$")


class EditError(ValueError):
    """A rejected edit: ``field`` names the offending value (``captions.scale``,
    ``crop_keyframes[2].w`` …)."""

    def __init__(self, field: str, message: str):
        self.field = field
        super().__init__(f"{field}: {message}")


def is_filler(word: str) -> bool:
    w = re.sub(r"[^\w]", "", str(word or "").lower())
    return w in FILLER_WORDS


# ── helpers ────────────────────────────────────────────────────────────────
def _num(v, field: str, lo: float | None = None, hi: float | None = None, *, allow_none=False):
    if v is None and allow_none:
        return None
    if type(v) not in (int, float) or isinstance(v, bool) or not math.isfinite(v):
        raise EditError(field, "must be a number")
    if lo is not None and v < lo:
        raise EditError(field, f"must be at least {lo:g}")
    if hi is not None and v > hi:
        raise EditError(field, f"must be at most {hi:g}")
    return float(v)


def _bool(v, field: str, *, allow_none=False):
    if v is None and allow_none:
        return None
    if type(v) is not bool:
        raise EditError(field, "must be true or false")
    return v


def _text(v, field: str, limit: int, *, allow_empty=True) -> str:
    if not isinstance(v, str):
        raise EditError(field, "must be a string")
    if len(v) > limit:
        raise EditError(field, f"is longer than {limit} characters")
    if any(ord(c) < 32 and c not in "\t\n\r" for c in v):
        raise EditError(field, "contains control characters")
    out = " ".join(v.split())
    if not allow_empty and not out:
        raise EditError(field, "must not be empty")
    return out


def default_state(clip: dict, *, preset: str = "pop", title_card: bool = True) -> dict:
    """The edit state of a clip that has none yet (legacy clips, first open)."""
    opts = clip.get("options") or {}
    return {
        "version": 1,
        "start_sec": round(float(clip.get("start_sec") or 0.0), 3),
        "end_sec": round(float(clip.get("end_sec") or 0.0), 3),
        "cuts": [], "remove_fillers": (opts.get("pacing") or "tight") == "tight",
        "tighten_silences": {"enabled": (opts.get("pacing") or "tight") == "tight", "max_pause_sec": None},
        "speed": 1.0, "layout": "auto", "crop_keyframes": None, "split_keyframes": None,
        "captions": {"enabled": bool(opts.get("captions", True)), "preset": opts.get("caption_preset") or preset,
                     "position": opts.get("caption_y"), "scale": 1.0, "max_words_per_line": None,
                     "uppercase": None, "highlight_color": None, "emoji_free": False, "word_edits": {}},
        "title_card": {"enabled": bool(opts.get("title_card", title_card)),
                       "text": (opts.get("heading") or clip.get("title") or "")[:MAX_TITLE]},
        "hook_text": {"enabled": False, "text": "", "start_sec": 0.0, "end_sec": 3.0, "position": 0.3},
    }


def state_from_render(clip: dict, render: dict, words: list[dict], **kw) -> dict:
    """The edit state that reproduces an engine render: its window and the
    pacing cuts it made (kind ``filler`` when a filler word sits in the cut)."""
    st = default_state(clip, **kw)
    win = render.get("window") or {}
    if win.get("start") is not None and win.get("end") is not None:
        st["start_sec"], st["end_sec"] = round(float(win["start"]), 3), round(float(win["end"]), 3)
    keeps = [(float(a), float(b)) for a, b in render.get("keeps") or []]
    cuts = []
    if keeps:
        cursor = st["start_sec"]
        for a, b in keeps + [(st["end_sec"], st["end_sec"])]:
            if a - cursor >= 0.02:
                kind = "filler" if any(is_filler(w["word"]) and w["start"] >= cursor - 0.05 and w["end"] <= a + 0.05
                                       for w in words) else "silence"
                cuts.append({"start": round(cursor, 3), "end": round(a, 3), "kind": kind})
            cursor = max(cursor, b)
    st["cuts"] = cuts
    paced = bool(cuts) or (clip.get("options") or {}).get("pacing") == "tight"
    st["remove_fillers"] = paced
    st["tighten_silences"] = {"enabled": paced, "max_pause_sec": None}
    st["speed"] = float(render.get("speed") or 1.0)
    return st


# ── validation + merge ─────────────────────────────────────────────────────
def _box(kf: dict, field: str, ctx: dict, aspect: float) -> dict:
    if not isinstance(kf, dict):
        raise EditError(field, "must be an object {t, x, y, w, h, ease}")
    unknown = set(kf) - {"t", "x", "y", "w", "h", "ease"}
    if unknown:
        raise EditError(f"{field}.{sorted(unknown)[0]}", "unknown field")
    t = _num(kf.get("t"), f"{field}.t", 0.0, ctx["duration"])
    x = _num(kf.get("x"), f"{field}.x", 0.0, 1.0)
    y = _num(kf.get("y"), f"{field}.y", 0.0, 1.0)
    w = _num(kf.get("w"), f"{field}.w", 0.0, 1.0)
    h = _num(kf.get("h"), f"{field}.h", 0.0, 1.0)
    if x + w > 1.0 + 1e-6:
        raise EditError(f"{field}.w", "box leaves the frame (x + w > 1)")
    if y + h > 1.0 + 1e-6:
        raise EditError(f"{field}.h", "box leaves the frame (y + h > 1)")
    W, H = ctx["width"], ctx["height"]
    if h * H < MIN_CROP_PX or w * W < MIN_CROP_PX * aspect:
        raise EditError(f"{field}.h", f"box is too small (under {MIN_CROP_PX} source pixels high)")
    got = (w * W) / (h * H)
    if abs(got / aspect - 1) > ASPECT_TOLERANCE:
        raise EditError(f"{field}.w", f"box must have the output panel's shape (w*width/(h*height) = {aspect:.4f}, got {got:.4f})")
    ease = kf.get("ease", "ease_in_out")
    if ease not in EASES:
        raise EditError(f"{field}.ease", f"must be one of {', '.join(EASES)}")
    return {"t": round(t, 3), "x": round(x, 5), "y": round(y, 5), "w": round(w, 5), "h": round(h, 5), "ease": ease}


def _track(v, field: str, ctx: dict, aspect: float) -> list[dict]:
    if not isinstance(v, list) or not v:
        raise EditError(field, "must be a non-empty list of keyframes")
    if len(v) > MAX_KEYFRAMES:
        raise EditError(field, f"at most {MAX_KEYFRAMES} keyframes")
    out = [_box(kf, f"{field}[{i}]", ctx, aspect) for i, kf in enumerate(v)]
    out.sort(key=lambda k: k["t"])
    for i in range(1, len(out)):
        if out[i]["t"] - out[i - 1]["t"] < 0.04:
            raise EditError(f"{field}[{i}].t", "keyframes must be at least 0.04 s apart")
    return out


def _cut_list(v, field: str, lo: float, hi: float) -> list[dict]:
    if not isinstance(v, list):
        raise EditError(field, "must be a list of [start, end] (source seconds)")
    if len(v) > MAX_CUTS:
        raise EditError(field, f"at most {MAX_CUTS} cuts")
    out = []
    for i, c in enumerate(v):
        f = f"{field}[{i}]"
        if isinstance(c, dict):
            if set(c) - {"start", "end", "kind"}:
                raise EditError(f, "unknown field in cut")
            a, b = c.get("start"), c.get("end")
        elif isinstance(c, (list, tuple)) and len(c) == 2:
            a, b = c
        else:
            raise EditError(f, "must be [start, end] or {start, end}")
        a = _num(a, f + ".start", lo - 1e-6, hi + 1e-6)
        b = _num(b, f + ".end", lo - 1e-6, hi + 1e-6)
        if b - a < MIN_CUT:
            raise EditError(f + ".end", f"a cut must be at least {MIN_CUT:g} s long")
        out.append({"start": round(max(lo, a), 3), "end": round(min(hi, b), 3), "kind": "user"})
    return out


def word_cuts(indices, field: str, words_by_i: dict, lo: float, hi: float) -> list[dict]:
    """Removed words (transcript indices) → source ranges: a run of removed
    words is cut from its first word's start to the next kept word's start
    (so the pause before the run stays and the one after it goes)."""
    if not isinstance(indices, list) or len(indices) > 5000:
        raise EditError(field, "must be a list of word indices")
    idx = set()
    for k, i in enumerate(indices):
        if type(i) is not int or i not in words_by_i:
            raise EditError(f"{field}[{k}]", "is not a word of this transcript")
        w = words_by_i[i]
        if w["end"] <= lo or w["start"] >= hi:
            raise EditError(f"{field}[{k}]", "word is outside the clip window")
        idx.add(i)
    order = sorted(words_by_i)
    pos = {i: n for n, i in enumerate(order)}
    out, run = [], []
    for i in sorted(idx, key=lambda i: pos[i]):
        if run and pos[i] != pos[run[-1]] + 1:
            out.append(run)
            run = []
        run.append(i)
    if run:
        out.append(run)
    cuts = []
    for r in out:
        first, last = words_by_i[r[0]], words_by_i[r[-1]]
        n = pos[r[-1]] + 1
        nxt = words_by_i[order[n]] if n < len(order) else None
        a = max(lo, first["start"] - 0.01)
        b = min(hi, nxt["start"] - 0.03) if nxt is not None and nxt["start"] < hi else min(hi, last["end"] + 0.05)
        if b - a >= MIN_CUT:
            cuts.append({"start": round(a, 3), "end": round(b, 3), "kind": "user"})
    return cuts


def apply_edit(state: dict, edit: dict, ctx: dict) -> dict:
    """``state`` + the client's ``edit`` → a new, validated state.

    ``ctx``: ``duration``, ``width``, ``height`` of the source, ``words`` (the
    transcript, each with its index ``i``), ``presets`` (caption preset ids),
    ``default_split`` (two default 9:8 boxes)."""
    if not isinstance(edit, dict):
        raise EditError("body", "must be a JSON object")
    unknown = set(edit) - _TOP_KEYS
    if unknown:
        raise EditError(sorted(unknown)[0], "unknown field")
    st = copy.deepcopy(state)
    dur = float(ctx["duration"])
    start = _num(edit["start_sec"], "start_sec", 0.0, dur) if "start_sec" in edit else st["start_sec"]
    end = _num(edit["end_sec"], "end_sec", 0.0, dur + 0.05) if "end_sec" in edit else st["end_sec"]
    end = min(end, dur)
    if end - start < MIN_DURATION:
        raise EditError("end_sec" if "end_sec" in edit else "start_sec",
                        f"the clip must be at least {MIN_DURATION:g} s long (got {end - start:.2f} s)")
    if end - start > MAX_DURATION:
        raise EditError("end_sec" if "end_sec" in edit else "start_sec",
                        f"the clip must be at most {MAX_DURATION:g} s long (got {end - start:.2f} s)")
    window_changed = abs(start - st["start_sec"]) > 1e-6 or abs(end - st["end_sec"]) > 1e-6
    st["start_sec"], st["end_sec"] = round(start, 3), round(end, 3)

    words = clean_words(ctx.get("words") or [])
    by_i = {w["i"]: w for w in words if "i" in w}

    # cuts
    user = [c for c in st.get("cuts") or [] if c.get("kind") == "user"]
    if "cuts" in edit:
        user = _cut_list(edit["cuts"], "cuts", start, end)
    if "cut_words" in edit:
        user = user + word_cuts(edit["cut_words"], "cut_words", by_i, start, end)
    user = [c for c in user if c["end"] > start and c["start"] < end]
    auto = [c for c in st.get("cuts") or [] if c.get("kind") in ("filler", "silence")]
    if "remove_fillers" in edit:
        st["remove_fillers"] = _bool(edit["remove_fillers"], "remove_fillers")
    tight = st.get("tighten_silences") or {"enabled": False, "max_pause_sec": None}
    if "tighten_silences" in edit:
        v = edit["tighten_silences"]
        if isinstance(v, bool):
            tight = {"enabled": v, "max_pause_sec": tight.get("max_pause_sec")}
        elif isinstance(v, dict):
            if set(v) - {"enabled", "max_pause_sec"}:
                raise EditError("tighten_silences", "unknown field (use enabled, max_pause_sec)")
            tight = {"enabled": _bool(v.get("enabled", True), "tighten_silences.enabled"),
                     "max_pause_sec": _num(v.get("max_pause_sec"), "tighten_silences.max_pause_sec",
                                           *PAUSE_RANGE, allow_none=True)}
        else:
            raise EditError("tighten_silences", "must be true/false or {enabled, max_pause_sec}")
    st["tighten_silences"] = tight
    fillers = [c for c in auto if c["kind"] == "filler"]
    silences = [c for c in auto if c["kind"] == "silence"]
    if "remove_fillers" in edit or window_changed:
        fillers = filler_cuts(words, start, end) if st["remove_fillers"] else []
    if "tighten_silences" in edit or window_changed:
        silences = (silence_cuts(words, start, end, tight.get("max_pause_sec") or DEFAULT_MAX_PAUSE)
                    if tight.get("enabled") else [])
    fillers = [c for c in fillers if c["end"] > start and c["start"] < end]
    silences = [c for c in silences if c["end"] > start and c["start"] < end]
    st["cuts"] = sorted(user + fillers + silences, key=lambda c: (c["start"], c["end"]))
    if len(st["cuts"]) > MAX_CUTS:
        raise EditError("cuts", f"at most {MAX_CUTS} cuts in total")

    if "speed" in edit:
        st["speed"] = round(_num(edit["speed"], "speed", *SPEED_RANGE), 4)

    # framing
    if "layout" in edit:
        if edit["layout"] not in LAYOUTS:
            raise EditError("layout", f"must be one of {', '.join(LAYOUTS)}")
        st["layout"] = edit["layout"]
    if "crop_keyframes" in edit:
        if edit["crop_keyframes"] is None:
            st["crop_keyframes"] = None
        else:
            st["crop_keyframes"] = _track(edit["crop_keyframes"], "crop_keyframes", ctx, OUT_W / OUT_H)
            if "layout" not in edit:
                st["layout"] = "single"
    if "split_keyframes" in edit:
        v = edit["split_keyframes"]
        if v is None:
            st["split_keyframes"] = None
        else:
            if not isinstance(v, list) or len(v) != 2:
                raise EditError("split_keyframes", "must be two keyframe lists [top, bottom]")
            st["split_keyframes"] = [_track(tr, f"split_keyframes[{j}]", ctx, OUT_W / SPLIT_PANEL_H)
                                     for j, tr in enumerate(v)]
            if "layout" not in edit:
                st["layout"] = "split"
    if st["layout"] in ("auto", "fit") and "crop_keyframes" in edit and edit["crop_keyframes"]:
        raise EditError("crop_keyframes", f"crop keyframes need layout single (layout is {st['layout']})")
    if st["layout"] == "split" and not st.get("split_keyframes"):
        st["split_keyframes"] = copy.deepcopy(ctx.get("default_split")) or None
        if not st["split_keyframes"]:
            raise EditError("split_keyframes", "layout split needs two keyframe lists")

    # captions
    if "captions" in edit:
        cv = edit["captions"]
        if isinstance(cv, bool):
            cv = {"enabled": cv}
        if not isinstance(cv, dict):
            raise EditError("captions", "must be an object")
        unknown = set(cv) - _CAPTION_KEYS
        if unknown:
            raise EditError(f"captions.{sorted(unknown)[0]}", "unknown field")
        cap = st["captions"]
        if "enabled" in cv:
            cap["enabled"] = _bool(cv["enabled"], "captions.enabled")
        if "preset" in cv:
            if cv["preset"] not in set(ctx.get("presets") or []):
                raise EditError("captions.preset", "unknown caption preset")
            cap["preset"] = cv["preset"]
        if "position" in cv:
            cap["position"] = _num(cv["position"], "captions.position", 0.0, 1.0, allow_none=True)
        if "scale" in cv:
            cap["scale"] = _num(cv["scale"], "captions.scale", *SCALE_RANGE)
        if "max_words_per_line" in cv:
            v = cv["max_words_per_line"]
            if v is not None and (type(v) is not int or not 1 <= v <= 5):
                raise EditError("captions.max_words_per_line", "must be a whole number from 1 to 5 (or null)")
            cap["max_words_per_line"] = v
        if "uppercase" in cv:
            cap["uppercase"] = _bool(cv["uppercase"], "captions.uppercase", allow_none=True)
        if "highlight_color" in cv:
            v = cv["highlight_color"]
            if v is not None and (not isinstance(v, str) or not _HEX.match(v)):
                raise EditError("captions.highlight_color", "must be a colour like #FFE234 (or null)")
            cap["highlight_color"] = v.upper() if v else None
        if "emoji_free" in cv:
            cap["emoji_free"] = _bool(cv["emoji_free"], "captions.emoji_free")
        if "word_edits" in cv:
            cap["word_edits"] = _word_edits(cv["word_edits"], cap.get("word_edits") or {}, by_i)

    if "title_card" in edit:
        tv = edit["title_card"]
        if isinstance(tv, bool):
            tv = {"enabled": tv}
        if not isinstance(tv, dict) or set(tv) - {"enabled", "text"}:
            raise EditError("title_card", "must be {enabled, text}")
        if "enabled" in tv:
            st["title_card"]["enabled"] = _bool(tv["enabled"], "title_card.enabled")
        if "text" in tv:
            st["title_card"]["text"] = _text(tv["text"], "title_card.text", MAX_TITLE)
        if st["title_card"]["enabled"] and not st["title_card"]["text"]:
            raise EditError("title_card.text", "an enabled title card needs text")

    out_dur = output_duration(st)
    if out_dur < MIN_OUTPUT:
        raise EditError("cuts", f"the cuts leave only {out_dur:.2f} s (at least {MIN_OUTPUT:g} s needed)")
    if out_dur > MAX_DURATION:
        raise EditError("speed", f"the clip would be {out_dur:.1f} s long (at most {MAX_DURATION:g} s)")

    if "hook_text" in edit:
        hv = edit["hook_text"]
        if isinstance(hv, bool):
            hv = {"enabled": hv}
        if not isinstance(hv, dict) or set(hv) - {"enabled", "text", "start_sec", "end_sec", "position"}:
            raise EditError("hook_text", "must be {enabled, text, start_sec, end_sec, position}")
        hk = st["hook_text"]
        if "enabled" in hv:
            hk["enabled"] = _bool(hv["enabled"], "hook_text.enabled")
        if "text" in hv:
            hk["text"] = _text(hv["text"], "hook_text.text", MAX_HOOK)
        if "start_sec" in hv:
            hk["start_sec"] = _num(hv["start_sec"], "hook_text.start_sec", 0.0, MAX_DURATION)
        if "end_sec" in hv:
            hk["end_sec"] = _num(hv["end_sec"], "hook_text.end_sec", 0.0, MAX_DURATION)
        if "position" in hv:
            hk["position"] = _num(hv["position"], "hook_text.position", 0.0, 1.0)
    hk = st["hook_text"]
    if hk.get("enabled"):
        if not hk.get("text"):
            raise EditError("hook_text.text", "an enabled hook text needs text")
        if hk["end_sec"] - hk["start_sec"] < 0.3:
            raise EditError("hook_text.end_sec", "must be at least 0.3 s after start_sec")
        if hk["start_sec"] >= out_dur:
            raise EditError("hook_text.start_sec", f"is after the end of the clip ({out_dur:.2f} s)")
    return st


def _word_edits(v, current: dict, by_i: dict) -> dict:
    """``[{"i", "text"}]`` or ``{"<i>": "text"}``; text "" hides the word in the
    captions, null removes an earlier edit."""
    items = v.items() if isinstance(v, dict) else None
    if items is None:
        if not isinstance(v, list):
            raise EditError("captions.word_edits", "must be a list of {i, text}")
        pairs = []
        for k, e in enumerate(v):
            if not isinstance(e, dict) or set(e) - {"i", "text"} or "i" not in e:
                raise EditError(f"captions.word_edits[{k}]", "must be {i, text}")
            pairs.append((e["i"], e.get("text"), f"captions.word_edits[{k}]"))
    else:
        pairs = []
        for key, text in items:
            try:
                i = int(key)
            except (TypeError, ValueError):
                raise EditError(f"captions.word_edits.{key}", "key must be a word index")
            pairs.append((i, text, f"captions.word_edits.{key}"))
    out = dict(current)
    for i, text, field in pairs:
        if type(i) is not int or i not in by_i:
            raise EditError(field + ".i", "is not a word of this transcript")
        if text is None:
            out.pop(str(i), None)
            continue
        out[str(i)] = _text(text, field + ".text", MAX_WORD_TEXT)
    if len(out) > MAX_WORD_EDITS:
        raise EditError("captions.word_edits", f"at most {MAX_WORD_EDITS} word edits")
    return out


# ── cut math ───────────────────────────────────────────────────────────────
def filler_cuts(words: list[dict], start: float, end: float) -> list[dict]:
    """Hesitation sounds inside the window, each cut with the pause around it
    shortened to KEEP_PAUSE (like the engine's tight pacing)."""
    ws = [w for w in clean_words(words) if w["end"] > start and w["start"] < end]
    spoken = [w for w in ws if not is_filler(w["word"])]
    out = []
    for w in ws:
        if not is_filler(w["word"]):
            continue
        prev = max((s for s in spoken if s["end"] <= w["start"] + 1e-6), key=lambda s: s["end"], default=None)
        nxt = min((s for s in spoken if s["start"] >= w["end"] - 1e-6), key=lambda s: s["start"], default=None)
        left = prev["end"] + KEEP_PAUSE / 2 if prev else start
        right = nxt["start"] - KEEP_PAUSE / 2 if nxt else end
        # the pause around the filler shrinks to KEEP_PAUSE; the filler itself
        # always goes in full (a frame of margin), never into a spoken word
        a = max(prev["end"] if prev else start, min(left, w["start"] - FRAME))
        b = min(nxt["start"] if nxt else end, max(right, w["end"] + FRAME))
        a, b = max(start, a), min(end, b)
        if b - a >= MIN_CUT:
            out.append({"start": round(a, 3), "end": round(b, 3), "kind": "filler"})
    return _merge(out, "filler")


def silence_cuts(words: list[dict], start: float, end: float, max_pause: float) -> list[dict]:
    """Pauses longer than ``max_pause`` between spoken words, shortened to
    KEEP_PAUSE; dead air before the first / after the last word too."""
    spoken = [w for w in clean_words(words) if w["end"] > start and w["start"] < end and not is_filler(w["word"])]
    out = []
    if not spoken:
        return out
    if spoken[0]["start"] - start > LEAD_IN + 0.2:
        out.append({"start": round(start, 3), "end": round(spoken[0]["start"] - LEAD_IN, 3), "kind": "silence"})
    for p, n in zip(spoken, spoken[1:]):
        gap = n["start"] - p["end"]
        if gap > max(max_pause, KEEP_PAUSE) and gap - KEEP_PAUSE >= MIN_CUT:
            out.append({"start": round(p["end"] + KEEP_PAUSE / 2, 3), "end": round(n["start"] - KEEP_PAUSE / 2, 3),
                        "kind": "silence"})
    if end - spoken[-1]["end"] > TAIL + 0.2:
        out.append({"start": round(spoken[-1]["end"] + TAIL, 3), "end": round(end, 3), "kind": "silence"})
    return out


def _merge(cuts: list[dict], kind: str | None = None) -> list[dict]:
    out: list[dict] = []
    for c in sorted(cuts, key=lambda c: c["start"]):
        if out and c["start"] <= out[-1]["end"] + 1e-6:
            out[-1] = {**out[-1], "end": max(out[-1]["end"], c["end"])}
        else:
            out.append(dict(c, kind=kind or c.get("kind", "user")))
    return out


def keeps(state: dict) -> list[tuple[float, float]]:
    """Kept source ranges: the window minus every cut; pieces shorter than
    MIN_PIECE are dropped (they would flash)."""
    a, b = float(state["start_sec"]), float(state["end_sec"])
    spans = [(max(a, c["start"]), min(b, c["end"])) for c in state.get("cuts") or []]
    spans = sorted((s, e) for s, e in spans if e > s)
    merged: list[list[float]] = []
    for s, e in spans:
        if merged and s <= merged[-1][1] + 1e-6:
            merged[-1][1] = max(merged[-1][1], e)
        else:
            merged.append([s, e])
    out, cursor = [], a
    for s, e in merged:
        if s - cursor >= MIN_PIECE:
            out.append((round(cursor, 3), round(s, 3)))
        cursor = max(cursor, e)
    if b - cursor >= MIN_PIECE:
        out.append((round(cursor, 3), round(b, 3)))
    return out


def output_duration(state: dict) -> float:
    return sum(b - a for a, b in keeps(state)) / float(state.get("speed") or 1.0)


class TimeMap:
    """Source seconds ↔ clip seconds for kept ranges and a speed."""

    def __init__(self, keep: list[tuple[float, float]], speed: float = 1.0):
        self.keeps = [(float(a), float(b)) for a, b in keep]
        self.speed = float(speed or 1.0)
        self.offsets, total = [], 0.0
        for a, b in self.keeps:
            self.offsets.append(total)
            total += b - a
        self.duration = total / self.speed

    def to_output(self, t: float) -> float | None:
        for (a, b), off in zip(self.keeps, self.offsets):
            if a - 1e-6 <= t <= b + 1e-6:
                return (off + min(max(t, a), b) - a) / self.speed
        return None

    def to_output_clamped(self, t: float) -> float:
        for (a, b), off in zip(self.keeps, self.offsets):
            if t < a:
                return off / self.speed
            if t <= b:
                return (off + t - a) / self.speed
        return self.duration

    def to_source(self, o: float) -> float:
        x = float(o) * self.speed
        for (a, b), off in zip(self.keeps, self.offsets):
            if x <= off + (b - a) + 1e-9:
                return a + max(0.0, x - off)
        return self.keeps[-1][1] if self.keeps else 0.0

    def table(self) -> list[list[float]]:
        """[[source start, source end, clip start]] per kept piece."""
        return [[round(a, 3), round(b, 3), round(off / self.speed, 3)] for (a, b), off in zip(self.keeps, self.offsets)]


def caption_words(state: dict, words: list[dict]) -> list[dict]:
    """The window's words with the caption edits applied (SOURCE time):
    edited text, hidden words dropped, emoji removed in emoji-free mode."""
    from .captions import strip_emoji
    cap = state.get("captions") or {}
    edits = cap.get("word_edits") or {}
    a, b = float(state["start_sec"]), float(state["end_sec"])
    out = []
    for w in clean_words(words):
        if w["end"] <= a or w["start"] >= b:
            continue
        text = edits.get(str(w.get("i")), w["word"]) if "i" in w else w["word"]
        if cap.get("emoji_free"):
            text = strip_emoji(text)
        text = " ".join(str(text).split())
        if not text:
            continue
        out.append({"word": text, "start": round(w["start"], 3), "end": round(w["end"], 3), "i": w.get("i")})
    return out


def output_words(state: dict, words: list[dict]) -> list[dict]:
    """Caption words on the clip's timeline (what the render burns in): a word
    whose audio was cut is dropped, one cut in part is clamped."""
    tm = TimeMap(keeps(state), state.get("speed") or 1.0)
    out = []
    for w in caption_words(state, words):
        if not any(min(b, w["end"]) - max(a, w["start"]) > 0 for a, b in tm.keeps):
            continue
        s = tm.to_output(w["start"])
        e = tm.to_output(w["end"])
        s = s if s is not None else tm.to_output_clamped(w["start"])
        e = e if e is not None else max(s + 0.001, tm.to_output_clamped(w["end"]))
        out.append({**w, "start": round(s, 3), "end": round(max(e, s + 0.001), 3),
                    "src_start": w["start"], "src_end": w["end"]})
    return out


# ── crop tracks → worker segments ──────────────────────────────────────────
def _box_at(track: list[dict], t: float) -> list[float]:
    """Interpolated box of a keyframe track at source time t."""
    if t <= track[0]["t"]:
        k = track[0]
        return [k["x"], k["y"], k["w"], k["h"]]
    for k0, k1 in zip(track, track[1:]):
        if t < k1["t"]:
            p = (t - k0["t"]) / max(1e-6, k1["t"] - k0["t"])
            e = ease(k0.get("ease", "ease_in_out"), p)
            return [k0[c] + (k1[c] - k0[c]) * e for c in ("x", "y", "w", "h")]
    k = track[-1]
    return [k["x"], k["y"], k["w"], k["h"]]


def ease(kind: str, p: float) -> float:
    p = max(0.0, min(1.0, p))
    if kind == "hold":
        return 0.0
    if kind == "linear":
        return p
    return p * p * (3 - 2 * p)


def track_segments(tracks: list[list[dict]], start: float, end: float) -> list[dict]:
    """Keyframe tracks (one per panel) → constant-motion segments for the
    renderer: ``[{"start", "end", "panels": [{"from", "to", "t0", "t1", "ease"}]}]``
    (source seconds). A segment boundary sits at every keyframe of every
    track, so each panel moves along exactly one keyframe span per segment;
    ``t0``/``t1`` are that span's own ends (the ease runs over the whole span)."""
    times = sorted({start, end, *[k["t"] for tr in tracks for k in tr if start < k["t"] < end]})
    segs = []
    for s, e in zip(times, times[1:]):
        if e - s < 1e-3:
            continue
        mid = (s + e) / 2
        panels = []
        for tr in tracks:
            if mid <= tr[0]["t"] or mid >= tr[-1]["t"] or len(tr) == 1:
                k = tr[0] if mid <= tr[0]["t"] else tr[-1]
                box = [k["x"], k["y"], k["w"], k["h"]]
                panels.append({"from": box, "to": box, "t0": s, "t1": e, "ease": "hold"})
                continue
            k0 = max((k for k in tr if k["t"] <= mid), key=lambda k: k["t"])
            k1 = min((k for k in tr if k["t"] > mid), key=lambda k: k["t"])
            b0 = [k0["x"], k0["y"], k0["w"], k0["h"]]
            b1 = [k1["x"], k1["y"], k1["w"], k1["h"]]
            kind = k0.get("ease", "ease_in_out")
            if kind == "hold" or b0 == b1:
                panels.append({"from": b0, "to": b0, "t0": s, "t1": e, "ease": "hold"})
            else:
                panels.append({"from": b0, "to": b1, "t0": k0["t"], "t1": k1["t"],
                               "ease": "linear" if kind == "linear" else "smooth"})
        segs.append({"start": round(s, 3), "end": round(e, 3), "panels": panels})
    return segs


def default_split(width: int, height: int, people: list[list[float]] | None = None) -> list[list[dict]]:
    """Two 9:8 panel boxes: around the two biggest faces when known, else the
    left and right thirds of the frame."""
    aspect = OUT_W / SPLIT_PANEL_H
    h = 0.8
    w = h * height * aspect / width
    if w > 1:
        w, h = 1.0, width / aspect / height
    centers = [(0.27, 0.45), (0.73, 0.45)]
    if people and len(people) >= 2:
        two = sorted(sorted(people, key=lambda b: -b[2] * b[3])[:2], key=lambda b: b[0])
        centers = [(b[0] + b[2] / 2, b[1] + b[3] / 2 + b[3] * 0.4) for b in two]
    out = []
    for cx, cy in centers:
        x = max(0.0, min(1 - w, cx - w / 2))
        y = max(0.0, min(1 - h, cy - h / 2))
        out.append([{"t": 0.0, "x": round(x, 5), "y": round(y, 5), "w": round(w, 5), "h": round(h, 5),
                     "ease": "hold"}])
    return out


def center_box(width: int, height: int, cx: float = 0.5, cy: float = 0.5, zoom: float = 1.0) -> list[float]:
    """The largest 9:16 box (divided by ``zoom``) centred on (cx, cy), inside the frame."""
    aspect = OUT_W / OUT_H
    h = 1.0 / zoom
    w = h * height * aspect / width
    if w > 1:
        w, h = 1.0 / zoom, width / aspect / height / zoom
    return [max(0.0, min(1 - w, cx - w / 2)), max(0.0, min(1 - h, cy - h / 2)), w, h]


# ── state → worker request ─────────────────────────────────────────────────
def caption_custom(state: dict, preset_style: dict | None, base: dict | None = None) -> dict:
    """CaptionStyle overrides for the worker (on top of the preset + the
    engine's default custom style)."""
    cap = state.get("captions") or {}
    out = dict(base or {})
    style = preset_style or {}
    scale = float(cap.get("scale") or 1.0)
    if abs(scale - 1.0) > 1e-3:
        for k in ("font_size", "outline_width", "shadow_blur", "shadow_offset", "shadow_spread",
                  "highlight_box_padding", "glow_radius", "glow_blur", "line_box_padding"):
            v = out.get(k, style.get(k))
            if isinstance(v, (int, float)) and not isinstance(v, bool) and v:
                out[k] = max(1, round(v * scale))
    if cap.get("max_words_per_line"):
        out["max_words_per_line"] = int(cap["max_words_per_line"])
    if cap.get("uppercase") is not None:
        out["uppercase"] = bool(cap["uppercase"])
    if cap.get("highlight_color"):
        if style.get("highlight_box_color"):
            out["highlight_box_color"] = cap["highlight_color"]
        else:
            out["highlight_color"] = cap["highlight_color"]
    return out


def render_plan(state: dict, words: list[dict], *, preset_style: dict | None = None,
                base_custom: dict | None = None) -> dict:
    """The engine worker's ``edit`` request fields for this state (paths and
    the source are added by the caller)."""
    cap = state.get("captions") or {}
    keep = keeps(state)
    layout = state.get("layout") or "auto"
    tracks = None
    if layout == "single" and state.get("crop_keyframes"):
        tracks = [state["crop_keyframes"]]
    elif layout == "split":
        tracks = state.get("split_keyframes")
    pos = cap.get("position")
    hook = state.get("hook_text") or {}
    return {
        "start": state["start_sec"], "end": state["end_sec"],
        "ranges": [[a, b] for a, b in keep],
        "layout": layout,
        "segments": track_segments(tracks, state["start_sec"], state["end_sec"]) if tracks else None,
        "speed": float(state.get("speed") or 1.0),
        "words": [{"word": w["word"], "start": w["start"], "end": w["end"]} for w in caption_words(state, words)],
        "captions": bool(cap.get("enabled", True)),
        "caption_preset": cap.get("preset") or "pop",
        "caption_custom": caption_custom(state, preset_style, base_custom),
        "caption_y": None if pos is None else max(0.1, min(0.9, float(pos))),
        "title": (state.get("title_card") or {}).get("text") or "",
        "title_card": bool((state.get("title_card") or {}).get("enabled")),
        "hook": ({"text": hook["text"], "start": float(hook["start_sec"]), "end": float(hook["end_sec"]),
                  "position": float(hook.get("position", 0.3))} if hook.get("enabled") and hook.get("text") else None),
    }


def summary(old: dict | None, new: dict) -> str:
    """A short human description of what an edit changed."""
    if not old:
        return "first version"
    bits = []
    if abs(old["start_sec"] - new["start_sec"]) > 1e-3 or abs(old["end_sec"] - new["end_sec"]) > 1e-3:
        bits.append(f"trim {new['start_sec']:.2f}-{new['end_sec']:.2f}s")
    ou = [c for c in old.get("cuts") or [] if c["kind"] == "user"]
    nu = [c for c in new.get("cuts") or [] if c["kind"] == "user"]
    if ou != nu:
        bits.append(f"{len(nu)} cut(s)")
    if old.get("remove_fillers") != new.get("remove_fillers"):
        bits.append("fillers " + ("removed" if new.get("remove_fillers") else "kept"))
    if old.get("tighten_silences") != new.get("tighten_silences"):
        t = new.get("tighten_silences") or {}
        bits.append("silences " + (f"tightened ({t.get('max_pause_sec') or DEFAULT_MAX_PAUSE:g}s)" if t.get("enabled") else "kept"))
    if old.get("speed") != new.get("speed"):
        bits.append(f"speed {new.get('speed'):g}x")
    if old.get("layout") != new.get("layout"):
        bits.append(f"layout {new.get('layout')}")
    if old.get("crop_keyframes") != new.get("crop_keyframes") and new.get("crop_keyframes"):
        bits.append(f"crop ({len(new['crop_keyframes'])} keyframe(s))")
    if old.get("split_keyframes") != new.get("split_keyframes") and new.get("split_keyframes") and new.get("layout") == "split":
        bits.append("split crops")
    oc, nc = old.get("captions") or {}, new.get("captions") or {}
    if oc.get("enabled") != nc.get("enabled"):
        bits.append("captions " + ("on" if nc.get("enabled") else "off"))
    if (oc.get("word_edits") or {}) != (nc.get("word_edits") or {}):
        bits.append(f"{len(nc.get('word_edits') or {})} caption fix(es)")
    style_keys = ("preset", "position", "scale", "max_words_per_line", "uppercase", "highlight_color", "emoji_free")
    if any(oc.get(k) != nc.get(k) for k in style_keys):
        bits.append(f"caption style {nc.get('preset')}")
    if old.get("title_card") != new.get("title_card"):
        tc = new.get("title_card") or {}
        bits.append("title card " + ("on" if tc.get("enabled") else "off"))
    if old.get("hook_text") != new.get("hook_text"):
        bits.append("hook text " + ("on" if (new.get("hook_text") or {}).get("enabled") else "off"))
    return ", ".join(bits) or "re-render (no changes)"
