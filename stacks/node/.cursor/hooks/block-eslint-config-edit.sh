#!/usr/bin/env bash
# preToolUse (+ beforeShellExecution): bloquea escritura/edición/borrado de la config de ESLint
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
  agent_message: `Hook block-eslint-config-edit: ${reason}. No se aplicó el cambio por seguridad.`,
}));
NODE
  elif command -v python3 >/dev/null 2>&1; then
    REASON="$reason" python3 <<'PY'
import json, os
reason = os.environ.get("REASON", "bloqueo por seguridad (fail-closed)")
print(json.dumps({
    "permission": "deny",
    "user_message": f"Bloqueado por agent-harness (fail-closed): {reason}",
    "agent_message": f"Hook block-eslint-config-edit: {reason}. No se aplicó el cambio por seguridad.",
}, ensure_ascii=False))
PY
  else
    printf '{"permission":"deny","user_message":"Bloqueado por agent-harness (fail-closed): %s","agent_message":"Hook block-eslint-config-edit: %s. No se aplicó el cambio por seguridad."}\n' \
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
    agent_message: 'Hook block-eslint-config-edit: JSON malformado; bloqueo fail-closed.',
  }));
  process.exit(0);
}

const DENY_EDIT = {
  permission: 'deny',
  user_message:
    'Bloqueado: no se puede crear, editar, sobrescribir ni borrar la configuración de ESLint (eslint.config.* / .eslintrc*).',
  agent_message:
    'Política React/Node: la config del linter es zona protegida. No debilites, desactives ni pises eslint.config.js|mjs|cjs|ts ni .eslintrc* para hacer pasar un check. Pide aprobación explícita del equipo si hace falta cambiar reglas.',
};

function deny(obj) {
  console.log(JSON.stringify(obj));
  process.exit(0);
}
function allow() {
  console.log(JSON.stringify({ permission: 'allow' }));
  process.exit(0);
}

