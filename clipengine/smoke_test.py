"""Smoke test for the Kleos Clip Engine (standard library only).

Starts the engine as a child process, checks the read endpoints and, with
``--url``, clips one video end to end: POST /api/clips/fetch, poll
/api/jobs/{id}, then download /file and /thumb of every clip and check them
with ffprobe. The server is always stopped again (by its PID).

    set KCE_DATA_DIR=...   (required, or pass --data)
    python smoke_test.py --python <venv>/Scripts/python.exe --port 7691
    python smoke_test.py --python <venv>/Scripts/python.exe --port 7691 --url https://youtu.be/... --count 1
"""
from __future__ import annotations

import argparse
import json
import os
import shutil
import signal
import subprocess
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

HERE = Path(__file__).resolve().parent


def _req(method: str, url: str, body: dict | None = None, timeout: float = 30.0):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(url, data=data, method=method,
                                 headers={"Content-Type": "application/json"} if data else {})
    with urllib.request.urlopen(req, timeout=timeout) as r:
        return r.status, r.headers.get("Content-Type", ""), r.read()


def _json(method: str, url: str, body: dict | None = None):
    status, _ct, raw = _req(method, url, body)
    return json.loads(raw)


def _probe(path: Path) -> dict:
    exe = shutil.which("ffprobe")
    if not exe:
        return {"error": "ffprobe not on PATH"}
    p = subprocess.run([exe, "-v", "error", "-show_entries",
                        "format=format_name,duration:stream=codec_type,codec_name,width,height",
                        "-of", "json", str(path)], capture_output=True, text=True)
    if p.returncode != 0:
        return {"error": p.stderr.strip()[:300]}
    return json.loads(p.stdout or "{}")


