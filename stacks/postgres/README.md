[← Volver al README principal](../../README.md) · Reglas para agentes: [AGENTS.md](./AGENTS.md)

# Stack PostgreSQL (reservado y en evolución)

Este directorio concentra **reglas duras** y el espacio para **hooks deterministas** al trabajar con **PostgreSQL** vía `pg`, **Neon**, **Supabase** u otros drivers compatibles.

## Propósito

- Evitar inyección SQL, fugas de datos por consultas sin límite y patrones N+1 en código aplicado por agentes.
- Alinear migraciones y acceso a datos con el mismo modelo modular que el resto de stacks.

## Estado actual de hooks

| Hoy | Roadmap |
|-----|---------|
| Sin `.cursor/hooks.json` activo; directorio `.cursor/hooks/` reservado (`.gitkeep`) | Hooks para concatenación SQL, `SELECT` sin `LIMIT`, validación de migraciones |

Las políticas vigentes se aplican en capa **Reviewer** vía [`AGENTS.md`](./AGENTS.md) hasta que existan scripts fail-closed.

---

## Reglas base (Reviewer — vigentes hoy)

Documentadas en [`AGENTS.md`](./AGENTS.md):

### Consultas parametrizadas

- Consultas **100 % parametrizadas** (`$1`, `$2`, …); prohibida la concatenación de strings con input de usuario en SQL.
- No uses `query(\`SELECT ... ${id}\`)` ni concatenación equivalente en código de producto.

### Listados y paginación

- Toda consulta de listado expuesta a API o UI debe llevar **`LIMIT`** acotado (y `OFFSET`/`cursor` según el patrón del proyecto).
- Evita `SELECT *` en rutas calientes; proyecta solo columnas necesarias.

### Migraciones

- Prefiere migraciones **idempotentes**: `CREATE TABLE IF NOT EXISTS`, `CREATE INDEX IF NOT EXISTS`, comprobar existencia antes de `ALTER` destructivos.
- Una migración por cambio lógico; reversible o documentada cuando no lo sea.

### Rendimiento y N+1

- Detecta y elimina **consultas N+1** (bucles que ejecutan una query por fila). Usa joins, `IN (...)`, batch loaders o capacidades del ORM.
- Índices alineados con filtros y ordenaciones reales de las queries del producto.

### Conexiones en serverless

- En funciones de corta vida, usa drivers/pools adaptados (**Neon serverless**, pool con máximo bajo, o proveedor gestionado).
- No abras una conexión nueva por request sin pool; cierra o devuelve al pool en `finally` / callbacks del driver.
- Timeouts de statement y de conexión acordes al SLA del endpoint.

### Transacciones y cierre

- Agrupa escrituras relacionadas en **transacciones**; maneja rollback en error.
- Antes de dar por cerrado un cambio: migraciones aplicables en entorno limpio (local o CI) sin error; revisión manual de SQL nuevo (parámetros, límites, ausencia de DDL peligroso accidental).

---

## Hooks y linters planificados (deterministas)

| Idea | Objetivo |
|------|----------|
| Concatenación en `query(...)` | Detectar template literals o `+` con variables en strings SQL |
| `SELECT` sin `LIMIT` | Advertir o bloquear listados sin tope en código de aplicación |
| Migraciones | Validar idempotencia básica y prohibir `DROP` destructivo sin convención |
| `pre-commit` / CI | sqlfluff o analizador custom en `.sql` de migraciones |

El directorio `.cursor/hooks/` está reservado para scripts futuros (hoy solo `.gitkeep`).

---

## Aplicar reglas al proyecto

```bash
./scripts/apply-harness.sh postgres <ruta-proyecto>
```

O combina stacks:

```bash
./scripts/apply-harness.sh react node postgres <ruta-proyecto>
```

Fusión de `AGENTS.md` y hooks con otros stacks: [README principal](../../README.md#fusión-multi-stack--scriptsapply-harnesssh).