# agent-harness

**agent-harness** es la fuente única de **reglas** y **hooks deterministas** que se aplican por tecnología (*stack*) a proyectos nuevos o existentes. El objetivo es que agentes de IA (Cloud Agents, Cursor, etc.) y humanos compartan las mismas cercas: lo que no debe entrar al repositorio se bloquea de forma **mecánica** cuando es sintácticamente detectable; lo que exige criterio de diseño se audita como **reglas de Reviewer** en `AGENTS.md`.

Documentación por stack: [react](stacks/react/README.md) · [node](stacks/node/README.md) · [postgres](stacks/postgres/README.md) · [java](stacks/java/README.md). Reglas universales: [base/AGENTS.md](base/AGENTS.md).

## Cómo se orquesta Software Factory V1

Orquestación de extremo a extremo: quién decide, cómo ejecuta un Cloud Agent en V1, cuándo abrir paralelismo y qué papel tiene el humano en los gates. El detalle de reglas para agentes vive en [base/AGENTS.md](base/AGENTS.md#orquestación-v1--1-cloud-agent-secuencial).

### Rol del Orquestador (Chief of Staff / Orquestador)

El Orquestador es el punto de entrada humano-asistido de la fábrica (por ejemplo, una conversación coordinada en Grok Build / Cursor). Recibe la petición del usuario, **define alcance y riesgo (Gate 1)**, elige el **Tier de modelo** adecuado para cada tarea y **aplica el harness** (`apply-harness.sh` + stacks) en el repositorio destino antes de delegar la ejecución a un Cloud Agent.

### Ejecución V1 — un Cloud Agent secuencial por MVP

En **V1** no se asume un enjambre de agentes dentro de un mismo MVP: un Cloud Agent **no** lanza subagentes en paralelo salvo que el Orquestador abra frentes separados (ver más abajo). Un solo Cloud Agent recorre el ciclo completo de forma **secuencial**, con **pasadas internas** explícitas:

1. **Implementación** — código y docs gobernados por hooks deterministas **fail-closed** (`preToolUse`, `beforeShellExecution`, `postToolUse`) y por [base/AGENTS.md](base/AGENTS.md) + stacks activos.
2. **Tester** — verificación real en el proyecto: `lint`, `build`, `typecheck` y tests del stack con **0 errores** (misma filosofía que la [puerta obligatoria de entrega](base/AGENTS.md#puerta-obligatoria-de-entrega)).
3. **Reviewer** — auditoría semántica contra `AGENTS.md`: seguridad fail-closed, rate limiting (incl. admin), secretos fuera del repo, paginación SQL, cadena de suministro pnpm, etc.

Si una pasada falla, el agente corrige y repite antes de abrir o actualizar el PR.

### Cuándo sí se abre paralelismo (FinOps / cuota)

| Modo | Límite | Cuándo |
|------|--------|--------|
| **Por defecto** | **1 hilo secuencial** | Casi todo el trabajo diario y cada MVP V1 |
| **`swarm` / `zerg` / mesa de directores** | **Máximo 3** frentes en paralelo | Arquitectura compleja con perspectivas contrastantes, o frentes **grandes e independientes** entre sí; cada frente lo lanza el **Orquestador** como Cloud Agent (o subagente) **separado**, no el agente del MVP por dentro |
| **`mega swarm`** | **Tope absoluto 4** | Solo con **confirmación explícita previa** del usuario |
| **`deep think` / auditorías** | **2–3 pasadas** enfocadas | Revisiones profundas; sin bucles infinitos de “una pasada más” |

Misma política documentada para agentes en [base/AGENTS.md — Tope de subagentes](base/AGENTS.md#tope-de-subagentes-y-pasadas).

### Matriz de modelos (4 Tiers — FinOps)

El Orquestador asigna el Tier en **Gate 1**; el Cloud Agent no debe usar el modelo más caro por defecto.

| Tier | Cuándo | Modelo y esfuerzo |
|------|--------|-------------------|
| **1 — Arquitectura / análisis complejo** | Diseño de sistemas, migraciones grandes, decisiones irreversibles, varios dominios | `grok-4.7` con `reasoning_effort: "high"`; `xhigh` **solo** si el usuario lo pide explícitamente |
| **2 — Código sensible** | Auth, seguridad, concurrencia, N+1, memoria, datos críticos | `grok-4.7` con `reasoning_effort: "medium"` o `"high"` (en casos límite, `grok-4.6` con `effort: "high"` como en [matriz base](base/AGENTS.md#matriz-de-modelos-4-niveles--ahorro-de-tokens-en-cloud-agents)) |
| **3 — Boilerplate y producto habitual** | CRUD, UI estándar, landings, formularios simples | `grok-4.7` `low`, `grok-4.6` `low`/`medium`, o `composer-2.5` |
| **4 — Documentación y trivias** | README, typos, renombrados mecánicos | `grok-4.5` `low`, `composer-2.5`, o `claude-haiku-5-5` / `gemini-3.8-flash` `low` |

### Gates humanos y defensa sin GitHub Rulesets de pago

| Gate | Momento | Humano | Defensa técnica (fail-closed) |
|------|---------|--------|-------------------------------|
| **Gate 1** | Antes de ejecutar | Aprueba **alcance** (qué se toca: código, hooks, solo docs, etc.) y **Tier** de modelo | Acuerdo explícito; el Orquestador no dispara trabajo fuera de ese alcance |
| **Gate 2** | Antes de **merge** de PRs | **Solo el humano** mergea (`feature/*` → `develop`, luego `develop` → `main` tras preview) | Hooks Cursor (`preToolUse`, `beforeShellExecution`), `.githooks/` (bloqueo de `--no-verify` vía shell), **GitHub Actions CI** en el PR — en lugar de depender de GitHub Rulesets de pago |

Los agentes preparan PRs y corrigen CI; **no** deben mergear a `main` ni saltarse el preview de `develop` salvo hotfix crítico acordado.

### Flujo extremo a extremo (diagrama)

Vista operativa de un vistazo (renderizador Mermaid de GitHub):

```mermaid
flowchart TD
  U["Usuario"]
  O["Orquestador<br/>harness en repo destino"]
  G1{"Gate 1<br/>alcance + Tier 1-4"}

  U -->|"petición"| O
  O -->|"propone alcance + Tier"| G1
  G1 -->|"usuario ajusta"| O
  G1 -->|"usuario aprueba"| O

  O -->|"V1: 1 Cloud Agent"| IN_CA["Entrada Cloud Agent<br/>AGENTS.md + hooks fail-closed"]

  subgraph CA["V1 — pasadas secuenciales (1 Cloud Agent)"]
    direction TB
    IN_CA --> RES["Research / Arquitectura<br/>Tier 1-2 cuando aplica"]
    RES --> DEV["Developer · Frontend / Backend<br/>Tier 2-3 · hooks fail-closed"]
    DEV --> TST["Tester<br/>lint · build · typecheck · tests = 0 errores"]
    TST -->|"OK"| REV["Reviewer<br/>auditoría semántica AGENTS.md"]
    TST -->|"falla"| DEV
    REV -->|"hallazgos"| DEV
    REV -->|"OK"| DEL["PR · reporte · puerta de entrega"]
  end

  DEL -->|"resultados"| O

  PAR["Agentes independientes<br/>(hasta 3 en paralelo — V2 / Mesa de Directores)"]
  O -.->|"alternativa paralela"| PAR
  PAR -.->|"resultados"| O

  O -->|"valida y resume"| G2{"Gate 2 humano + CI"}

  G2 --> U
  U -->|"merge feature → develop"| DEV_BR["rama develop"]
  G2 -->|"pide cambios"| O
  DEV_BR --> PREV["Preview Vercel develop"]
  PREV -->|"feedback preview"| O
  PREV -->|"validación OK"| PRMAIN["PR develop → main"]
  U -->|"merge a producción"| PRMAIN
  PRMAIN --> PROD["Producción Vercel"]
```

Vista compacta en texto (misma secuencia que arriba):

```text
Usuario ↔ Orquestador (Gate 1) → 1 Cloud Agent V1 (Research → Developer → Tester ⇄ Reviewer) → Orquestador
  → Gate 2 + CI + Preview → develop → main → Producción  |  feedback humano/preview → Orquestador
  Opcional: Orquestador → hasta 3 Cloud Agents en paralelo → resultados → Orquestador
```

---

## Filosofía — Software Factory V1

### Dos capas de enforcement

| Capa | Mecanismo | Qué cubre | Ejemplo en este repo |
|------|-----------|-----------|----------------------|
| **Hooks deterministas (fail-closed)** | `.cursor/hooks.json` + scripts en `.cursor/hooks/`, ESLint, `.githooks/`, CI | Patrones **sintácticos y mecánicos** antes de persistir cambios o ejecutar shell | Prohibir `useEffect` en `src/`/`app/`; bloquear `npm`/`npx`/`package-lock.json`; impedir `git --no-verify`; no pisar `eslint.config.*` / `.eslintrc*` |
| **Reglas de Reviewer** | Secciones en `AGENTS.md` (base + stacks) | **Semántica y contexto**: auth fail-closed, rate limits en admin, secretos solo en el proveedor, diseño de paginación SQL | `stacks/node/AGENTS.md` (seguridad y cadena de suministro que no es un solo grep) |

Los hooks **no sustituyen** al Reviewer en seguridad de negocio: un handler puede ser sintácticamente válido y aun así violar fail-closed o filtrar secretos. Ambas capas cuentan para la puerta de entrega descrita en [base/AGENTS.md](base/AGENTS.md).

### Flujo de trabajo (gates y Gitflow)

Resumen operativo alineado con [Cómo se orquesta Software Factory V1](#cómo-se-orquesta-software-factory-v1): Gate 1 (alcance + Tier) → Cloud Agent secuencial (Implementación → Tester → Reviewer) → PR a `develop` → preview → PR a `main`.

**Ramas** (`main` = producción, `develop` = integración con preview): trabajo en `feature/*`, `fix/*` o `cursor/*` desde **`develop`**; PRs de features con base **`develop`**, no `main` (salvo hotfixes críticos acordados). Detalle completo en [base/AGENTS.md](base/AGENTS.md#gitflow-oficial--software-factory-v1).

---

## Árbol del repositorio

```text
agent-harness/
├── README.md
├── base/
│   └── AGENTS.md
├── stacks/
│   ├── react/          # hooks deterministas: useEffect, shell bypass, anti-npm, anti-pisado ESLint, ESLint, pnpm
│   ├── node/           # hooks anti-npm + anti-pisado ESLint + AGENTS.md (Reviewer seguridad)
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
| **react** | Sí | `block-shell-bypass.sh`, `block-use-effect.sh`, `block-npm.sh`, `block-eslint-config-edit.sh`, `post-edit-lint.sh` | `eslint.config.js`, `.githooks/`, `.github/workflows/ci.yml` (push/PR en `develop` y `main`), `pnpm-workspace.yaml`, `.npmrc` |
| **node** | Sí | `block-npm.sh`, `block-eslint-config-edit.sh` | `pnpm-workspace.yaml`, `.npmrc` |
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
2. **`beforeShellExecution` — `block-shell-bypass.sh`:** impide editar `src/`/`app/` por `sed`, redirecciones, `tee`, etc., bloquea sobrescribir o borrar `eslint.config.*` / `.eslintrc*` por shell, y bloquea `git --no-verify` / cambiar `core.hooksPath`.
3. **`preToolUse` + `beforeShellExecution` — `block-npm.sh`:** ver cadena de suministro más abajo.
4. **`preToolUse` + `beforeShellExecution` — `block-eslint-config-edit.sh`:** ver anti-pisado de ESLint más abajo.
5. **`postToolUse` — `post-edit-lint.sh`:** ESLint puntual (o contexto útil sin `node_modules`).
6. **`eslint.config.js`:** `no-restricted-imports` y `no-restricted-syntax` alineados con el hook.
7. **`.githooks/pre-commit` / `pre-push`:** `pnpm run lint` y `pnpm run build`.
8. **CI** (`.github/workflows/ci.yml`): dispara en `push` y `pull_request` sobre `develop` y `main`; ver más abajo.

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

### React y Node — anti-pisado de configuración ESLint (`stacks/react/`, `stacks/node/`)

**Problema:** un agente o un script puede debilitar, desactivar o **pisar** las reglas del linter del proyecto para “hacer pasar” el check, o romper un `eslint.config.*` / `.eslintrc*` personalizado. Eso se detectó al sincronizar **Bruma & Pétalo**: `apply-harness.sh` copiaba `eslint.config.js` a ciegas y las herramientas de edición podían reescribir la config del linter.

**Política determinista:** `block-eslint-config-edit.sh` (fail-closed) en `preToolUse` (`Write|Edit|StrReplace|MultiEdit`) y `beforeShellExecution`, en **ambos** stacks:

- Deniega crear, editar, sobrescribir o borrar `eslint.config.js`, `eslint.config.mjs`, `eslint.config.cjs`, `eslint.config.ts`, `.eslintrc`, `.eslintrc.js`, `.eslintrc.cjs`, `.eslintrc.json`, `.eslintrc.yml` y `.eslintrc.yaml`.
- JSON vacío o malformado, o ausencia de `node`/`python3` → **deny**.
- En React, `block-shell-bypass.sh` refuerza el mismo cierre: no se puede pisar ni borrar esa config vía `sed`, redirecciones, `tee`, `rm`, `cp`, etc.
- `apply-harness.sh` **conserva** un `eslint.config.*` / `.eslintrc*` ya presente en el destino y muestra un aviso; solo copia la plantilla del stack si el repo aún no tiene config. `--force-eslint-config` fuerza la copia cuando el equipo lo pide de forma explícita.

Así el linter sigue siendo la cerca del proyecto (prohibición de `useEffect` en React, reglas propias en Node) y no un archivo que el agente pueda vaciar para obtener un lint en verde.

### CI/CD — disparo en `develop` y `main`

**Problema:** si el workflow de CI solo corre en `main`, los PRs de features que entran a `develop` (Gitflow oficial: `feature` → `develop` → Preview → `main`) pueden fusionarse **sin** lint/build en la rama de integración.

**Política:** las plantillas de GitHub Actions del harness (`.github/workflows/ci.yml` y `stacks/react/.github/workflows/ci.yml`) disparan en `push` y `pull_request` sobre **`develop` y `main`** (`branches: [develop, main]`). El workflow de React mantiene **pnpm** obligatorio (`pnpm/action-setup`, `pnpm install --frozen-lockfile`, `pnpm run lint`, `pnpm run build`) y ejecuta `typecheck`, `test:api` o `test` solo si el `package.json` los define.

### Java — paginación en base de datos (`stacks/java/`)

**Estado actual:** solo documentación y roadmap; no hay hooks ni `AGENTS.md` en el stack. La regla acordada está en [stacks/java/README.md](stacks/java/README.md).

**Idea de diseño:** prohibir `findAll()` sin argumentos (carga tabla completa en heap); exigir paginación en el SGBD (`Pageable`, `LIMIT`/`OFFSET`) y, para escalar, **keyset pagination** con **índices** acordes al orden/filtro de la consulta.

### Fusión multi-stack — `scripts/apply-harness.sh`

Un solo comando aplica varios stacks y deja un proyecto coherente:

```bash
./scripts/apply-harness.sh react node postgres /ruta/al/proyecto
```

**`AGENTS.md`:** concatena `base/AGENTS.md` + cada `stacks/<stack>/AGENTS.md` en el **orden de los argumentos**, separados por `---`.

**Artefactos:** por cada stack, copia hooks (scripts), `.githooks/`, workflows CI y plantillas `pnpm-workspace.yaml` / `.npmrc` **solo si el destino aún no las tiene** (`copy_if_missing`). Si el destino **ya tiene** `eslint.config.*` o `.eslintrc*`, se **conserva** esa config y se muestra un aviso; la plantilla `eslint.config.js` del stack solo se copia cuando no hay ninguna. `--force-eslint-config` sobrescribe a propósito.

**Fusión de `.cursor/hooks.json` (determinista, sin pérdida ni duplicados):**

1. Si el destino ya tenía `hooks.json`, esa copia es la **primera fuente**.
2. Se añaden los `hooks.json` de cada stack en orden.
3. `merge_hooks_json` (Node o Python) une eventos (`beforeShellExecution`, `preToolUse`, `postToolUse`, …); dentro de cada evento deduplica entradas por clave `command::matcher`.
4. Versión del JSON fusionado = máximo `version` entre fuentes.

Así `react node` conserva `block-use-effect.sh` y `block-shell-bypass.sh` **y** registra `block-npm.sh` y `block-eslint-config-edit.sh` una sola vez por evento. Si el destino no es Git, el script indica cómo fijar `core.hooksPath` después.

### Tabla de estado honesta

| Stack | Hooks deterministas activos hoy | Documentación / Reviewer |
|-------|--------------------------------|---------------------------|
| **react** | `useEffect`, bypass shell, anti-npm, anti-pisado ESLint, ESLint post-edición, git hooks, CI plantilla (`develop` + `main`) | `AGENTS.md`, README |
| **node** | anti-npm (`block-npm.sh`), anti-pisado ESLint (`block-eslint-config-edit.sh`) | `AGENTS.md` (seguridad, validación, TS), README |
| **postgres** | Reservado (`.cursor/hooks/.gitkeep`) | `AGENTS.md` (SQL parametrizado, `LIMIT`, migraciones, serverless) |
| **python** | Roadmap | `README.md` |
| **java** | Roadmap | `README.md` (`findAll`, paginación keyset) |

---

## Hooks de Cursor (referencia)

| Evento | Scripts típicos (stack react; node añade anti-npm) |
|--------|-----------------------------------------------------|
| **beforeShellExecution** | `block-shell-bypass.sh`, `block-npm.sh`, `block-eslint-config-edit.sh` |
| **preToolUse** | `block-use-effect.sh`, `block-npm.sh`, `block-eslint-config-edit.sh` (matcher Write\|Edit\|StrReplace\|MultiEdit) |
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

[`.github/workflows/ci.yml`](.github/workflows/ci.yml) en `push` y `pull_request` sobre **`develop` y `main`**:

- `bash -n` en todos los `.sh` y `.githooks/`.
- Pruebas de `block-use-effect.sh`, `block-shell-bypass.sh`, `block-npm.sh`, `block-eslint-config-edit.sh`, `post-edit-lint.sh`.
- `apply-harness.sh` sobre repos temporales (`react` solo; `node` solo; `react node postgres`) comprobando fusión de `hooks.json`, `core.hooksPath` y **conservación** de un `eslint.config.js` ya existente.

Los proyectos que reciben el stack React copian [`stacks/react/.github/workflows/ci.yml`](stacks/react/.github/workflows/ci.yml) (`pnpm install --frozen-lockfile`, lint, build; `typecheck` / `test:api` / `test` si existen) con el mismo disparo en `develop` y `main`.

---

## Contribuir

- Reglas **universales** → solo [base/AGENTS.md](base/AGENTS.md).
- Reglas y hooks **por tecnología** → `stacks/<stack>/` (hooks deterministas + `AGENTS.md`).
- Nuevos hooks: mantener fail-closed, añadir pruebas en CI del harness, documentar en el README del stack y aquí si cambia el mapa global.