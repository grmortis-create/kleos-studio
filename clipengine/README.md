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
| `GET /api/health` | `{"ok": true, "app": "Kleos Clip Engine", "engine": "kleos-clip-engine", "version": "1.1.0", "features": [...], "ts": "...Z"}` (`features`: see "Editor API") |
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

## Editor API (engine 1.1)

`GET /api/health` → `features` lists what this engine can do: `variants`, `caption_files`,
`package_zip`, `editor_project`, `manual_render`, `versions`, `text_cuts`, `crop_keyframes`,
`layouts`, `speed`, `caption_styles`, `hook_text`, `preview_render`, `waveform`, `filmstrip`,
`features`, `exact_cuts`. Every 1.0 endpoint and field is unchanged.

### Cuts (auto clips)

Every planned clip is snapped before it is rendered (`app/services/cuts.py`):
start/end never split a word (the edge word is the one whose middle is inside the
window), a start on the tail of a sentence moves back to its start (≤ 4 s) or forward to
the next one, an end in mid-sentence moves to the sentence end (≤ 7 s) or back to the
previous one (a pause ≥ 0.6 s counts as an edge unless the word before it is "and",
"the", "και", "να"…), the planner's length limits win over sentence moves, and the clip
keeps 0.25 s of air before the first word and 0.30 s after the last (less only when the
next/previous word follows closer; never into it), so the first word starts within
0.6 s of the clip start. With the cut review on, its reviewed edges stay and only the air
is set. Overlapping clips of one job (sharing > 1 s, also across the parts of a fast run)
keep the higher score. `meta.cut` records `planned`, `plan_stage` / `render_stage`
(the rules that moved each edge, first/last word, lead/tail air) and `final`.
`features.replay_peak_overlap` / `replay_peaks_in_clip` say how much of a "Most replayed"
peak (the 15 s around it) the clip covers.

### Files of a clip

