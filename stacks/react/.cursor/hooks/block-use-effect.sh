#!/usr/bin/env bash
# preToolUse: bloquea useEffect/useLayoutEffect en src/ y app/; protege zonas del harness
set -euo pipefail

INPUT="$(cat)"

deny_security() {
  local reason="$1"
  if command -v node >/dev/null 2>&1; then
    REASON="$reason" node <<'NODE'
const reason = process.env.REASON || 'bloqueo por seguridad (fail-closed)';
console.log(JSON.stringify({
  permission: 'deny',
  user_message: `Bloqueado por agent-harness (fail-closed): ${reason}`,
  agent_message: `Hook block-use-effect: ${reason}. No se aplicó el cambio por seguridad.`,
}));
NODE
  elif command -v python3 >/dev/null 2>&1; then
    REASON="$reason" python3 <<'PY'
import json, os
reason = os.environ.get("REASON", "bloqueo por seguridad (fail-closed)")
print(json.dumps({
    "permission": "deny",
    "user_message": f"Bloqueado por agent-harness (fail-closed): {reason}",
    "agent_message": f"Hook block-use-effect: {reason}. No se aplicó el cambio por seguridad.",
}, ensure_ascii=False))
PY
  else
    printf '{"permission":"deny","user_message":"Bloqueado por agent-harness (fail-closed): %s","agent_message":"Hook block-use-effect: %s. No se aplicó el cambio por seguridad."}\n' \
      "$reason" "$reason"
  fi
}

if [[ -z "${INPUT// }" ]]; then
  deny_security "entrada JSON vacía"
  exit 0
fi

if ! command -v node >/dev/null 2>&1 && ! command -v python3 >/dev/null 2>&1; then
  deny_security "no hay node ni python3 para validar la entrada de forma segura"
  exit 0
fi

