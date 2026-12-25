# Reglas universales (cualquier tecnología)

Estas reglas aplican a **todo** proyecto que use agent-harness, independientemente del stack. El stack activo añade reglas y herramientas adicionales en su propio `AGENTS.md`.

## Dos capas: hooks deterministas y reglas de revisión (Reviewer)

- **Hooks deterministas** (p. ej. `preToolUse` en `stacks/react/`): bloquean patrones de **sintaxis** concretos antes de persistir cambios (como prohibir `useEffect` en `src/`). El fallo es mecánico y automático.
- **Reglas de revisión del arnés** (secciones en `AGENTS.md` del stack, como seguridad en `stacks/node/`): exigen **semántica y contexto** (fail-closed sin tokens fallback, rate limits en admin, secretos solo en el proveedor). Las aplica el agente en implementación y el revisor en PR; no son sustituibles por un único grep sin falsos positivos.

Ambas capas cuentan para la puerta de entrega; no confundas una regla documental de arquitectura con un hook de sintaxis ya cableado en `.cursor/hooks.json`.

## Matriz de modelos (4 niveles — ahorro de tokens en Cloud Agents)

Elige el modelo y el esfuerzo de razonamiento según el riesgo y la complejidad de la tarea. No uses el modelo más caro por defecto.

| Nivel | Cuándo usarlo | Modelo recomendado |
|-------|----------------|-------------------|
| **1 — Análisis / arquitectura muy compleja** | Diseño de sistemas, migraciones grandes, decisiones irreversibles, múltiples dominios | `grok-4.7` con `reasoning_effort: "high"`. Usa `xhigh` **solo** si el usuario lo pide explícitamente. |
| **2 — Código sensible** | Concurrencia, N+1, memoria, seguridad, auth, logging, permisos, datos críticos | `grok-4.7` con `reasoning_effort: "medium"` o `"high"`, o `grok-4.6` con `effort: "high"`. |
| **3 — Boilerplate y producto habitual** | CRUD, controladores, UI estándar, landings, formularios simples | `grok-4.7` con `reasoning_effort: "low"`, `grok-4.6` en `"low"`/`"medium"`, o `composer-2.5`. |
| **4 — Documentación y tareas triviales** | Typos, comentarios, README, renombrados mecánicos | `grok-4.5` con `effort: "low"`, o `claude-haiku-5-5` / `gemini-3.8-flash` en `"low"`. |

## Tope de subagentes y pasadas

- **Por defecto:** un solo hilo secuencial. No lances subagentes sin necesidad.
- **`swarm it` / `zerg it` / `mesa de directores`:** como máximo **3** subagentes en paralelo, solo en frentes grandes e **independientes** entre sí.
- **`mega swarm`:** tope absoluto de **4** subagentes; requiere **confirmación previa** del usuario.
- **`deep think` / auditorías:** máximo **2 a 3** pasadas enfocadas; evita bucles infinitos de “una pasada más”.

## Puerta obligatoria de entrega

**Ningún cambio se considera entregado** sin cumplir todo lo siguiente en el stack activo:

1. Hooks de Cursor (`preToolUse` / `postToolUse`) sin denegaciones pendientes.
2. Linters del stack con **0 errores**.
3. Comando de **build** del stack con **0 errores**.
4. Si el proyecto usa Git con `.githooks`, el **pre-commit** debe pasar antes de commitear.

Si falla cualquiera de estos puntos, corrige antes de informar al usuario que el trabajo está listo.

## Gitflow oficial — Software Factory V1

Reglas de ramas y promoción para proyectos de la fábrica. Aplícalas en todo repositorio que use este harness salvo que el equipo documente una excepción explícita.

### Ramas principales

| Rama | Rol | Despliegue en Vercel |
|------|-----|----------------------|
| **`main`** | Producción | Automático a **producción** |
| **`develop`** | Integración y pruebas previas | Automático como **Preview Deployment** |

### Ramas de trabajo

- Crea ramas de feature a partir de **`develop`**, con prefijos como `feature/*`, `fix/*` o `cursor/*`.
- Abre los Pull Requests con **base `develop`**, no contra `main`.
- **No abras PRs de features directamente contra `main`**, salvo **hotfixes críticos** aprobados explícitamente por el responsable del proyecto.

### Flujo de promoción

1. **Rama de trabajo → `develop`:** abre un PR hacia `develop`. Debe pasar lint, build, typecheck, tests y la auditoría del Reviewer antes del merge.
2. **Merge a `develop`:** Vercel genera un **Preview Deployment** automático de `develop`.
3. **Gate de validación:** el usuario (o QA designado) prueba manualmente en el Preview de `develop` antes de tocar producción.
4. **`develop` → `main`:** abre un PR de promoción de `develop` a `main`. Tras el merge, Vercel despliega a **producción**.

Los agentes **no** deben mergear a `main` ni saltarse el Preview de `develop` salvo instrucción explícita del usuario para un hotfix crítico.

## Comportamiento general del agente

- Minimiza el alcance del diff; no mezcles refactors no pedidos.
- Sigue convenciones del repositorio destino (nombres, estructura, estilo).
- Los mensajes al usuario y la documentación generada deben ser claros; en equipos hispanohablantes, el español es preferible salvo que el repo exija otro idioma.