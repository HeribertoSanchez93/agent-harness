## Modelos por nivel (perfil Anthropic)

Traduce los niveles de `AGENTS.md` a modelos concretos. Vale cuando el modelo en uso es de Anthropic. Es una guía: nada la hace cumplir.

| Nivel | Modelo recomendado |
|-------|-------------------|
| **1 — Análisis / arquitectura muy compleja** | `claude-fable-5-2` o `claude-opus-5-6` con esfuerzo `high`. Usa `xhigh` o `max` **solo** si el usuario lo pide explícitamente. |
| **2 — Código sensible** | `claude-opus-5-6` con esfuerzo `medium` o `high`. |
| **3 — Boilerplate y producto habitual** | `claude-sonnet-5-6` con esfuerzo `low` o `medium`. |
| **4 — Documentación y tareas triviales** | `claude-haiku-5-5` con esfuerzo `low`. |

Al delegar en un subagente, elige su modelo con el mismo criterio (`opus`, `sonnet` o `haiku`).

### Reviewer

`harness-reviewer` usa el nivel 2 solo cuando el cambio toca API, autenticación o datos: `claude-opus-5-6` con esfuerzo `medium`. En los demás casos hereda el nivel aprobado en Gate 1.
