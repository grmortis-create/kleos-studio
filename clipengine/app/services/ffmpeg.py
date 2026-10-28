"""FFmpeg / ffprobe helpers. Both binaries are found by name on PATH."""
from __future__ import annotations

import json
import shutil
import subprocess


class FFmpegError(RuntimeError):
    pass


def ffmpeg_path() -> str | None:
    return shutil.which("ffmpeg")


def ffprobe_path() -> str | None:
    return shutil.which("ffprobe")


def run(args: list[str], *, timeout: int = 1800) -> subprocess.CompletedProcess:
    exe = ffmpeg_path()
    if not exe:
        raise FFmpegError("ffmpeg not found on PATH")
    proc = subprocess.run([exe, "-hide_banner", "-nostdin", "-y", *args],
                          capture_output=True, text=True, encoding="utf-8", errors="replace", timeout=timeout)
    if proc.returncode != 0:
        tail = (proc.stderr or "")[-1600:]
        raise FFmpegError(f"ffmpeg failed (exit {proc.returncode}):\n{tail}")
    return proc


def media_duration(path: str) -> float:
    """Media duration in seconds via ffprobe (0.0 when unknown)."""
    exe = ffprobe_path()
    if not exe:
        return 0.0
    try:
        proc = subprocess.run([exe, "-v", "error", "-show_entries", "format=duration", "-of", "json", path],
                              capture_output=True, text=True, timeout=60)
        return float((json.loads(proc.stdout or "{}").get("format") or {}).get("duration") or 0.0)
    except Exception:  # noqa: BLE001
        return 0.0
