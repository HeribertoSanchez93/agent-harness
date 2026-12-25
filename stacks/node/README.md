# Stack Node.js / TypeScript

Este directorio concentra **reglas duras**, el hook determinista de cadena de suministro y el espacio para hooks futuros del stack **Node.js** y **TypeScript**: APIs backend, workers y **Vercel Serverless Functions**.

## Capas de enforcement

| Capa | Dónde vive | Qué hace |
|------|------------|----------|
| **Hook determinista** | `.cursor/hooks.json` + `.cursor/hooks/block-npm.sh` | Bloqueo mecánico fail-closed de **`npm`**, **`npx`** y **`package-lock.json`**. JSON vacío o malformado, o ausencia de `node`/`python3`, deniega. |
| **Regla de revisión (Reviewer)** | `AGENTS.md` | En proyectos nuevos: `pnpm-lock.yaml`, `packageManager` fijado a pnpm, `onlyBuiltDependencies` auditado y `minimumReleaseAge`. El resto de reglas Node (validación, secretos, timeouts) también se revisan con criterio semántico. |

## Cadena de suministro (pnpm v10+)

Queda prohibido `npm`, `npx` y `package-lock.json`. Usa `pnpm install`, `pnpm run` y `pnpm dlx`.

Plantillas de referencia (se copian al aplicar el harness si el destino aún no las tiene):

- [`pnpm-workspace.yaml`](./pnpm-workspace.yaml) — `minimumReleaseAge: 1440`, `onlyBuiltDependencies`, `ignoreScripts`
- [`.npmrc`](./.npmrc) — `engine-strict` e `ignore-scripts`

En `package.json` del proyecto: `"packageManager": "pnpm@10.33.4"` (o otra v10+ fijada por el equipo).

## Reglas base (revisión)

Documentadas en `AGENTS.md` de este stack y fusionadas con `base/AGENTS.md` al aplicar el harness:

- Validación estricta de entradas (body, query, headers) antes de lógica de negocio.
- Sin secretos de producción en código; variables de entorno y gestores de secretos.
- Timeouts cortos en `fetch` y clientes HTTP hacia servicios externos y webhooks.
- Comparación de tokens y secretos con `crypto.timingSafeEqual` (tiempo constante).
- Tipado estricto en TypeScript; evitar `any` en fronteras públicas.

## Hooks y linters planificados (deterministas)

Además de `block-npm.sh`, cuando se implementen otros hooks vivirán en `.cursor/hooks.json` y scripts bajo `.cursor/hooks/`:

| Idea | Objetivo |
|------|----------|
| Secretos hardcodeados | Detectar patrones tipo API keys, JWT en literales o `.env` commiteado |
| `fetch` sin timeout | Exigir `AbortSignal` / timeout en llamadas salientes |
| `eval` / `new Function` | Bloquear ejecución dinámica de código en rutas de producto |
| Payload sin validación | Alertar o denegar handlers que lean `req.body` sin esquema (Zod, valibot, etc.) |
| `pre-commit` / CI | `tsc --noEmit`, ESLint server, pruebas unitarias de handlers críticos |

Aplica el stack con:

```bash
./scripts/apply-harness.sh node <proyecto>
```

Fullstack: `./scripts/apply-harness.sh react node postgres <proyecto>`. La fusión de `.cursor/hooks.json` conserva los hooks de React y añade `block-npm.sh` sin duplicados.