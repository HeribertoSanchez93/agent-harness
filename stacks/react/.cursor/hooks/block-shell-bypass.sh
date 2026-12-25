#!/usr/bin/env bash
# beforeShellExecution: bloquea bypass de hooks (git --no-verify, edición por shell en zonas protegidas)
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
  agent_message: `Hook block-shell-bypass: ${reason}. Comando de shell rechazado.`,
}));
NODE
  elif command -v python3 >/dev/null 2>&1; then
    REASON="$reason" python3 <<'PY'
import json, os
reason = os.environ.get("REASON", "bloqueo por seguridad (fail-closed)")
print(json.dumps({
    "permission": "deny",
    "user_message": f"Bloqueado por agent-harness (fail-closed): {reason}",
    "agent_message": f"Hook block-shell-bypass: {reason}. Comando de shell rechazado.",
}, ensure_ascii=False))
PY
  else
    printf '{"permission":"deny","user_message":"Bloqueado por agent-harness (fail-closed): %s","agent_message":"Hook block-shell-bypass: %s. Comando de shell rechazado."}\n' \
      "$reason" "$reason"
  fi
}

allow() {
  if command -v node >/dev/null 2>&1; then
    node -e 'console.log(JSON.stringify({permission:"allow"}))'
  elif command -v python3 >/dev/null 2>&1; then
    python3 -c 'import json; print(json.dumps({"permission":"allow"}))'
  else
    echo '{"permission":"allow"}'
  fi
}

if [[ -z "${INPUT// }" ]]; then
  deny_security "entrada JSON vacía"
  exit 0
fi

if ! command -v node >/dev/null 2>&1 && ! command -v python3 >/dev/null 2>&1; then
  deny_security "no hay node ni python3 para validar el comando de forma segura"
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
    agent_message: 'Hook block-shell-bypass: JSON malformado; bloqueo fail-closed.',
  }));
  process.exit(0);
}

const ti = data.tool_input || data;
let cmd = '';
for (const k of ['command', 'shell_command', 'cmd']) {
  if (typeof ti[k] === 'string' && ti[k]) { cmd = ti[k]; break; }
}
if (!cmd && typeof data.command === 'string') cmd = data.command;
if (!cmd) {
  console.log(JSON.stringify({ permission: 'allow' }));
  process.exit(0);
}

const c = cmd.replace(/\\/g, '/');

// git --no-verify
if (/\bgit\b/.test(c) && /--no-verify\b/.test(c)) {
  console.log(JSON.stringify({
    permission: 'deny',
    user_message: 'Bloqueado: git --no-verify desactiva los hooks de commit/push.',
    agent_message: 'No uses --no-verify. Corrige lint/build y haz commit normalmente.',
  }));
  process.exit(0);
}

// git config core.hooksPath
if (/\bgit\s+config\b/i.test(c) && /core\.hooksPath/i.test(c)) {
  console.log(JSON.stringify({
    permission: 'deny',
    user_message: 'Bloqueado: no se puede cambiar core.hooksPath (bypass de .githooks).',
    agent_message: 'core.hooksPath está fijado por agent-harness; no lo modifiques por shell.',
  }));
  process.exit(0);
}

const protectedSeg =
  /(\.cursor\/|\.githooks\/|eslint\.config(?:\.[A-Za-z0-9]+)?|\.eslintrc(?:\.[A-Za-z0-9]+)?|\.github\/workflows\/)/i;
const productSeg = /(^|[\s/'"])(src\/|app\/)/;
const writeVerbs =
  /(sed\s+-i|perl\s+-pi|perl\s+-i\b|tee\b|(^|[^\w])mv\b|(^|[^\w])rm\b|(^|[^\w])cp\b|(^|[^\w])chmod\b|(^|[^\w])unlink\b|(^|[^\w])truncate\b|python3?\s+-c\b|node\s+-e\b|cat\s+[^|>]*>|echo\s+[^|>]*>|\s>>\s|\s>\s)/;

if (writeVerbs.test(c) && protectedSeg.test(c)) {
  console.log(JSON.stringify({
    permission: 'deny',
    user_message: 'Bloqueado: no se pueden modificar .cursor/, .githooks/, eslint.config.*, .eslintrc* ni .github/workflows/ por shell.',
    agent_message: 'Zonas de seguridad del harness: no sobrescribas ni borres la config de ESLint ni otras zonas protegidas por redirecciones, sed, tee, rm o cp.',
  }));
  process.exit(0);
}

// Edición directa en src/ o app/ (forzar preToolUse)
const directWrite =
  /(sed\s+-i|perl\s+-pi|perl\s+-i\b|tee\b|cat\s+[^|>]*>|echo\s+[^|>]*>|\s>>\s|\s>\s|python3?\s+-c\b|node\s+-e\b)/;
if (directWrite.test(c) && productSeg.test(c)) {
  console.log(JSON.stringify({
    permission: 'deny',
    user_message: 'Bloqueado: no edites archivos en src/ o app/ por shell; usa las herramientas Write/Edit/StrReplace.',
    agent_message: 'Las ediciones en código de producto deben pasar por preToolUse (block-use-effect y ESLint).',
  }));
  process.exit(0);
}

console.log(JSON.stringify({ permission: 'allow' }));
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
        "agent_message": "Hook block-shell-bypass: JSON malformado; bloqueo fail-closed.",
    }, ensure_ascii=False))
    raise SystemExit(0)

