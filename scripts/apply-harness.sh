#!/usr/bin/env bash
# Uso: ./scripts/apply-harness.sh <stack> <ruta-proyecto>
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
HARNESS_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

usage() {
  echo "Uso: $0 <stack> <ruta-proyecto>" >&2
  echo "Ejemplo: $0 react ../mi-frontend" >&2
  exit 1
}

[[ $# -eq 2 ]] || usage

STACK="$1"
TARGET_RAW="$2"
STACK_DIR="$HARNESS_ROOT/stacks/$STACK"
BASE_AGENTS="$HARNESS_ROOT/base/AGENTS.md"

if [[ ! -d "$STACK_DIR" ]]; then
  echo "Error: no existe el stack '$STACK' en stacks/$STACK" >&2
  exit 1
fi

if [[ ! -f "$BASE_AGENTS" ]]; then
  echo "Error: falta base/AGENTS.md en el harness" >&2
  exit 1
fi

mkdir -p "$TARGET_RAW"
TARGET="$(cd "$TARGET_RAW" && pwd)"

STACK_AGENTS="$STACK_DIR/AGENTS.md"
if [[ ! -f "$STACK_AGENTS" ]]; then
  echo "Aviso: stacks/$STACK/AGENTS.md no existe; solo se copiará base/AGENTS.md" >&2
fi

echo "Aplicando harness: stack=$STACK destino=$TARGET"

# AGENTS.md fusionado
{
  cat "$BASE_AGENTS"
  echo ""
  echo "---"
  echo ""
  if [[ -f "$STACK_AGENTS" ]]; then
    cat "$STACK_AGENTS"
  fi
} >"$TARGET/AGENTS.md"

# eslint.config.js (React u otros stacks que lo incluyan)
if [[ -f "$STACK_DIR/eslint.config.js" ]]; then
  cp "$STACK_DIR/eslint.config.js" "$TARGET/eslint.config.js"
  echo "  Copiado eslint.config.js"
fi

# .cursor/hooks.json y scripts
if [[ -f "$STACK_DIR/.cursor/hooks.json" ]]; then
  mkdir -p "$TARGET/.cursor/hooks"
  cp "$STACK_DIR/.cursor/hooks.json" "$TARGET/.cursor/hooks.json"
  if [[ -d "$STACK_DIR/.cursor/hooks" ]]; then
    shopt -s nullglob
    for hook in "$STACK_DIR/.cursor/hooks/"*; do
      [[ -f "$hook" ]] || continue
      base="$(basename "$hook")"
      cp "$hook" "$TARGET/.cursor/hooks/$base"
      if [[ -x "$hook" ]]; then
        chmod +x "$TARGET/.cursor/hooks/$base"
      fi
    done
    shopt -u nullglob
  fi
  echo "  Copiado .cursor/hooks.json y hooks/"
fi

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
  echo "  Copiado .githooks/"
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
  echo "  Copiado .github/workflows/"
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
echo "Revisa que el proyecto tenga los scripts del stack (p. ej. npm run lint / npm run build en React)."