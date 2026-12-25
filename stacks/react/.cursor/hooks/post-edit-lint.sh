#!/usr/bin/env bash
# postToolUse: ESLint puntual tras editar archivos en src/ y app/
set -euo pipefail

INPUT="$(cat)"

emit_additional_context() {
  local msg="$1"
  if command -v node >/dev/null 2>&1; then
    MSG="$msg" node <<'NODE'
const msg = process.env.MSG || '';
console.log(JSON.stringify({ additional_context: msg }));
NODE
  elif command -v python3 >/dev/null 2>&1; then
    python3 - "$msg" <<'PY'
import json, sys
msg = sys.argv[1] if len(sys.argv) > 1 else ""
print(json.dumps({"additional_context": msg}, ensure_ascii=False))
PY
  else
    # Escapar comillas y saltos para JSON mínimo
    local escaped
    escaped="${msg//\\/\\\\}"
    escaped="${escaped//\"/\\\"}"
    escaped="${escaped//$'\n'/\\n}"
    printf '{"additional_context":"%s"}\n' "$escaped"
  fi
}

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
if [[ ! "$NORM" =~ (^|/)(src|app)/.*\.(ts|tsx|js|jsx|mjs|cjs)$ ]]; then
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

run_eslint() {
  local eslint_bin="$1"
  set +e
  LINT_OUT="$("$eslint_bin" "$FILE_PATH" 2>&1)"
  LINT_CODE=$?
  set -e

  if [[ $LINT_CODE -ne 0 ]]; then
    emit_additional_context "ESLint falló en ${FILE_PATH}:
${LINT_OUT}"
    exit 0
  fi
  echo '{}'
  exit 0
}

ESLINT_LOCAL="./node_modules/.bin/eslint"
if [[ -x "$ESLINT_LOCAL" ]]; then
  run_eslint "$ESLINT_LOCAL"
fi

if command -v eslint >/dev/null 2>&1; then
  run_eslint "$(command -v eslint)"
fi

# Sin ESLint: verificación directa + aviso obligatorio (nunca omitir en silencio)
FORBIDDEN_LINES=""
if command -v grep >/dev/null 2>&1; then
  while IFS= read -r line; do
    [[ -n "$line" ]] && FORBIDDEN_LINES+="${line}"$'\n'
  done < <(grep -nE '\buse(Layout)?Effect\b' "$FILE_PATH" 2>/dev/null || true)
fi

MSG="agent-harness post-edit-lint: node_modules aún no está instalado (falta ./node_modules/.bin/eslint) y no hay eslint global en PATH."
MSG+=" Ejecuta \`pnpm install && pnpm run lint\` antes de cerrar la tarea; el pre-commit y el CI también lo exigen. No uses npm ni npx."

if [[ -n "$FORBIDDEN_LINES" ]]; then
  MSG+="
Coincidencias prohibidas (useEffect/useLayoutEffect) en ${FILE_PATH}:
${FORBIDDEN_LINES}"
else
  MSG+="
Archivo revisado sin ESLint: ${FILE_PATH} (no se detectaron useEffect/useLayoutEffect por grep, pero el lint formal sigue siendo obligatorio)."
fi

emit_additional_context "$MSG"