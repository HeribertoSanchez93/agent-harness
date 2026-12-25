#!/usr/bin/env bash
# Scenario tests: script syntax, post-edit-lint and apply-harness.sh end to end.
# Hook verdicts are covered by the case tables (see conformance_test.go).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
APPLY="$ROOT/scripts/apply-harness.sh"
SCRATCH="$(mktemp -d)"
trap 'rm -rf "$SCRATCH"' EXIT

fail() {
  echo "FAIL [$SCENARIO]: $*" >&2
  exit 1
}

scenario() {
  SCENARIO="$1"
  echo "== $SCENARIO"
}

new_dir() {
  mktemp -d "$SCRATCH/XXXXXX"
}

assert_file() { [[ -f "$1" ]] || fail "missing file ${1#"$SCRATCH"/}"; }
assert_executable() { [[ -x "$1" ]] || fail "not executable: ${1#"$SCRATCH"/}"; }
assert_grep() { grep -q -- "$1" "$2" || fail "'$1' not found in ${2#"$SCRATCH"/}"; }
refute_grep() { ! grep -q -- "$1" "$2" || fail "'$1' must not appear in ${2#"$SCRATCH"/}"; }

assert_count() {
  local expected="$1" pattern="$2" file="$3" actual
  actual="$(grep -c -- "$pattern" "$file" || true)"
  [[ "$actual" -eq "$expected" ]] || fail "'$pattern' appears $actual times in ${file#"$SCRATCH"/}, want $expected"
}

# Fails when a hooks.json event registers the same command+matcher twice.
assert_no_duplicate_hooks() {
  node - "$1" <<'NODE' || fail "duplicate entries in hooks.json"
const { hooks } = JSON.parse(require('fs').readFileSync(process.argv[2], 'utf8'));
for (const [event, entries] of Object.entries(hooks)) {
  const keys = entries.map((e) => `${e.command}::${e.matcher || ''}`);
  if (new Set(keys).size !== keys.length) {
    console.error(`duplicates in ${event}: ${keys.join(', ')}`);
    process.exit(1);
  }
}
NODE
}

# Fails unless the event registers every given command.
assert_hooks_registered() {
  local file="$1" event="$2"
  shift 2
  node - "$file" "$event" "$@" <<'NODE' || fail "missing hook in $event"
const [file, event, ...expected] = process.argv.slice(2);
const { hooks } = JSON.parse(require('fs').readFileSync(file, 'utf8'));
const registered = (hooks[event] || []).map((e) => e.command);
const missing = expected.filter((name) => !registered.includes(`./.cursor/hooks/${name}`));
if (missing.length) {
  console.error(`${event} is missing: ${missing.join(', ')}`);
  process.exit(1);
}
NODE
}

scenario "shell scripts parse"
while IFS= read -r -d '' script; do
  bash -n "$script" || fail "syntax error in ${script#"$ROOT"/}"
done < <(find "$ROOT" -type f \( -name '*.sh' -o -path '*/.githooks/*' \) -not -path "$ROOT/.git/*" -print0)

scenario "post-edit-lint reports context without node_modules"
TARGET="$(new_dir)"
mkdir -p "$TARGET/src"
printf '%s\n' 'export function App() { useEffect(() => {}, []); }' >"$TARGET/src/App.tsx"
OUT="$(cd "$TARGET" && printf '%s' '{"tool_input":{"path":"src/App.tsx"}}' | bash "$ROOT/stacks/react/.cursor/hooks/post-edit-lint.sh")"
[[ "$OUT" != "{}" ]] || fail "returned an empty object"
[[ "$OUT" == *'"additional_context"'* ]] || fail "no additional_context in: $OUT"
[[ "$OUT" == *useEffect* ]] || fail "useEffect not mentioned in: $OUT"

scenario "apply react into a git repo"
TARGET="$(new_dir)"
git init -q "$TARGET"
"$APPLY" react "$TARGET" >/dev/null
assert_file "$TARGET/.github/workflows/ci.yml"
assert_file "$TARGET/.cursor/hooks.json"
for hook in block-use-effect block-shell-bypass block-npm block-eslint-config-edit post-edit-lint; do
  assert_executable "$TARGET/.cursor/hooks/$hook.sh"