function basenamePath(token) {
  const t = String(token || '').replace(/\\/g, '/').replace(/['"]/g, '');
  const parts = t.split('/').filter(Boolean);
  return (parts.pop() || t).toLowerCase();
}

function isEslintConfigPath(token) {
  const base = basenamePath(token);
  if (!base) return false;
  if (/^eslint\.config\.(js|mjs|cjs|ts)$/.test(base)) return true;
  if (base === '.eslintrc') return true;
  if (/^\.eslintrc\.(js|cjs|json|yml|yaml)$/.test(base)) return true;
  return false;
}

function collectPaths(ti) {
  const paths = [];
  const pathKeys = ['path', 'file_path', 'filePath', 'target_file', 'targetFile'];
  for (const k of pathKeys) {
    if (typeof ti[k] === 'string' && ti[k]) paths.push(ti[k]);
  }
  if (Array.isArray(ti.edits)) {
    for (const e of ti.edits) {
      if (!e || typeof e !== 'object') continue;
      for (const k of pathKeys) {
        if (typeof e[k] === 'string' && e[k]) paths.push(e[k]);
      }
    }
  }
  if (Array.isArray(ti.files)) {
    for (const f of ti.files) {
      if (typeof f === 'string' && f) paths.push(f);
      else if (f && typeof f === 'object') {
        for (const k of pathKeys) {
          if (typeof f[k] === 'string' && f[k]) paths.push(f[k]);
        }
      }
    }
  }
  return paths;
}

function tokenize(input) {
  const tokens = [];
  const s = String(input || '');
  let i = 0;
  const push = (t, v) => tokens.push({ t, v });
  while (i < s.length) {
    const ch = s[i];
    if (ch === ' ' || ch === '\t' || ch === '\r') { i++; continue; }
    if (ch === '\n') { push('op', ';'); i++; continue; }
    if (ch === '#') { while (i < s.length && s[i] !== '\n') i++; continue; }
    if (s.startsWith('&&', i)) { push('op', '&&'); i += 2; continue; }
    if (s.startsWith('||', i)) { push('op', '||'); i += 2; continue; }
    if (s.startsWith('>>', i)) { push('redir', '>>'); i += 2; continue; }
    if (s.startsWith('>|', i)) { push('redir', '>'); i += 2; continue; }
    if ('|&;()'.includes(ch)) { push('op', ch); i++; continue; }
    if (ch === '>' || ch === '<') { push('redir', ch); i++; continue; }
    if (ch === "'" || ch === '"') {
      const q = ch;
      i++;
      let val = '';
      while (i < s.length && s[i] !== q) {
        if (q === '"' && s[i] === '\\' && i + 1 < s.length) { val += s[i + 1]; i += 2; continue; }
        val += s[i];
        i++;
      }
      if (s[i] === q) i++;
      push('w', val);
      continue;
    }
    let val = '';
    while (i < s.length && !/[\s|&;()<>`]/.test(s[i]) && s[i] !== '\n') {
      if (s[i] === '\\' && i + 1 < s.length) { val += s[i + 1]; i += 2; continue; }
      val += s[i];
      i++;
    }
    if (val) push('w', val);
    else i++;
  }
  return tokens;
}

const WRITE_VERBS = new Set([
  'tee', 'cp', 'mv', 'install', 'touch', 'truncate', 'dd', 'rm', 'unlink',
  'sed', 'perl', 'python', 'python3', 'node',
]);

function commandTouchesEslintConfig(cmd) {
  if (!cmd) return false;
  const tokens = tokenize(cmd);
  let words = [];
  let redirs = [];
  const flush = () => {
    for (const r of redirs) {
      if ((r.op === '>' || r.op === '>>') && isEslintConfigPath(r.target)) return true;
    }
    if (!words.length) {
      words = [];
      redirs = [];
      return false;
    }
    let idx = 0;
    while (idx < words.length && /^[A-Za-z_][A-Za-z0-9_]*=/.test(words[idx])) idx++;
    if (idx >= words.length) {
      words = [];
      redirs = [];
      return false;
    }
    const base = basenamePath(words[idx]);
    const rest = words.slice(idx + 1);
    let hit = false;
    if (WRITE_VERBS.has(base)) {
      if (base === 'sed' || base === 'perl') {
        const writes = rest.some((w) => w === '-i' || w.startsWith('-i') || w === '-pi' || w.startsWith('-pi'));
        hit = writes && rest.some(isEslintConfigPath);
      } else {
        hit = rest.some(isEslintConfigPath);
      }
    }
    words = [];
    redirs = [];
    return hit;
  };

  for (let i = 0; i < tokens.length; i++) {
    const tok = tokens[i];
    if (tok.t === 'op') {
      if (flush()) return true;
      continue;
    }
    if (tok.t === 'redir') {
      const next = tokens[i + 1];
      const target = next && next.t === 'w' ? next.v : '';
      redirs.push({ op: tok.v, target });
      if (next && next.t === 'w') i++;
      continue;
    }
    if (tok.t === 'w') words.push(tok.v);
  }
  return flush();
}

const ti = data.tool_input || data;
for (const p of collectPaths(ti)) {
  if (isEslintConfigPath(p)) deny(DENY_EDIT);
}

let cmd = '';
for (const k of ['command', 'shell_command', 'cmd']) {
  if (typeof ti[k] === 'string' && ti[k]) { cmd = ti[k]; break; }
}
if (!cmd && typeof data.command === 'string') cmd = data.command;
if (cmd && commandTouchesEslintConfig(cmd)) deny(DENY_EDIT);

allow();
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
        "agent_message": "Hook block-eslint-config-edit: JSON malformado; bloqueo fail-closed.",
    }, ensure_ascii=False))
    raise SystemExit(0)

DENY_EDIT = {
    "permission": "deny",
    "user_message": "Bloqueado: no se puede crear, editar, sobrescribir ni borrar la configuración de ESLint (eslint.config.* / .eslintrc*).",
    "agent_message": "Política React/Node: la config del linter es zona protegida. No debilites, desactives ni pises eslint.config.js|mjs|cjs|ts ni .eslintrc* para hacer pasar un check. Pide aprobación explícita del equipo si hace falta cambiar reglas.",
}

def basename_path(token):
    t = str(token or "").replace("\\", "/").replace("'", "").replace('"', "")
    parts = [p for p in t.split("/") if p]
    return (parts[-1] if parts else t).lower()

def is_eslint_config_path(token):
    base = basename_path(token)
    if not base:
        return False
    if re.match(r"^eslint\.config\.(js|mjs|cjs|ts)$", base):
        return True
    if base == ".eslintrc":
        return True
    if re.match(r"^\.eslintrc\.(js|cjs|json|yml|yaml)$", base):
        return True
    return False

def collect_paths(ti):
    paths = []
    path_keys = ("path", "file_path", "filePath", "target_file", "targetFile")
    for k in path_keys:
        v = ti.get(k)
        if isinstance(v, str) and v:
            paths.append(v)
    for e in ti.get("edits") or []:
        if isinstance(e, dict):
            for k in path_keys:
                v = e.get(k)
                if isinstance(v, str) and v:
                    paths.append(v)
    for f in ti.get("files") or []:
        if isinstance(f, str) and f:
            paths.append(f)
        elif isinstance(f, dict):
            for k in path_keys:
                v = f.get(k)
                if isinstance(v, str) and v:
                    paths.append(v)
    return paths

def tokenize(inp):
    tokens = []
    s = str(inp or "")
    i = 0
    n = len(s)
    while i < n:
        ch = s[i]
        if ch in " \t\r":
            i += 1
            continue
        if ch == "\n":
            tokens.append(("op", ";"))
            i += 1
            continue
        if ch == "#":
            while i < n and s[i] != "\n":
                i += 1
            continue
        if s.startswith("&&", i):
            tokens.append(("op", "&&")); i += 2; continue
        if s.startswith("||", i):
            tokens.append(("op", "||")); i += 2; continue
        if s.startswith(">>", i):
            tokens.append(("redir", ">>")); i += 2; continue
        if s.startswith(">|", i):
            tokens.append(("redir", ">")); i += 2; continue
        if ch in "|&;()":
            tokens.append(("op", ch)); i += 1; continue
        if ch in "<>":
            tokens.append(("redir", ch)); i += 1; continue
        if ch in "'\"":
            q = ch
            i += 1
            val = []
            while i < n and s[i] != q:
                if q == '"' and s[i] == "\\" and i + 1 < n:
                    val.append(s[i + 1]); i += 2; continue
                val.append(s[i]); i += 1
            if i < n and s[i] == q:
                i += 1
            tokens.append(("w", "".join(val)))
            continue
        val = []
        while i < n and s[i] not in " \t\r\n|&;()<>`":
            if s[i] == "\\" and i + 1 < n:
                val.append(s[i + 1]); i += 2; continue
            val.append(s[i]); i += 1
        if val:
            tokens.append(("w", "".join(val)))
        else:
            i += 1
    return tokens

WRITE_VERBS = {
    "tee", "cp", "mv", "install", "touch", "truncate", "dd", "rm", "unlink",
    "sed", "perl", "python", "python3", "node",
}

def command_touches_eslint_config(cmd):
    if not cmd:
        return False
    tokens = tokenize(cmd)
    words, redirs = [], []

    def flush():
        nonlocal words, redirs
        for op, target in redirs:
            if op in (">", ">>") and is_eslint_config_path(target):
                words, redirs = [], []
                return True
        if not words:
            words, redirs = [], []
            return False
        idx = 0
        while idx < len(words) and re.match(r"^[A-Za-z_][A-Za-z0-9_]*=", words[idx]):
            idx += 1
        if idx >= len(words):
            words, redirs = [], []
            return False
        base = basename_path(words[idx])
        rest = words[idx + 1:]
        hit = False
        if base in WRITE_VERBS:
            if base in ("sed", "perl"):
                writes = any(w == "-i" or w.startswith("-i") or w == "-pi" or w.startswith("-pi") for w in rest)
                hit = writes and any(is_eslint_config_path(w) for w in rest)
            else:
                hit = any(is_eslint_config_path(w) for w in rest)
        words, redirs = [], []
        return hit

    i = 0
    while i < len(tokens):
        kind, val = tokens[i]
        if kind == "op":
            if flush():
                return True
            i += 1
            continue
        if kind == "redir":
            target = ""
            if i + 1 < len(tokens) and tokens[i + 1][0] == "w":
                target = tokens[i + 1][1]
                i += 1
            redirs.append((val, target))
            i += 1
            continue
        if kind == "w":
            words.append(val)
        i += 1
    return flush()

ti = data.get("tool_input", data)
if not isinstance(ti, dict):
    ti = {}
for p in collect_paths(ti):
    if is_eslint_config_path(p):
        print(json.dumps(DENY_EDIT, ensure_ascii=False))
        raise SystemExit(0)

cmd = ""
for k in ("command", "shell_command", "cmd"):
    v = ti.get(k)
    if isinstance(v, str) and v:
        cmd = v
        break
if not cmd and isinstance(data.get("command"), str):
    cmd = data["command"]
if cmd and command_touches_eslint_config(cmd):
    print(json.dumps(DENY_EDIT, ensure_ascii=False))
    raise SystemExit(0)

print(json.dumps({"permission": "allow"}))
PY
    return
  fi

  deny_security "no hay node ni python3 para validar la entrada de forma segura"
}

evaluate
