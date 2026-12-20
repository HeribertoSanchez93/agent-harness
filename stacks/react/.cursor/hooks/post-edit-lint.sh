#!/usr/bin/env bash
# postToolUse: ESLint puntual tras editar archivos en src/
set -euo pipefail

INPUT="$(cat)"

extract_path() {
  if command -v node >/dev/null 2>&1; then
    NODE_INPUT="$INPUT" node <<'NODE'
const raw = process.env.NODE_INPUT || '';
let data;
try { data = JSON.parse(raw); } catch { process.exit(0); }
const ti = data.tool_input || data;
const pathKeys = ['path', 'file_path', 'filePath', 'target_file'];
for (const k of pathKeys) {
  if (typeof ti[k] === 'string' && ti[k]) {
    console.log(ti[k]);
    process.exit(0);
  }
}
NODE
    return
  fi
  if command -v python3 >/dev/null 2>&1; then
    PYTHON_INPUT="$INPUT" python3 <<'PY'
import json, os, sys
raw = os.environ.get("PYTHON_INPUT", "")
try:
    data = json.loads(raw)
except json.JSONDecodeError:
    sys.exit(0)
ti = data.get("tool_input", data)
for k in ("path", "file_path", "filePath", "target_file"):
    v = ti.get(k)
    if isinstance(v, str) and v:
        print(v)
        break
PY
  fi
}

FILE_PATH="$(extract_path || true)"

if [[ -z "${FILE_PATH:-}" ]]; then
  echo '{}'
  exit 0
fi

NORM="${FILE_PATH//\\//}"
if [[ ! "$NORM" =~ (^|/)src/.*\.(ts|tsx|js|jsx)$ ]]; then
  echo '{}'
  exit 0
fi

if [[ ! -f "$FILE_PATH" && -f "./$FILE_PATH" ]]; then
  FILE_PATH="./$FILE_PATH"
fi

if [[ ! -f "$FILE_PATH" ]]; then
  echo '{}'
  exit 0
fi

ESLINT="./node_modules/.bin/eslint"
if [[ ! -x "$ESLINT" ]]; then
  echo '{}'
  exit 0
fi

set +e
LINT_OUT="$("$ESLINT" "$FILE_PATH" 2>&1)"
LINT_CODE=$?
set -e

if [[ $LINT_CODE -ne 0 ]]; then
  if command -v node >/dev/null 2>&1; then
    FILE_PATH="$FILE_PATH" LINT_OUT="$LINT_OUT" node <<'NODE'
const file = process.env.FILE_PATH;
const out = process.env.LINT_OUT || '';
const msg = `ESLint falló en ${file}:\n${out}`;
console.log(JSON.stringify({ additional_context: msg }));
NODE
  elif command -v python3 >/dev/null 2>&1; then
    python3 - "$FILE_PATH" "$LINT_OUT" <<'PY'
import json, sys
file = sys.argv[1]
out = sys.argv[2] if len(sys.argv) > 2 else ""
msg = f"ESLint falló en {file}:\n{out}"
print(json.dumps({"additional_context": msg}, ensure_ascii=False))
PY
  else
    printf '{"additional_context":"ESLint falló en %s"}' "$FILE_PATH"
  fi
  exit 0
fi

echo '{}'