# agent-harness

**agent-harness** es la fuente única de **reglas duras** y **hooks deterministas** que puedes aplicar por tecnología (stack) a cualquier proyecto nuevo o existente. Su objetivo es que los agentes de IA (Cloud Agents, Cursor, etc.) no entreguen código que viole convenciones críticas del equipo: el bloqueo es mecánico, no solo documental.

## Gitflow — Software Factory V1

Flujo oficial de ramas y despliegues (Vercel) para proyectos de la fábrica. Las mismas reglas están en `base/AGENTS.md` para agentes; al aplicar el harness con `apply-harness.sh`, se fusionan en el `AGENTS.md` del proyecto destino.

### Ramas principales

| Rama | Rol | Vercel |
|------|-----|--------|
| **`main`** | Producción | Despliegue automático a producción |
| **`develop`** | Integración / preview | Preview Deployment automático para pruebas manuales |

### Trabajo diario

1. **`main`:** no abras PRs de features contra esta rama (solo hotfixes críticos con aprobación explícita).
2. **`develop`:** punto de integración; todo el equipo y los agentes parten de aquí.
3. **Ramas de trabajo:** crea `feature/*`, `fix/*` o `cursor/*` **desde `develop`** y abre el PR con **base `develop`**.

### Promoción hasta producción

```text
feature/* | fix/* | cursor/*
        │
        ▼  PR (lint, build, typecheck, tests, Reviewer)
    develop  ──►  Preview Deployment (Vercel)
        │
        ▼  pruebas manuales (gate de validación)
        │
        ▼  PR develop → main
      main  ──►  producción (Vercel)
```

## Árbol de carpetas

```
agent-harness/
├── README.md                 # Este documento
├── base/
│   └── AGENTS.md             # Reglas universales (cualquier stack)
├── stacks/
│   ├── react/
│   │   ├── AGENTS.md
│   │   ├── README.md
│   │   ├── eslint.config.js
│   │   ├── pnpm-workspace.yaml  # Plantilla pnpm v10+ (minimumReleaseAge, onlyBuiltDependencies)
│   │   ├── .npmrc
│   │   ├── .cursor/
│   │   │   ├── hooks.json
│   │   │   └── hooks/
│   │   │       ├── block-shell-bypass.sh
│   │   │       ├── block-use-effect.sh
│   │   │       ├── block-npm.sh
│   │   │       └── post-edit-lint.sh
│   │   ├── .github/
│   │   │   └── workflows/
│   │   │       └── ci.yml    # CI de plantilla (pnpm install, lint, build)
│   │   └── .githooks/
│   │       ├── pre-commit
│   │       └── pre-push
│   ├── node/                 # Node.js / TS backend, Vercel Functions
│   │   ├── AGENTS.md
│   │   ├── README.md
│   │   ├── pnpm-workspace.yaml
│   │   ├── .npmrc
│   │   └── .cursor/
│   │       ├── hooks.json
│   │       └── hooks/
│   │           └── block-npm.sh
│   ├── postgres/             # PostgreSQL (pg, Neon, Supabase); hooks futuros
│   │   ├── AGENTS.md
│   │   ├── README.md
│   │   └── .cursor/hooks/    # Reservado (.gitkeep)
│   ├── python/               # Espacio para Ruff, mypy y hooks futuros
│   │   └── README.md
│   └── java/                 # Espacio para Checkstyle, SpotBugs y hooks futuros
│       └── README.md
├── .github/
│   └── workflows/
│       └── ci.yml            # CI del repo harness (bash -n + pruebas de hooks)
└── scripts/
    └── apply-harness.sh      # Aplicar un stack a un proyecto destino
```

## Hooks nativos de Cursor

Los stacks que incluyen `.cursor/hooks.json` registran hooks **deterministas** alrededor de las herramientas del agente:

| Hook | Cuándo | Qué hace |
|------|--------|----------|
| **beforeShellExecution** | Antes de ejecutar un comando de terminal | Bloquea bypass: `git --no-verify`, cambiar `core.hooksPath`, escribir en `.cursor/`, `.githooks/`, `eslint.config*` o `.github/workflows/`, y ediciones directas en `src/` o `app/` por redirecciones, `sed -i`, `tee`, `python -c`, etc. En stacks **node** y **react**, `block-npm.sh` deniega `npm`, `npx` y escrituras a `package-lock.json`. |
| **preToolUse** | Antes de `Write`, `Edit`, `StrReplace`, etc. | Impide auto-edición de zonas del harness; bloquea `useEffect` / `useLayoutEffect` en `src/` y `app/` (incl. `.mjs` / `.cjs`); bloquea crear o editar `package-lock.json`. |
| **postToolUse** | Después de la misma clase de herramientas | ESLint puntual (o fallback con grep) sobre ficheros en `src/` y `app/`. |

Todo hook aplica política **fail-closed**: JSON vacío o malformado, o ausencia de `node` y `python3`, devuelve `{"permission":"deny"}` (nunca `allow` por defecto en rutas sensibles).

