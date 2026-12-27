[← Volver al README principal](../../README.md) · Reglas para agentes: [AGENTS.md](./AGENTS.md)

# Stack React

Este directorio concentra **reglas duras**, **hooks deterministas** y plantillas de toolchain del stack **React**.

## Capas de enforcement

| Capa | Dónde vive | Qué hace |
|------|------------|----------|
| **Hook determinista** | `.cursor/hooks.json` + `.cursor/hooks/` | Bloqueo mecánico fail-closed: `useEffect` en `src/`/`app/`, bypass de shell, **`npm` / `npx` / `package-lock.json`**, anti-pisado de `eslint.config.*` / `.eslintrc*`. |
| **Regla de revisión (Reviewer)** | `AGENTS.md` | En proyectos nuevos: `pnpm-lock.yaml`, `packageManager` fijado a pnpm, `onlyBuiltDependencies` auditado y `minimumReleaseAge`. |
| **ESLint + git hooks + CI** | `eslint.config.js`, `.githooks/`, `.github/workflows/ci.yml` | Lint y build con **pnpm** (`pnpm run lint`, `pnpm run build`). CI en `push`/`pull_request` sobre **`develop` y `main`**. |

---

## Prohibición de `useEffect` y `useLayoutEffect`

**Problema:** `useEffect` y `useLayoutEffect` en UI de producto suelen esconder estado derivado mal modelado, efectos en cascada, condiciones de carrera con datos async y código difícil de razonar en revisión.

**Política:** prohibidos en `src/` y `app/` (`.ts`, `.tsx`, `.js`, `.jsx`, `.mjs`, `.cjs`). Patrones preferidos: valores derivados en render, handlers (`onClick`, `onSubmit`), datos vía librerías declarativas o APIs del framework (loaders, Server Components), CSS en lugar de sincronizar DOM con efectos.

### Capas deterministas (defensa en profundidad)

