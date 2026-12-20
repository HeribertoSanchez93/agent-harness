# Stack Python (reservado)

Este directorio está preparado para futuras **reglas duras** y **hooks deterministas** del stack Python.

## Planificado

- **Ruff**: lint y formato en `pre-commit` y posiblemente `postToolUse`.
- **mypy**: comprobación de tipos obligatoria antes de entregar cambios.
- **`.cursor/hooks.json`**: bloqueos `preToolUse` para patrones prohibidos (por ejemplo imports circulares o `eval` en código de producto).
- **`AGENTS.md`**: convenciones específicas (async, capas, tests).

Mientras no exista implementación, usa `base/AGENTS.md` solo o espera a que se añada el stack completo antes de `./scripts/apply-harness.sh python <proyecto>`.