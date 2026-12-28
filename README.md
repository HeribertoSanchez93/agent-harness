# agent-harness

**agent-harness** es la fuente única de **reglas** y **hooks deterministas** que se aplican por tecnología (*stack*) a proyectos nuevos o existentes. El objetivo es que agentes de IA (Cloud Agents, Cursor, etc.) y humanos compartan las mismas cercas: lo que no debe entrar al repositorio se bloquea de forma **mecánica** cuando es sintácticamente detectable; lo que exige criterio de diseño se audita como **reglas de Reviewer** en `AGENTS.md`.

Reglas universales: [base/AGENTS.md](base/AGENTS.md). Las **decisiones de ingeniería por tecnología** viven en cada stack (tabla siguiente), no en este índice.

## Cómo se orquesta Software Factory V1

Orquestación de extremo a extremo: quién decide, cómo ejecuta un Cloud Agent en V1, cuándo abrir paralelismo y qué papel tiene el humano en los gates. El detalle de reglas para agentes vive en [base/AGENTS.md](base/AGENTS.md#orquestación-v1--1-cloud-agent-secuencial).

### Rol del Orquestador (Chief of Staff / Orquestador)

El Orquestador es el punto de entrada humano-asistido de la fábrica (por ejemplo, una conversación coordinada en Grok Build / Cursor). Recibe la petición del usuario, **define alcance y riesgo (Gate 1)**, elige el **Tier de modelo** adecuado para cada tarea y **aplica el harness** (`harness apply` + stacks) en el repositorio destino antes de delegar la ejecución a un Cloud Agent.

### Ejecución V1 — un Cloud Agent secuencial por MVP

En **V1** el agente principal de la entrega **hace de orquestador**. No lanza `harness-orchestrator` como subagente: eso anidaría niveles. Implementa y, con un commit, lanza dos subagentes **obligatorios**, uno tras otro y nunca en paralelo:

1. **Implementación** — código y docs gobernados por hooks deterministas **fail-closed** (`preToolUse`, `beforeShellExecution`, `postToolUse`) y por [base/AGENTS.md](base/AGENTS.md) + stacks activos.
2. **Tester** — el agente principal lanza `harness-tester` con el alcance, el commit y lo que necesite (arranca sin contexto). Verificación real: `lint`, `build`, `typecheck` y tests del stack con **0 errores**. En React, un cambio de interfaz se prueba además con Playwright en un navegador real, desde la terminal.
3. **Reviewer** — solo si el Tester aprueba, lanza `harness-reviewer`. Auditoría semántica contra `AGENTS.md`: seguridad fail-closed, rate limiting (incl. admin), secretos fuera del repo, paginación SQL, cadena de suministro pnpm, etc. Usa nivel 2 solo si el cambio toca API, autenticación o datos; si no, hereda el nivel de Gate 1.

Esos dos subagentes son la excepción a no lanzar subagentes. Si un rol no se puede lanzar, se reporta: no se sustituye en silencio. Si una pasada falla, el agente corrige y repite antes de abrir o actualizar el PR.

### Cuándo sí se abre paralelismo (FinOps / cuota)

| Modo | Límite | Cuándo |
|------|--------|--------|
| **Por defecto** | **1 hilo secuencial** | Casi todo el trabajo diario y cada MVP V1 |
| **Frentes en paralelo** | **Máximo 3** frentes en paralelo | Arquitectura compleja con perspectivas contrastantes, o frentes **grandes e independientes** entre sí; cada frente lo lanza el **Orquestador** como Cloud Agent (o subagente) **separado**, no el agente del MVP por dentro |
| **Un cuarto frente** | **Tope absoluto 4** | Solo con **confirmación explícita previa** del usuario |
| **Auditorías** | **2–3 pasadas** enfocadas | Revisiones profundas; sin bucles infinitos de “una pasada más” |

Misma política documentada para agentes en [base/AGENTS.md — Tope de subagentes](base/AGENTS.md#tope-de-subagentes-y-pasadas).

### Niveles de modelo (4 niveles — FinOps)

El Orquestador asigna el nivel en **Gate 1**; no se usa el modelo más caro por defecto. Las reglas (`base/AGENTS.md`) definen los cuatro niveles sin nombrar proveedor:

| Nivel | Cuándo | Esfuerzo |
|-------|--------|----------|
| **1 — Arquitectura / análisis complejo** | Diseño de sistemas, migraciones grandes, decisiones irreversibles | Alto |
| **2 — Código sensible** | Auth, seguridad, concurrencia, N+1, memoria, datos críticos | Medio o alto |
| **3 — Boilerplate y producto habitual** | CRUD, UI estándar, landings, formularios simples | Bajo o medio |
| **4 — Documentación y trivias** | README, typos, renombrados mecánicos | Bajo |

Qué modelo es cada nivel lo dice un perfil por proveedor, en [Perfiles](#perfiles).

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
    DEV --> TST["Tester<br/>lint · build · typecheck · tests = 0 errores<br/>Playwright si hay cambio de UI"]
    TST -->|"OK"| REV["Reviewer<br/>auditoría semántica AGENTS.md"]
    TST -->|"falla"| DEV
    REV -->|"hallazgos"| DEV
    REV -->|"OK"| DEL["PR · reporte · puerta de entrega"]
  end

  DEL -->|"resultados"| O

  PAR["Agentes independientes<br/>(hasta 3 en paralelo — V2)"]
  O -.->|"alternativa paralela"| PAR
  PAR -.->|"resultados"| O

  O -->|"valida y resume"| G2{"Gate 2 humano + CI"}

  G2 --> U
  U -->|"merge feature → develop"| DEV_BR["rama develop"]
  G2 -->|"pide cambios"| O
  DEV_BR --> PREV["Entorno previo (develop)"]
  PREV -->|"feedback preview"| O
  PREV -->|"validación OK"| PRMAIN["PR develop → main"]
  U -->|"merge a producción"| PRMAIN
  PRMAIN --> PROD["Producción"]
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
│   ├── AGENTS.md
│   ├── review.json          # reglas de revisión de la base
│   └── roles/               # orquestador, tester y reviewer
├── profiles/                # modelos por proveedor y destinos de despliegue
├── stacks/
│   ├── react/
│   ├── node/
│   ├── postgres/
│   ├── python/
│   └── java/
├── cmd/harness/             # comando único en Go: check, apply y review
├── internal/
│   ├── checks/              # la decisión, una sola copia
│   ├── shell/               # qué ejecuta una línea de shell
│   ├── adapters/            # entrada y respuesta por arnés
│   ├── apply/               # instala reglas, roles y hooks en un proyecto
│   └── review/              # comprueba el informe del Reviewer
├── .github/workflows/ci.yml
├── scripts/
│   └── apply-harness.sh
└── tests/
    ├── cases.jsonl          # acción → veredicto esperado
    ├── bypass.jsonl         # fugas conocidas
    ├── conformance_test.go  # ambas tablas contra bash y contra el binario
    ├── parity_test.go       # bash y Go coinciden fuera de las tablas
    ├── scenarios.sh         # apply-harness.sh de extremo a extremo
    └── run.sh               # punto de entrada único
```

---

## Stacks — índice de documentación

Cada fila enlaza al **README del stack** (decisiones de ingeniería, hooks y roadmap) y a su **`AGENTS.md`** cuando existe.

| Stack | Qué cubre (resumen) | Hooks activos hoy | Documentación |
|-------|---------------------|-------------------|---------------|
| **react** | UI sin `useEffect`/`useLayoutEffect`, **pnpm**, anti-bypass shell, anti-pisado ESLint, lint post-edición, CI en `develop`+`main` | `block-use-effect.sh`, `block-shell-bypass.sh`, `block-npm.sh`, `block-eslint-config-edit.sh`, `post-edit-lint.sh` + `.githooks/` | [README](stacks/react/README.md) · [AGENTS.md](stacks/react/AGENTS.md) |
| **node** | APIs Node/TS: **pnpm**, anti-pisado ESLint; seguridad fail-closed, rate limit y secretos en capa **Reviewer** | `block-npm.sh`, `block-eslint-config-edit.sh` | [README](stacks/node/README.md) · [AGENTS.md](stacks/node/AGENTS.md) |
| **postgres** | SQL parametrizado, `LIMIT`, migraciones idempotentes, N+1, pooling serverless (Reviewer); hooks en roadmap | Reservado (`.cursor/hooks/.gitkeep`) | [README](stacks/postgres/README.md) · [AGENTS.md](stacks/postgres/AGENTS.md) |
| **java** | Prohibición de `findAll()` sin args; paginación en SGBD y keyset; hooks/AGENTS en roadmap | Ninguno (solo docs) | [README](stacks/java/README.md) |
| **python** | Roadmap Ruff, mypy y hooks `preToolUse` | Ninguno (solo docs) | [README](stacks/python/README.md) |

Referencia de eventos Cursor (`beforeShellExecution`, `preToolUse`, `postToolUse`) y scripts por stack: [stacks/react/README.md#hooks-de-cursor](stacks/react/README.md#hooks-de-cursor).

---

## Fusión multi-stack — `scripts/apply-harness.sh`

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

Puerta de entrega del proyecto destino: hooks sin denegaciones pendientes + lint/build (+ typecheck/tests según stack) en **0 errores**; ver [base/AGENTS.md](base/AGENTS.md#puerta-obligatoria-de-entrega).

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

## Pruebas y CI de agent-harness

Las pruebas viven en [`tests/`](tests/) y se ejecutan igual en local y en CI:

```bash
bash tests/run.sh   # requiere bash, git, node y go
```

Cada fila de las tablas se ejecuta dos veces: contra los scripts bash que hoy se instalan en los proyectos y contra el binario en Go que los va a reemplazar. Los dos deben dar el mismo veredicto, salvo en las filas marcadas con `legacy`: denegaciones que el binario ya aplica y los scripts, que ya no se corrigen, todavía dejan pasar.

| Archivo | Qué comprueba |
|---------|---------------|
| [`tests/cases.jsonl`](tests/cases.jsonl) | Tabla de casos: cada línea es una acción del agente y el veredicto (`allow` / `deny`) que el hook debe devolver |
| [`tests/parity_test.go`](tests/parity_test.go) | Acciones fuera de las tablas: el binario nunca permite lo que los scripts deniegan, y las diferencias deliberadas quedan marcadas |
| [`tests/bypass.jsonl`](tests/bypass.jsonl) | **Fugas conocidas**: acciones que deberían denegarse y hoy se permiten también en el binario |
| [`tests/scenarios.sh`](tests/scenarios.sh) | `bash -n` en scripts, `post-edit-lint.sh` y `apply-harness.sh` de extremo a extremo (fusión de `hooks.json`, conservación de `eslint.config.js`, `core.hooksPath`) |

### Qué garantizan los hooks y qué no

Filtrar comandos de shell con expresiones regulares no es completo. Las fugas detectadas se registran en `bypass.jsonl` en lugar de ocultarse (por ejemplo un script enviado a `bash` por una tubería, o el nombre del programa guardado en una variable), y `tests/run.sh` imprime en cada ejecución la lista de las que siguen abiertas. Cada fuga registrada debe esperar `deny`, y un mismo `id` no puede aparecer en las dos tablas. La suite falla si una fuga registrada deja de reproducirse, para obligar a moverla a `cases.jsonl` cuando se corrija.

Para añadir un caso: una línea JSON con `id`, `check` (nombre del hook sin `.sh`), `input` (o `raw` para entradas que no son JSON) y `expect`. Las fugas llevan además `leak` con la descripción. Campos opcionales de un caso: `legacy` (`"allow"` cuando los scripts bash todavía permiten lo que el binario deniega) y `productDirs` (carpetas de producto con las que se ejecuta el caso).

| Nivel | Mecanismo | Promesa |
|-------|-----------|---------|
| Garantizado | Lint y build en CI y en `pre-push` | Lo que viola las reglas no llega a la rama protegida |
| Mejor esfuerzo | Hooks del arnés | Corta el error temprano; un comando rebuscado puede evadirlos |

[`.github/workflows/ci.yml`](.github/workflows/ci.yml) ejecuta `bash tests/run.sh` en `push` y `pull_request` sobre **`develop` y `main`**, en Linux, macOS y Windows.

### Pruebas que ejecutan ESLint

[`tests/eslint_template_test.go`](tests/eslint_template_test.go) instala ESLint con pnpm en un proyecto temporal y analiza archivos reales con la plantilla del stack React. Necesitan pnpm y red, así que solo corren con la variable `HARNESS_ESLINT_E2E`:

| Valor | Qué instala | Dónde se usa |
|-------|-------------|--------------|
| `1` | Las versiones fijadas en `pinnedVersions` (ESLint, TypeScript, `@babel/core`, `@babel/eslint-parser`) | El CI de cada `push` y `pull_request` |
| `latest` | La versión más reciente que pnpm acepta de cada paquete: el stack espera 24 horas tras una publicación (`minimumReleaseAge`) | [`.github/workflows/eslint-latest.yml`](.github/workflows/eslint-latest.yml), cada lunes o a mano |
| sin definir o vacía | Nada: las pruebas se saltan | Una ejecución local normal |
| otro valor | Las pruebas fallan: no se elige un modo por un error al escribir | — |

Con las versiones fijadas, una publicación nueva de esos cuatro paquetes no puede poner en rojo un pull request; las pruebas comprueban que la versión instalada es la fijada. La ejecución semanal con las últimas sirve de aviso: si falla, una versión nueva rompe la plantilla, o hay que subir las versiones fijadas. No es un check obligatorio. GitHub solo ejecuta los flujos programados desde la rama por defecto.

Solo se fijan esos cuatro paquetes: sus dependencias se resuelven en cada instalación y una de ellas todavía puede cambiar el resultado. La instalación sigue necesitando el registro. Al subir una versión fijada, debe llevar más de 24 horas publicada, o pnpm la rechaza. GitHub puede desactivar un flujo programado tras 60 días sin actividad en el repositorio.

```bash
HARNESS_ESLINT_E2E=1 bash tests/run.sh        # versiones fijadas
HARNESS_ESLINT_E2E=latest bash tests/run.sh   # últimas versiones
```

### Checks en Go (`harness check`)

La lógica de los cuatro hooks de permiso existe una sola vez, en Go, sin depender de Node ni de Python:

```bash
go build -o harness ./cmd/harness
echo '{"tool_input":{"command":"npm install"}}' | ./harness check pnpm-only --from cursor
# {"permission":"deny","user_message":"...","agent_message":"..."}
```

| Check | Script que reemplaza | Qué impide |
|-------|----------------------|------------|
| `use-effect` | `block-use-effect.sh` | `useEffect` / `useLayoutEffect` en las carpetas de producto; editar zonas del harness (`.cursor/`, `.codex/`, `.githooks/`, la configuración de ESLint, `.github/workflows/`) |
| `pnpm-only` | `block-npm.sh` | `npm`, `npx`, `yarn`, `bun`, `bunx` y sus lockfiles (`package-lock.json`, `yarn.lock`, `bun.lock*`) |
| `pnpm-version` | — (solo en Go) | Otra versión de pnpm que la del arnés: en `"packageManager"` de un `package.json`, y en comandos (`corepack use pnpm@…`, `pnpm dlx pnpm@…`, `pnpm self-update`) |
| `lint-config` | `block-eslint-config-edit.sh` | Crear, editar o borrar la configuración de ESLint |
| `shell-bypass` | `block-shell-bypass.sh` | `--no-verify` y `git commit -n`, `core.hooksPath` en cualquier forma, escribir, copiar o mover por shell hacia zonas protegidas o código de producto |
| `subagent-models` | — (solo en Go) | En Cursor / Grok Build, iniciar un subagente con un modelo que no sea `grok-*` o `composer-*` (ni `inherit`), o sin modelo declarado. No lo activa ningún stack: lo instala el arnés `cursor` |

| Carpeta | Responsabilidad |
|---------|-----------------|
| [`internal/checks`](internal/checks) | La decisión. Recibe una acción ya normalizada y no sabe de qué arnés viene |
| [`internal/shell`](internal/shell) | Qué programas ejecuta una línea de shell, incluidos subshells, `bash -c`, `eval`, `find -exec` y los que lanzan a otro (`sudo`, `env`, `timeout`, `xargs`) |
| [`internal/adapters`](internal/adapters) | Traduce la entrada y la respuesta de cada arnés. Hoy: `cursor` (Cursor y Grok Build), `claude-code`, `gemini` y `codex` |
| [`cmd/harness`](cmd/harness) | El comando. Todo lo que no se puede evaluar se deniega |

Las carpetas de producto son `src` y `app`. Un proyecto con otra estructura las indica en el comando del hook, y la lista reemplaza a la predeterminada:

```bash
./harness check use-effect --from cursor --product-dirs src,app,components
./harness check shell-bypass --from cursor --product-dirs src,app,components
```

#### La versión de pnpm

Todos los proyectos con el stack `node` o `react` usan la misma versión de pnpm. Está escrita en un solo sitio, la constante `PnpmVersion` de [`internal/checks/pnpmversion.go`](internal/checks/pnpmversion.go); para pasar a otra se cambia ahí y se reinstala `harness`.

```bash
harness pnpm-version                      # imprime la versión
harness pnpm-version --check              # comprueba el package.json de la carpeta actual
harness pnpm-version --check <proyecto>
```

| Dónde | Qué hace |
|-------|----------|
| Hook `pnpm-version` (agentes) | Bloquea escribir otro `"packageManager"` en un `package.json`, los comandos que eligen otra versión y apagar el cambio automático de versión (`manage-package-manager-versions`) |
| `pre-commit` (stack `react`) | Ejecuta `harness pnpm-version --check`: rechaza el commit si `package.json` no fija esa versión o no fija ninguna |
| Job `review` del CI (stack `react`) | La misma comprobación, sobre lo que llega al pull request |

Con `"packageManager"` fijado, pnpm descarga y ejecuta esa versión aunque la instalada en la máquina sea otra, y el CI instala la misma porque `pnpm/action-setup` la lee de `package.json`.

Límites:

- Un hook de agente ve solo el texto que una edición cambia, no el archivo entero: que el campo exista lo comprueban `pre-commit` y el CI, no el hook.
- Una edición parcial que nombra la versión anterior se bloquea, también cuando la corrige: se corrige con `pnpm pkg set packageManager=pnpm@<versión>` o reescribiendo el archivo entero.
- El hook no ve un `package.json` escrito con `sed`, `node -e` o una redirección; eso lo detectan `pre-commit` y el CI.
- `--check` termina en 0 en una carpeta sin `package.json`, solo mira el de la raíz, y lee el archivo de la carpeta de trabajo, no el preparado para el commit.
- El job `review` del CI compila `harness` desde `main` (o `AGENT_HARNESS_REF`): el paso nuevo falla hasta que este cambio esté en esa rama. Un `harness` anterior en el PATH hace que `pre-commit` rechace todo commit.
- `pre-commit` avisa y sigue si `harness` no está en el PATH.
- El stack `node` no instala `pre-commit` ni CI: ahí solo actúa el hook de agente.
- Al subir la versión, los proyectos ya instalados fallan en `pre-commit` y en el CI hasta que actualicen su `package.json`.
- Un proyecto instalado antes de este cambio conserva su CI con `version: 10` hasta que se reinstale la plantilla.

#### Un adaptador por arnés

La misma regla responde en el formato que cada arnés entiende. `--from` elige el adaptador:

| `--from` | Arnés | Denegar | Permitir |
|----------|-------|---------|----------|
| `cursor` | Cursor y Grok Build | Salida 0 y `{"permission":"deny",...}` en stdout | Salida 0 y `{"permission":"allow"}` |
| `claude-code` | Claude Code (`PreToolUse`) | Salida 2 y el motivo en stderr, que Claude Code le devuelve al modelo | Salida 0 sin ninguna respuesta |
| `gemini` | Gemini CLI (`BeforeTool`) | Salida 2 y el motivo en stderr, que el agente recibe como error de la herramienta | Salida 0 sin ninguna respuesta |
| `codex` | Codex CLI (`PreToolUse`) | Salida 2 y el motivo en stderr | Salida 0 sin ninguna respuesta |

```bash
echo '{"tool_name":"Bash","tool_input":{"command":"npm install"}}' | ./harness check pnpm-only --from claude-code
# stderr: Bloqueado: npm, npx, yarn y bun están prohibidos...
# código de salida: 2
```

En Claude Code, permitir es **no decidir**: el hook no responde y la acción sigue por el flujo de permisos normal. Responder `allow` le quitaría al usuario la pregunta de confirmación (las reglas `deny` y `ask` de Claude Code se aplican igual), y un check solo tiene motivos para denegar.

Claude Code también acepta la denegación como JSON en stdout con salida 0; se usa la salida 2 porque no depende de que esa respuesta se interprete. Un hook que falla con otro código, por ejemplo porque el binario no está instalado, o que supera su tiempo límite, **no bloquea**. Por eso el comando convierte en salida 2 todo lo que no puede evaluar; lo que queda fuera de su alcance es que el binario exista en la máquina.

Así se declara una regla en `.claude/settings.json` (todavía no lo instala `apply-harness.sh`; es la fase 6). El ejemplo cubre solo `Bash`; cada regla se declara también para las herramientas de edición que le correspondan (`Write|Edit|MultiEdit|NotebookEdit`):

```json
{
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Bash",
        "hooks": [{ "type": "command", "command": "harness check pnpm-only --from claude-code" }]
      }
    ]
  }
}
```

En Gemini CLI la regla se declara en `.gemini/settings.json`, con los nombres de sus herramientas (`run_shell_command`, `write_file`, `replace`):

```json
{
  "hooks": {
    "BeforeTool": [
      {
        "matcher": "run_shell_command",
        "hooks": [{ "name": "pnpm-only", "type": "command", "command": "harness check pnpm-only --from gemini" }]
      }
    ]
  }
}
```

El adaptador de Gemini CLI sigue su documentación y pasa la tabla de casos, pero **no se ha probado dentro de Gemini CLI**. Queda por comprobar en vivo que una salida 0 sin respuesta se toma como "sin decisión". Gemini CLI trata cualquier otro código de salida como un aviso y continúa, así que tiene el mismo límite que Claude Code si el binario no está instalado.

`tests/cases.jsonl` y `tests/bypass.jsonl` se ejecutan contra los scripts bash y contra el binario con cada adaptador: una regla da el mismo veredicto en todos.

### Instalar en un proyecto: `harness apply`

Un solo comando deja el proyecto protegido en todos los arneses, sin elegir uno a mano:

```bash
git clone https://github.com/HeribertoSanchez93/agent-harness && cd agent-harness
go install ./cmd/harness
harness apply react node postgres ../mi-proyecto
```

Cuando haya una versión publicada se podrá descargar el binario de GitHub Releases, sin Go (ver «Versiones publicadas» más abajo).

| Qué instala | Dónde |
|-------------|-------|
| Las reglas (base + cada stack) | Un bloque marcado dentro de `AGENTS.md`, que leen Cursor, Grok Build y Codex |
| Las mismas reglas para Claude Code | `CLAUDE.md` con la línea `@AGENTS.md` |
| Las mismas reglas para Gemini CLI | `context.fileName` en `.gemini/settings.json` |
| Un hook por cada regla del stack | `.cursor/hooks.json`, `.claude/settings.json`, `.gemini/settings.json`, `.codex/hooks.json` |
| Plantillas del stack | ESLint, pnpm, `.githooks/` y el flujo de CI |

Una regla no recibe la acción entera: se escribe como una función que juzga **un archivo** (su ruta y su texto) y otra que juzga el comando de shell. El núcleo recorre los archivos de la acción y la deniega si alguno, o el comando, se deniega. Una regla escrita así, sin guardar nada entre una llamada y otra, no tiene cómo juzgar el texto de un archivo por la ruta de otro. No es una garantía absoluta: una regla que guarde estado propio entre llamadas podría volver a mezclarlos, y eso se revisa al aceptar la regla.

El adaptador decide qué texto va con qué ruta. Si la herramienta lo dice (una entrada con su ruta y su texto, o un parche por archivo), cada archivo se juzga con el suyo. Un texto sin dueño declarado se da a todas las rutas de la llamada, y una ruta que la llamada nombra fuera de toda entrada recibe todos los textos; las dos lecturas pueden bloquear de más y nunca de menos. Si dos archivos se deniegan por motivos distintos, el mensaje es el del primero.

Qué reglas activa cada stack está en `stacks/<stack>/checks.json`. Añadir una regla nueva es escribir el check en Go y nombrarlo ahí: `harness apply` la declara en todos los arneses.

| Opción | Efecto |
|--------|--------|
| `--harness claude-code,gemini` | Instala solo esos arneses. Sin la opción se instalan todos |
| `--deploy vps` | Añade a `AGENTS.md` el perfil de despliegue (`vercel` o `vps`). Sin la opción las reglas no nombran proveedor |
| `--force-eslint-config` | Reemplaza la configuración de ESLint del proyecto por la del stack |

Lo que el proyecto ya tenía se conserva: sus propios hooks, permisos y ajustes siguen en el archivo, y ejecutar el comando dos veces no cambia nada. Si un archivo de configuración no es JSON válido, o existe pero está vacío, el comando se detiene sin escribir nada. Cada archivo se escribe entero con otro nombre y luego se renombra: una escritura que falla deja el archivo que había. Un destino que un enlace simbólico saca del proyecto se rechaza; un enlace que queda dentro del proyecto se respeta y se escribe en el archivo al que apunta. Esa comprobación ocurre archivo por archivo, así que un enlace encontrado a mitad de la instalación la deja a medias. Un archivo que ya existía conserva sus permisos, salvo los que son del arnés (`.githooks/`, el flujo de CI y el script de lint), y uno de solo lectura no se reemplaza: el comando se detiene. Un archivo con otros enlaces duros se escribe en su sitio, para que todos sus nombres reciban el texto nuevo; es el único caso en que la escritura no es atómica. `.githooks/`, el flujo de CI y `.cursor/hooks/post-edit-lint.sh` sí se sobrescriben, igual que con el script anterior. Si el proyecto ya usa otra carpeta de hooks de git (por ejemplo `.husky`), se respeta y el comando avisa.

`AGENTS.md` se fusiona, no se reemplaza. Las reglas del arnés van entre dos marcas, cada una en su propia línea:

```markdown
<!-- agent-harness:start (harness apply rewrites this block; write your own rules outside it) -->
...reglas del arnés...
<!-- agent-harness:end -->
```

| Qué encuentra el comando | Qué hace |
|--------------------------|----------|
| No hay `AGENTS.md`, o solo tiene espacios | Escribe el bloque |
| Hay `AGENTS.md` con el bloque | Reescribe solo el bloque; el texto de antes y de después queda byte por byte |
| Hay `AGENTS.md` con texto y sin bloque | Conserva ese texto y añade el bloque debajo; lo avisa en la salida |
| Las marcas no forman un bloque (falta una, sobran, o el final va antes del inicio) | Se detiene sin escribir nada |
| Un bloque de código (` ``` ` o `~~~`) que nunca se cierra | Se detiene sin escribir nada |
| El archivo no es UTF-8 (por ejemplo UTF-16, como lo guarda `>` en PowerShell 5) | Se detiene sin escribir nada |

