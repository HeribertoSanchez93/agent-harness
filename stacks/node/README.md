# Stack Node.js / TypeScript (reservado y en evolución)

Este directorio concentra **reglas duras** y el espacio para **hooks deterministas** del stack **Node.js** y **TypeScript**: APIs backend, workers y **Vercel Serverless Functions**.

## Propósito

- Guiar a agentes y humanos con convenciones de seguridad, tipado y límites operativos en código servidor.
- Dejar preparado el mismo patrón modular que `stacks/react/`: `AGENTS.md`, `.cursor/hooks/` y futuros linters en CI.

## Reglas base (documentales hoy)

Documentadas en `AGENTS.md` de este stack y fusionadas con `base/AGENTS.md` al aplicar el harness:

- Validación estricta de entradas (body, query, headers) antes de lógica de negocio.
- Sin secretos de producción en código; variables de entorno y gestores de secretos.
- Timeouts cortos en `fetch` y clientes HTTP hacia servicios externos y webhooks.
- Comparación de tokens y secretos con `crypto.timingSafeEqual` (tiempo constante).
- Tipado estricto en TypeScript; evitar `any` en fronteras públicas.

## Hooks y linters planificados (deterministas)

Cuando se implementen, vivirán en `.cursor/hooks.json` y scripts bajo `.cursor/hooks/`:

| Idea | Objetivo |
|------|----------|
| Secretos hardcodeados | Detectar patrones tipo API keys, JWT en literales o `.env` commiteado |
| `fetch` sin timeout | Exigir `AbortSignal` / timeout en llamadas salientes |
| `eval` / `new Function` | Bloquear ejecución dinámica de código en rutas de producto |
| Payload sin validación | Alertar o denegar handlers que lean `req.body` sin esquema (Zod, valibot, etc.) |
| `pre-commit` / CI | `tsc --noEmit`, ESLint server, pruebas unitarias de handlers críticos |

Mientras no existan hooks mecánicos, aplica `./scripts/apply-harness.sh node <proyecto>` para fusionar `AGENTS.md` y reservar `.cursor/hooks/`.