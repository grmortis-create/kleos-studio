"""Fast top moments from long videos — use what viewers already told us.

A 3-hour stream takes minutes to download and longer to transcribe. YouTube
already knows where its best moments are: the "Most replayed" graph (yt-dlp
``heatmap``) shows where viewers rewound and rewatched. So for a long video:

1. read the graph (metadata only, one request);
2. pick the peaks — the replay spike is the payoff, so each window starts
   well before it (the setup) and ends a little after it;
3. download ONLY those windows (``download_ranges``), a few minutes of video
   instead of hours;
4. let the clip engine find the complete moment inside each window, with its
   cut check.

Without a graph (new uploads, Twitch/Kick VODs, other sites) the caller falls
back to the full download.
"""
from __future__ import annotations

import logging
import re
import statistics
import time
from pathlib import Path
from typing import Callable

from ..config import DOWNLOADS_DIR, settings
from . import sources

log = logging.getLogger("moments")

MIN_LONG = 8 * 60          # shorter videos are downloaded whole (fast anyway)
BEFORE, AFTER = 75.0, 40.0  # seconds of setup before a replay peak, and of payoff after it


def peaks(heatmap: list[dict], duration: float, *, count: int = 6, min_gap: float = 90.0) -> list[dict]:
    """The strongest replay peaks: [{"at", "start", "end", "heat"}], best first.

    The first and last 2% are skipped (intros and end screens get replayed for
    the wrong reasons); neighbouring bins are smoothed so one noisy bin does not
    win; peaks closer than ``min_gap`` count as one."""
    pts = [p for p in heatmap or [] if isinstance(p, dict) and p.get("end_time") is not None]
    if len(pts) < 10 or not duration:
        return []
    vals = [float(p.get("value") or 0) for p in pts]
    smooth = [(vals[max(0, i - 1)] + 2 * vals[i] + vals[min(len(vals) - 1, i + 1)]) / 4 for i in range(len(vals))]
    floor = statistics.mean(smooth) + 0.35 * statistics.pstdev(smooth)
    cand = []
    for i, p in enumerate(pts):
        mid = (float(p["start_time"]) + float(p["end_time"])) / 2
        if mid < duration * 0.02 or mid > duration * 0.98:
            continue
        left = smooth[i - 1] if i else -1
        right = smooth[i + 1] if i + 1 < len(smooth) else -1
        if smooth[i] >= left and smooth[i] >= right and smooth[i] >= floor:
            cand.append((smooth[i], mid))
    cand.sort(reverse=True)
    out: list[dict] = []
    for heat, at in cand:
        if any(abs(at - o["at"]) < min_gap for o in out):
            continue
        out.append({"at": round(at, 1), "start": round(max(0.0, at - BEFORE), 1),
                    "end": round(min(duration, at + AFTER), 1), "heat": round(heat, 3)})
        if len(out) >= count:
            break
    return out


def merge(windows: list[dict]) -> list[dict]:
    """Overlapping windows become one (in time order)."""
    out: list[dict] = []
    for w in sorted(windows, key=lambda w: w["start"]):
        if out and w["start"] <= out[-1]["end"] + 5:
            out[-1]["end"] = max(out[-1]["end"], w["end"])
            out[-1]["heat"] = max(out[-1]["heat"], w["heat"])
            out[-1]["peaks"].append(w["at"])
        else:
            out.append({**w, "peaks": [w["at"]]})
    return out


def plan(info: dict, *, count: int = 6) -> list[dict]:
    """Windows to download for a long video, or [] when the full download is better.
    YouTube: the "Most replayed" graph. Twitch broadcasts: the clips viewers made
    during the stream (Twitch's own "most replayed")."""
    dur = float(info.get("duration") or 0)
    if dur < MIN_LONG:
        return []
    found = peaks(info.get("heatmap") or [], dur, count=count)
    if not found and info.get("platform") == "twitch":
        found = twitch_peaks(info, count=count)
    return merge(found)


def twitch_peaks(info: dict, *, count: int = 6, min_gap: float = 90.0) -> list[dict]:
    """Peaks of a Twitch broadcast from the clips viewers made while it was live.
    A clip is created at the END of the moment it holds, so the window reaches
    back over the clip's length plus setup time. Works best for recent streams
    (Twitch lists a channel's top clips per day / week / month / all time)."""
    if "/videos/" not in str(info.get("webpage_url") or "") or not info.get("timestamp"):
        return []
    from datetime import datetime, timezone
    login = str(info.get("uploader_id") or info.get("channel") or "").lower()
    if not login:
        return []
    start, dur = float(info["timestamp"]), float(info.get("duration") or 0)
    age_days = (datetime.now(timezone.utc).timestamp() - start) / 86400
    rng = "24hr" if age_days < 1.5 else "7d" if age_days < 7 else "30d" if age_days < 30 else "all"
    hits = []
    for c in twitch_channel_clips(login, window=rng, limit=100):
        pub = c.get("published_at")
        t = pub.timestamp() - start if pub else -1
        if 0 <= t <= dur:
            hits.append((int(c.get("views") or 0), t, float(c.get("duration") or 30)))
    hits.sort(reverse=True)
    top = max([h[0] for h in hits] or [1]) or 1
    out: list[dict] = []
    for views, t, clip_len in hits:
        at = max(0.0, t - clip_len / 2)
        if any(abs(at - o["at"]) < min_gap for o in out):
            continue
        out.append({"at": round(at, 1), "start": round(max(0.0, t - clip_len - 60), 1),
                    "end": round(min(dur, t + 25), 1), "heat": round(views / top, 3)})
        if len(out) >= count:
            break
    return out


