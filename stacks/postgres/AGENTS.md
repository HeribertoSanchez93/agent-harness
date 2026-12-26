# Reglas del stack PostgreSQL

Estas reglas se fusionan con `base/AGENTS.md` al aplicar el harness. Aplican a acceso a datos con **PostgreSQL** (`pg`, drivers serverless, ORM con SQL crudo, etc.).

## Consultas parametrizadas

- **Todas** las consultas que incluyan input variable deben usar parámetros (`$1`, `$2`, …) o el mecanismo parametrizado del ORM. **Prohibido** interpolar strings de usuario en SQL.
- No uses `query(\`SELECT ... ${id}\`)` ni concatenación equivalente en código de producto.

## Listados y paginación

- Toda consulta de listado expuesta a API o UI debe llevar **`LIMIT`** acotado (y `OFFSET`/`cursor` según el patrón del proyecto).
- Evita `SELECT *` en rutas calientes; proyecta solo columnas necesarias.

## Migraciones

- Prefiere migraciones **idempotentes**: `CREATE TABLE IF NOT EXISTS`, `CREATE INDEX IF NOT EXISTS`, comprobar existencia antes de `ALTER` destructivos.
- Una migración por cambio lógico; reversible o documentada cuando no lo sea.
- No mezcles datos de prueba de gran volumen en migraciones de esquema en producción.

## Rendimiento y N+1

- Detecta y elimina **consultas N+1** (bucles que ejecutan una query por fila). Usa joins, `IN (...)`, batch loaders o capacidades del ORM.
- Índices alineados con filtros y ordenaciones reales de las queries del producto.

## Conexiones en serverless

- En funciones de corta vida, usa drivers/pools adaptados (driver serverless, pool con máximo bajo, o proveedor gestionado); el perfil de despliegue dice cuál corresponde.
- No abras una conexión nueva por request sin pool; cierra o devuelve al pool en `finally` / callbacks del driver.
- Timeouts de statement y de conexión acordes al SLA del endpoint.

## Transacciones

- Agrupa escrituras relacionadas en **transacciones**; maneja rollback en error.
- Nivel de aislamiento explícito solo cuando haya requisito; por defecto sigue la convención del proyecto.

## Antes de dar por cerrado un cambio

- Migraciones aplicables en entorno limpio (local o CI) sin error.
- Revisión manual de SQL nuevo: parámetros, límites y ausencia de DDL peligroso accidental.