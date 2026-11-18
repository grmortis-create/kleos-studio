"""Spelling of English words and names in a Greek transcript.

Whisper hears Greek speech and writes every word with Greek letters, also the
English words and the names of shops, brands and products: «σίναμον ρολ» for
cinnamon roll, «κούκι» for the shop Kuki. An AI reads the transcript and says
how such words are spelled. ViewForge keeps a correction only when:

* the heard text is in the transcript and has Greek letters (or the correction
  is a name that the user typed), and
* the correction sounds like the heard text, so the AI cannot put in another word.

Then the words of the correction replace the heard words, with their times.
Any failure keeps the transcript as it was.
"""

from __future__ import annotations

import difflib
import json
import logging
import re
import unicodedata
from typing import Callable, Iterable

log = logging.getLogger("spelling")

VERSION = 2              # a transcript corrected by an older version gets the new rules
CHUNK_CHARS = 30000      # one AI call reads at most this much text
MAX_FIXES = 150
MIN_SOUND = 0.6          # how close a correction must sound to the heard text
MIN_SOUND_NAME = 0.45    # a name that the user typed may sound a little further

# Greek loan words sound like their English source, so the sound check cannot
# catch them: they always stay in Greek letters (the start of the word, folded).
KEEP_GREEK = ("καφε", "πιτσ", "σοκολατ", "μπεργκερ", "βιντεο", "σαντουιτσ", "τοστ", "κεικ", "σαλατ", "πατατ",
              "σωσ", "μπισκοτ", "κρεπ", "σουβλακ", "γυρο", "ταξι", "μπαρ", "κλαμπ", "τσιπσ")

SYSTEM = (
    "You correct the spelling of an automatic transcript. The speech recognition heard Greek speech and wrote "
    "every word with Greek letters: also the English words, the product names and the names of shops and brands. "
    "Find those words and give their correct spelling.\n"
    "Rules:\n"
    "- Only English words, product names and shop or brand names. For example «σίναμον ρολ» is cinnamon roll, "
    "«σνίκερς» is Snickers, «μπίσκοφ» is Biscoff, «κίντερ» is Kinder. One heard word can join two English words: "
    "«κουκιντό» can be cookie dough.\n"
    "- When a heard word sounds like a KNOWN NAME, write the KNOWN NAME.\n"
    "- Some words are already in Latin letters but wrong, because the speech recognition put a KNOWN NAME into "
    "another word (with the known name Kuki, «kukido» can be cookie dough). Give those too.\n"
    "- Never change a normal Greek word. Never translate. Never correct grammar. Greek loan words that Greeks write "
    "in Greek letters stay as they are (καφές, πίτσα, σοκολάτα, μπέργκερ, βίντεο).\n"
    "- \"heard\" is the exact text as it appears in the transcript: one word or a few words in a row. "
    "\"write\" is the correct spelling.\n"
    "- Give each pair one time, also if it appears many times. If you are not sure, leave it out.\n"
    'Return only JSON: {"fixes":[{"heard":"","write":""}]}'
)

_GREEK = re.compile(r"[Ͱ-Ͽἀ-῿]")
_EDGE = re.compile(r"^([^\w]*)(.*?)([^\w]*)$", re.S)

# Greek letters (and pairs of letters) as they sound in Latin letters.
_PAIRS = [("ου", "u"), ("μπ", "b"), ("ντ", "d"), ("γκ", "g"), ("γγ", "g"), ("τσ", "ts"), ("τζ", "dz"),
          ("αι", "e"), ("ει", "i"), ("οι", "i"), ("υι", "i"), ("αυ", "af"), ("ευ", "ef")]
_LETTERS = dict(zip("αβγδεζηθικλμνξοπρστυφχψω", ["a", "v", "g", "d", "e", "z", "i", "th", "i", "k", "l", "m", "n",
                                                  "x", "o", "p", "r", "s", "t", "i", "f", "ch", "ps", "o"]))


def fold(text: str) -> str:
    """Lower case, no accents, final sigma as sigma."""
    nfd = unicodedata.normalize("NFD", str(text or "").lower())
    return "".join(ch for ch in nfd if unicodedata.category(ch) != "Mn").replace("ς", "σ")


def _sound_greek(text: str) -> str:
    t = fold(text)
    for a, b in _PAIRS:
        t = t.replace(a, b)
    return "".join(_LETTERS.get(ch, ch) for ch in t)


def _sound_latin(text: str) -> str:
    t = fold(text)
    t = re.sub(r"c(?=[eiy])", "s", t)
    for a, b in (("ph", "f"), ("sh", "s"), ("ck", "k"), ("ch", "k"), ("ee", "i"), ("oo", "u"), ("ou", "u"),
                 ("ae", "e"), ("x", "ks"), ("j", "dz"), ("q", "k"), ("w", "u"), ("y", "i"), ("c", "k"), ("h", "")):
        t = t.replace(a, b)
    return t


def _squash(text: str) -> str:
    """Letters only, without double letters: "sinnamon" and "sinamon" are one sound."""
    t = re.sub(r"[^a-z0-9]", "", text)
    return re.sub(r"(.)\1+", r"\1", t)


def sounds_alike(heard: str, write: str) -> float:
    """How close two spellings sound, 0 to 1."""
    a = _squash(_sound_latin(_sound_greek(heard)))
    b = _squash(_sound_latin(write))
    if not a or not b:
        return 0.0
    return difflib.SequenceMatcher(None, a, b).ratio()


