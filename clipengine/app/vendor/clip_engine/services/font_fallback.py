"""Fonts for text the bundled faces cannot draw (Greek, Cyrillic, …).

The bundled caption/title faces (Montserrat, Anton, Poppins…) are Latin
only. Pillow (title card, hook text) draws a missing glyph as a box, and
libass falls back glyph by glyph to whatever system face it finds, mixing
styles inside one word. So when a text has characters the chosen face lacks,
a heavy system face that covers it is used for the whole text instead.
"""

import os
import unicodedata
from functools import lru_cache
from typing import Optional

# (family name libass / DirectWrite / fontconfig resolves, font file) — heavy first.
SYSTEM_FONTS = (
    ("Segoe UI Black", r"C:\Windows\Fonts\seguibl.ttf"),
    ("Arial Black", r"C:\Windows\Fonts\ariblk.ttf"),
    ("Segoe UI", r"C:\Windows\Fonts\segoeuib.ttf"),
    ("Arial", r"C:\Windows\Fonts\arialbd.ttf"),
    ("DejaVu Sans", "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf"),
    ("Noto Sans", "/usr/share/fonts/truetype/noto/NotoSans-Bold.ttf"),
    ("Liberation Sans", "/usr/share/fonts/truetype/liberation/LiberationSans-Bold.ttf"),
    ("Arial", "/System/Library/Fonts/Supplemental/Arial Bold.ttf"),
    ("Arial Unicode MS", "/Library/Fonts/Arial Unicode.ttf"),
)


@lru_cache(maxsize=32)
def _font(path: str):
    from PIL import ImageFont
    return ImageFont.truetype(path, 48)


@lru_cache(maxsize=4096)
def _has_glyph(path: str, ch: str) -> bool:
    try:
        font = _font(path)
        missing = bytes(font.getmask("\U0010FFFF"))
        return bytes(font.getmask(ch)) != missing
    except Exception:
        return True          # cannot tell: keep the chosen face


def covers(path: Optional[str], text: str) -> bool:
    """Whether the font file draws every visible character of ``text``."""
    if not path or not os.path.isfile(path):
        return True
    for ch in set(text or ""):
        if ch.isspace() or unicodedata.category(ch)[0] in ("C", "Z") or ord(ch) < 0x80:
            continue
        if not _has_glyph(path, ch):
            return False
    return True


def fallback(text: str) -> Optional[tuple[str, str]]:
    """(family, file) of the first installed system face that covers ``text``."""
    for family, path in SYSTEM_FONTS:
        if os.path.isfile(path) and covers(path, text):
            return family, path
    return None


def font_file_for(path: Optional[str], text: str) -> Optional[str]:
    """``path`` when it can draw ``text``, else a covering system font (or ``path``)."""
    if covers(path, text):
        return path
    alt = fallback(text)
    return alt[1] if alt else path


def greek_caps(text: str) -> str:
    """Greek in capitals drops its accents (ΈΡΧΕΤΑΙ → ΕΡΧΕΤΑΙ, keeps diaeresis)."""
    if not any("\u0370" <= ch <= "\u03ff" or "\u1f00" <= ch <= "\u1fff" for ch in text):
        return text
    nfd = unicodedata.normalize("NFD", text)
    return unicodedata.normalize("NFC", "".join(ch for ch in nfd if ch not in ("\u0301", "\u0342", "\u0313", "\u0314")))