evaluate() {
  if command -v node >/dev/null 2>&1; then
    NODE_INPUT="$INPUT" node <<'NODE'
const raw = process.env.NODE_INPUT || '';
let data;
try { data = JSON.parse(raw); } catch {
  console.log(JSON.stringify({
    permission: 'deny',
    user_message: 'Bloqueado por agent-harness (fail-closed): JSON de entrada malformado.',
    agent_message: 'Hook block-use-effect: JSON malformado; bloqueo fail-closed.',
  }));
  process.exit(0);
}
const ti = data.tool_input || data;
const pathKeys = ['path', 'file_path', 'filePath', 'target_file'];
let filePath = '';
for (const k of pathKeys) {
  if (typeof ti[k] === 'string' && ti[k]) { filePath = ti[k]; break; }
}
const chunks = [];
for (const k of ['contents', 'content', 'new_string', 'old_string', 'instructions']) {
  if (typeof ti[k] === 'string') chunks.push(ti[k]);
}
if (Array.isArray(ti.edits)) {
  for (const e of ti.edits) {
    if (e && typeof e.new_string === 'string') chunks.push(e.new_string);
    if (e && typeof e.old_string === 'string') chunks.push(e.old_string);
  }
}
if (Array.isArray(ti.commands)) {
  for (const c of ti.commands) {
    if (c && typeof c.new_string === 'string') chunks.push(c.new_string);
  }
}
const text = chunks.join('\n');
const norm = filePath.replace(/\\/g, '/');
const isProtected =
  /(^|\/)\.cursor(\/|$)/.test(norm) ||
  /(^|\/)\.githooks(\/|$)/.test(norm) ||
  /eslint\.config/i.test(norm) ||
  /(^|\/)\.github\/workflows(\/|$)/.test(norm);
if (isProtected) {
  console.log(JSON.stringify({
    permission: 'deny',
    user_message:
      'Bloqueado: no se puede editar .cursor/, .githooks/, eslint.config ni .github/workflows/ desde el agente.',
    agent_message:
      'Zonas de seguridad del harness; estas rutas no son editables por herramientas del agente.',
  }));
  process.exit(0);
}
const isProduct =
  ((/(^|\/)src\//.test(norm) || /(^|\/)app\//.test(norm)) &&
    /\.(tsx?|jsx?|mjs|cjs)$/i.test(norm));
const forbidden = isProduct && /\buse(?:Layout)?Effect\b/.test(text);
if (forbidden) {
  console.log(JSON.stringify({
    permission: 'deny',
    user_message:
      'Bloqueado por agent-harness: useEffect/useLayoutEffect están prohibidos en src/ y app/.',
    agent_message:
      'Regla dura de stacks/react: está prohibido usar useEffect o useLayoutEffect en código de producto. Usa valores derivados en render, manejadores de eventos o CSS/APIs declarativas.',
  }));
} else {
  console.log(JSON.stringify({ permission: 'allow' }));
}
NODE
    return
  fi

  if command -v python3 >/dev/null 2>&1; then
    PYTHON_INPUT="$INPUT" python3 <<'PY'
import json, os, re

raw = os.environ.get("PYTHON_INPUT", "")
try:
    data = json.loads(raw)
except json.JSONDecodeError:
    print(json.dumps({
        "permission": "deny",
        "user_message": "Bloqueado por agent-harness (fail-closed): JSON de entrada malformado.",
        "agent_message": "Hook block-use-effect: JSON malformado; bloqueo fail-closed.",
    }, ensure_ascii=False))
    raise SystemExit(0)

ti = data.get("tool_input", data)
path_keys = ("path", "file_path", "filePath", "target_file")
file_path = ""
for k in path_keys:
    v = ti.get(k)
    if isinstance(v, str) and v:
        file_path = v
        break

chunks = []
for k in ("contents", "content", "new_string", "old_string", "instructions"):
    v = ti.get(k)
    if isinstance(v, str):
        chunks.append(v)
for e in ti.get("edits") or []:
    if isinstance(e, dict):
        if isinstance(e.get("new_string"), str):
            chunks.append(e["new_string"])
        if isinstance(e.get("old_string"), str):
            chunks.append(e["old_string"])
for c in ti.get("commands") or []:
    if isinstance(c, dict) and isinstance(c.get("new_string"), str):
        chunks.append(c["new_string"])

text = "\n".join(chunks)
norm = file_path.replace("\\", "/")
is_protected = bool(
    re.search(r"(^|/)\.cursor(/|$)", norm)
    or re.search(r"(^|/)\.githooks(/|$)", norm)
    or re.search(r"eslint\.config", norm, re.I)
    or re.search(r"(^|/)\.github/workflows(/|$)", norm)
)
if is_protected:
    print(
        json.dumps(
            {
                "permission": "deny",
                "user_message": "Bloqueado: no se puede editar .cursor/, .githooks/, eslint.config ni .github/workflows/ desde el agente.",
                "agent_message": "Zonas de seguridad del harness; estas rutas no son editables por herramientas del agente.",
            },
            ensure_ascii=False,
        )
    )
    raise SystemExit(0)

is_product = bool(
    (re.search(r"(^|/)src/", norm) or re.search(r"(^|/)app/", norm))
    and re.search(r"\.(tsx?|jsx?|mjs|cjs)$", norm, re.I)
)
forbidden = is_product and bool(re.search(r"\buse(?:Layout)?Effect\b", text))

if forbidden:
    print(
        json.dumps(
            {
                "permission": "deny",
                "user_message": "Bloqueado por agent-harness: useEffect/useLayoutEffect están prohibidos en src/ y app/.",
                "agent_message": "Regla dura de stacks/react: está prohibido usar useEffect o useLayoutEffect en código de producto. Usa valores derivados en render, manejadores de eventos o CSS/APIs declarativas.",
            },
            ensure_ascii=False,
        )
    )
else:
    print(json.dumps({"permission": "allow"}))
PY
    return
  fi

  deny_security "no hay node ni python3 para validar la entrada de forma segura"
}

evaluate