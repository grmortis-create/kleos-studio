# Kleos Studio

**YouTube optimization studio for agencies that work with Greek creators.**

Kleos Studio audits every video of a channel and rates each element from **1 to 10**
with research-based rules: **titles, thumbnails, descriptions, tags and social
links**. It shows what to fix and why. It lets your AI models (Claude, OpenAI / Codex,
DeepSeek, Gemini, local models, by API key or through their CLIs) write the fixes,
and it re-scores every suggestion with the same rubric. It also finds Greek creators
with weak packaging and manages them as leads.

One program (`kleos.exe`, written in Go) holds the server, the database and the web
interface. Nothing else needs to be installed to use it.

---

## Features

| Area | What you get |
| --- | --- |
| **Dashboard** | Portfolio score, trend, element balance radar, score distribution, biggest recurring problems, creators that need attention, best lead opportunities, pipeline, AI usage, activity feed. |
| **Creators** | Workspace of creators with "what we must fix" goals, live audit progress, cards or table, bulk actions. |
| **Creator profile** | Scores per element, history charts, top issues with fixes, score-vs-views scatter, video table, **social links audit** (canonical socials, wrong / outdated / broken links per video, one-click corrected descriptions with diff), thumbnail gallery with face / text overlays and colour consistency, keywords and tag gaps, fix plan, AI channel strategy, CRM notes, audit report (Greek / English, printable to PDF). |
| **Real performance** | For channels the owner connects: impressions, click-through rate, views, watch time and retention from YouTube Analytics, Kleos score vs real CTR, and measured 7- and 28-day results of every applied change. |
| **Instagram & TikTok** | Researched 1-10 rubric for profile, bio, links, captions, hashtags, format, cadence, engagement and cross-platform consistency; data from Instagram Login, TikTok Login Kit, Instagram Business Discovery, the creator's data export or manual entry; AI bio and caption rewrites re-scored by the rubric. See docs/SOCIAL.md. |
| **Video optimizer** | Live editor for title, description, tags and thumbnail; every keystroke is re-scored. AI panel compares several models side by side, each answer re-scored by the rubric, with an optional judge model. YouTube previews (search, home, mobile, suggested). Apply: copy, record, or **publish to YouTube** (OAuth). |
| **Client briefs** | One click rewrites a creator's weakest videos as a sample, scores them before and after, explains every fixed check and projects the channel score. Send it as a Greek or English page (print to PDF). Nothing is published. |
| **AI thumbnail review** | A vision model answers a fixed 8-point checklist per thumbnail (subject, emotion, readable text, story, contrast, simplicity, title fit, finish). The review is cached per image and counts for 50% of the thumbnail score. |
| **Greek Radar** | Finds Greek channels by niche / keywords / trending, quick-audits them and ranks them by **opportunity** (big audience + weak packaging) with a 1-10 rating per element. |
| **Leads pipeline** | Kanban (lead → contacted → in talks → client), filters, AI-written outreach e-mails in Greek with audit facts. |
| **AI Hub** | Connect Claude (official SDK), OpenAI, DeepSeek, Gemini, OpenRouter, Ollama, any OpenAI-compatible server, and the **Claude Code, Codex and Gemini CLIs** (use your subscriptions). Routing per task, usage and cost tracking. |
| **MCP server** | AI agents (Claude Code, Codex, Claude Desktop, Gemini CLI) connect **into** the studio: read audits, score drafts against the rubric, save suggestions for review. |
| **Model arena** | Leaderboard of models by real rubric results: average score, lift, wins, approvals, cost, latency. |
| **Thumbnail lab** | Generate thumbnails with GPT Image, Gemini "Nano Banana", local **ComfyUI** workflows or the local Asset Studio; every image is analyzed and scored; compare, A/B pack, publish. |
| **Shorts clips** | The **built-in clip engine** cuts long videos into Shorts (exact word-safe cuts, AI-picked moments, face framing, captions). The **Shorts editor** edits by text (cut words, fillers, silences), moves and zooms the 9:16 frame with keyframes, styles captions, previews live with platform safe zones and renders versions. Every Short gets a researched **viral score** for YouTube Shorts, Reels and TikTok (plus an optional AI review), a clean no-text version, SRT/VTT captions, and a **delivery ZIP** for the creator. |
| **Team** | Works alone with no setup, or as a shared team server with accounts, roles and API tokens. |

---

## Quick start (Windows)

1. Double-click **`Setup (first time).bat`**. It installs Go and Node.js if they are
   missing, installs the UI packages and builds `dist\kleos.exe`.
2. Double-click **`Start Kleos Studio.bat`**. The studio opens at
   <http://127.0.0.1:7654>.

macOS / Linux: `./scripts/setup.sh`, then `./dist/kleos`.

Everything is stored in the `data` folder next to the program (database, encrypted
keys, caches, generated images). Copy that folder to move the studio to another PC.

### First steps in the studio

1. **AI Hub** → add the keys you have (Claude, OpenAI, DeepSeek, Gemini) or use the
   CLIs that are already signed in (`claude`, `codex login`, `gemini`).
2. **Creators** → *Add creator* → paste a channel link or `@handle`. The audit runs
   in the background (about 10-30 seconds).
