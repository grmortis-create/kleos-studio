# Kleos Clip Engine

A small local HTTP service that turns a video link into finished vertical Shorts:
download (yt-dlp) → word-level transcript (faster-whisper, GPU or CPU) → AI clip
planning and cut check (through Kleos's LLM bridge) → face-tracked 9:16 render
with burned-in captions (vendored BridgeClip engine, FFmpeg, OpenCV YuNet).

It is the Shorts pipeline of the "YouTube Automation Studio" app, cut down to the
clip path only. Kleos Studio ships this folder as embedded source and runs it as a
child process; it is not meant to be exposed to a network.

## How Kleos runs it

1. Build a venv once: `uv venv --python 3.12 <venv>` and
   `uv pip install --python <venv>/Scripts/python.exe -r requirements.lock`.
2. Start it with the working directory set to this folder (the one that contains `app/`):

   ```
   <venv>/Scripts/python.exe -m app.main --host 127.0.0.1 --port <N>
   ```

   It binds only to `--host`. `GET /api/health` answers as soon as it is ready
   (about 1 s).

Environment:

| Variable | Meaning |
| --- | --- |
| `KCE_DATA_DIR` (required) | The only place it writes: `db.sqlite`, `downloads/`, `transcripts/`, `engine/` (scratch), `clips/clip_<id>/`, `logs/`, `tmp/` (TEMP for itself and its children), `cache/` (yt-dlp, bytecode). |
| `HF_HOME` | Hugging Face cache for the Whisper models (downloaded on first use). |
| `KCE_LLM_URL`, `KCE_LLM_TOKEN` | Kleos LLM bridge. When set, provider `kleos` is first in the chain. |
| `KCE_WHISPER_DEVICE` | `auto` (default) \| `cpu` \| `cuda`. CUDA falls back to CPU by itself. |
| `KCE_WHISPER_MODEL` | Optional model override (defaults: GPU `large-v3-turbo` int8_float16, CPU `small` int8). |
| `PYTHONPYCACHEPREFIX` | Recommended: `<KCE_DATA_DIR>/cache/pycache`, so no `__pycache__` lands next to the source. (The package sets this itself after its first import, so without it only `app/__pycache__/__init__*.pyc` is written.) |
| `YTA_<NAME>` | Overrides any default in `app/config.py`, e.g. `YTA_CLIP_FAST_COUNT=4`, `YTA_LLM_PRIORITY=groq,gemini`. |
| `YTA_<PROVIDER>_API_KEY` | Optional fallback LLM keys: `GROQ`, `GEMINI`, `DEEPSEEK`, `OPENAI`, `ANTHROPIC`. |

There is no settings file. On PATH it needs `ffmpeg` and `ffprobe`, and `deno` or
`node` (yt-dlp solves YouTube's player challenges with it).

### LLM bridge protocol

`POST {KCE_LLM_URL}` with `Authorization: Bearer {KCE_LLM_TOKEN}` and

```json
{"task": "clip_plan | cut_check | cut_repair | other", "system": "...", "prompt": "...", "json": true, "maxTokens": 8000}
```

`200 {"text": "...", "provider": "...", "model": "..."}` is an answer. Any other
status (`{"error": "..."}`) moves on to the next provider: keyless Pollinations, a
local Ollama, then any keyed API. Timeout 300 s. When nobody answers the clip
planner, the job fails with `No AI answered: set up an AI provider in Kleos → AI hub`;
when only the cut check (`cut_check` / `cut_repair`) gets no answer, the moments are
planned again without the cut check. Note: keyless Pollinations currently refuses
planner-sized prompts (HTTP 402 / timeouts, Oct 2026), so in practice the bridge or a
keyed provider is needed.

## HTTP API

| Endpoint | Answer |
| --- | --- |
| `GET /api/health` | `{"ok": true, "app": "Kleos Clip Engine", "engine": "kleos-clip-engine", "version": "1.0.0", "ts": "...Z"}` |
| `GET /api/clips/engine` | `{available, reason, mode, caption_presets: [{id, name, description, preview_colors}], layouts: [{id, name, description}], defaults: {caption_preset, layout, pacing, title_card}, whisper: {...}, js_runtime}` |
| `POST /api/clips/fetch` | body `{url, count, aspect, layout, pacing, caption_preset, title_card, auto, fast, clip_request?, keyterms?}` → `{"job_id": N}` |
| `GET /api/jobs?limit=N` | recent jobs |
| `GET /api/jobs/{id}` | `{job: {id, type, status: queued\|running\|succeeded\|failed\|cancelled, progress 0-1, current_stage, params, result: {clips: [ids], count, engine, ...}, error, created_at, started_at, finished_at}, events: [{ts, stage, level, message, data}]}` |
| `POST /api/jobs/{id}/cancel` | `{"ok": bool}`; kills the engine worker and its FFmpeg children (process tree on Windows, process group elsewhere) |
| `GET /api/clips?limit=N` | `[clip]` newest first |
| `GET /api/clips/{id}` | `{id, title, caption, hashtags, start_sec, end_sec, score 0-100, status, aspect, out_path, meta, ...}` |
| `GET /api/clips/{id}/file` | `video/mp4` |
| `GET /api/clips/{id}/thumb` | `image/jpeg` (made on first request, cached) |

Timestamps are UTC with a trailing `Z`. `error` holds the reason on its first line.
A fast run (long video, only the "Most replayed" parts) lists parts that failed in
`result.failed_parts`; if every part fails the job fails.

## Run it by hand (development)

```
uv venv --python 3.12 .venv
uv pip install --python .venv/Scripts/python.exe -r requirements.lock
set KCE_DATA_DIR=%TEMP%\kce-data
.venv\Scripts\python.exe -m app.main --port 7690
.venv\Scripts\python.exe smoke_test.py --python .venv\Scripts\python.exe --port 7691 --url https://www.youtube.com/watch?v=MMmOLN5zBLY
```

`smoke_test.py` starts its own server, checks the endpoints, clips the video,
downloads `/file` and `/thumb`, checks them with ffprobe, and stops the server.
Without `KCE_LLM_URL` the planner falls back to the keyless Pollinations API.

Layout: `app/main.py` (HTTP), `app/jobs.py` (job runner), `app/services/clipper.py`
(the clip job), `smartclip.py` (drives the engine worker), `engine_worker.py`
(runs in its own process: `python -m app.services.engine_worker`, JSON lines on
stdin/stdout), `transcribe.py`, `sources.py` / `moments.py` (yt-dlp),
`app/providers/llm.py` (LLM chain), `app/vendor/` (the BridgeClip engine + assets).

## Licenses

- `app/vendor/clip_engine/` — BridgeClip engine, MIT, see `app/vendor/LICENSE-bridgeclip.txt`.
- `app/vendor/assets/fonts/` — Montserrat, Poppins, Anton, Archivo Black, Plus Jakarta Sans,
  Instrument Serif: SIL Open Font License 1.1 (an `*-OFL.txt` next to each font).
- `app/vendor/assets/models/face_detection_yunet_2023mar.onnx` — OpenCV Zoo YuNet, MIT
  (`YuNet-LICENSE`). See `app/vendor/THIRD_PARTY_NOTICES.md`.
- The rest of `app/` is the clip pipeline of YouTube Automation Studio, shipped as part of
  Kleos Studio under Kleos Studio's terms.
- Python dependencies keep their own licenses (installed from `requirements.lock`, not
  bundled). FFmpeg, deno/node and the Whisper models are not bundled either.
