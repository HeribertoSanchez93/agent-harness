## Modelos por nivel (perfil xAI)

Traduce los niveles de `AGENTS.md` a modelos concretos. Vale cuando el modelo en uso es de xAI. La tabla es una guía; la regla de subagentes de abajo sí se hace cumplir.

| Nivel | Modelo recomendado |
|-------|-------------------|
| **1 — Análisis / arquitectura muy compleja** | `grok-4.7` con `reasoning_effort: "high"`. Usa `xhigh` **solo** si el usuario lo pide explícitamente. |
| **2 — Código sensible** | `grok-4.7` con `reasoning_effort: "medium"` o `"high"`, o `grok-4.6` con `effort: "high"`. |
| **3 — Boilerplate y producto habitual** | `grok-4.7` con `reasoning_effort: "low"`, `grok-4.6` en `"low"`/`"medium"`, o `composer-2.5`. |
| **4 — Documentación y tareas triviales** | `grok-4.5` con `effort: "low"` o `composer-2.5`. |

### Reviewer

`harness-reviewer` usa el nivel 2 solo cuando el cambio toca API, autenticación o datos: lánzalo con `grok-4.7[reasoning_effort=medium]`. En los demás casos hereda el nivel aprobado en Gate 1 (`model: inherit`, o el mismo modelo y esfuerzo de esa sesión). El padre nombra el modelo al lanzar el subagente; los parámetros van entre corchetes.

### Subagentes

- Un subagente se lanza solo con un modelo `grok-*` o `composer-*` de la tabla, o con `model: inherit`. Un modelo de otro proveedor se cobra aparte aunque el agente principal use Grok o Composer.
- El hook `subagent-models` rechaza cualquier otro modelo, y también un subagente que no declara el suyo. Solo permite o rechaza: no cambia el modelo. Acepta un modelo permitido con parámetros entre corchetes, como `grok-4.7[reasoning_effort=medium]`.
- No uses los subagentes de navegador, de uso del escritorio ni de revisión de video si solo funcionan con un modelo de otro proveedor. Las pruebas de interfaz se hacen con Playwright desde la terminal, no con esos subagentes.
- Si el hook rechaza un subagente, no busques otra vía para lanzarlo: haz la tarea tú mismo con las herramientas que tienes o dile al usuario que no se pudo. Si el rol que no se pudo lanzar es `harness-tester` o `harness-reviewer`, repórtalo: no sustituyas esa pasada en silencio.
