## Modelos por nivel (perfil xAI)

Traduce los niveles de `AGENTS.md` a modelos concretos. Vale cuando el modelo en uso es de xAI. Es una guía: nada la hace cumplir.

| Nivel | Modelo recomendado |
|-------|-------------------|
| **1 — Análisis / arquitectura muy compleja** | `grok-4.7` con `reasoning_effort: "high"`. Usa `xhigh` **solo** si el usuario lo pide explícitamente. |
| **2 — Código sensible** | `grok-4.7` con `reasoning_effort: "medium"` o `"high"`, o `grok-4.6` con `effort: "high"`. |
| **3 — Boilerplate y producto habitual** | `grok-4.7` con `reasoning_effort: "low"`, `grok-4.6` en `"low"`/`"medium"`, o `composer-2.5`. |
| **4 — Documentación y tareas triviales** | `grok-4.5` con `effort: "low"` o `composer-2.5`. |