3. Open a video → *AI optimize* → pick several models → compare → apply.
4. **Greek Radar** → pick niches → *Start scan* to find leads.
5. Optional: **Settings → YouTube data** → add a free YouTube Data API key (10,000
   units/day). Without a key the studio reads public pages (keyless mode).

---

## Working as a team (you + your co-developer)

### 1. The code lives on GitHub (private repository)

- Your co-developer clones the repository and double-clicks **`Setup (first time).bat`**.
- Both of you push changes to GitHub. Every push runs the tests in GitHub Actions (CI).
- To get the latest code on a developer PC: `scripts\update.ps1` (git pull + rebuild).

### 2. Updates reach every installed studio automatically

1. Write what changed in `CHANGELOG.md` (a `## 1.1.0 - <date>` section). Every studio
   shows this section in **What's new** after the update.
2. Publish the version: `scripts\release.ps1 1.1.0`. It tags the code and pushes.
3. GitHub Actions builds Kleos Studio for Windows, macOS and Linux and publishes a
   **GitHub Release** (about 3-5 minutes).
4. Every running studio checks GitHub every hour and shows **"Update available"**.
   One click (or *Install updates automatically* in **Settings → Data & system →
   Updates**) backs up the database, replaces the program file and restarts.
   The data folder is never changed by an update.

For a private repository, each studio needs a read-only GitHub token
(fine-grained token, *Contents: read*) in **Settings → Data & system → Updates**.
The owner of the repository makes one token and uses it on every PC: a token that
a collaborator makes often cannot read a repository of another personal account.

### 3. Use the same studio and the same data together

The studio is a server with a database, background jobs and local AI tools, so
static hosts (Cloudflare Pages, Netlify) cannot run it. Free options:

| Option | How | Notes |
| --- | --- | --- |
| **Cloudflare Tunnel** (free, 1 minute) | Run `scripts\share.ps1` on the studio PC and send the `https://….trycloudflare.com` link. | Creates the first admin account if needed. The PC must stay on. The link changes on every start; a free Cloudflare account with a domain gives a fixed address. |
| **Same office / VPN** | `dist\kleos.exe --host 0.0.0.0`, then open `http://<pc-ip>:7654`. | Create accounts first: `dist\kleos.exe user add …`. |
| **Free cloud server** | Oracle Cloud *Always Free* (ARM VM): download `kleos-linux-arm64` from a release, or run `docker compose up -d`. Add Cloudflare Tunnel for HTTPS. | Always on. Use API keys there (the Claude / Codex CLIs run on the machine that hosts the studio). |

Security: as soon as the studio is reachable from another computer or through a
tunnel, sign-in is required. Requests through a tunnel never get the local
"open" mode.

**Docker on a server:**

```bash
docker compose up -d
docker compose exec kleos /app/kleos user add --email you@example.com --name You --password <secret> --data /data
```

## Connect AI agents to the studio (MCP)

`kleos mcp` is an MCP server (stdio). It gives agents 17 tools: `list_creators`,
`get_video_audit`, `score_draft`, `save_suggestion`, `run_greek_radar` and more.
The exact snippets for your machine are in **AI Hub → Connect AI agents**. Example:

```bash
claude mcp add kleos-studio -- "C:\path\to\dist\kleos.exe" mcp --url http://127.0.0.1:7654
```

Codex: add to `~/.codex/config.toml`

```toml
[mcp_servers.kleos-studio]
command = "C:\\path\\to\\dist\\kleos.exe"
args = ["mcp", "--url", "http://127.0.0.1:7654"]
```

With team accounts, create an API token in **Settings → Team & API** and add
`--token <TOKEN>`. The REST API accepts the same token as `Authorization: Bearer`.

---

## Development

```text
cmd/kleos/            entry point (serve | mcp | user | version)
internal/model/       shared data model (mirrored in web/src/lib/types.ts)
internal/scoring/     1-10 rating engine + methodology (docs/METHODOLOGY.md)
internal/socials/     social link detection and description fixing
internal/youtube/     Data API v3 + keyless reader + OAuth publishing
internal/analysis/    thumbnail vision metrics, faces, text, link checker
internal/ai/          LLM providers (API + CLI) and optimization prompts
internal/creative/    image generation, ComfyUI, clip system bridge
internal/audit/       fetch → analyze → score → store pipeline
internal/discovery/   Greek Radar
internal/api/         REST + SSE API, serves the UI
internal/mcpserver/   MCP server
internal/store/       SQLite (pure Go), encrypted secrets
web/                  React 19 + TypeScript + Vite + Tailwind UI (embedded in the binary)
```

- Dev mode with hot reload: `scripts\dev.ps1` → <http://localhost:5173> (API on 7654).
- Build: `scripts\build.ps1` (add `-All` for macOS and Linux binaries).
- Checks: `go vet ./...`, `go test ./...`, `cd web && npm run typecheck`.
- The scoring rules, weights and sources are in **docs/METHODOLOGY.md** and on the
  Methodology page of the studio.

## Privacy and keys

API keys and OAuth tokens are encrypted in the database with a key file
(`data/.secret.key`). Keep the `data` folder private. The studio only talks to
YouTube, the AI providers you enable, and the local services you configure.