done
assert_file "$TARGET/eslint.config.js"
assert_file "$TARGET/pnpm-workspace.yaml"
assert_file "$TARGET/.npmrc"
assert_grep 'block-npm' "$TARGET/.cursor/hooks.json"
assert_grep 'block-use-effect' "$TARGET/.cursor/hooks.json"
assert_grep 'block-eslint-config-edit' "$TARGET/.cursor/hooks.json"
assert_grep 'develop' "$TARGET/.github/workflows/ci.yml"
[[ "$(git -C "$TARGET" config --get core.hooksPath)" == ".githooks" ]] || fail "core.hooksPath not set"
assert_executable "$TARGET/.githooks/pre-push"
assert_grep 'pnpm run lint' "$TARGET/.githooks/pre-push"
assert_grep 'pnpm run build' "$TARGET/.githooks/pre-push"

scenario "apply node only"
TARGET="$(new_dir)"
"$APPLY" node "$TARGET" >/dev/null
assert_file "$TARGET/.cursor/hooks.json"
assert_executable "$TARGET/.cursor/hooks/block-npm.sh"
assert_executable "$TARGET/.cursor/hooks/block-eslint-config-edit.sh"
assert_grep 'block-npm' "$TARGET/.cursor/hooks.json"
assert_grep 'block-eslint-config-edit' "$TARGET/.cursor/hooks.json"
refute_grep 'block-use-effect' "$TARGET/.cursor/hooks.json"
assert_grep 'Reglas del stack Node.js' "$TARGET/AGENTS.md"
assert_file "$TARGET/pnpm-workspace.yaml"
assert_file "$TARGET/.npmrc"

scenario "apply react node postgres merges rules and hooks"
TARGET="$(new_dir)"
"$APPLY" react node postgres "$TARGET" >/dev/null
assert_grep 'Reglas del stack React' "$TARGET/AGENTS.md"
assert_grep 'Reglas del stack Node.js' "$TARGET/AGENTS.md"
assert_grep 'Reglas del stack PostgreSQL' "$TARGET/AGENTS.md"
assert_file "$TARGET/eslint.config.js"
for hook in block-use-effect block-shell-bypass block-npm block-eslint-config-edit post-edit-lint; do
  assert_executable "$TARGET/.cursor/hooks/$hook.sh"
  assert_grep "$hook" "$TARGET/.cursor/hooks.json"
done
# Each shared hook is registered once per event: shell + preToolUse.
assert_count 2 'block-npm.sh' "$TARGET/.cursor/hooks.json"
assert_count 2 'block-eslint-config-edit.sh' "$TARGET/.cursor/hooks.json"
assert_no_duplicate_hooks "$TARGET/.cursor/hooks.json"
assert_hooks_registered "$TARGET/.cursor/hooks.json" beforeShellExecution \
  block-shell-bypass.sh block-npm.sh block-eslint-config-edit.sh
assert_hooks_registered "$TARGET/.cursor/hooks.json" preToolUse \
  block-use-effect.sh block-npm.sh block-eslint-config-edit.sh

scenario "apply keeps an existing eslint.config.js"
TARGET="$(new_dir)"
printf '%s\n' 'export default [{ rules: { "no-console": "error" } }];' >"$TARGET/eslint.config.js"
BEFORE="$(cat "$TARGET/eslint.config.js")"
OUT="$("$APPLY" react "$TARGET")"
[[ "$(cat "$TARGET/eslint.config.js")" == "$BEFORE" ]] || fail "existing eslint.config.js was overwritten"
[[ "$OUT" == *'se conservó la configuración ESLint existente'* ]] || fail "no notice about the kept ESLint config"
assert_grep 'block-eslint-config-edit' "$TARGET/.cursor/hooks.json"
assert_grep 'block-use-effect' "$TARGET/.cursor/hooks.json"
assert_no_duplicate_hooks "$TARGET/.cursor/hooks.json"

echo "scenarios: ok"
