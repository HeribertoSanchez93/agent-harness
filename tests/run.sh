#!/usr/bin/env bash
# Single entry point for the harness tests, used locally and by CI.
# Requires: bash, git, node and go.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

for tool in git node go; do
  command -v "$tool" >/dev/null 2>&1 || { echo "tests/run.sh: missing required tool: $tool" >&2; exit 1; }
done

echo "== case tables (cases.jsonl, bypass.jsonl)"
go test ./tests/ -count=1

bash tests/scenarios.sh
