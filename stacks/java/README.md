# Stack Java (reservado)

Este directorio está preparado para futuras **reglas duras** y **hooks deterministas** del stack Java.

## Planificado

- **Checkstyle** y/o **SpotBugs**: calidad y bugs potenciales en CI y hooks locales.
- **Maven/Gradle**: integración de `verify` como puerta obligatoria en `AGENTS.md`.
- **`.cursor/hooks.json`**: validaciones mecánicas antes de escribir en `src/main/java`.
- **`AGENTS.md`**: capas (dominio, aplicación, infra), manejo de excepciones y pruebas.

Mientras no exista implementación, usa `base/AGENTS.md` solo o espera a que se añada el stack completo antes de `./scripts/apply-harness.sh java <proyecto>`.