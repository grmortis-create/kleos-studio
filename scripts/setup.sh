#!/usr/bin/env bash
# Kleos Studio - one-command setup for macOS / Linux.
#   ./scripts/setup.sh
# Needs Go 1.25+ and Node.js 20+. On macOS it can install them with Homebrew.
set -euo pipefail
cd "$(dirname "$0")/.."

need() { command -v "$1" >/dev/null 2>&1; }

if ! need go || ! need node; then
  if need brew; then
    need go || brew install go
    need node || brew install node
  else
    echo "Please install Go (https://go.dev/dl) and Node.js LTS (https://nodejs.org), then run this again." >&2
    exit 1
  fi
fi
go version
node --version

echo "==> Installing UI packages"
(cd web && { [ -f package-lock.json ] && npm ci --no-audit --no-fund || npm install --no-audit --no-fund; })

./scripts/build.sh

cat <<'MSG'

Done. Start the studio:      ./dist/kleos
Share it with your team:     ./dist/kleos --host 0.0.0.0
Optional AI CLIs:            npm i -g @anthropic-ai/claude-code @openai/codex @google/gemini-cli
MSG