ti = data.get("tool_input", data)
cmd = ""
for k in ("command", "shell_command", "cmd"):
    v = ti.get(k)
    if isinstance(v, str) and v:
        cmd = v
        break
if not cmd and isinstance(data.get("command"), str):
    cmd = data["command"]
if not cmd:
    print(json.dumps({"permission": "allow"}))
    raise SystemExit(0)

c = cmd.replace("\\", "/")

if re.search(r"\bgit\b", c) and re.search(r"--no-verify\b", c):
    print(json.dumps({
        "permission": "deny",
        "user_message": "Bloqueado: git --no-verify desactiva los hooks de commit/push.",
        "agent_message": "No uses --no-verify. Corrige lint/build y haz commit normalmente.",
    }, ensure_ascii=False))
    raise SystemExit(0)

if re.search(r"\bgit\s+config\b", c, re.I) and re.search(r"core\.hooksPath", c, re.I):
    print(json.dumps({
        "permission": "deny",
        "user_message": "Bloqueado: no se puede cambiar core.hooksPath (bypass de .githooks).",
        "agent_message": "core.hooksPath está fijado por agent-harness; no lo modifiques por shell.",
    }, ensure_ascii=False))
    raise SystemExit(0)

protected_seg = re.compile(
    r"(\.cursor/|\.githooks/|eslint\.config(?:\.[A-Za-z0-9]+)?|\.eslintrc(?:\.[A-Za-z0-9]+)?|\.github/workflows/)",
    re.I,
)
product_seg = re.compile(r"(^|[\s/'\"])(src/|app/)")
write_verbs = re.compile(
    r"(sed\s+-i|perl\s+-pi|perl\s+-i\b|tee\b|(^|[^\w])mv\b|(^|[^\w])rm\b|"
    r"(^|[^\w])cp\b|(^|[^\w])chmod\b|(^|[^\w])unlink\b|(^|[^\w])truncate\b|"
    r"python3?\s+-c\b|node\s+-e\b|"
    r"cat\s+[^|>]*>|echo\s+[^|>]*>|\s>>\s|\s>\s)"
)

if write_verbs.search(c) and protected_seg.search(c):
    print(json.dumps({
        "permission": "deny",
        "user_message": "Bloqueado: no se pueden modificar .cursor/, .githooks/, eslint.config.*, .eslintrc* ni .github/workflows/ por shell.",
        "agent_message": "Zonas de seguridad del harness: no sobrescribas ni borres la config de ESLint ni otras zonas protegidas por redirecciones, sed, tee, rm o cp.",
    }, ensure_ascii=False))
    raise SystemExit(0)

direct_write = re.compile(
    r"(sed\s+-i|perl\s+-pi|perl\s+-i\b|tee\b|cat\s+[^|>]*>|echo\s+[^|>]*>"
    r"|\s>>\s|\s>\s|python3?\s+-c\b|node\s+-e\b)"
)
if direct_write.search(c) and product_seg.search(c):
    print(json.dumps({
        "permission": "deny",
        "user_message": "Bloqueado: no edites archivos en src/ o app/ por shell; usa las herramientas Write/Edit/StrReplace.",
        "agent_message": "Las ediciones en código de producto deben pasar por preToolUse (block-use-effect y ESLint).",
    }, ensure_ascii=False))
    raise SystemExit(0)

print(json.dumps({"permission": "allow"}))
PY
    return
  fi

  deny_security "no hay node ni python3 para validar el comando de forma segura"
}

evaluate