#!/usr/bin/env bash
# Single entry point for the harness tests, used locally and by CI.
# Requires: bash, git, node and go.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

for tool in git node go; do
  command -v "$tool" >/dev/null 2>&1 || { echo "tests/run.sh: missing required tool: $tool" >&2; exit 1; }
done

echo "== go vet"
go vet ./...

echo "== unit tests and case tables (bash hooks and Go binary)"
go test ./... -count=1

# A passing run prints only "ok", so list the leaks that are still open.
echo "== known leaks still open (bypass.jsonl)"
go test ./tests/ -count=1 -run '^TestKnownLeaks$' -v | sed -n 's/.*KNOWN LEAK \[go\]: /  - /p' | sort

bash tests/scenarios.sh