Las reglas propias del proyecto se escriben fuera del bloque: lo que esté dentro se pierde en la siguiente instalación. Una marca solo cuenta si ocupa la línea entera, sin sangría; mencionada dentro de una frase o mostrada dentro de un bloque de código es texto. Los espacios al final de la línea y una marca BOM al inicio del archivo no estorban. El bloque se escribe con finales de línea LF aunque el resto del archivo use CRLF.

Un `AGENTS.md` instalado por una versión anterior del arnés no tiene marcas, así que se trata como texto del proyecto: las reglas viejas quedan arriba y las nuevas debajo, duplicadas. El comando lo avisa y hay que borrar la copia vieja a mano, una vez.

La plantilla de ESLint del stack React analiza JavaScript y JSX. Para TypeScript carga el parser de Babel si el proyecto lo tiene instalado (`pnpm add -D @babel/core @babel/eslint-parser`); sin él, los archivos `.ts` y `.tsx` fallan con `Parsing error`. Se eligió Babel porque lee la sintaxis de TypeScript sin depender de la versión del compilador: `typescript-eslint` 8.77 no admite TypeScript 7. Esos paquetes piden Node 22.18 o superior, y por eso el CI del stack usa Node 22. La plantilla solo cambia el análisis de `src/` y `app/`. Límite conocido: Babel no lee `export @decorador class` (sí `@decorador export class`) ni la forma antigua `module Nombre {}`. Un proyecto que ya tenía la plantilla anterior la conserva: para recibir la nueva hay que reinstalar con `--force-eslint-config`.

