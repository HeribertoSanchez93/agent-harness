# Stack Node.js / TypeScript

Este directorio concentra **`AGENTS.md`** (reglas para agentes y humanos), el hook determinista de cadena de suministro y el espacio para hooks futuros en **Node.js**, **TypeScript**, APIs backend, workers y **Vercel Serverless Functions**.

## Reglas de revisión vs hooks deterministas

El harness distingue **dos capas** de enforcement:

| Capa | Dónde vive | Qué hace | Ejemplo en el repo |
|------|------------|----------|-------------------|
| **Reglas de revisión del arnés (Reviewer)** | `AGENTS.md` del stack (+ fusión con `base/AGENTS.md`) | Obligan a aplicar **criterio semántico**: fail-closed sin tokens fallback, rate limits en admin, `.gitignore` de `.env`, `pnpm-lock.yaml`, `packageManager` fijado a pnpm, `onlyBuiltDependencies` auditado y `minimumReleaseAge`. El agente y el revisor las comprueban al implementar o al revisar PRs. | Secciones *Arquitectura y seguridad* y *Cadena de suministro* (Reviewer) en `stacks/node/AGENTS.md` |
| **Hooks deterministas de sintaxis** | `.cursor/hooks.json` + scripts en `.cursor/hooks/` | Bloquean **patrones mecánicos** antes o después de escribir (JSON malformado → deny, literales prohibidos en rutas concretas). | `stacks/react/`: ban de `useEffect` en `src/`/`app/` vía `block-use-effect.sh`. `stacks/node/`: ban de `npm` / `npx` / `package-lock.json` vía `block-npm.sh` y anti-pisado de ESLint vía `block-eslint-config-edit.sh` |

**Importante:** las reglas de seguridad de arquitectura (fail-closed en auth/admin, rate limit, `.env` fuera de Git) son del primer tipo (**revisión / Reviewer**). No se confunden con un hook como el ban de `useEffect` o `block-npm.sh`: un hook puede denegar una cadena concreta; las reglas de revisión exigen que el diseño del handler (variables de entorno, límites, secretos) sea correcto aunque el diff sea sintácticamente válido.

El hook `block-npm.sh` **complementa** estas reglas en la política mecánica de cadena de suministro; no todas las políticas de seguridad se pueden reducir a grep o AST sin falsos positivos.

## Cadena de suministro (pnpm v10+)

Queda prohibido `npm`, `npx` y `package-lock.json`. Usa `pnpm install`, `pnpm run` y `pnpm dlx`.

Plantillas de referencia (se copian al aplicar el harness si el destino aún no las tiene):

- [`pnpm-workspace.yaml`](./pnpm-workspace.yaml) — `minimumReleaseAge: 1440`, `onlyBuiltDependencies`, `ignoreScripts`
- [`.npmrc`](./.npmrc) — `engine-strict` e `ignore-scripts`

En `package.json` del proyecto: `"packageManager": "pnpm@10.33.4"` (o otra v10+ fijada por el equipo).

## Reglas en `AGENTS.md` (revisión — vigentes)

Al ejecutar `./scripts/apply-harness.sh node <proyecto>`, se fusionan con `base/AGENTS.md`:

### Arquitectura y seguridad (Reviewer)

- **Fail-closed en auth/admin:** sin contraseñas, PINs ni tokens fallback por defecto en producción; sin pistas demo en el frontend.
- **Rate limiting:** obligatorio en endpoints sensibles **y** autenticados/admin (`GET`/`PATCH`/`DELETE`, no solo `POST` públicos); respuesta `429` + `Retry-After`.
- **Secretos:** cero `.env` reales en Git; `.gitignore` con `.env` y `.env.*`; solo `.env.example` con placeholders vacíos; secretos solo en el proveedor (Vercel, etc.).

### Cadena de suministro (Reviewer)

- `pnpm-lock.yaml` presente; sin `package-lock.json`.
- `"packageManager": "pnpm@…"` fijado.
- `onlyBuiltDependencies` auditado y `minimumReleaseAge` (p. ej. `1440`) en proyectos nuevos.

### Operación y calidad (Reviewer)

- Validación estricta de entradas (body, query, rutas) antes de negocio o datos.
- Sin secretos de producción en código ni logs; comparación timing-safe de tokens.
- Timeouts cortos en llamadas salientes y verificación de firmas en webhooks.
- TypeScript estricto en fronteras públicas.

Detalle completo en [`AGENTS.md`](./AGENTS.md).

## Hooks y linters planificados (deterministas)

Además de `block-npm.sh` y `block-eslint-config-edit.sh` (fail-closed: no editar ni pisar `eslint.config.*` / `.eslintrc*`), cuando se implementen otros hooks vivirán en `.cursor/hooks.json` y scripts bajo `.cursor/hooks/`:

| Idea | Objetivo |
|------|----------|
| Secretos hardcodeados | Detectar patrones obvios (API keys, JWT en literales, `.env` fuera de `.gitignore`) |
| `fetch` sin timeout | Exigir `AbortSignal` / timeout en llamadas salientes |
| `eval` / `new Function` | Bloquear ejecución dinámica en código de producto |
| Payload sin validación | Alertar handlers que lean `req.body` sin esquema |
| `pre-commit` / CI | `tsc --noEmit`, ESLint server, pruebas de handlers críticos |

Aplica el stack con:

```bash
./scripts/apply-harness.sh node <proyecto>
```

para fusionar `AGENTS.md` y registrar `block-npm.sh` y `block-eslint-config-edit.sh`. En proyectos fullstack:

```bash
./scripts/apply-harness.sh react node postgres <proyecto>
```

La fusión de `.cursor/hooks.json` conserva los hooks de React y añade `block-npm.sh` y `block-eslint-config-edit.sh` sin duplicados.