def _tokens(text: str) -> list[str]:
    return [fold(_EDGE.match(t).group(2)) for t in str(text or "").split() if _EDGE.match(t).group(2)]


def parse_fixes(answer: str, text: str, names: Iterable[str] = ()) -> list[tuple[str, str]]:
    """The corrections of an AI answer that pass the checks, longest first."""
    m = re.search(r"\{.*\}", answer or "", re.S)
    if not m:
        return []
    try:
        data = json.loads(m.group(0))
    except ValueError:
        return []
    known = {fold(n): n for n in names if str(n).strip()}
    folded_text = " " + " ".join(_tokens(text)) + " "
    out, seen = [], set()
    for f in data.get("fixes") or []:
        if not isinstance(f, dict):
            continue
        heard = " ".join(str(f.get("heard") or "").split())
        write = " ".join(str(f.get("write") or "").split())
        if not heard or not write or len(write) > 60 or len(heard.split()) > 4:
            continue
        key = " ".join(_tokens(heard))
        if not key or key in seen or (" " + key + " ") not in folded_text:
            continue                    # not in the transcript
        name = known.get(fold(write))
        if name:
            write = name                # the user's spelling of a name
        if not _GREEK.search(heard) and not name and not any(k in key.replace(" ", "") for k in known if k):
            continue                    # already in Latin letters: only a typed name, or a word broken by one, may change
        if _GREEK.search(write) or fold(write) == fold(heard):
            continue                    # no change, or Greek again
        if not name and any(t.startswith(KEEP_GREEK) for t in key.split()):
            continue                    # a Greek loan word: it stays in Greek
        if sounds_alike(heard, write) < (MIN_SOUND_NAME if name else MIN_SOUND):
            log.info("spelling: %r -> %r does not sound alike: skipped", heard, write)
            continue
        seen.add(key)
        out.append((key, write))
        if len(out) >= MAX_FIXES:
            break
    out.sort(key=lambda kv: -len(kv[0].split()))
    return out


def apply_fixes(words: list[dict], fixes: list[tuple[str, str]]) -> tuple[list[dict], list[dict]]:
    """Replace the heard words with their spelling. The new word takes the times of
    the words that it replaces, and keeps the punctuation around them."""
    if not fixes:
        return words, []
    plain = [fold(_EDGE.match(str(w.get("word", ""))).group(2)) for w in words]
    used = [False] * len(words)
    replace: dict[int, tuple[int, str]] = {}
    applied: dict[str, dict] = {}
    for key, write in fixes:
        parts = key.split()
        n = len(parts)
        for i in range(len(words) - n + 1):
            if any(used[i:i + n]) or plain[i:i + n] != parts:
                continue
            first = _EDGE.match(str(words[i].get("word", "")))
            last = _EDGE.match(str(words[i + n - 1].get("word", "")))
            text = write
            if first.group(2)[:1].isupper() and text[:1].islower():
                text = text[:1].upper() + text[1:]     # a sentence starts here
            replace[i] = (n, first.group(1) + text + last.group(3))
            for k in range(i, i + n):
                used[k] = True
            a = applied.setdefault(key, {"heard": key, "write": write, "count": 0})
            a["count"] += 1
    out, i = [], 0
    while i < len(words):
        if i in replace:
            n, text = replace[i]
            w = dict(words[i])
            w["word"] = text
            w["end"] = words[i + n - 1].get("end", w.get("end"))
            out.append(w)
            i += n
            continue
        out.append(words[i])
        i += 1
    return out, list(applied.values())


def _chunks(words: list[dict]) -> list[str]:
    out, cur, size = [], [], 0
    for w in words:
        t = str(w.get("word", "")).strip()
        if size + len(t) + 1 > CHUNK_CHARS and cur:
            out.append(" ".join(cur))
            cur, size = [], 0
        cur.append(t)
        size += len(t) + 1
    if cur:
        out.append(" ".join(cur))
    return out


def correct(words: list[dict], ask: Callable[[str, str], str], *, names: Iterable[str] = (),
            title: str = "", language: str | None = None) -> tuple[list[dict], list[dict] | None]:
    """Correct the spelling of a transcript with one AI call per part of the text.
    ``ask(system, prompt)`` returns the AI's answer. Only a Greek transcript gets
    this step. When the AI does not answer, the words stay as they were and the
    list of corrections is None, so that a later run tries again."""
    if not words or (language and not str(language).startswith("el")):
        return words, []
    names = [str(n).strip() for n in names or [] if str(n).strip()]
    fixes: list[tuple[str, str]] = []
    have = set()
    for text in _chunks(words):
        if not _GREEK.search(text):
            continue
        prompt = (f"KNOWN NAMES: {', '.join(names) or '(none)'}\nVIDEO TITLE: {title or '(unknown)'}\n"
                  f"TRANSCRIPT:\n{text}")
        try:
            answer = ask(SYSTEM, prompt)
        except Exception as e:  # noqa: BLE001
            log.warning("spelling: the AI did not answer (%s): the transcript stays as it is", e)
            return words, None
        for key, write in parse_fixes(answer, text, names):
            if key not in have:
                have.add(key)
                fixes.append((key, write))
    # A typed name is always written the way that the user typed it ("kuki" -> "Kuki").
    for n in names:
        key = " ".join(_tokens(n))
        if key and key not in have and not _GREEK.search(n):
            have.add(key)
            fixes.append((key, n))
    fixes.sort(key=lambda kv: -len(kv[0].split()))
    return apply_fixes(words, fixes)
