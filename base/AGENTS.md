# Reglas universales (cualquier tecnología)

Estas reglas aplican a **todo** proyecto que use agent-harness, independientemente del stack. El stack activo añade reglas y herramientas adicionales en su propio `AGENTS.md`.

## Dos capas: hooks deterministas y reglas de revisión (Reviewer)

- **Hooks deterministas** (p. ej. `preToolUse` en `stacks/react/`): bloquean patrones de **sintaxis** concretos antes de persistir cambios (como prohibir `useEffect` en `src/`). El fallo es mecánico y automático.
- **Reglas de revisión del arnés** (secciones en `AGENTS.md` del stack, como seguridad en `stacks/node/`): exigen **semántica y contexto** (fail-closed sin tokens fallback, rate limits en admin, secretos solo en el proveedor). Las aplica el agente en implementación y el revisor en PR; no son sustituibles por un único grep sin falsos positivos.

Ambas capas cuentan para la puerta de entrega; no confundas una regla documental de arquitectura con un hook de sintaxis ya cableado en la configuración del arnés.

## Niveles de modelo (4 niveles — ahorro de tokens)

Elige el modelo y el esfuerzo de razonamiento según el riesgo y la complejidad de la tarea. No uses el modelo más caro por defecto. Qué modelo concreto corresponde a cada nivel lo dice el perfil de modelos de tu proveedor, que `harness apply` deja junto a estas reglas.

| Nivel | Cuándo usarlo | Esfuerzo |
|-------|----------------|----------|
| **1 — Análisis / arquitectura muy compleja** | Diseño de sistemas, migraciones grandes, decisiones irreversibles, múltiples dominios | Alto; el máximo solo si el usuario lo pide |
| **2 — Código sensible** | Concurrencia, N+1, memoria, seguridad, auth, logging, permisos, datos críticos | Medio o alto |
| **3 — Boilerplate y producto habitual** | CRUD, controladores, UI estándar, landings, formularios simples | Bajo o medio |
| **4 — Documentación y tareas triviales** | Typos, comentarios, README, renombrados mecánicos | Bajo, con el modelo más económico |

## Orquestación V1 — 1 agente secuencial

En **Software Factory V1**, por defecto **un solo** agente principal ejecuta cada entrega de forma **secuencial**. Ese agente **no** lanza subagentes en paralelo por dentro. El paralelismo (como máximo 3 frentes, o 4 con confirmación) lo abre el **orquestador externo** como ejecuciones separadas cuando los frentes son grandes e independientes.

El **agente principal** de cada entrega orquesta esa entrega: implementa el cambio y, cuando hay un commit, lanza las pasadas de prueba y de revisión como subagentes **secuenciales**. El **orquestador externo** es otra figura: abre ejecuciones separadas; no es el agente principal de cada entrega.

No lances `harness-orchestrator` como subagente: el agente principal ya orquesta su entrega, y un segundo orquestador anidaría niveles. El rol `harness-orchestrator` describe el flujo del agente principal cuando la sesión se abre ya con ese rol.

Pasadas obligatorias, en este orden:

1. **Implementación** — el agente principal escribe el cambio, respetando los hooks fail-closed del stack y estas reglas, y deja un commit.
2. **Tester** — el agente principal lanza `harness-tester` y espera a que termine. `lint`, `build`, `typecheck` y las pruebas del stack deben terminar con **0 errores** (ver puerta de entrega abajo). Si el stack exige pruebas de interfaz en un navegador, el Tester también las ejecuta.
3. **Reviewer** — solo cuando el Tester aprueba, el agente principal lanza `harness-reviewer`. Auditoría semántica de `AGENTS.md` (seguridad fail-closed, rate limits, secretos, paginación, etc.).

`harness-tester` y `harness-reviewer` son **obligatorios**. Son la excepción a la regla de no lanzar subagentes. Lánzalos **uno tras otro**, nunca en paralelo, y nunca a la vez que otro subagente.

Cada subagente arranca **sin el contexto** de quien lo lanza. Al lanzarlo, pásale:

- el alcance aprobado en Gate 1
- el commit a comprobar (`git rev-parse HEAD`)
- las rutas, comandos y restricciones que necesite para su pasada

Si un rol no se puede lanzar (el arnés lo rechaza, no está instalado o falla al arrancar), **repórtalo**. No sustituyas esa pasada en silencio haciendo tú el trabajo del Tester o del Reviewer.

Cada pasada tiene su rol, que `harness apply` instala como agente del arnés: `harness-orchestrator`, `harness-tester` y `harness-reviewer`. El Reviewer deja `.harness/review-report.json` con un veredicto y su evidencia por cada regla de `.harness/review-rules.json`, y `harness review` comprueba que el informe esté completo, sin ningún `fail` y hecho sobre el commit que se entrega.

