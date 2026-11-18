"""Local speech-to-text with word timings (faster-whisper), GPU first.

Everything that cuts or captions real footage needs to know *when* each word is
said: the clip finder snaps cuts to sentence ends and captions fill word by word.
This module is the one place that produces those timings.

* One shared model per process. CUDA (``int8_float16``, about 1.6 GB of VRAM for
  large-v3) when the card answers; CPU ``int8`` with a smaller model otherwise.
  A CUDA failure at load OR mid-run (a missing cuDNN DLL shows up only on the
  first decode) flips the module to CPU for the rest of the process.
* ``KCE_WHISPER_DEVICE`` = auto | cpu | cuda, ``KCE_WHISPER_MODEL`` overrides
  the model name. Models come from the Hugging Face cache (``HF_HOME``).
* Results are cached on disk by file identity (path + size + mtime), so a
  two-hour podcast is transcribed once, not on every re-cut.

Word shape everywhere in the engine: ``{"word": "Hello,", "start": 1.02, "end": 1.31}``
(punctuation stays attached — the sentence splitter relies on it).
"""
from __future__ import annotations

import hashlib
import json
import logging
import threading
from pathlib import Path
from typing import Callable

from ..config import TRANSCRIPTS_DIR, settings

log = logging.getLogger("transcribe")

_LOCK = threading.Lock()
_MODEL = None
_MODEL_KEY: tuple | None = None
_CUDA_BROKEN = False


class TranscribeError(RuntimeError):
    pass


# ── model ──────────────────────────────────────────────────────────────────
_DLL_DIRS_ADDED = False


def _cuda_dll_candidates() -> list[Path]:
    """Folders that may hold CUDA 12 cuBLAS + cuDNN 9 DLLs.

    CTranslate2 needs them at decode time but does not ship them: use the pip
    "nvidia-*" wheels (nvidia-cublas-cu12, nvidia-cudnn-cu12) when they are
    installed in this environment, a CUDA toolkit (``CUDA_PATH``), or folders
    named in ``YTA_CUDA_DLL_DIRS`` (comma separated). Without them the
    transcriber falls back to the CPU automatically.
    """
    import os
    import site
    extra = settings.get("cuda_dll_dirs") or []
    if isinstance(extra, str):
        extra = [x for x in extra.split(os.pathsep if os.pathsep in extra else ",") if x]
    out: list[Path] = [Path(p) for p in extra]
    try:
        dirs = site.getsitepackages() + [site.getusersitepackages()]
    except Exception:  # noqa: BLE001 — some embedded/venv layouts lack these
        dirs = []
    for sp in dirs:
        out += sorted(Path(sp).glob("nvidia/*/bin"))
    if os.environ.get("CUDA_PATH"):
        out.append(Path(os.environ["CUDA_PATH"]) / "bin")
    return out


def _ensure_cuda_dlls() -> None:
    """Make cublas64_12.dll / cudnn*64_9.dll loadable (Windows only, once)."""
    global _DLL_DIRS_ADDED
    import os
    if _DLL_DIRS_ADDED or os.name != "nt":
        return
    _DLL_DIRS_ADDED = True
    have_blas = have_dnn = False
    for d in _cuda_dll_candidates():
        try:
            blas = (d / "cublas64_12.dll").exists()
            dnn = (d / "cudnn64_9.dll").exists()
        except OSError:
            continue
        if not (blas or dnn):
            continue
        try:
            os.add_dll_directory(str(d))
        except (OSError, AttributeError):
            pass
        # Appended, not prepended: nothing the studio already resolves can be
        # shadowed by a torch/lib copy of some unrelated DLL.
        os.environ["PATH"] = os.environ.get("PATH", "") + os.pathsep + str(d)
        have_blas, have_dnn = have_blas or blas, have_dnn or dnn
        log.info("CUDA libraries from %s", d)
        if have_blas and have_dnn:
            break


def _cuda_ok() -> bool:
    if _CUDA_BROKEN:
        return False
    try:
        import ctranslate2
        if ctranslate2.get_cuda_device_count() <= 0:
            return False
    except Exception:  # noqa: BLE001
        return False
    _ensure_cuda_dlls()
    return True