Esto complementa (no sustituye) **ESLint**, **pre-commit**, **pre-push** y el **build** del stack: la puerta de entrega exige **0 errores** en todos ellos.

## Cómo aplicar el harness en un proyecto

Desde la raíz de este repositorio:

```bash
./scripts/apply-harness.sh <stack> [<stack> ...] <ruta-proyecto>
```

Ejemplo para un frontend React en `../mi-app`:

```bash
./scripts/apply-harness.sh react ../mi-app
```

Ejemplo fullstack (reglas React + Node + Postgres en un solo `AGENTS.md`):

```bash
./scripts/apply-harness.sh react node postgres ../mi-fullstack
```

El script:

1. Valida que exista cada `stacks/<stack>`.
2. Genera `<ruta-proyecto>/AGENTS.md` fusionando `base/AGENTS.md` y cada `stacks/<stack>/AGENTS.md` **en el orden indicado**.
3. Copia la configuración de cada stack (`eslint.config.js`, scripts en `.cursor/hooks/`, `.githooks/`, plantillas en `.github/workflows/`, y `pnpm-workspace.yaml` / `.npmrc` si el destino aún no los tiene).
4. **Fusiona** `.cursor/hooks.json` de todos los stacks (y del destino si ya existía) de forma determinista y **sin duplicados**, para que `react node postgres` conserve `block-use-effect.sh` y añada `block-npm.sh`.
5. Si `<ruta-proyecto>` es un repositorio Git (existe `.git`), ejecuta automáticamente `git config core.hooksPath .githooks`.

Asegúrate de que el proyecto destino tenga las dependencias del stack (por ejemplo `eslint` y scripts `lint`/`build` en React).

## Git hooks (`.githooks/`)

| Hook | Acción |
|------|--------|
| **pre-commit** | `pnpm run lint` |
| **pre-push** | `pnpm run lint && pnpm run build` |

## CI/CD (GitHub Actions)

Este repositorio incluye `.github/workflows/ci.yml`, que en cada `push` y `pull_request`:

- Ejecuta `bash -n` sobre todos los scripts `.sh` y archivos en `.githooks/`.
- Prueba `block-use-effect.sh` (`app/` y `src/`, zonas protegidas, fail-closed).
- Prueba `block-shell-bypass.sh` (`--no-verify`, `core.hooksPath`, escrituras por shell, comandos legítimos).
- Prueba `block-npm.sh` (bloqueo de `npm`/`npx`/`package-lock.json`, fail-closed, y comandos `pnpm` permitidos).
- Prueba `post-edit-lint.sh` sin `node_modules` (debe devolver `additional_context`, no `{}` silencioso).
- Ejecuta `scripts/apply-harness.sh react` en un repositorio Git temporal y verifica `core.hooksPath=.githooks` y `pre-push` ejecutable.
- Aplica solo `node`, solo `react`, y `react node postgres`, comprobando que sobreviven los hooks de React y el hook anti-npm.

Los proyectos React a los que aplicas el stack reciben la plantilla `stacks/react/.github/workflows/ci.yml` (`pnpm install --frozen-lockfile`, `pnpm run lint`, `pnpm run build` en `push`/`pull_request` hacia `main`).

## Cadena de suministro (Node y React)

En proyectos **Node** y **React** está prohibido usar `npm`, `npx` y `package-lock.json`. El gestor obligatorio es **pnpm v10+**.

- **Hook determinista:** `block-npm.sh` bloquea invocaciones de `npm`/`npx` y la creación o edición de `package-lock.json`.
- **Regla de revisión (Reviewer):** comprobar `pnpm-lock.yaml`, `"packageManager": "pnpm@…"`, `onlyBuiltDependencies` auditado y `minimumReleaseAge` (p. ej. `1440`) en proyectos nuevos.

Plantillas: `stacks/node/pnpm-workspace.yaml`, `stacks/node/.npmrc`, `stacks/react/pnpm-workspace.yaml`, `stacks/react/.npmrc`.

## Stacks disponibles

| Stack | Estado |
|-------|--------|
| **react** | Sin `useEffect` en `src/`/`app/`, hooks Cursor (shell + tools), anti-npm/`package-lock.json`, pnpm v10+, ESLint, pre-commit/pre-push |
| **node** | Backend Node/TS: `AGENTS.md` con **reglas de revisión** de seguridad (fail-closed, rate limit admin, `.env` fuera de Git); hook determinista anti-npm/`npx`/`package-lock.json`; pnpm v10+ |
| **postgres** | SQL parametrizado, límites y migraciones: `AGENTS.md`; hooks reservados |
| **python** | Reservado (Ruff, mypy) |
| **java** | Reservado (Checkstyle, SpotBugs); documentada regla futura `findAll()` sin args |

## Contribuir

Añade reglas en `base/AGENTS.md` solo si aplican a **todas** las tecnologías. Las reglas específicas van en `stacks/<tecnología>/AGENTS.md` y en hooks o linters del stack.