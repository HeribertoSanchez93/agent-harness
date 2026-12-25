#!/usr/bin/env bash
# Uso: ./scripts/apply-harness.sh [--force-eslint-config] <stack> [<stack> ...] <ruta-proyecto>
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
HARNESS_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

usage() {
  echo "Uso: $0 [--force-eslint-config] <stack> [<stack> ...] <ruta-proyecto>" >&2
  echo "Ejemplo: $0 react ../mi-frontend" >&2
  echo "Ejemplo: $0 react node postgres ../mi-fullstack" >&2
  echo "  --force-eslint-config  sobrescribe eslint.config.* existente con la plantilla del stack" >&2
  exit 1
}

FORCE_ESLINT_CONFIG=0
POSITIONAL=()
while [[ $# -gt 0 ]]; do
  case "$1" in
    --force-eslint-config)
      FORCE_ESLINT_CONFIG=1
      shift
      ;;
    -h|--help)
      usage
      ;;
    --)
      shift
      POSITIONAL+=("$@")
      break
      ;;
    -*)
      echo "Error: opción desconocida: $1" >&2
      usage
      ;;
    *)
      POSITIONAL+=("$1")
      shift
      ;;
  esac
done

set -- "${POSITIONAL[@]}"
[[ $# -ge 2 ]] || usage

TARGET_RAW="${@: -1}"
STACK_NAMES=("${@:1:$#-1}")

if [[ ${#STACK_NAMES[@]} -eq 0 ]]; then
  usage
fi

BASE_AGENTS="$HARNESS_ROOT/base/AGENTS.md"

if [[ ! -f "$BASE_AGENTS" ]]; then
  echo "Error: falta base/AGENTS.md en el harness" >&2
  exit 1
fi

for STACK in "${STACK_NAMES[@]}"; do
  STACK_DIR="$HARNESS_ROOT/stacks/$STACK"
  if [[ ! -d "$STACK_DIR" ]]; then
    echo "Error: no existe el stack '$STACK' en stacks/$STACK" >&2
    exit 1
  fi
done

mkdir -p "$TARGET_RAW"
TARGET="$(cd "$TARGET_RAW" && pwd)"

STACKS_CSV=$(IFS=,; echo "${STACK_NAMES[*]}")
echo "Aplicando harness: stacks=$STACKS_CSV destino=$TARGET"

HOOKS_JSON_SOURCES=()

copy_if_missing() {
  local src="$1"
  local dest="$2"
  local label="$3"
  if [[ -f "$src" && ! -f "$dest" ]]; then
    cp "$src" "$dest"
    echo "  $label"
  fi
}

# Devuelve 0 si el destino ya tiene alguna config de ESLint (flat o legacy).
target_has_eslint_config() {
  local f
  shopt -s nullglob
  for f in \
    "$TARGET"/eslint.config.js \
    "$TARGET"/eslint.config.mjs \
    "$TARGET"/eslint.config.cjs \
    "$TARGET"/eslint.config.ts \
    "$TARGET"/.eslintrc \
    "$TARGET"/.eslintrc.js \
    "$TARGET"/.eslintrc.cjs \
    "$TARGET"/.eslintrc.json \
    "$TARGET"/.eslintrc.yml \
    "$TARGET"/.eslintrc.yaml
  do
    if [[ -f "$f" ]]; then
      shopt -u nullglob
      return 0
    fi
  done
  shopt -u nullglob
  return 1
}

existing_eslint_config_path() {
  local f
  shopt -s nullglob
  for f in \
    "$TARGET"/eslint.config.js \
    "$TARGET"/eslint.config.mjs \
    "$TARGET"/eslint.config.cjs \
    "$TARGET"/eslint.config.ts \
    "$TARGET"/.eslintrc \
    "$TARGET"/.eslintrc.js \
    "$TARGET"/.eslintrc.cjs \
    "$TARGET"/.eslintrc.json \
    "$TARGET"/.eslintrc.yml \
    "$TARGET"/.eslintrc.yaml
  do
    if [[ -f "$f" ]]; then
      shopt -u nullglob
      printf '%s\n' "$f"
      return 0
    fi
  done
  shopt -u nullglob
  return 1
}

merge_hooks_json() {
  local dest="$1"
  shift
  local sources=("$@")
  if [[ ${#sources[@]} -eq 0 ]]; then
    return 0
  fi

  mkdir -p "$(dirname "$dest")"

  if command -v node >/dev/null 2>&1; then
    node - "$dest" "${sources[@]}" <<'NODE'
const fs = require('fs');
const dest = process.argv[2];
const sources = process.argv.slice(3);
const merged = { version: 1, hooks: {} };
const seen = {};

for (const file of sources) {
  if (!file || !fs.existsSync(file)) continue;
  let data;
  try {
    data = JSON.parse(fs.readFileSync(file, 'utf8'));
  } catch (err) {
    console.error(`Error: hooks.json malformado en ${file}`);
    process.exit(1);
  }
  if (typeof data.version === 'number' && data.version > merged.version) {
    merged.version = data.version;
  }
  const hooks = data.hooks && typeof data.hooks === 'object' ? data.hooks : {};
  for (const [event, entries] of Object.entries(hooks)) {
    if (!Array.isArray(entries)) continue;
    if (!merged.hooks[event]) merged.hooks[event] = [];
    if (!seen[event]) seen[event] = new Set();
    for (const entry of entries) {
      if (!entry || typeof entry !== 'object') continue;
      const key = `${entry.command || ''}::${entry.matcher || ''}`;
      if (seen[event].has(key)) continue;
      seen[event].add(key);
      merged.hooks[event].push(entry);
    }
  }
}

fs.writeFileSync(dest, JSON.stringify(merged, null, 2) + '\n');
NODE
    return
  fi

  if command -v python3 >/dev/null 2>&1; then
    python3 - "$dest" "${sources[@]}" <<'PY'
import json, os, sys

dest = sys.argv[1]
sources = sys.argv[2:]
merged = {"version": 1, "hooks": {}}
seen = {}

for path in sources:
    if not path or not os.path.isfile(path):
        continue
    try:
        with open(path, encoding="utf-8") as fh:
            data = json.load(fh)
    except json.JSONDecodeError:
        print(f"Error: hooks.json malformado en {path}", file=sys.stderr)
        raise SystemExit(1)
    version = data.get("version", 1)
    if isinstance(version, int) and version > merged["version"]:
        merged["version"] = version
    hooks = data.get("hooks") or {}
    if not isinstance(hooks, dict):
        continue
    for event, entries in hooks.items():
        if not isinstance(entries, list):
            continue
        merged["hooks"].setdefault(event, [])
        seen.setdefault(event, set())
        for entry in entries:
            if not isinstance(entry, dict):
                continue
            key = f"{entry.get('command') or ''}::{entry.get('matcher') or ''}"
            if key in seen[event]:
                continue
            seen[event].add(key)
            merged["hooks"][event].append(entry)

with open(dest, "w", encoding="utf-8") as fh:
    json.dump(merged, fh, indent=2, ensure_ascii=False)
    fh.write("\n")
PY
    return
  fi

  echo "Error: se necesita node o python3 para fusionar .cursor/hooks.json" >&2
  exit 1
}

apply_stack_artifacts() {
  local STACK="$1"
  local STACK_DIR="$HARNESS_ROOT/stacks/$STACK"

  # eslint.config.js (React u otros stacks que lo incluyan).
  # No pisar una config existente del proyecto salvo --force-eslint-config.
  if [[ -f "$STACK_DIR/eslint.config.js" ]]; then
    if target_has_eslint_config && [[ "$FORCE_ESLINT_CONFIG" -ne 1 ]]; then
      local kept
      kept="$(existing_eslint_config_path || true)"
      echo "  [$STACK] Aviso: se conservó la configuración ESLint existente (${kept#$TARGET/}); no se sobrescribió con la plantilla del stack. Usa --force-eslint-config para forzar la copia."
    else
      if target_has_eslint_config && [[ "$FORCE_ESLINT_CONFIG" -eq 1 ]]; then
        echo "  [$STACK] --force-eslint-config: se sobrescribe la config ESLint existente con la plantilla del stack"
      fi
      cp "$STACK_DIR/eslint.config.js" "$TARGET/eslint.config.js"
      echo "  [$STACK] Copiado eslint.config.js"
    fi
  fi

  # scripts de hooks (aunque el stack aún no tenga hooks.json)
  if [[ -d "$STACK_DIR/.cursor/hooks" ]]; then
    mkdir -p "$TARGET/.cursor/hooks"
    shopt -s nullglob
    for hook in "$STACK_DIR/.cursor/hooks/"*; do
      [[ -f "$hook" ]] || continue
      base="$(basename "$hook")"
      [[ "$base" == ".gitkeep" ]] && continue
      cp "$hook" "$TARGET/.cursor/hooks/$base"
      if [[ -x "$hook" ]]; then
        chmod +x "$TARGET/.cursor/hooks/$base"
      fi
    done
    shopt -u nullglob
  fi

  if [[ -f "$STACK_DIR/.cursor/hooks.json" ]]; then
    HOOKS_JSON_SOURCES+=("$STACK_DIR/.cursor/hooks.json")
    echo "  [$STACK] Registrado .cursor/hooks.json para fusión"
  elif [[ -d "$STACK_DIR/.cursor/hooks" ]]; then
    echo "  [$STACK] Copiados scripts en .cursor/hooks/"
  fi

  # Plantillas pnpm (solo si el destino aún no las tiene)
  copy_if_missing "$STACK_DIR/pnpm-workspace.yaml" "$TARGET/pnpm-workspace.yaml" \
    "[$STACK] Copiado pnpm-workspace.yaml (plantilla pnpm v10+)"
  copy_if_missing "$STACK_DIR/.npmrc" "$TARGET/.npmrc" \
    "[$STACK] Copiado .npmrc (plantilla pnpm v10+)"

  # .githooks
  if [[ -d "$STACK_DIR/.githooks" ]]; then
    mkdir -p "$TARGET/.githooks"
    shopt -s nullglob
    for gh in "$STACK_DIR/.githooks/"*; do
      [[ -f "$gh" ]] || continue
      base="$(basename "$gh")"
      cp "$gh" "$TARGET/.githooks/$base"
      if [[ -x "$gh" ]]; then
        chmod +x "$TARGET/.githooks/$base"
      fi
    done
    shopt -u nullglob
    echo "  [$STACK] Copiado .githooks/"
  fi

  # .github/workflows (plantillas CI del stack)
  if [[ -d "$STACK_DIR/.github/workflows" ]]; then
    mkdir -p "$TARGET/.github/workflows"
    shopt -s nullglob
    for wf in "$STACK_DIR/.github/workflows/"*; do
      [[ -f "$wf" ]] || continue
      base="$(basename "$wf")"
      cp "$wf" "$TARGET/.github/workflows/$base"
    done
    shopt -u nullglob
    echo "  [$STACK] Copiado .github/workflows/"
  fi
}

# AGENTS.md fusionado: base + cada stack en orden
{
  cat "$BASE_AGENTS"
  for STACK in "${STACK_NAMES[@]}"; do
    STACK_AGENTS="$HARNESS_ROOT/stacks/$STACK/AGENTS.md"
    echo ""
    echo "---"
    echo ""
    if [[ -f "$STACK_AGENTS" ]]; then
      cat "$STACK_AGENTS"
    else
      echo "Aviso: stacks/$STACK/AGENTS.md no existe; se omitió contenido de este stack." >&2
    fi
  done
} >"$TARGET/AGENTS.md"

if [[ -f "$TARGET/.cursor/hooks.json" ]]; then
  HOOKS_JSON_SOURCES=("$TARGET/.cursor/hooks.json" "${HOOKS_JSON_SOURCES[@]}")
fi

for STACK in "${STACK_NAMES[@]}"; do
  apply_stack_artifacts "$STACK"
done

if [[ ${#HOOKS_JSON_SOURCES[@]} -gt 0 ]]; then
  merge_hooks_json "$TARGET/.cursor/hooks.json" "${HOOKS_JSON_SOURCES[@]}"
  echo "  Fusionado .cursor/hooks.json (${#HOOKS_JSON_SOURCES[@]} fuente(s), sin duplicados)"
fi

if [[ -d "$TARGET/.git" ]]; then
  git -C "$TARGET" config core.hooksPath .githooks
  echo "  Configurado git core.hooksPath=.githooks"
fi

echo ""
echo "Harness aplicado correctamente."
echo ""
if [[ ! -d "$TARGET/.git" ]]; then
  echo "El destino no es un repositorio Git; cuando lo sea, ejecuta:"
  echo "  cd \"$TARGET\""
  echo "  git config core.hooksPath .githooks"
  echo ""
fi
echo "Revisa que el proyecto tenga los scripts de cada stack (p. ej. pnpm run lint / pnpm run build en React)."
echo "En Node y React usa pnpm (v10+); npm, npx y package-lock.json están prohibidos."
echo "Si el destino ya tenía eslint.config.* o .eslintrc*, esa config se conservó (salvo --force-eslint-config)."