def _plan() -> tuple[str, str, str]:
    """(model name, device, compute type) for the current settings + hardware."""
    import os
    want = str(settings.get("whisper_device", "auto") or "auto").lower()
    override = (os.environ.get("KCE_WHISPER_MODEL") or "").strip()
    if want in ("auto", "cuda") and _cuda_ok():
        return (override or str(settings.get("whisper_model_gpu", "large-v3-turbo")), "cuda",
                str(settings.get("whisper_compute_cuda", "int8_float16")))
    return (override or str(settings.get("whisper_model_cpu", "small")), "cpu",
            str(settings.get("whisper_compute_cpu", "int8")))


def _load():
    """Return the shared model, (re)loading it when the plan changed."""
    global _MODEL, _MODEL_KEY, _CUDA_BROKEN
    name, device, compute = _plan()
    key = (name, device, compute)
    if _MODEL is not None and _MODEL_KEY == key:
        return _MODEL
    from faster_whisper import WhisperModel  # heavy import, keep it lazy
    try:
        _MODEL = WhisperModel(name, device=device, compute_type=compute)
        _MODEL_KEY = key
        log.info("whisper loaded: %s on %s (%s)", name, device, compute)
        return _MODEL
    except Exception as e:  # noqa: BLE001
        if device != "cuda":
            raise TranscribeError(f"could not load whisper '{name}': {e}") from e
        log.warning("whisper on CUDA failed to load (%s) — falling back to CPU", e)
        _CUDA_BROKEN = True
        return _load()


def status() -> dict:
    name, device, compute = _plan()
    return {"model": name, "device": device, "compute": compute,
            "loaded": _MODEL_KEY is not None, "cuda_broken": _CUDA_BROKEN}


# ── cache ──────────────────────────────────────────────────────────────────
def _cache_file(path: Path, language: str | None) -> Path:
    st = path.stat()
    ident = f"{path.resolve()}|{st.st_size}|{int(st.st_mtime)}|{language or ''}"
    return TRANSCRIPTS_DIR / (hashlib.sha1(ident.encode("utf-8")).hexdigest()[:20] + ".json")


def _hint_for(path: Path) -> str:
    """Names worth spelling right (from the download's title/creator): passed to
    Whisper as its initial prompt so "Kai Cenat" does not come out "Keisenad"."""
    side = Path(str(path) + ".info.json")
    if not side.exists():
        return ""
    try:
        info = json.loads(side.read_text("utf-8"))
    except Exception:  # noqa: BLE001
        return ""
    bits = [str(info.get("title") or ""), str(info.get("creator") or "")]
    text = " ".join(b for b in bits if b)
    text = " ".join(w for w in text.split() if not w.startswith("#"))
    return text[:200]


def clean_terms(terms) -> list[str]:
    """The names and words that the user typed, without empties and doubles."""
    out, seen = [], set()
    for t in terms or []:
        t = " ".join(str(t or "").split())[:60]
        if t and t.casefold() not in seen:
            seen.add(t.casefold())
            out.append(t)
        if len(out) >= 40:
            break
    return out


def source_title(path: str) -> str:
    """The title of a downloaded video, or ""."""
    side = Path(str(path) + ".info.json")
    try:
        return str(json.loads(side.read_text("utf-8")).get("title") or "") if side.exists() else ""
    except Exception:  # noqa: BLE001
        return ""


def _same_terms(a, b) -> bool:
    return sorted(t.casefold() for t in a or []) == sorted(t.casefold() for t in b or [])


def cached(path: str, language: str | None = None, terms: list[str] | None = None) -> dict | None:
    """The cached transcript for ``path`` if one exists, without transcribing.
    With ``terms``, only a transcript made with the same names counts: other
    names change how Whisper spells. Without ``terms`` (the editor), any."""
    p = Path(path)
    if not p.exists():
        return None
    f = _cache_file(p, language)
    if f.exists():
        try:
            out = json.loads(f.read_text("utf-8"))
        except Exception:  # noqa: BLE001
            return None
        if terms is not None and not _same_terms(out.get("terms"), clean_terms(terms)):
            return None
        return out
    return None


def store(path: str, language: str | None, out: dict) -> None:
    """Save a transcript in the cache, for example after its spelling was corrected."""
    try:
        _cache_file(Path(path), language).write_text(json.dumps(out), "utf-8")
    except Exception as e:  # noqa: BLE001
        log.debug("transcript cache write failed: %s", e)