Si el Tester no aprueba, o el Reviewer deja algún `fail`, el agente principal corrige, deja un commit nuevo y repite desde el Tester.

### Nivel del Reviewer

`harness-reviewer` usa el **nivel 2** solo cuando el cambio toca API, autenticación o datos. En los demás casos hereda el nivel aprobado en Gate 1. El perfil de modelos del proveedor dice qué modelo concreto corresponde y cómo nombrarlo al lanzar el subagente.

### Gates humanos

- **Gate 1 (antes de ejecutar):** el humano aprueba **alcance** y **Tier** de modelo; no amplíes el diff fuera de lo acordado.
- **Gate 2 (antes de merge):** el humano es quien **mergea** los PRs (`develop` y luego `main`). Los agentes corrigen CI y proponen cambios, pero no mergean. La defensa técnica usa hooks del arnés (`preToolUse`, `beforeShellExecution`, bloqueo de `--no-verify`), `.githooks/` y CI del repo — sin depender de GitHub Rulesets de pago.

## Tope de subagentes y pasadas

- **Por defecto:** un solo hilo secuencial. No lances subagentes sin necesidad. El agente principal no lanza subagentes en paralelo por dentro.
- **Excepción obligatoria:** `harness-tester` y, cuando este aprueba, `harness-reviewer`, uno tras otro.
- **Frentes en paralelo:** como máximo **3** ejecuciones separadas, solo en frentes grandes e **independientes** entre sí. Las abre el **orquestador externo**, no el agente principal de cada entrega. Esos frentes no sustituyen al Tester ni al Reviewer de cada entrega.
- **Un cuarto frente:** tope absoluto de **4** ejecuciones; requiere **confirmación previa** del usuario.
- **Auditorías:** máximo **2 a 3** pasadas enfocadas; evita bucles infinitos de “una pasada más”.

## Puerta obligatoria de entrega

**Ningún cambio se considera entregado** sin cumplir todo lo siguiente en el stack activo:

1. Hooks del arnés (`preToolUse` / `postToolUse`) sin denegaciones pendientes.
2. Linters del stack con **0 errores**.
3. Comando de **build** del stack con **0 errores**.
4. **Typecheck** y **pruebas** del stack con **0 errores**. Si un comando no existe, el Tester lo dice y no lo cuenta como aprobado.
5. Si el stack exige pruebas de interfaz en un navegador, el Tester las ejecutó y las reportó. Si no se pudieron ejecutar, no cuenta como aprobado.
6. Si el proyecto usa Git con `.githooks`, el **pre-commit** debe pasar antes de commitear.
7. `harness-tester` y `harness-reviewer` se lanzaron y terminaron; `harness review` no reporta problemas sobre el commit que se entrega.

Si falla cualquiera de estos puntos, corrige antes de informar al usuario que el trabajo está listo.

## Gitflow oficial — Software Factory V1

Reglas de ramas y promoción para proyectos de la fábrica. Aplícalas en todo repositorio que use este harness salvo que el equipo documente una excepción explícita.

### Ramas principales

| Rama | Rol | Despliegue |
|------|-----|------------|
| **`main`** | Producción | **Producción** |
| **`develop`** | Integración y pruebas previas | **Entorno previo** (preview o staging) |

### Ramas de trabajo

- Crea ramas de feature a partir de **`develop`**, con prefijos como `feature/*` o `fix/*`.
- Abre los Pull Requests con **base `develop`**, no contra `main`.
- **No abras PRs de features directamente contra `main`**, salvo **hotfixes críticos** aprobados explícitamente por el responsable del proyecto.

### Flujo de promoción

Regla: todo cambio se valida en un entorno previo antes de producción.

1. **Rama de trabajo → `develop`:** abre un PR hacia `develop`. Debe pasar lint, build, typecheck, tests y la auditoría del Reviewer antes del merge.
2. **Merge a `develop`:** el cambio queda en el **entorno previo**. Cómo se obtiene ese entorno lo dice el perfil de despliegue del proyecto.
3. **Gate de validación (preview):** el usuario (o QA designado) prueba manualmente en el entorno previo antes de tocar producción (complementa **Gate 2**, no lo sustituye).
4. **`develop` → `main`:** abre un PR de promoción de `develop` a `main`. Tras el merge humano (**Gate 2**), se despliega a **producción**.

Los agentes **no** deben mergear a `main` ni saltarse el entorno previo salvo instrucción explícita del usuario para un hotfix crítico.

## Comportamiento general del agente

- Minimiza el alcance del diff; no mezcles refactors no pedidos.
- Sigue convenciones del repositorio destino (nombres, estructura, estilo).
- Los mensajes al usuario y la documentación generada deben ser claros; en equipos hispanohablantes, el español es preferible salvo que el repo exija otro idioma.
