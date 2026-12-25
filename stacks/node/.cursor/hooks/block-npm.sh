#!/usr/bin/env bash
# beforeShellExecution + preToolUse: bloquea npm, npx y package-lock.json (pnpm obligatorio)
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
  agent_message: `Hook block-npm: ${reason}. Comando o escritura rechazados.`,
}));
NODE
  elif command -v python3 >/dev/null 2>&1; then
    REASON="$reason" python3 <<'PY'
import json, os
reason = os.environ.get("REASON", "bloqueo por seguridad (fail-closed)")
print(json.dumps({
    "permission": "deny",
    "user_message": f"Bloqueado por agent-harness (fail-closed): {reason}",
    "agent_message": f"Hook block-npm: {reason}. Comando o escritura rechazados.",
}, ensure_ascii=False, separators=(',', ':')))
PY
  else
    printf '{"permission":"deny","user_message":"Bloqueado por agent-harness (fail-closed): %s","agent_message":"Hook block-npm: %s. Comando o escritura rechazados."}\n' \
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
    agent_message: 'Hook block-npm: JSON malformado; bloqueo fail-closed.',
  }));
  process.exit(0);
}

const DENY_NPM = {
  permission: 'deny',
  user_message: 'Bloqueado: npm y npx están prohibidos por seguridad de cadena de suministro. Usa pnpm o pnpm dlx.',
  agent_message: 'Política Node/React: no invoques npm ni npx (tampoco por ruta, encadenados, subshells ni bash -c). Instala con pnpm install, ejecuta scripts con pnpm run y binarios puntuales con pnpm dlx o pnpm exec.',
};
const DENY_LOCK = {
  permission: 'deny',
  user_message: 'Bloqueado: package-lock.json está prohibido. Usa pnpm-lock.yaml.',
  agent_message: 'Política Node/React: no crees ni edites package-lock.json. El lockfile del proyecto debe ser pnpm-lock.yaml.',
};

function deny(obj) {
  console.log(JSON.stringify(obj));
  process.exit(0);
}
function allow() {
  console.log(JSON.stringify({ permission: 'allow' }));
  process.exit(0);
}

