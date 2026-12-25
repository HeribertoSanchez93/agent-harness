# agent-harness

**agent-harness** es la fuente única de **reglas** y **hooks deterministas** que se aplican por tecnología (*stack*) a proyectos nuevos o existentes. El objetivo es que agentes de IA (Cloud Agents, Cursor, etc.) y humanos compartan las mismas cercas: lo que no debe entrar al repositorio se bloquea de forma **mecánica** cuando es sintácticamente detectable; lo que exige criterio de diseño se audita como **reglas de Reviewer** en `AGENTS.md`.

Documentación por stack: [react](stacks/react/README.md) · [node](stacks/node/README.md) · [postgres](stacks/postgres/README.md) · [java](stacks/java/README.md). Reglas universales: [base/AGENTS.md](base/AGENTS.md).

---

## Filosofía — Software Factory V1

### Dos capas de enforcement

| Capa | Mecanismo | Qué cubre | Ejemplo en este repo |
|------|-----------|-----------|----------------------|
| **Hooks deterministas (fail-closed)** | `.cursor/hooks.json` + scripts en `.cursor/hooks/`, ESLint, `.githooks/`, CI | Patrones **sintácticos y mecánicos** antes de persistir cambios o ejecutar shell | Prohibir `useEffect` en `src/`/`app/`; bloquear `npm`/`npx`/`package-lock.json`; impedir `git --no-verify` |
| **Reglas de Reviewer** | Secciones en `AGENTS.md` (base + stacks) | **Semántica y contexto**: auth fail-closed, rate limits en admin, secretos solo en el proveedor, diseño de paginación SQL | `stacks/node/AGENTS.md` (seguridad y cadena de suministro que no es un solo grep) |

Los hooks **no sustituyen** al Reviewer en seguridad de negocio: un handler puede ser sintácticamente válido y aun así violar fail-closed o filtrar secretos. Ambas capas cuentan para la puerta de entrega descrita en [base/AGENTS.md](base/AGENTS.md).

### Flujo de trabajo (gates y Gitflow)

```text
Gate 1 — Alcance
    Acuerdo explícito de qué se cambia (código, hooks, solo documentación, etc.)
        │
        ▼
Ejecución
    Rama de trabajo desde develop · harness aplicado · implementación
        │
        ▼
Puerta de entrega (local + hooks Cursor)
    preToolUse/postToolUse sin denegaciones · lint/build/typecheck en 0 errores · pre-commit si hay .githooks
        │
        ▼
PR → develop
    CI + revisión humana/agente (Gate 2 — Reviewer: AGENTS.md, seguridad, diseño)
        │
        ▼
develop  ──►  Preview Deployment (Vercel)  ──►  pruebas manuales
        │
        ▼
PR develop → main  ──►  producción (Vercel)
```

