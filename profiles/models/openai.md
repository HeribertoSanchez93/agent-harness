## Modelos por nivel (perfil OpenAI)

Traduce los niveles de `AGENTS.md` a modelos concretos. Vale cuando el modelo en uso es de OpenAI. Es una guía: nada la hace cumplir.

| Nivel | Modelo recomendado |
|-------|-------------------|
| **1 — Análisis / arquitectura muy compleja** | `gpt-6.3-astra` con esfuerzo `high`. Usa `xhigh` o más **solo** si el usuario lo pide explícitamente. |
| **2 — Código sensible** | `gpt-6.3-astra` con esfuerzo `medium`, o `gpt-6.2-sol` con esfuerzo `high`. |
| **3 — Boilerplate y producto habitual** | `gpt-6.2-sol` con esfuerzo `low` o `medium`. |
| **4 — Documentación y tareas triviales** | `gpt-6-luna` con esfuerzo `low`. |

Al delegar en un subagente, elige su modelo y su esfuerzo con el mismo criterio.

### Reviewer

`harness-reviewer` usa el nivel 2 solo cuando el cambio toca API, autenticación o datos: `gpt-6.3-astra` con esfuerzo `medium`. En los demás casos hereda el nivel aprobado en Gate 1. Codex aplica la fila de abajo al iniciar el rol y no cambia de modelo según el diff: esa fila es el nivel 2, para cubrir el caso sensible.

### Modelo de cada rol

`harness apply` escribe estas filas en el archivo de cada rol (`model` y `model_reasoning_effort`), y el arnés las aplica al iniciar ese agente. Cada rol necesita su fila.

| Rol | Modelo | Esfuerzo |
|-----|--------|----------|
| `harness-orchestrator` | `gpt-6.3-astra` | `high` |
| `harness-reviewer` | `gpt-6.3-astra` | `medium` |
| `harness-tester` | `gpt-6.2-sol` | `medium` |