def _stop(proc: subprocess.Popen) -> None:
    if proc.poll() is not None:
        return
    if os.name == "nt":
        subprocess.run(["taskkill", "/PID", str(proc.pid), "/T", "/F"], capture_output=True)
    else:
        try:
            os.killpg(proc.pid, signal.SIGTERM)
        except ProcessLookupError:
            pass
    try:
        proc.wait(timeout=20)
    except subprocess.TimeoutExpired:
        proc.kill()


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--python", default=sys.executable, help="interpreter of the engine's venv")
    ap.add_argument("--port", type=int, default=7691)
    ap.add_argument("--data", default=os.environ.get("KCE_DATA_DIR", ""), help="KCE_DATA_DIR")
    ap.add_argument("--url", default="", help="video to clip end to end (optional)")
    ap.add_argument("--count", type=int, default=1)
    ap.add_argument("--fast", action="store_true", help="allow the Most-replayed fast path")
    ap.add_argument("--timeout", type=float, default=3600, help="seconds to wait for the clip job")
    args = ap.parse_args()
    for stream in (sys.stdout, sys.stderr):          # job messages contain non-ASCII (→, …)
        try:
            stream.reconfigure(encoding="utf-8", errors="replace")
        except (AttributeError, ValueError):
            pass
    if not args.data:
        print("set KCE_DATA_DIR or pass --data", file=sys.stderr)
        return 2
    env = {**os.environ, "KCE_DATA_DIR": args.data}
    base = f"http://127.0.0.1:{args.port}"
    Path(args.data).mkdir(parents=True, exist_ok=True)
    log = open(Path(args.data) / "smoke_server.log", "w", encoding="utf-8", errors="replace")
    kw = {"start_new_session": True} if os.name != "nt" else {}
    t0 = time.time()
    proc = subprocess.Popen([args.python, "-m", "app.main", "--host", "127.0.0.1", "--port", str(args.port)],
                            cwd=str(HERE), env=env, stdout=log, stderr=subprocess.STDOUT, **kw)
    print(f"server pid {proc.pid}")
    timings: dict[str, float] = {}
    ok = True
    try:
        for _ in range(240):
            try:
                health = _json("GET", base + "/api/health")
                break
            except Exception:  # noqa: BLE001
                if proc.poll() is not None:
                    print("server exited early; see smoke_server.log", file=sys.stderr)
                    return 1
                time.sleep(0.5)
        else:
            print("server did not answer", file=sys.stderr)
            return 1
        timings["startup_s"] = round(time.time() - t0, 1)
        print("GET /api/health ->", json.dumps(health))
        t = time.time()
        eng = _json("GET", base + "/api/clips/engine")
        timings["engine_status_s"] = round(time.time() - t, 1)
        print("GET /api/clips/engine ->", json.dumps({k: eng[k] for k in ("available", "reason", "mode", "defaults", "whisper", "js_runtime") if k in eng}),
              f"presets={len(eng.get('caption_presets') or [])} layouts={len(eng.get('layouts') or [])}")
        clips = _json("GET", base + "/api/clips?limit=5")
        print(f"GET /api/clips?limit=5 -> {len(clips)} clip(s)")
        try:
            _req("GET", base + "/api/jobs/999999")
            print("GET /api/jobs/999999 -> unexpected 200")
            ok = False
        except urllib.error.HTTPError as e:
            print(f"GET /api/jobs/999999 -> {e.code} {e.read().decode()[:80]}")
        if not args.url:
            return 0 if ok else 1

        body = {"url": args.url, "count": args.count, "aspect": "9:16", "layout": "auto", "pacing": "tight",
                "caption_preset": "pop", "title_card": True, "auto": True, "fast": bool(args.fast)}
        t = time.time()
        job_id = _json("POST", base + "/api/clips/fetch", body)["job_id"]
        print(f"POST /api/clips/fetch -> job {job_id}")
        last = None
        stages: dict[str, float] = {}
        while time.time() - t < args.timeout:
            env_ = _json("GET", f"{base}/api/jobs/{job_id}")
            job = env_["job"]
            msg = next((e["message"] for e in reversed(env_["events"]) if e.get("message")), "")
            line = (job["status"], job["current_stage"], msg)
            if line != last:
                print(f"  [{time.time() - t:7.1f}s] {job['status']:<9} {job['progress']:.2f} {job['current_stage']:<11} {msg[:110]}")
                last = line
                stages.setdefault(job["current_stage"], round(time.time() - t, 1))
            if job["status"] in ("succeeded", "failed", "cancelled"):
                break
            time.sleep(2)
        timings["job_s"] = round(time.time() - t, 1)
        timings.update({f"stage_{k}_at_s": v for k, v in stages.items()})
        print("job ->", json.dumps({k: job.get(k) for k in ("id", "status", "progress", "current_stage", "result", "created_at", "started_at", "finished_at")}))
        if job["status"] != "succeeded":
            print("job error:", (job.get("error") or "").split("\n")[0])
            return 1
        out_dir = Path(args.data) / "smoke"
        out_dir.mkdir(exist_ok=True)
        for cid in job["result"].get("clips") or []:
            c = _json("GET", f"{base}/api/clips/{cid}")
            print(f"clip {cid}: score={c['score']} {c['start_sec']}-{c['end_sec']}s status={c['status']} "
                  f"title={c['title']!r} hashtags={c['hashtags']}")
            for kind, ext in (("file", "mp4"), ("thumb", "jpg")):
                status, ct, raw = _req("GET", f"{base}/api/clips/{cid}/{kind}", timeout=120)
                dest = out_dir / f"clip_{cid}.{ext}"
                dest.write_bytes(raw)
                info = _probe(dest)
                print(f"  /{kind}: HTTP {status} {ct} {len(raw)} bytes -> {json.dumps(info)[:300]}")
                if "error" in info:
                    ok = False
        return 0 if ok else 1
    finally:
        _stop(proc)
        log.close()
        print("server stopped; timings:", json.dumps(timings))


if __name__ == "__main__":
    sys.exit(main())