def twitch_channel_clips(login: str, *, window: str = "24hr", limit: int = 15) -> list[dict]:
    """A Twitch channel's top clips of a period: [{"url", "views", "duration", "published_at"}]."""
    from datetime import datetime, timezone
    url = f"https://www.twitch.tv/{login}/clips?filter=clips&range={window}"
    out: list[dict] = []
    try:
        import yt_dlp
        with yt_dlp.YoutubeDL(sources.ydl_opts(extract_flat=True, skip_download=True, playlistend=limit)) as ydl:
            res = ydl.extract_info(url, download=False) or {}
        for e in (res.get("entries") or [])[:limit]:
            if not e:
                continue
            ts = e.get("timestamp")
            out.append({"url": e.get("url") or e.get("webpage_url") or "", "title": e.get("title") or "",
                        "views": int(e.get("view_count") or 0), "duration": float(e.get("duration") or 0),
                        "published_at": datetime.fromtimestamp(ts, timezone.utc) if ts else None})
    except Exception as e:  # noqa: BLE001
        log.debug("twitch clips failed (%s): %s", login, e)
    return [c for c in out if c["url"]]


def iter_windows(url: str, info: dict, windows: list[dict], *, emit: Callable | None = None,
                 cancelled: Callable[[], bool] | None = None):
    """Download only ``windows`` of ``url`` and yield each part as soon as it is
    on disk: {"path", "offset", "start", "end", "heat", "peaks"}. Parts download
    side by side (YouTube serves a partial download at about real-time speed per
    connection, so one-by-one would add the parts' lengths), and the caller can
    start clipping the first part while the others still download."""
    from concurrent.futures import ThreadPoolExecutor, as_completed
    # yt-dlp looks for a program named "ffmpeg" on PATH before a partial
    # download (it ignores ffmpeg_location there), so ffmpeg must be on PATH.
    DOWNLOADS_DIR.mkdir(parents=True, exist_ok=True)
    stem = re.sub(r"[^A-Za-z0-9_.-]+", "_", f"{info.get('platform', 'web')}_{info.get('id') or int(time.time())}")[:70]
    if emit:
        mins = sum(w["end"] - w["start"] for w in windows) / 60
        emit(level="info", stage="download",
             message=f"Downloading only the {len(windows)} peak part(s) — {mins:.0f} min "
                     f"of {float(info.get('duration') or 0) / 60:.0f} min, side by side")
    errors: list[str] = []
    with ThreadPoolExecutor(max_workers=min(4, len(windows) or 1)) as pool:
        futs = {pool.submit(_fetch_one, url, info, stem, w, cancelled): w for w in windows}
        for fut in as_completed(futs):
            try:
                part = fut.result()
            except Exception as e:  # noqa: BLE001
                errors.append(str(e))
                continue
            if part:
                yield part
    if errors and len(errors) == len(windows):
        raise sources.FetchError(sources._clean_err(Exception(errors[0])))


def _fetch_one(url: str, info: dict, stem: str, w: dict,
               cancelled: Callable[[], bool] | None = None) -> dict | None:
    import yt_dlp
    from yt_dlp.utils import DownloadCancelled, download_range_func

    def hook(_d: dict) -> None:
        if cancelled and cancelled():          # Stop works during part downloads too
            raise DownloadCancelled("stopped")

    if cancelled and cancelled():
        return None
    path = DOWNLOADS_DIR / f"{stem}_at{int(w['start'])}-{int(w['end'])}.mp4"
    if not (path.exists() and path.stat().st_size > 0):
        h = int(settings.get("source_max_height", 1080) or 1080)
        opts = {
            **sources.ydl_opts(),
            "outtmpl": str(DOWNLOADS_DIR / f"{stem}_at%(section_start)d-%(section_end)d.%(ext)s"),
            "format": (f"bv*[height<={h}][vcodec^=avc1]+ba[ext=m4a]/bv*[height<={h}][ext=mp4]+ba[ext=m4a]/"
                       f"bv*[height<={h}]+ba/b[height<={h}]/b"),
            "merge_output_format": "mp4",
            "download_ranges": download_range_func(None, [(w["start"], w["end"])]),
            "overwrites": False,
            "progress_hooks": [hook],
        }
        with yt_dlp.YoutubeDL(opts) as ydl:
            ydl.extract_info(url, download=True)
    if not path.exists():
        # yt-dlp rounds section times its own way: find the nearest file
        near = sorted(DOWNLOADS_DIR.glob(f"{stem}_at*.mp4"), key=lambda p: abs(_start_of(p) - w["start"]))
        path = near[0] if near and abs(_start_of(near[0]) - w["start"]) < 3 else None
    if not path or path.stat().st_size == 0:
        return None
    sources._write_sidecar(path, {**info, "section_start": w["start"], "section_end": w["end"]}, url)
    return {**w, "path": str(path), "offset": w["start"]}


def _start_of(p: Path) -> float:
    m = re.search(r"_at(\d+)-\d+\.mp4$", p.name)
    return float(m.group(1)) if m else -1e9


def stamp(seconds: float) -> str:
    s = int(seconds)
    return f"{s // 3600}:{s % 3600 // 60:02d}:{s % 60:02d}" if s >= 3600 else f"{s // 60}:{s % 60:02d}"
