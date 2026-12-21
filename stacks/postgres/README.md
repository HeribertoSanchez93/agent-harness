# Stack PostgreSQL (reservado y en evolución)

Este directorio concentra **reglas duras** y el espacio para **hooks deterministas** al trabajar con **PostgreSQL** vía `pg`, **Neon**, **Supabase** u otros drivers compatibles.

## Propósito

- Evitar inyección SQL, fugas de datos por consultas sin límite y patrones N+1 en código aplicado por agentes.
- Alinear migraciones y acceso a datos con el mismo modelo modular que el resto de stacks.

## Reglas base (documentales hoy)

Documentadas en `AGENTS.md` de este stack:

- Consultas **100 % parametrizadas** (`$1`, `$2`, …); prohibida la concatenación de strings con input de usuario en SQL.
- `LIMIT` acotado en listados y APIs paginadas.
- Migraciones **idempotentes** cuando sea posible (`CREATE TABLE IF NOT EXISTS`, comprobaciones previas).
- Cierre o liberación correcta de conexiones en entornos **serverless** (pool mínimo, `neon-serverless`, etc.).

## Hooks y linters planificados (deterministas)

| Idea | Objetivo |
|------|----------|
| Concatenación en `query(...)` | Detectar template literals o `+` con variables en strings SQL |
| `SELECT` sin `LIMIT` | Advertir o bloquear listados sin tope en código de aplicación |
| Migraciones | Validar idempotencia básica y prohibir `DROP` destructivo sin convención |
| `pre-commit` / CI | sqlfluff o analizador custom en `.sql` de migraciones |

El directorio `.cursor/hooks/` está reservado para scripts futuros (hoy solo `.gitkeep`).

Aplica reglas al proyecto con:

```bash
./scripts/apply-harness.sh postgres <ruta-proyecto>
```

O combina stacks, por ejemplo: `./scripts/apply-harness.sh react node postgres <ruta-proyecto>`.