**Ramas** (`main` = producción, `develop` = integración con preview): trabajo en `feature/*`, `fix/*` o `cursor/*` desde **`develop`**; PRs de features con base **`develop`**, no `main` (salvo hotfixes críticos acordados). Detalle completo en [base/AGENTS.md](base/AGENTS.md#gitflow-oficial--software-factory-v1).

---

## Árbol del repositorio

```text
agent-harness/
├── README.md
├── base/
│   └── AGENTS.md
├── stacks/
│   ├── react/          # hooks deterministas: useEffect, shell bypass, anti-npm, ESLint, pnpm
│   ├── node/           # hook anti-npm + AGENTS.md (Reviewer seguridad)
│   ├── postgres/       # AGENTS.md; hooks reservados (.cursor/hooks/.gitkeep)
│   ├── python/         # roadmap (README)
│   └── java/           # roadmap (README; regla findAll documentada)
├── .github/workflows/ci.yml
└── scripts/
    └── apply-harness.sh
```

Hooks y plantillas concretas por stack:

| Stack | `.cursor/hooks.json` | Scripts en `.cursor/hooks/` | Otros artefactos |
|-------|----------------------|----------------------------|------------------|
| **react** | Sí | `block-shell-bypass.sh`, `block-use-effect.sh`, `block-npm.sh`, `post-edit-lint.sh` | `eslint.config.js`, `.githooks/`, `.github/workflows/ci.yml`, `pnpm-workspace.yaml`, `.npmrc` |
| **node** | Sí | `block-npm.sh` | `pnpm-workspace.yaml`, `.npmrc` |
| **postgres** | No (reservado) | `.gitkeep` | `AGENTS.md` |
| **python** | No | — | `README.md` |
| **java** | No | — | `README.md` |

---

## Decisiones de ingeniería por tecnología

### React (`stacks/react/`)

**Problema:** `useEffect` y `useLayoutEffect` en UI de producto suelen esconder estado derivado mal modelado, efectos en cascada, condiciones de carrera con datos async y código difícil de razonar en revisión.

**Política:** prohibidos en `src/` y `app/` (`.ts`, `.tsx`, `.js`, `.jsx`, `.mjs`, `.cjs`). Patrones preferidos: valores derivados en render, handlers (`onClick`, `onSubmit`), datos vía librerías declarativas o APIs del framework (loaders, Server Components), CSS en lugar de sincronizar DOM con efectos.

**Capas deterministas (defensa en profundidad):**

1. **`preToolUse` — `block-use-effect.sh`:** deniega Write/Edit/StrReplace que introduzcan efectos en rutas de producto; protege también zonas del harness (`.cursor/`, `eslint.config.js`, workflows).
2. **`beforeShellExecution` — `block-shell-bypass.sh`:** impide editar `src/`/`app/` por `sed`, redirecciones, `tee`, etc., y bloquea `git --no-verify` / cambiar `core.hooksPath`.
3. **`preToolUse` + `beforeShellExecution` — `block-npm.sh`:** ver cadena de suministro más abajo.
4. **`postToolUse` — `post-edit-lint.sh`:** ESLint puntual (o contexto útil sin `node_modules`).
5. **`eslint.config.js`:** `no-restricted-imports` y `no-restricted-syntax` alineados con el hook.
6. **`.githooks/pre-commit` / `pre-push`:** `pnpm run lint` y `pnpm run build`.

Detalle: [stacks/react/AGENTS.md](stacks/react/AGENTS.md), [stacks/react/README.md](stacks/react/README.md).

### Node y React — cadena de suministro (`stacks/node/`, `stacks/react/`)

**Riesgo:** `npm`/`npx` facilitan ejecución de scripts de lifecycle en dependencias transitivas (incidentes de supply-chain), lockfiles heterogéneos (`package-lock.json` vs `pnpm-lock.yaml`) y installs sin política de “edad” de paquetes.

**Política determinista:** `block-npm.sh` (fail-closed) en `beforeShellExecution` y `preToolUse`:

- Deniega invocaciones reales de `npm` y `npx` (incl. rutas absolutas, pipelines `&&` / `|`, subshells).
- Deniega crear o editar `package-lock.json`.
- JSON vacío/malformado o ausencia de `node`/`python3` → **deny** (nunca allow por defecto en esta política).
- Permite `pnpm`, `pnpm dlx`, `pnpm run`.

**Estandarización pnpm v10+** (plantillas copiadas si el destino no las tiene):

- [`stacks/react/pnpm-workspace.yaml`](stacks/react/pnpm-workspace.yaml) / [`stacks/node/pnpm-workspace.yaml`](stacks/node/pnpm-workspace.yaml): `minimumReleaseAge: 1440` (24 h antes de instalar una versión nueva), `onlyBuiltDependencies: []` (lifecycle de dependencias bloqueado hasta auditoría explícita), `strictDepBuilds`, `ignoreScripts: true` en install.
- [`.npmrc`](stacks/react/.npmrc) del stack: refuerzo de política de scripts y engines.

**Regla Reviewer** (no hook): verificar `pnpm-lock.yaml`, `"packageManager": "pnpm@…"` en `package.json`, lista `onlyBuiltDependencies` revisada y `minimumReleaseAge` en proyectos nuevos o migrados.

### Node — seguridad en capa Reviewer (`stacks/node/`)

Estas políticas viven en [stacks/node/AGENTS.md](stacks/node/AGENTS.md) y se validan en **implementación + Gate 2 (PR)**, no con un grep universal (evita falsos positivos y captura diseño del handler):

| Tema | Qué exige el Reviewer |
|------|------------------------|
| **Auth fail-closed** | Sin contraseñas, PINs ni tokens por defecto en producción (`?? 'dev'`, `|| 'changeme'`). Rutas admin/autenticadas deben responder **503/401** si falta secreto válido, sin “modo abierto”. |
| **Rate limiting** | No solo en `POST` públicos: también en rutas **autenticadas/admin** (`GET`, `PATCH`, …). Exceso → **429** + **`Retry-After`** cuando aplique. |
| **Secretos y `.env`** | Cero secretos reales en Git; `.gitignore` de `.env` / `.env.*`; solo `.env.example` con placeholders vacíos; secretos en Vercel u otro vault. |
| **Comparación de tokens** | `crypto.timingSafeEqual` (u equivalente) en secretos; timeouts en `fetch` saliente; validación de esquema antes de negocio. |

El hook `block-npm.sh` cubre **solo** la parte mecánica npm/npx/lockfile. Más contexto: [stacks/node/README.md](stacks/node/README.md).

### Java — paginación en base de datos (`stacks/java/`)

**Estado actual:** solo documentación y roadmap; no hay hooks ni `AGENTS.md` en el stack. La regla acordada está en [stacks/java/README.md](stacks/java/README.md).

**Idea de diseño:** prohibir `findAll()` sin argumentos (carga tabla completa en heap); exigir paginación en el SGBD (`Pageable`, `LIMIT`/`OFFSET`) y, para escalar, **keyset pagination** con **índices** acordes al orden/filtro de la consulta.

### Fusión multi-stack — `scripts/apply-harness.sh`

Un solo comando aplica varios stacks y deja un proyecto coherente:

```bash
./scripts/apply-harness.sh react node postgres /ruta/al/proyecto
```

**`AGENTS.md`:** concatena `base/AGENTS.md` + cada `stacks/<stack>/AGENTS.md` en el **orden de los argumentos**, separados por `---`.

**Artefactos:** por cada stack, copia hooks (scripts), `eslint.config.js`, `.githooks/`, workflows CI y plantillas `pnpm-workspace.yaml` / `.npmrc` **solo si el destino aún no las tiene** (`copy_if_missing`).

**Fusión de `.cursor/hooks.json` (determinista, sin pérdida ni duplicados):**

1. Si el destino ya tenía `hooks.json`, esa copia es la **primera fuente**.
2. Se añaden los `hooks.json` de cada stack en orden.
3. `merge_hooks_json` (Node o Python) une eventos (`beforeShellExecution`, `preToolUse`, `postToolUse`, …); dentro de cada evento deduplica entradas por clave `command::matcher`.
4. Versión del JSON fusionado = máximo `version` entre fuentes.

Así `react node` conserva `block-use-effect.sh` y `block-shell-bypass.sh` **y** registra `block-npm.sh` una sola vez. Si el destino no es Git, el script indica cómo fijar `core.hooksPath` después.

### Tabla de estado honesta

| Stack | Hooks deterministas activos hoy | Documentación / Reviewer |
|-------|--------------------------------|---------------------------|
| **react** | `useEffect`, bypass shell, anti-npm, ESLint post-edición, git hooks, CI plantilla | `AGENTS.md`, README |
| **node** | anti-npm (`block-npm.sh`) | `AGENTS.md` (seguridad, validación, TS), README |
| **postgres** | Reservado (`.cursor/hooks/.gitkeep`) | `AGENTS.md` (SQL parametrizado, `LIMIT`, migraciones, serverless) |
| **python** | Roadmap | `README.md` |
| **java** | Roadmap | `README.md` (`findAll`, paginación keyset) |

---

## Hooks de Cursor (referencia)

| Evento | Scripts típicos (stack react; node añade anti-npm) |
|--------|-----------------------------------------------------|
| **beforeShellExecution** | `block-shell-bypass.sh`, `block-npm.sh` |
| **preToolUse** | `block-use-effect.sh`, `block-npm.sh` (matcher Write\|Edit\|StrReplace\|MultiEdit) |
| **postToolUse** | `post-edit-lint.sh` (mismo matcher) |

Política **fail-closed** en rutas sensibles: entrada JSON inválida o entorno sin `node`/`python3` donde el script lo exige → `permission: deny`.

Puerta de entrega del proyecto destino: hooks sin denegaciones pendientes + lint/build (+ typecheck/tests según stack) en **0 errores**; ver [base/AGENTS.md](base/AGENTS.md#puerta-obligatoria-de-entrega).

---

## Guía rápida — adoptar el harness

Desde la raíz de **este** repositorio:

```bash
# Solo frontend React
./scripts/apply-harness.sh react ../mi-app

# Fullstack (reglas + fusión de hooks)
./scripts/apply-harness.sh react node postgres ../mi-fullstack
```

Tras aplicar: instalar dependencias con **pnpm**, definir scripts `lint`/`build`/`typecheck` si faltan, y revisar el `AGENTS.md` generado. Si el destino es Git, el script configura `git config core.hooksPath .githooks`.

---

## Caso de estudio: Bruma & Pétalo

Proyecto real construido con este harness: repositorio privado [`HeribertoSanchez93/bruma-petalo-landing`](https://github.com/HeribertoSanchez93/bruma-petalo-landing) (preview público en Vercel). Marca ficticia de mascarillas — piloto **Software Factory V1**.

| Capa | Implementación |
|------|----------------|
| **Frontend** | React 19 + TypeScript + Vite; landing, formulario de leads, chat calificador determinista, panel `/admin` sin `useEffect` (navegación con estado + `history.pushState`). Cercas importadas vía `apply-harness.sh` (`AGENTS.md`, ESLint, `.cursor/hooks/`, `.githooks/`, CI). |
| **API** | Vercel Functions (Node): `POST/GET/PATCH` de leads, `POST /api/chat`; librerías en `api/_lib/` (`storage`, `auth`, `rateLimit`, `validation`, `webhook`, `http`). |
| **Datos** | Postgres vía `pg` y SQL parametrizado cuando hay `DATABASE_URL`; modo demo en `/tmp` si no (efímero en serverless — reglas postgres del harness aplican al diseño). |
| **Hardening `/admin`** | JWT **HS256** verificado con `jose` (`algorithms: ['HS256']` fijado); claims acotados (`iss`, `aud`, `role`, `sub`, `jti`, `iat`, `exp`); **fail-closed** si `ADMIN_TOKEN` no está definido (503 en admin). Rate limit por IP en rutas sensibles (429 + `Retry-After`). El Bearer **no** es el secreto en claro: el secreto solo firma/verifica. |
| **CLI local** | Tokens de admin emitidos por el CLI [`generadorTokensLandingPage`](https://github.com/HeribertoSanchez93/generadorTokensLandingPage) (mismo `ADMIN_TOKEN` en entorno local o Vercel, nunca commiteado). |

Ilustra la separación de capas de este repo: **hooks** frenan `useEffect` y bypass en el frontend; **Reviewer node** exige fail-closed, 429 en admin y secretos fuera de Git — reflejado en la API de leads y en el contrato JWT del panel.

---

## CI/CD de agent-harness

[`.github/workflows/ci.yml`](.github/workflows/ci.yml) en cada push/PR:

- `bash -n` en todos los `.sh` y `.githooks/`.
- Pruebas de `block-use-effect.sh`, `block-shell-bypass.sh`, `block-npm.sh`, `post-edit-lint.sh`.
- `apply-harness.sh` sobre repos temporales (`react` solo; `node` solo; `react node postgres`) comprobando fusión de `hooks.json` y `core.hooksPath`.

Los proyectos que reciben el stack React copian [`stacks/react/.github/workflows/ci.yml`](stacks/react/.github/workflows/ci.yml) (`pnpm install --frozen-lockfile`, lint, build).

---

## Contribuir

- Reglas **universales** → solo [base/AGENTS.md](base/AGENTS.md).
- Reglas y hooks **por tecnología** → `stacks/<stack>/` (hooks deterministas + `AGENTS.md`).
- Nuevos hooks: mantener fail-closed, añadir pruebas en CI del harness, documentar en el README del stack y aquí si cambia el mapa global.