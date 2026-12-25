[← Volver al README principal](../../README.md)

# Stack Java (reservado)

Este directorio está preparado para futuras **reglas duras** y **hooks deterministas** del stack Java. Hoy solo hay documentación acordada; no hay `.cursor/hooks.json`, linters cableados ni `AGENTS.md` en este stack.

## Estado actual

| Hooks / AGENTS | Documentación |
|----------------|---------------|
| **Roadmap** — sin scripts activos | Reglas de paginación y `findAll()` acordadas (esta página) |

Mientras no exista implementación, usa [base/AGENTS.md](../../base/AGENTS.md) solo o espera a que se añada el stack completo antes de `./scripts/apply-harness.sh java <proyecto>` (el directorio existe para documentación; aplicar `java` solo fusionará reglas cuando exista `stacks/java/AGENTS.md`).

---

## Hibernate / Spring Data: `findAll()` sin argumentos

**Idea de diseño:** prohibir `findAll()` **sin argumentos** (carga el contenido completo de la tabla en memoria del proceso JVM). Es incorrecto para listados o APIs paginadas y escala mal en tablas grandes.

En repositorios JPA, **está prohibido** invocar `findAll()` **sin argumentos**.

**Permitido y esperado:**

- `findAll(Pageable pageable)` con `Pageable` acotado (tamaño de página explícito).
- Consultas con límite en el motor: `findAllBy…`, `@Query` con `LIMIT` / `OFFSET`, o APIs de paginación del framework.

### Paginación en el motor de base de datos (no en memoria)

- La paginación debe ejecutarse **dentro del SGBD** (`LIMIT` + `OFFSET`, o mejor **paginación por cursor / keyset** con `WHERE id > :cursor ORDER BY id LIMIT :n`).
- **Keyset pagination** evita el coste creciente de `OFFSET` en páginas altas: cada página se ancla a la última clave vista, no salta filas ya leídas.
- Requiere **índices alineados** con el orden y el filtro de la consulta (p. ej. índice en `(created_at, id)` si se ordena y pagina por esas columnas); sin índice adecuado el motor puede recorrer tablas enteras aunque la API “pida una página”.

Cuando el stack Java esté implementado, esta regla vivirá en hooks `preToolUse`, linters (p. ej. ArchUnit o SpotBugs custom) y en `AGENTS.md`.

---

## Planificado

- **Checkstyle** y/o **SpotBugs**: calidad y bugs potenciales en CI y hooks locales.
- **Maven/Gradle**: integración de `verify` como puerta obligatoria en `AGENTS.md`.
- **`.cursor/hooks.json`**: validaciones mecánicas antes de escribir en `src/main/java`.
- **`AGENTS.md`**: capas (dominio, aplicación, infra), manejo de excepciones y pruebas.

Relacionado con datos: las reglas SQL y `LIMIT` del stack [postgres](../postgres/README.md) aplican al acceso desde servicios Java que hablan con PostgreSQL.