function basenameCmd(token) {
  const t = String(token || '').replace(/\\/g, '/');
  const base = t.split('/').pop() || t;
  return base.replace(/\.(cmd|exe|bat)$/i, '').toLowerCase();
}
function isNpmFamily(token) {
  const b = basenameCmd(token);
  return b === 'npm' || b === 'npx';
}
function isPackageLockPath(token) {
  const t = String(token || '').replace(/\\/g, '/').replace(/['"]/g, '');
  return /(^|\/)package-lock\.json$/i.test(t);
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
    if (s.startsWith('<<', i)) { push('redir', '<<'); i += 2; continue; }
    if (s.startsWith('>|', i)) { push('redir', '>'); i += 2; continue; }
    if ('|&;()'.includes(ch)) { push('op', ch); i++; continue; }
    if (ch === '>' || ch === '<') { push('redir', ch); i++; continue; }
    if (ch === '`') {
      i++;
      let inner = '';
      while (i < s.length && s[i] !== '`') { inner += s[i]; i++; }
      if (s[i] === '`') i++;
      push('sub', inner);
      continue;
    }
    if (ch === '$' && s[i + 1] === '(') {
      i += 2;
      let depth = 1;
      let inner = '';
      while (i < s.length && depth > 0) {
        if (s[i] === '(') depth++;
        else if (s[i] === ')') {
          depth--;
          if (depth === 0) { i++; break; }
        }
        if (depth > 0) inner += s[i];
        i++;
      }
      push('sub', inner);
      continue;
    }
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

const PREFIXES = new Set(['sudo', 'command', 'builtin', 'exec', 'time', 'nohup', 'nice', 'env', 'stdbuf']);
const SHELLS = new Set(['bash', 'sh', 'zsh', 'dash', 'ksh']);
const WRITE_VERBS = new Set(['tee', 'cp', 'mv', 'install', 'touch', 'truncate', 'dd', 'sed', 'perl']);

function analyzeCommand(cmd, depth) {
  if (!cmd || depth > 8) return null;
  const tokens = tokenize(cmd);
  for (const tok of tokens) {
    if (tok.t === 'sub') {
      const nested = analyzeCommand(tok.v, depth + 1);
      if (nested) return nested;
    }
  }

  let words = [];
  let redirs = [];
  const flush = () => {
    const result = analyzeSimple(words, redirs, depth);
    words = [];
    redirs = [];
    return result;
  };

  for (let i = 0; i < tokens.length; i++) {
    const tok = tokens[i];
    if (tok.t === 'op') {
      const hit = flush();
      if (hit) return hit;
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

function analyzeSimple(words, redirs, depth) {
  for (const r of redirs) {
    if ((r.op === '>' || r.op === '>>') && isPackageLockPath(r.target)) return DENY_LOCK;
  }
  if (!words.length) return null;

  let idx = 0;
  while (idx < words.length && /^[A-Za-z_][A-Za-z0-9_]*=/.test(words[idx])) idx++;
  while (idx < words.length && PREFIXES.has(basenameCmd(words[idx]))) {
    const p = basenameCmd(words[idx]);
    idx++;
    if (p === 'env') {
      while (idx < words.length && (/^[A-Za-z_][A-Za-z0-9_]*=/.test(words[idx]) || words[idx].startsWith('-'))) idx++;
    } else {
      while (idx < words.length && words[idx].startsWith('-')) idx++;
    }
  }
  if (idx >= words.length) return null;

  const cmd0 = words[idx];
  const base = basenameCmd(cmd0);
  if (isNpmFamily(cmd0)) return DENY_NPM;

  if (SHELLS.has(base)) {
    for (let j = idx + 1; j < words.length; j++) {
      if (words[j] === '-c' && words[j + 1]) {
        const nested = analyzeCommand(words[j + 1], depth + 1);
        if (nested) return nested;
      }
    }
  }
  if (base === 'eval') {
    const nested = analyzeCommand(words.slice(idx + 1).join(' '), depth + 1);
    if (nested) return nested;
  }

  if (WRITE_VERBS.has(base) || base === 'python' || base === 'python3' || base === 'node') {
    const writes = base === 'sed' || base === 'perl'
      ? words.some((w) => w === '-i' || w.startsWith('-i') || w === '-pi' || w.startsWith('-pi'))
      : true;
    if (writes && words.slice(idx + 1).some(isPackageLockPath)) return DENY_LOCK;
  }
  return null;
}

const ti = data.tool_input || data;
const pathKeys = ['path', 'file_path', 'filePath', 'target_file'];
let filePath = '';
for (const k of pathKeys) {
  if (typeof ti[k] === 'string' && ti[k]) { filePath = ti[k]; break; }
}
if (filePath && isPackageLockPath(filePath)) deny(DENY_LOCK);

let cmd = '';
for (const k of ['command', 'shell_command', 'cmd']) {
  if (typeof ti[k] === 'string' && ti[k]) { cmd = ti[k]; break; }
}
if (!cmd && typeof data.command === 'string') cmd = data.command;
if (!cmd) allow();

const hit = analyzeCommand(cmd, 0);
if (hit) deny(hit);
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
        "agent_message": "Hook block-npm: JSON malformado; bloqueo fail-closed.",
    }, ensure_ascii=False, separators=(',', ':')))
    raise SystemExit(0)

DENY_NPM = {
    "permission": "deny",
    "user_message": "Bloqueado: npm y npx están prohibidos por seguridad de cadena de suministro. Usa pnpm o pnpm dlx.",
    "agent_message": "Política Node/React: no invoques npm ni npx (tampoco por ruta, encadenados, subshells ni bash -c). Instala con pnpm install, ejecuta scripts con pnpm run y binarios puntuales con pnpm dlx o pnpm exec.",
}
DENY_LOCK = {
    "permission": "deny",
    "user_message": "Bloqueado: package-lock.json está prohibido. Usa pnpm-lock.yaml.",
    "agent_message": "Política Node/React: no crees ni edites package-lock.json. El lockfile del proyecto debe ser pnpm-lock.yaml.",
}

def basename_cmd(token):
    t = str(token or "").replace("\\", "/")
    base = t.split("/")[-1] or t
    return re.sub(r"\.(cmd|exe|bat)$", "", base, flags=re.I).lower()

def is_npm_family(token):
    return basename_cmd(token) in ("npm", "npx")

def is_package_lock_path(token):
    t = str(token or "").replace("\\", "/").replace("'", "").replace('"', "")
    return bool(re.search(r"(^|/)package-lock\.json$", t, re.I))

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
        if s.startswith("<<", i):
            tokens.append(("redir", "<<")); i += 2; continue
        if s.startswith(">|", i):
            tokens.append(("redir", ">")); i += 2; continue
        if ch in "|&;()":
            tokens.append(("op", ch)); i += 1; continue
        if ch in "<>":
            tokens.append(("redir", ch)); i += 1; continue
        if ch == "`":
            i += 1
            inner = []
            while i < n and s[i] != "`":
                inner.append(s[i]); i += 1
            if i < n and s[i] == "`":
                i += 1
            tokens.append(("sub", "".join(inner)))
            continue
        if ch == "$" and i + 1 < n and s[i + 1] == "(":
            i += 2
            depth = 1
            inner = []
            while i < n and depth > 0:
                if s[i] == "(":
                    depth += 1
                elif s[i] == ")":
                    depth -= 1
                    if depth == 0:
                        i += 1
                        break
                if depth > 0:
                    inner.append(s[i])
                i += 1
            tokens.append(("sub", "".join(inner)))
            continue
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

PREFIXES = {"sudo", "command", "builtin", "exec", "time", "nohup", "nice", "env", "stdbuf"}
SHELLS = {"bash", "sh", "zsh", "dash", "ksh"}
WRITE_VERBS = {"tee", "cp", "mv", "install", "touch", "truncate", "dd", "sed", "perl"}

def analyze_command(cmd, depth):
    if not cmd or depth > 8:
        return None
    tokens = tokenize(cmd)
    for kind, val in tokens:
        if kind == "sub":
            nested = analyze_command(val, depth + 1)
            if nested:
                return nested

    words, redirs = [], []

    def flush():
        nonlocal words, redirs
        result = analyze_simple(words, redirs, depth)
        words, redirs = [], []
        return result

    i = 0
    while i < len(tokens):
        kind, val = tokens[i]
        if kind == "op":
            hit = flush()
            if hit:
                return hit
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

def analyze_simple(words, redirs, depth):
    for op, target in redirs:
        if op in (">", ">>") and is_package_lock_path(target):
            return DENY_LOCK
    if not words:
        return None
    idx = 0
    while idx < len(words) and re.match(r"^[A-Za-z_][A-Za-z0-9_]*=", words[idx]):
        idx += 1
    while idx < len(words) and basename_cmd(words[idx]) in PREFIXES:
        p = basename_cmd(words[idx])
        idx += 1
        if p == "env":
            while idx < len(words) and (re.match(r"^[A-Za-z_][A-Za-z0-9_]*=", words[idx]) or words[idx].startswith("-")):
                idx += 1
        else:
            while idx < len(words) and words[idx].startswith("-"):
                idx += 1
    if idx >= len(words):
        return None
    cmd0 = words[idx]
    base = basename_cmd(cmd0)
    if is_npm_family(cmd0):
        return DENY_NPM
    if base in SHELLS:
        j = idx + 1
        while j < len(words):
            if words[j] == "-c" and j + 1 < len(words):
                nested = analyze_command(words[j + 1], depth + 1)
                if nested:
                    return nested
            j += 1
    if base == "eval":
        nested = analyze_command(" ".join(words[idx + 1:]), depth + 1)
        if nested:
            return nested
    if base in WRITE_VERBS or base in ("python", "python3", "node"):
        if base in ("sed", "perl"):
            writes = any(w == "-i" or w.startswith("-i") or w == "-pi" or w.startswith("-pi") for w in words)
        else:
            writes = True
        if writes and any(is_package_lock_path(w) for w in words[idx + 1:]):
            return DENY_LOCK
    return None

ti = data.get("tool_input", data)
file_path = ""
for k in ("path", "file_path", "filePath", "target_file"):
    v = ti.get(k)
    if isinstance(v, str) and v:
        file_path = v
        break
if file_path and is_package_lock_path(file_path):
    print(json.dumps(DENY_LOCK, ensure_ascii=False, separators=(',', ':')))
    raise SystemExit(0)

cmd = ""
for k in ("command", "shell_command", "cmd"):
    v = ti.get(k)
    if isinstance(v, str) and v:
        cmd = v
        break
if not cmd and isinstance(data.get("command"), str):
    cmd = data["command"]
if not cmd:
    print(json.dumps({"permission":"allow"}, separators=(",", ":")))
    raise SystemExit(0)

hit = analyze_command(cmd, 0)
if hit:
    print(json.dumps(hit, ensure_ascii=False, separators=(',', ':')))
else:
    print(json.dumps({"permission":"allow"}, separators=(",", ":")))
PY
    return
  fi

  deny_security "no hay node ni python3 para validar la entrada de forma segura"
}

evaluate
