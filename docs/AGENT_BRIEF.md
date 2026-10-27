# Kleos Studio - brief for contributors (human or AI agent)

Kleos Studio is a local-first YouTube optimization studio for an agency that
works with **Greek YouTubers**. It audits channels and videos (titles,
thumbnails, descriptions, tags, social links), rates each element 1-10 with
research-based rules, finds under-optimized Greek creators (lead generation),
and connects AI models (Claude, OpenAI/Codex, DeepSeek, Gemini, local models;
by API and by CLI) plus image/video generators (GPT Image, Nano Banana,
ComfyUI) and an external clip system (long video -> Shorts).

## Stack

- **Backend:** Go 1.27, module name `kleos`. Single binary `kleos.exe`
  (`cmd/kleos`). SQLite via `modernc.org/sqlite` (pure Go, no CGO).
  HTTP with the standard `net/http` mux. The React UI is embedded with `go:embed`.
- **Frontend:** `web/` - React 19 + TypeScript + Vite 8 + Tailwind CSS 4,
  Recharts 3, Radix UI, lucide-react, TanStack Query, react-router 8.
- **Default port:** `7654`. Ports that are NOT ours: `8777` (Asset Studio /
  dev tools), `8099` (YouTube Automation clip system), `8188` (ComfyUI).

## Layout

```
cmd/kleos/            entry point (serve | mcp | version)
internal/model/       shared data shapes (CONTRACT - read only for agents)
internal/socials/     social link extraction / normalization / fixing
internal/scoring/     1-10 rating engine + methodology
internal/youtube/     YouTube Data API v3 + keyless (InnerTube/RSS/watch page) + OAuth publish
internal/analysis/    thumbnail image metrics, face/text detection, link health
internal/ai/          text LLM providers (API + CLI) and optimization tasks
internal/creative/    image generation, ComfyUI, external clip system
internal/store/       SQLite persistence
internal/jobs/        background jobs + progress events
internal/audit/       orchestration: fetch -> analyze -> score -> store
internal/discovery/   Greek Radar (lead discovery)
internal/api/         REST API + SSE
internal/mcpserver/   MCP server so AI agents can connect to the studio
web/                  React UI
docs/                 documentation
```

## Rules for agents working in parallel

1. **Edit only the package(s) you own.** Several agents work at the same time
   in this folder. Never edit files of another package, and never edit
   `internal/model/model.go`. If you need a new field in `model`, put the data
   in your own package types, and list the field request in your final report.
2. **Keep the exported signatures of the contract stub** in your package. You
   may add new exported functions, types and files.
3. **Go toolchain:** in Git Bash run `export PATH="/c/Program Files/Go/bin:$PATH"`
   first (PowerShell: `$env:Path = "C:\Program Files\Go\bin;" + $env:Path`).
4. **Dependencies:** prefer the standard library. Already available:
   `modernc.org/sqlite`, `github.com/anthropics/anthropic-sdk-go`,
   `github.com/modelcontextprotocol/go-sdk`, `github.com/esimov/pigo`,
   `golang.org/x/image`, `golang.org/x/crypto`. If you truly need another
   module, run `go get <module>@<version>` and list it in your report.
   **Never run `go mod tidy`** (it removes modules other agents still need).
5. **Build and test only your package:** `go build ./internal/<pkg>/...`,
   `go vet ./internal/<pkg>/...`, `go test ./internal/<pkg>/...`. If the build
   breaks because of another package, wait a moment and retry; do not fix it.
6. **Do not run `npm install`** or edit `web/` unless you own a web task.
7. **Never kill processes by name** (taskkill /IM, pkill). Stop only PIDs you started.
8. **Never print, log or commit secrets.** Do not read API keys from other
   projects on this machine.
9. **Code search:** a live code graph answers "where is X / what calls X":
   `curl -s --get 'http://127.0.0.1:8777/api/graphify/query' --data-urlencode 'root=C:\Users\Administrator\Downloads\youtube tags desc links titles thumbnails optimizer' --data-urlencode 'q=<symbol>'`.
   Never read any `graphify-out/graph.json` file.
10. **Blocked web page (403 / "Just a moment")?** Use the stealth fetcher:
    `curl -s -X POST http://127.0.0.1:8777/api/web/fetch -H 'content-type: application/json' -d '{"url":"<url>","chars":20000}'`
    and keyless search: `curl -s --get http://127.0.0.1:8777/api/web/search --data-urlencode 'q=<query>'`.
11. **Quality bar:** production code - context cancellation, timeouts,
    bounded concurrency, clear errors (wrap with `%w`), no panics on bad input,
    table-driven tests, doc comments on exported names. Go code must pass `go vet`.
12. **Final report:** what you built, exported API (beyond the stub), test
    results (paste the `go test` summary), known limits, and model field requests.

## Scores

Every element gets a score 1.0-10.0 (one decimal) from weighted checks:
`score = 1 + 9 * earned / possible`. Bands: >= 8 good ("Optimized"),
6-7.9 warning ("Decent"), 4-5.9 serious ("Needs work"), < 4 critical.
Each `model.Check` has an id like `title.length`, a status (pass/warn/fail/info),
an impact (high/medium/low), a measured detail and a concrete fix.