# ── transcription ──────────────────────────────────────────────────────────
class TranscribeCancelled(TranscribeError):
    pass


def _decode(model, path: str, *, language: str | None, device: str,
            total_hint: float, emit: Callable | None, hint: str = "", hotwords: str = "",
            cancelled: Callable[[], bool] | None = None) -> dict:
    segments, info = model.transcribe(
        path,
        language=language or None,
        word_timestamps=True,
        vad_filter=True,
        vad_parameters={"min_silence_duration_ms": 400},
        beam_size=5 if device == "cuda" else 1,
        condition_on_previous_text=False,   # stops the "same line forever" loop on long audio
        initial_prompt=hint or None,
        hotwords=hotwords or None,          # the names that the user typed: spelled as typed
    )
    total = float(getattr(info, "duration", 0.0) or total_hint or 0.0)
    words: list[dict] = []
    segs: list[dict] = []
    last_pct = -1
    for seg in segments:
        if cancelled and cancelled():
            raise TranscribeCancelled("stopped")
        segs.append({"start": round(float(seg.start), 3), "end": round(float(seg.end), 3),
                     "text": (seg.text or "").strip()})
        for w in (seg.words or []):
            txt = (w.word or "").strip()
            if txt:
                words.append({"word": txt, "start": round(float(w.start), 3),
                              "end": round(float(w.end), 3),
                              "p": round(float(getattr(w, "probability", 1.0) or 0.0), 3)})
        if emit and total > 0:
            pct = int(100 * min(1.0, float(seg.end) / total))
            if pct >= last_pct + 10:
                last_pct = pct
                emit(level="info", stage="transcribe", message=f"Transcribing… {pct}%")
    return {"language": getattr(info, "language", "") or (language or ""),
            "duration": round(total, 3), "words": words, "segments": segs}


def transcribe(path: str, *, language: str | None = None, cache: bool = True,
               emit: Callable | None = None, cancelled: Callable[[], bool] | None = None,
               terms: list[str] | None = None) -> dict:
    """Word-level transcript of a media file.

    Returns ``{"language", "duration", "model", "device", "words": [...],
    "segments": [{"start","end","text"}]}``. Raises :class:`TranscribeError`
    when no model can run at all; an empty-but-valid result means silence.
    """
    global _CUDA_BROKEN, _MODEL, _MODEL_KEY
    p = Path(path)
    if not p.exists():
        raise TranscribeError(f"no such file: {path}")
    # None = any saved transcript (the editor, a render); a list = made with these names.
    want = None if terms is None else clean_terms(terms)
    terms = want or []
    hint = _hint_for(p)
    if terms:
        hint = (hint + ". " if hint else "") + ", ".join(terms)
    if cache:
        hit = cached(path, language, want)
        if hit is not None:
            return hit
    with _LOCK:
        for attempt in range(2):
            model = _load()
            name, device, _compute = _MODEL_KEY or _plan()
            try:
                out = _decode(model, str(p), language=language, device=device,
                              total_hint=0.0, emit=emit, hint=hint[:400], hotwords=", ".join(terms),
                              cancelled=cancelled)
                break
            except TranscribeCancelled:
                raise
            except Exception as e:  # noqa: BLE001
                if device == "cuda" and attempt == 0:
                    # A missing cuBLAS / cuDNN DLL only surfaces on the first decode.
                    log.warning("whisper CUDA decode failed (%s) — retrying on CPU", e)
                    _CUDA_BROKEN = True
                    _MODEL, _MODEL_KEY = None, None
                    continue
                raise TranscribeError(f"transcription failed: {e}") from e
        out["model"], out["device"] = name, device
        out["terms"] = terms
    if cache:
        store(str(p), language, out)
    return out


def words_in(words: list[dict], start: float, end: float, *, relative: bool = True) -> list[dict]:
    """The words that start inside ``[start, end)``, optionally re-based to 0."""
    off = start if relative else 0.0
    return [{"word": w["word"], "start": round(w["start"] - off, 3), "end": round(w["end"] - off, 3)}
            for w in words if start <= w["start"] < end]
