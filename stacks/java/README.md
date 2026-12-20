# Stack Java (reservado)

Este directorio está preparado para futuras **reglas duras** y **hooks deterministas** del stack Java.

## Reglas acordadas (futuras)

### Hibernate / Spring Data: `findAll()` sin argumentos

En repositorios JPA, **está prohibido** invocar `findAll()` **sin argumentos** (carga completa de la tabla en memoria). Está **permitido** el uso paginado `findAll(Pageable pageable)` y consultas acotadas (`findAllBy…`, `@Query` con `LIMIT`, etc.).

Cuando el stack Java esté implementado, esta regla vivirá en hooks `preToolUse`, linters (p. ej. ArchUnit o SpotBugs custom) y en `AGENTS.md`.

## Planificado

- **Checkstyle** y/o **SpotBugs**: calidad y bugs potenciales en CI y hooks locales.
- **Maven/Gradle**: integración de `verify` como puerta obligatoria en `AGENTS.md`.
- **`.cursor/hooks.json`**: validaciones mecánicas antes de escribir en `src/main/java`.
- **`AGENTS.md`**: capas (dominio, aplicación, infra), manejo de excepciones y pruebas.

Mientras no exista implementación, usa `base/AGENTS.md` solo o espera a que se añada el stack completo antes de `./scripts/apply-harness.sh java <proyecto>`.