Límites conocidos:

- Los hooks llaman a `harness`, que tiene que estar en el `PATH` de quien abra el proyecto. Si falta, Cursor bloquea porque cada hook se declara con `failClosed`; Claude Code, Gemini CLI y Codex no tienen esa opción y siguen adelante sin bloquear.
- Si una escritura falla a medias (un archivo de solo lectura, por ejemplo), lo ya escrito queda escrito; el comando termina con error y se puede volver a ejecutar.
- Un archivo de configuración con comentarios o con marca BOM se rechaza en lugar de reescribirse.
- Sin probar dentro de Cursor, Claude Code ni Gemini CLI: los nombres de herramientas de cada matcher salen de su documentación. Para Codex, ver [Codex](#codex).
- Al reescribir un archivo de configuración existente, sus claves quedan en orden alfabético.
- `scripts/apply-harness.sh` sigue disponible; instala solo para Cursor y con los hooks en bash.

**Estado:** los proyectos destino siguen usando los scripts bash, que no reciben las correcciones de fugas: esas existen solo en el binario. El binario los reemplazará cuando exista su distribución (un ejecutable por sistema, con suma de verificación); ver [la propuesta](docs/propuesta-portabilidad.md). `post-edit-lint.sh` no es un check de permiso y no se migra en esta fase.

Las plantillas de CI que se copian a proyectos destino (p. ej. [stacks/react/.github/workflows/ci.yml](stacks/react/.github/workflows/ci.yml)) se documentan en el README de cada stack.

#### Versiones publicadas y máquinas sin `harness`

Un tag `vX.Y.Z` publica en GitHub Releases los binarios (`harness-linux-amd64`, `harness-linux-arm64`, `harness-darwin-amd64`, `harness-darwin-arm64`, `harness-windows-amd64.exe`) y `checksums.txt` con sus SHA-256 ([release.yml](.github/workflows/release.yml)). `harness version` imprime la versión, o `dev` si el binario no salió de un tag de versión.

Los hooks de Cursor y Grok Build bloquean toda acción cuando `harness` no responde. Un Cloud Agent arranca en una máquina nueva, sin `harness`, y no puede ejecutar ni el comando que lo instalaría. Por eso `harness apply`, cuando el propio `harness` es una versión publicada, deja además:

| Archivo | Qué hace |
|---------|----------|
| `.cursor/environment.json` | Su paso `install` ejecuta el guion antes de que el agente empiece. Si el proyecto ya tenía un `install`, queda como `bash .cursor/install-harness.sh && ( <el que había> )` y el resto del archivo se conserva. Un `install` de varias líneas o que empieza por `#` se rechaza |
| `.cursor/install-harness.sh` | Descarga el binario de esa versión, comprueba su SHA-256 y lo instala en `/usr/local/bin` (con `sudo` si hace falta y está permitido) o, si no puede, en `~/.local/bin`; `HARNESS_INSTALL_DIR` elige otra carpeta. No hace nada si esa versión ya está instalada |

Un `harness` compilado desde el código no tiene nada que descargar: no escribe esos archivos y lo dice. Para elegir la versión a mano: `harness apply --harness-version v1.2.3 …`.

Para fijar los binarios del proyecto, descarga el `checksums.txt` de la versión y pásalo a `apply`, que lo deja en `.cursor/harness-checksums.txt`; haz commit de ese archivo. El guion comprueba contra él y no contra el de la descarga:

```bash
harness apply --harness-version v1.2.3 --harness-checksums ./checksums.txt react node mi-proyecto
```

Al cambiar de versión hay que pasar el `checksums.txt` de la nueva. Si el proyecto tiene checksums fijados de otra versión y no se le dan los nuevos, `apply` se detiene sin escribir nada: el guion descargaría el binario nuevo, lo compararía con los checksums viejos y no instalaría nada. Un agente no puede corregir ese archivo, porque `.cursor/` es zona del arnés; por eso lo mantiene `apply`. Para dejar de fijarlos, borra el archivo.

Límites:

- `apply` solo comprueba la forma del `checksums.txt` que recibe (un SHA-256 por binario): nada en el archivo dice de qué versión es. Si se le pasa el de otra versión, el guion falla al instalar.
- `apply` no descarga los checksums: quien lo ejecuta los trae, y de eso depende que fijarlos proteja de una versión manipulada.
- Si el guion instalado no declara su versión, o los checksums se copiaron antes de que existiera, `apply` no sabe de qué versión son y pide `--harness-checksums`.
- `--harness-checksums` necesita una versión publicada y el arnés `cursor`; sin alguno de los dos, `apply` se detiene.
- Sin `.cursor/harness-checksums.txt`, el binario y su checksum vienen del mismo sitio: detecta una descarga dañada, no una versión manipulada en GitHub.
- La documentación de Grok Build dice que `install` se ejecuta en cada Build, después del clone; no dice de forma expresa que ese paso quede fuera de los hooks. No está comprobado en un Cloud Agent real.
- El paso necesita salida a `github.com` durante el Build. Si falla, el Build falla o el agente arranca bloqueado; no se abre.
- Solo Cursor y Grok Build tienen este paso. En Claude Code, Gemini y Codex una máquina sin `harness` no está cubierta; si se elige una versión sin instalar `cursor`, `apply` avisa de que no se usa.
- `~/.local/bin` puede no estar en el `PATH` de los hooks; el guion avisa pero termina bien, así que el Build pasa y el agente queda bloqueado.
- Un `.cursor/environment.json` en el repositorio puede sustituir al entorno guardado en el panel de Grok Build o Cursor; revisa que no pierdas un paso que tenías allí.
- Si `.cursor/environment.json` o el guion no se pueden escribir (solo lectura, una carpeta en su lugar), `apply` falla después de haber escrito las reglas y los hooks.
- Todavía no hay ninguna versión publicada: hasta el primer tag, `--harness-version` apunta a una descarga que no existe.

---

### Perfiles

Las reglas que recibe todo proyecto no nombran proveedor. Un perfil dice cómo las cumple uno concreto.

| Perfil | Archivo | Dónde lo deja `harness apply` |
|--------|---------|------------------------------|
| Modelos de xAI | `profiles/models/xai.md` | `.cursor/rules/harness-models.mdc`, como regla que siempre aplica |
| Modelos de Anthropic | `profiles/models/anthropic.md` | `CLAUDE.md`, entre dos marcas; el resto del archivo no se toca |
| Modelos de OpenAI | `profiles/models/openai.md` | `model` y `model_reasoning_effort` en el archivo de cada rol de Codex (`.codex/agents/*.toml`); la tabla de niveles va en las instrucciones del orquestador |
| Despliegue | `profiles/deploy/vercel.md`, `vps.md` | Al final de `AGENTS.md`, solo con `--deploy` |

Cada arnés recibe únicamente los modelos de su proveedor, y `AGENTS.md` no nombra ninguno. Cambiar de modelo o de versión es editar un archivo de perfil y volver a ejecutar `harness apply`.

Límites conocidos:

- La tabla de modelos es una guía: nada obliga al agente a seguirla. La excepción son los subagentes de Cursor / Grok Build (ver abajo).
- El perfil va con el arnés, no con el modelo en uso. Si en Cursor se elige un modelo de otro proveedor, la tabla instalada no le corresponde.
- Gemini CLI no tiene perfil de modelos todavía.
- En Codex el modelo de cada rol sí se aplica: el arnés lo lee del archivo del rol al iniciar ese agente. La sesión principal no recibe la tabla de niveles: Codex solo lee `AGENTS.md`, que no nombra proveedor. Un rol sin fila en `profiles/models/openai.md` detiene la instalación.
- Si `CLAUDE.md` es un enlace a `AGENTS.md`, el perfil de Anthropic no se escribe.
- No hay perfiles de CI: la única plantilla es la de GitHub Actions del stack de React.
- No se probó que Cursor / Grok Build cargue la regla ni que Claude Code siga la tabla.
- El resto de este README aún describe la fábrica con términos de un proveedor (por ejemplo "Cloud Agent").

### Modelos de los subagentes en Cursor / Grok Build

En Grok Build un subagente puede correr con un modelo de otro proveedor aunque el agente principal use Grok o Composer, y ese uso se cobra aparte. `harness apply` deja tres cosas para impedirlo:

| Qué | Dónde | Qué hace |
|-----|-------|----------|
| Hook `subagentStart` | `.cursor/hooks.json`, sin matcher y con `failClosed` | `harness check subagent-models --from cursor` lee `subagent_model` y rechaza el subagente si el modelo no empieza por `grok-` o `composer-` y no es `inherit` |
| Regla en el perfil | `.cursor/rules/harness-models.mdc` | Le dice al agente qué modelos puede usar un subagente y qué hacer si el hook lo rechaza |
| Roles | `.cursor/agents/*.md` | Llevan `model: inherit` y la instrucción de leer las reglas |

Un subagente que no declara modelo también se rechaza: nada prueba cuál usaría. El hook solo permite o rechaza; no cambia el modelo.

Límites conocidos:

- **La versión `v0.1.0` no conoce este check.** Un proyecto cuyo `.cursor/environment.json` instala `v0.1.0` y que recibe este hook bloquea todos los subagentes en un Cloud Agent, también los de Grok ("check desconocido"). Hay que publicar una versión que lo incluya y volver a ejecutar `harness apply` con ella.
- **No está probado en un Cloud Agent real.** Los nombres de los campos salen de la documentación de Grok Build; no se comprobó qué valor llega en `subagent_model` (por ejemplo, si un subagente que hereda el modelo llega como `inherit`, con el nombre del modelo o vacío). Si llega vacío, el hook rechaza todos los subagentes, también los roles del arnés.
- Si el subagente de navegador o el de revisión de video solo funcionan con un modelo de otro proveedor, quedan bloqueados por completo. Es la decisión tomada: no hay excepción.
- El hook no es una garantía de cobro. Hay reportes de que en un Cloud Agent `subagentStart` no se dispara en el primer turno. El control que sí limita el gasto está en la cuenta: el tope mensual de uso adicional (en un plan individual) o el bloqueo de modelos por equipo (solo Enterprise).
- El modelo del agente principal no se controla: lo elige quien lanza la corrida. `inherit` hereda ese modelo, sea cual sea.
- `inherit` aparte, el nombre del modelo tiene que ser entero: `grok-` o `composer-`, la versión y, si acaso, opciones entre corchetes. Un identificador con otro formato (por ejemplo `xai/grok-4.7`) se rechaza. Un modelo permitido con parámetros, como `grok-4.7[reasoning_effort=medium]`, sí pasa.
- La lista de modelos permitidos está en el código (`internal/checks/subagentmodels.go`), no en el perfil: cambiarla es cambiar el binario.
- No cubre lo que un subagente ya iniciado hace con el escritorio: un comando tecleado en una terminal de la máquina no pasa por los hooks de shell.
- Solo Cursor / Grok Build. Claude Code, Gemini CLI y Codex no reciben este hook.

### Codex

`harness apply --harness codex <stack>... <proyecto>` deja el proyecto listo para Codex CLI. Comprobado con Codex CLI 0.180.0 en Windows 10 y con su [documentación de hooks](https://learn.chatgpt.com/docs/hooks).

| Pieza | Qué se instala | Cómo lo usa Codex |
|-------|----------------|-------------------|
| Reglas | `AGENTS.md` | Lo lee solo, desde la raíz del repositorio hasta la carpeta de trabajo |
| Hooks | `.codex/hooks.json`, evento `PreToolUse` | `^Bash$` para los comandos de shell y `^apply_patch$` para las ediciones que Codex hace con su herramienta de parches; cada regla del stack es un `harness check <regla> --from codex` |
| Roles | `.codex/agents/harness-*.toml` | Agentes propios del proyecto, que Codex inicia como subagentes |
| Modelos | `model` y `model_reasoning_effort` en cada rol | Se aplican al iniciar ese agente |

**Lo que tiene que hacer quien abre el proyecto, una vez por máquina.** Codex no ejecuta ningún hook de un proyecto hasta que el usuario lo autoriza, y eso no se puede instalar:

1. Tener `harness` en el `PATH`.
2. Confiar en el proyecto: abrir `codex` en su carpeta y aceptar la pregunta de confianza (o `codex exec --trust`). Sin eso Codex ignora todo `.codex/` y avisa `Untrusted project-local configuration is disabled`.
3. Ejecutar `/hooks` dentro de Codex y aprobar cada hook del arnés. Un hook nuevo o cambiado queda en revisión y **se omite** hasta aprobarlo.

Límites:

- **Sin aprobar, no hay cerca.** Probado en vivo: en un proyecto recién instalado y sin confiar, Codex ejecutó `npm install` sin llamar al hook. El mismo binario, con la entrada que Codex documenta, lo deniega con salida 2.
- **No hay cierre ante fallos.** Un hook que falta, falla con otro código o agota su tiempo deja pasar la acción; Codex no tiene un equivalente de `failClosed`.
- **La aprobación no viaja con el repositorio.** Codex la guarda en `~/.codex/config.toml`, por ruta absoluta del `hooks.json`, evento, posición y hash de la definición. Cada persona, cada máquina y cada copia del proyecto en otra ruta aprueba de nuevo, y también cada vez que `harness apply` añade una regla. En Windows la misma ruta aparece guardada dos veces, con `\` y con `/`.
- En un worktree enlazado de git, Codex lee los hooks de la carpeta `.codex/` del checkout principal, no de la del worktree.
- Los hooks de un mismo evento se lanzan a la vez y basta con que uno deniegue. Las llamadas a herramientas MCP y la búsqueda web no pasan por estas reglas; `^Bash$` y `^apply_patch$` no las cubren.
- **Lo que se escribe en un shell ya abierto no se revisa.** Según la documentación de Codex, `write_stdin` no vuelve a ejecutar `PreToolUse`: si Codex abre un shell interactivo y después le envía texto, ese texto nunca llega a las reglas.
- **En Windows las reglas de shell casi no cubren nada.** Codex ejecuta los comandos con PowerShell y las reglas leen la línea como shell POSIX. Observado con el binario: `Set-Content eslint.config.js x`, `Remove-Item eslint.config.js`, `Out-File -FilePath src/App.tsx ...`, `Remove-Item -Recurse .codex` y `powershell -EncodedCommand ...` pasan todas las reglas de shell (salida 0). Sí se deniegan `npm install`, `npm.cmd install` y `cmd /c npm install`. Las ediciones por `apply_patch` se revisan igual en cualquier sistema.
- **`.codex/` es zona del harness**, igual que `.cursor/`: `use-effect` deniega editar `.codex/hooks.json` o `.codex/agents/*.toml`, y `shell-bypass` deniega borrarlos o sobrescribirlos con comandos POSIX (`rm -rf .codex`, redirecciones, `cp`, `mv`, `sed -i`). Solo los stacks que activan esas dos reglas (hoy React) quedan protegidos; con el stack de Node solo, el agente puede reescribir sus propios hooks. `.claude/` y `.gemini/` no son zona del harness en ningún stack.
- Los archivos `.codex/agents/harness-*.toml` son del arnés: `harness apply` los reemplaza enteros cada vez, sin avisar. Un cambio hecho a mano (otro modelo, otras instrucciones) se pierde; el modelo se cambia en `profiles/models/openai.md`.
- No se observó en vivo a Codex bloquear una acción con el hook aprobado: aprobarlo es un paso del usuario. Tampoco se observó a Codex iniciar los roles; el formato de `.codex/agents/*.toml` sale de su [documentación de subagentes](https://learn.chatgpt.com/docs/agent-configuration/subagents) y se comprobó que es TOML válido.
- Si el proyecto declara hooks también en `.codex/config.toml`, Codex carga los dos y avisa; `harness apply` solo lee y extiende `.codex/hooks.json`.

### Roles e informe del Reviewer

`harness apply` instala tres roles como agentes de cada arnés. El contenido sale de `base/roles/` y es el mismo en todos; Codex lo recibe en su propio formato.

| Rol | Qué hace |
|-----|----------|
| `harness-orchestrator` | Describe el flujo: el agente principal implementa y lanza Tester y Reviewer. No se lanza como subagente anidado |
| `harness-tester` | Corre lint, build, typecheck y pruebas; en un cambio de interfaz, también Playwright en el navegador |
| `harness-reviewer` | Da un veredicto con evidencia por cada regla de revisión |

| Arnés | Dónde quedan |
|-------|--------------|
| Cursor / Grok Build | `.cursor/agents/`, con `model: inherit` en la cabecera y, al final, una sección que manda leer las reglas y limita los modelos de otros subagentes |
| Claude Code | `.claude/agents/` |
| Gemini CLI | `.gemini/agents/` |
| Codex CLI | `.codex/agents/<rol>.toml`, con `name`, `description`, `developer_instructions`, `model` y `model_reasoning_effort` |

Las reglas de revisión tienen identificador. Las de la base están en `base/review.json` y las de cada stack en `stacks/<stack>/review.json`; el proyecto recibe la lista que le toca en `.harness/review-rules.json`.

El Reviewer escribe `.harness/review-report.json`:

```json
{
  "commit": "<git rev-parse HEAD>",
  "rules": [
    { "id": "node/rate-limiting", "verdict": "pass", "evidence": "api/_lib/rateLimit.ts:12" }
  ]
}
```

Y un comando lo comprueba:

```bash
harness review            # en la raíz del proyecto
harness review <proyecto>
```

Termina en 0 solo si cada regla tiene exactamente un veredicto (`pass`, `fail` o `not-applicable`) con evidencia, ninguno es `fail`, y nada cambió desde el commit revisado salvo el informe. Con cualquier problema los lista y termina en 2.

Límites:

- El comando comprueba que el informe esté completo y corresponda al commit. No comprueba que la evidencia sea cierta: eso sigue siendo criterio de quien revisa.
- El CI que instala el stack de React lo corre en cada pull request (trabajo `review`). No necesita ningún secreto: este repositorio es público y se clona sin token, así que también corre en los pull requests desde un fork y en los de Dependabot.
- El trabajo compila `harness` desde la rama `main` de este repositorio, de modo que no pasa hasta que el comando `review` esté en `main`. Un proyecto puede fijar otra versión (un tag o un commit) con la variable de repositorio `AGENT_HARNESS_REF`; sin ella, un cambio en `main` afecta a todos los proyectos a la vez.
- No corre en los push a `develop` y `main`: tras el merge el árbol ya no es el del commit revisado.
- Los demás stacks no traen plantilla de CI; ahí se corre a mano. Tampoco está en los hooks de git.
- La ejecución en GitHub Actions no se probó; se probaron los mismos pasos en las pruebas del comando.
- Los roles no se probaron en vivo dentro de ningún arnés. Sus formatos se tomaron de la documentación de cada uno.
- Cursor también lee `.claude/agents/`; si se instalan los dos, usa el de `.cursor/agents/`.
- En Codex un rol es un subagente: se inicia cuando se le pide a Codex que delegue en él (por ejemplo, "usa el agente harness-reviewer"). No hay forma de abrir la sesión principal como orquestador.

## Contribuir

- Reglas **universales** → solo [base/AGENTS.md](base/AGENTS.md).
- Reglas y hooks **por tecnología** → `stacks/<stack>/` (README + hooks deterministas + `AGENTS.md`).
- Nuevos hooks: mantener fail-closed, añadir sus casos en `tests/cases.jsonl`, documentar en el **README del stack** y actualizar la [tabla de índice](#stacks--índice-de-documentación) si cambia el mapa global.

## Licencia

[Apache License 2.0](LICENSE). Se puede usar, modificar y redistribuir, también con fines comerciales. Quien redistribuya el código o un derivado debe conservar el aviso de copyright y el archivo [NOTICE](NOTICE), que da crédito a este repositorio.