1. **`preToolUse` — `block-use-effect.sh`:** deniega Write/Edit/StrReplace que introduzcan efectos en rutas de producto; protege también zonas del harness (`.cursor/`, `eslint.config.js`, workflows).
2. **`beforeShellExecution` — `block-shell-bypass.sh`:** impide editar `src/`/`app/` por `sed`, redirecciones, `tee`, etc., bloquea sobrescribir o borrar `eslint.config.*` / `.eslintrc*` por shell, y bloquea `git --no-verify` / cambiar `core.hooksPath`.
3. **`preToolUse` + `beforeShellExecution` — `block-npm.sh`:** cadena de suministro (ver siguiente sección).
4. **`preToolUse` + `beforeShellExecution` — `block-eslint-config-edit.sh`:** anti-pisado de ESLint (ver sección dedicada).
5. **`postToolUse` — `post-edit-lint.sh`:** ESLint puntual (o contexto útil sin `node_modules`).
6. **`eslint.config.js`:** `no-restricted-imports` y `no-restricted-syntax` alineados con el hook. Analiza JavaScript y JSX; para TypeScript usa el parser de Babel si el proyecto lo tiene instalado (`pnpm add -D @babel/core @babel/eslint-parser`), que no depende de la versión de TypeScript. Sin esos paquetes, cada archivo `.ts`/`.tsx` falla con `Parsing error`.
7. **`.githooks/pre-commit` / `pre-push`:** `pnpm run lint` y `pnpm run build`.
8. **CI** (`.github/workflows/ci.yml`): dispara en `push` y `pull_request` sobre `develop` y `main` (ver [CI](#cicd-en-develop-y-main)).

Patrones preferidos y comandos de cierre: [AGENTS.md](./AGENTS.md).

---

## Cadena de suministro (pnpm v10+)

**Riesgo:** `npm`/`npx` facilitan ejecución de scripts de lifecycle en dependencias transitivas (incidentes de supply-chain), lockfiles heterogéneos (`package-lock.json` vs `pnpm-lock.yaml`) y installs sin política de “edad” de paquetes.

**Política determinista:** `block-npm.sh` (fail-closed) en `beforeShellExecution` y `preToolUse`:

- Deniega invocaciones reales de `npm` y `npx` (incl. rutas absolutas, pipelines `&&` / `|`, subshells).
- Deniega crear o editar `package-lock.json`.
- JSON vacío/malformado o ausencia de `node`/`python3` → **deny** (nunca allow por defecto en esta política).
- Permite `pnpm`, `pnpm dlx`, `pnpm run`.

Comandos habituales:

```bash
pnpm install
pnpm run lint
pnpm run build
pnpm dlx <paquete>
```

**Estandarización pnpm v10+** (plantillas copiadas si el destino no las tiene):

- [`pnpm-workspace.yaml`](./pnpm-workspace.yaml) — `minimumReleaseAge: 1440` (24 h antes de instalar una versión nueva), `onlyBuiltDependencies: []` (lifecycle de dependencias bloqueado hasta auditoría explícita), `strictDepBuilds`, `ignoreScripts: true` en install.
- [`.npmrc`](./.npmrc) — refuerzo de política de scripts y `engine-strict`.

En `package.json` del proyecto:

```json
{
  "packageManager": "pnpm@10.34.10"
}
```

La versión es la misma en todos los proyectos y la fija agent-harness (`harness pnpm-version` la imprime). El hook `pnpm-version` bloquea otra versión; `pre-commit` y el job `review` del CI comprueban el `package.json` entero con `harness pnpm-version --check`. El CI no trae versión propia de pnpm: instala la de `packageManager`.

**Regla Reviewer**: verificar `pnpm-lock.yaml`, lista `onlyBuiltDependencies` revisada y `minimumReleaseAge` en proyectos nuevos o migrados.

---

## Anti-pisado de configuración ESLint

**Problema:** un agente o un script puede debilitar, desactivar o **pisar** las reglas del linter del proyecto para “hacer pasar” el check, o romper un `eslint.config.*` / `.eslintrc*` personalizado. Eso se detectó al sincronizar **Bruma & Pétalo**: `apply-harness.sh` copiaba `eslint.config.js` a ciegas y las herramientas de edición podían reescribir la config del linter.

**Política determinista:** `block-eslint-config-edit.sh` (fail-closed) en `preToolUse` (`Write|Edit|StrReplace|MultiEdit`) y `beforeShellExecution`:

- Deniega crear, editar, sobrescribir o borrar `eslint.config.js`, `eslint.config.mjs`, `eslint.config.cjs`, `eslint.config.ts`, `.eslintrc`, `.eslintrc.js`, `.eslintrc.cjs`, `.eslintrc.json`, `.eslintrc.yml` y `.eslintrc.yaml`.
- JSON vacío o malformado, o ausencia de `node`/`python3` → **deny**.
- `block-shell-bypass.sh` refuerza el mismo cierre: no se puede pisar ni borrar esa config vía `sed`, redirecciones, `tee`, `rm`, `cp`, etc.
- `apply-harness.sh` **conserva** un `eslint.config.*` / `.eslintrc*` ya presente en el destino y muestra un aviso; solo copia la plantilla del stack si el repo aún no tiene config. `--force-eslint-config` fuerza la copia cuando el equipo lo pide de forma explícita.

Así el linter sigue siendo la cerca del proyecto (prohibición de `useEffect`, reglas propias) y no un archivo que el agente pueda vaciar para obtener un lint en verde.

El stack **node** registra el mismo hook cuando se fusionan stacks; detalle compartido en [stacks/node/README.md](../node/README.md#anti-pisado-de-configuración-eslint).

---

## CI/CD en `develop` y `main`

**Problema:** si el workflow de CI solo corre en `main`, los PRs de features que entran a `develop` (Gitflow: `feature` → `develop` → Preview → `main`) pueden fusionarse **sin** lint/build en la rama de integración.

**Política:** la plantilla [`.github/workflows/ci.yml`](./.github/workflows/ci.yml) dispara en `push` y `pull_request` sobre **`develop` y `main`** (`branches: [develop, main]`). Mantiene **pnpm** obligatorio (`pnpm/action-setup`, `pnpm install --frozen-lockfile`, `pnpm run lint`, `pnpm run build`) y ejecuta `typecheck`, `test:api` o `test` solo si el `package.json` los define.

---

## Hooks de Cursor

| Evento | Scripts en este stack |
|--------|------------------------|
| **beforeShellExecution** | `block-shell-bypass.sh`, `block-npm.sh`, `block-eslint-config-edit.sh` |
| **preToolUse** | `block-use-effect.sh`, `block-npm.sh`, `block-eslint-config-edit.sh` (matcher `Write\|Edit\|StrReplace\|MultiEdit`) |
| **postToolUse** | `post-edit-lint.sh` (mismo matcher) |

Política **fail-closed** en rutas sensibles: entrada JSON inválida o entorno sin `node`/`python3` donde el script lo exige → `permission: deny`.

---

## Aplicar el stack

```bash
./scripts/apply-harness.sh react <ruta-proyecto>
```

Fullstack:

```bash
./scripts/apply-harness.sh react node postgres <ruta-proyecto>
```

El script **fusiona** `.cursor/hooks.json` y conserva los hooks de React junto con los del stack node/postgres sin duplicados. Fusión global: [README principal — apply-harness.sh](../../README.md#fusión-multi-stack--scriptsapply-harnesssh).