Each render is a **version** (`v1` = the engine's render, `v2…` = edits). The current
one is what `/file` and `/thumb` serve; older ones stay.

| Endpoint | Answer |
| --- | --- |
| `GET /api/clips/{id}/file?variant=captioned\|clean` | MP4 of the current version (default `captioned`; `clean` = same cut and framing, no captions / title card / hook text). 404 for clips made by engine 1.0 (they only have `captioned`). |
| `GET /api/clips/{id}/captions.srt` `.vtt` `.json` | The burned-in words on the clip's clock (after cuts and speed): ≤ 2 lines × 24 chars, ≤ 3.2 s per cue, natural case. JSON: `{words: [{i, word, start, end, src_start}], cues: [{start, end, text, lines, words}], duration, speed, captions_burned}` (`i` = transcript word index). |
| `GET /api/clips/{id}/package.zip` | `captioned.mp4`, `clean.mp4`, `captions.srt`, `captions.vtt`, `metadata.txt` (title, description, hashtags, source credit), `thumb.jpg` (1080×1920). |
| `GET /api/clips/{id}/features` | The current version's features (below). |
| `GET /api/clips/{id}/versions` | `{current, versions: [{id, kind: auto\|polish\|edit\|preview\|legacy, preview, created_at, summary, duration_sec, variants, window, size_bytes}]}` |
| `GET /api/clips/{id}/versions/{vid}/file?variant=…`, `…/versions/{vid}/captions.srt\|vtt\|json` | A version's files. |
| `GET /api/clips/{id}/source.mp4` | 480p H.264/AAC proxy of the padded source window (clip ± 15 s, keyframe every 0.5 s), built on first request (a few seconds) and cached. Proxy time 0 = source second `project.proxy.start_sec`. |
| `GET /api/clips/{id}/waveform.json` | `{start_sec, end_sec, interval_sec: 0.02, count, peaks: [0-1 …]}` of the padded window (source seconds). |
| `GET /api/clips/{id}/filmstrip.jpg` | One sprite of 20-40 frames (160 px wide tiles, 10 per row) of the padded window; `project.filmstrip.times` gives each tile's source second. |

### `GET /api/clips/{id}/project`

```json
{"clip": {"id": 7, "title": "…", "score": 74, "current_version": 2, "start_sec": 31.2, "end_sec": 64.8, …},
 "source": {"duration": 356.1, "width": 1920, "height": 1080, "fps": 29.97, "has_audio": true,
            "available": true, "url": "https://…", "offset_sec": 0, "kind": "full|part"},
 "proxy": {"url": "/api/clips/7/source.mp4", "start_sec": 16.2, "end_sec": 79.8, "height": 480, "ready": false},
 "edit": { …the edit state, below… },
 "edit_map": {"keeps": [[31.2, 40.1, 0.0], [40.6, 64.8, 8.9]], "speed": 1.0, "duration_sec": 33.1},
 "transcript": {"start_sec": 16.2, "end_sec": 79.8, "language": "en",
                "segments": [{"start", "end", "text"}], "words": [{"i": 412, "word": "So", "start": 31.45, "end": 31.6}]},
 "fillers": [{"i", "word", "start", "end"}], "silences": [{"start", "end", "duration"}],
 "captions": {"words": [{"i", "word", "start", "end", "src_start", "src_end", "edited"}], "edits": {"415": "fixed"}},
 "analysis": {"ranges": [[a, b]], "shots": [{"start", "end", "layout", "people": [[x, y, w, h]], "cam_box", "screen_box",
              "views": [{"t", "panels": [[x, y, w, h]]}]}], "faces": [[t, [[x, y, w, h]]]]},
 "suggested": {"single": [{"t", "x", "y", "w", "h", "ease"}], "split": [[{…}], [{…}]]},
 "caption_presets": [{"id", "name", "description", "preview_colors", "style": {"font_name", "font_size", "uppercase",
                      "max_words_per_line", "primary_color", "highlight_color", "outline_color", "outline_width",
                      "highlight_box_color", "glow_color", "line_box_color", "future_words", "karaoke_fill", …}}],
 "layouts": [{"id": "auto|single|split|fit", …}], "eases": ["linear", "ease_in_out", "hold"],
 "versions": […], "features": {…}, "cut": {…},
 "waveform": {"url": "/api/clips/7/waveform.json", "interval_sec": 0.02},
 "filmstrip": {"url": "/api/clips/7/filmstrip.jpg", "count": 21, "columns": 10, "rows": 3, "tile_width": 160,
               "tile_height": 90, "times": [16.2, 19.23, …]},
 "limits": {"min_duration_sec": 5, "max_duration_sec": 180, "speed": [0.75, 1.5], "caption_scale": [0.5, 2], …}}
```

All times are SOURCE seconds (the clip's own source file — for a fast run that is the
downloaded part; add `source.offset_sec` for full-video time) except `captions.words`
and the caption files, which are clip seconds. Boxes are normalized to the source frame.

### Edit state and `POST /api/clips/{id}/render`

The body is any subset of the edit state (unsent fields keep their current value), plus
`"preview": true` for a quick check render. Answer: `{"job_id", "clip_id", "preview",
"summary", "duration_sec"}`; poll `GET /api/jobs/{job_id}` (type `render`; `result:
{clips: [id], clip_id, version, preview, duration_sec}`; Stop = `POST /api/jobs/{id}/cancel`).
A bad value answers `400 {"detail": {"error": "captions.scale: must be at most 2", "field": "captions.scale"}}`.

```json
{"start_sec": 31.2, "end_sec": 64.8,
 "cuts": [[40.1, 40.6]],                 "cut_words": [415, 416],
 "remove_fillers": true,                 "tighten_silences": {"enabled": true, "max_pause_sec": 0.7},
 "speed": 1.1,
 "layout": "single",
 "crop_keyframes": [{"t": 31.2, "x": 0.30, "y": 0.0, "w": 0.3164, "h": 1.0, "ease": "ease_in_out"},
                    {"t": 40.0, "x": 0.45, "y": 0.1, "w": 0.2531, "h": 0.8, "ease": "hold"}],
 "split_keyframes": [[{…top…}], [{…bottom…}]],
 "captions": {"enabled": true, "preset": "pop", "position": 0.7, "scale": 1.2, "max_words_per_line": 2,
              "uppercase": false, "highlight_color": "#00FF88", "emoji_free": true,
              "word_edits": [{"i": 415, "text": "fixed"}, {"i": 420, "text": ""}]},
 "title_card": {"enabled": true, "text": "How to sound smart"},
 "hook_text": {"enabled": true, "text": "Wait for the end…", "start_sec": 0, "end_sec": 3, "position": 0.25},
 "preview": false}
```

Rules (strict; the field name comes back on a 400):

* `start_sec`/`end_sec`: inside the source, 5-180 s apart; the kept time after cuts and
  speed must be ≥ 3 s and ≤ 180 s.
* `cuts` (replaces the user cuts) — `[start, end]` or `{start, end}` source seconds inside
  the window, ≥ 0.1 s each, ≤ 300; `cut_words` adds cuts for transcript word indices (a
  run of words is cut from its first word to the next kept word, so the pause after it
  goes too). The state lists every cut as `{start, end, kind: user|filler|silence}`.
* `remove_fillers` cuts hesitation sounds (um/uh/…, εε/εμ…) with the pause around them
  shortened to 0.26 s; `tighten_silences` shortens pauses longer than `max_pause_sec`
  (0.2-3, default 0.7 = the engine's tight pacing) to 0.26 s, and dead air at the ends.
  Turning either off removes its cuts; a new window recomputes them. The engine's own
  pacing cuts of an auto clip appear as `filler` / `silence` cuts, so an unchanged
  re-render keeps its rhythm.
* `speed` 0.75-1.5 (pitch kept: FFmpeg `atempo`); captions follow.
* `layout`: `auto` (the analyzer: speaker crop, two-person split, screen + webcam, per
  shot), `single` (with `crop_keyframes`: exactly those crops; without: face tracking),
  `split` (two crops stacked top/bottom, `split_keyframes` = [top, bottom] tracks; default:
  around the two biggest faces, else the left/right thirds), `fit` (whole frame over a
  blurred copy). Sending `crop_keyframes` alone sets `single`, `split_keyframes` alone
  sets `split`.
* Keyframes: `t` source seconds, box `x, y, w, h` 0-1 inside the frame, aspect of the
  output panel within 3 % (`w*width/(h*height)` = 0.5625 single, 1.125 split), ≥ 160
  source pixels high (smaller box = zoom in, up to ~6x), ≤ 60 per track, ≥ 0.04 s apart.
  `ease` = how the box moves to the NEXT keyframe: `linear`, `ease_in_out` (smoothstep,
  default) or `hold` (stays, then jumps). Before the first / after the last keyframe the
  box holds.
* `captions`: `preset` one of `/api/clips/engine` presets; `position` 0-1 of the height
  (clamped to 0.1-0.9, null = per layout, off faces); `scale` 0.5-2 (font, outline,
  shadow, boxes); `max_words_per_line` 1-5; `uppercase` and `highlight_color` (#RRGGBB:
  the active word, or its pill on pill presets) null = preset; `emoji_free` strips emoji;
  `word_edits` `[{i, text}]` or `{"i": text}` — text ≤ 40 chars, `""` hides the word
  (audio stays), `null` drops the edit. `enabled: false` = no burned captions (the
  caption files are still written).
* `title_card.text` ≤ 120 chars (needed when enabled). `hook_text.text` ≤ 80 chars,
  `start_sec`/`end_sec` on the clip's clock (≥ 0.3 s long, starts before the end),
  `position` 0-1 — drawn only into the captioned variant.
* `preview: true` renders a 540×960 captioned-only file with the fastest encoder settings
  (version `kind: preview`, never current; `/versions/{vid}/file`).

A render uses the full-resolution source file (downloaded again through yt-dlp when it
was deleted) and writes both variants, the caption files and the features.

### Features (`/features`, `meta.features`, `project.features`)

| Name | Meaning (unit) |
| --- | --- |
| `duration_sec` | clip length (s) |
| `first_word_sec` | when speech starts (s from clip start) |
| `hook_text`, `hook_words` | words starting in the first 3 s, and how many |
| `words_per_sec`, `words_per_sec_hook` | speech rate overall / in the first 3 s (words/s) |
| `ends_on_sentence`, `end_gap_sec` | last word ends a sentence (punctuation, or a ≥ 0.6 s pause in the source after a non-dangling word); time after the last word (s) |
| `silence_ratio`, `longest_silence_sec` | share of the clip below -35 dB for ≥ 0.3 s (FFmpeg silencedetect; `silence_source: ffmpeg`, or word gaps as fallback); longest such stretch (s). `speech_gap_ratio` / `longest_gap_sec`: the same from word gaps |
| `loudness_lufs` | integrated loudness (LUFS, EBU R128) |
| `loudness_peak_lu`, `loudness_peak_ratio` | loudest 2 s window vs the median 2 s window: LU (dB) and amplitude ratio (10^(LU/20)) |
| `scene_cuts`, `cuts_per_10s`, `scene_cut_times` | picture changes (FFmpeg scene score > 0.3 on the clean variant), per 10 s, and when (s); `edit_cuts` = jump cuts made by the edit |
| `face_coverage` | share of analysed instants (4 per s) with a face visible in the 9:16 frame (0-1) |
| `face_size` | median height of the biggest face / frame height (0-1) |
| `face_center_offset` | median horizontal distance of that face from the centre (0 = centred, 0.5 = at the edge) |
| `caption_coverage` | share of speech time that has burned-in captions (0-1; 0 when captions are off) |
| `replay_peak_overlap`, `replay_peaks_in_clip` | 0-1 share of the best covered "Most replayed" peak zone (15 s), and the peaks touching the clip (full-video s); null without replay data |
| `question_or_claim_in_hook`, `hook_signals` | the first 3 s ask a question (`?`, Greek `;`, why/how/γιατί/πώς…) or make a strong claim (never/secret/ποτέ/κανείς/το μεγαλύτερο λάθος…) |
| `loop_hint` | 0-1 heuristic: 40 % word overlap of the first and last 6 words (`loop_word_similarity`) + 60 % first/last frame likeness (`loop_frame_similarity`, rescaled from 0.7-1) |
| `virality_score`, `virality_reason`, `planner_scores` | the planner's score (0-100), its topic + rubric (hook, standalone, arc, quotability, ending: 0-10) |
| `word_count`, `speed` | words in the clip, playback speed |

Faces for edited crops come from the clip's earlier analysis (`analysis.json`), so
`face_*` of a manual crop is measured against what the analyzer saw in that window.

Non-Latin text: the bundled faces are Latin(+Cyrillic) only. When a title card, hook
text or the captions contain characters the chosen face lacks (Greek…), a heavy system
face that has them is used for that text (Windows: Segoe UI Black / Arial Black; Linux:
DejaVu / Noto / Liberation Sans), and Greek in capitals drops its accents (ΕΡΧΕΤΑΙ).
Video endpoints answer HTTP Range requests (seeking in a `<video>` element).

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

Unit tests (standard library only): `.venv\Scripts\python.exe -m unittest discover -s tests`
(cut snapping, de-duplication, edit validation, caption files, feature math; the renderer
tests skip themselves without the engine's packages).

Layout: `app/main.py` (HTTP), `app/jobs.py` (job runner), `app/services/clipper.py`
(the clip job, editor render jobs), `cuts.py` (exact cut points), `editor.py` (edit state,
validation, cut math), `clipstore.py` (versions, caption files, features, package, editor
media), `features.py`, `captions.py`, `smartclip.py` (drives the engine worker), `engine_worker.py`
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
