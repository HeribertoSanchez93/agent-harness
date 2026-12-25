# Reglas del stack Node.js / TypeScript

Estas reglas se fusionan con `base/AGENTS.md` al aplicar el harness. Aplican a **backend Node**, **TypeScript** y **funciones serverless** (p. ej. Vercel Functions, rutas API).

## Cadena de suministro: pnpm obligatorio (npm / npx prohibidos)

En proyectos Node queda prohibido usar **`npm`**, **`npx`** y **`package-lock.json`**. El gestor obligatorio es **pnpm v10+** (bloqueo de lifecycle scripts por defecto, `minimumReleaseAge` y lista explícita `onlyBuiltDependencies`).

### Hook determinista

`.cursor/hooks/block-npm.sh` (fail-closed) se registra en `beforeShellExecution` y `preToolUse`:

- Deniega invocaciones reales de `npm` y `npx` (`npm install`, `npm ci`, `npm i`, `npm run`, `npm exec`, `npm pkg`, `npx`, rutas como `/usr/bin/npm`, encadenados `&&` / `;` / `|`, subshells y `bash -c`).
- Deniega crear o editar `package-lock.json`.
- Si falta `node` y `python3`, o el JSON del hook está vacío o malformado, **deniega**.
- Permite `pnpm`, `pnpm dlx`, `pnpm run` y texto que solo menciona `npm` sin ejecutar el binario.

Sustituye `npx <pkg>` por `pnpm dlx <pkg>` y `npm run <script>` por `pnpm run <script>`.

### Regla de revisión (Reviewer)

El Reviewer y el agente deben comprobar en proyectos nuevos (y al migrar):

- Existe **`pnpm-lock.yaml`** y no hay `package-lock.json`.
- `package.json` fija `"packageManager": "pnpm@…"`.
- Lifecycle scripts bloqueados: `onlyBuiltDependencies` auditado (lista explícita) y/o `ignoreScripts`.
- `minimumReleaseAge` (recomendado `1440`) en `pnpm-workspace.yaml`.

Plantillas de referencia: `stacks/node/pnpm-workspace.yaml` y `stacks/node/.npmrc`.

## Validación de entradas

- Toda ruta pública o autenticada debe validar **body**, **query** y parámetros de ruta con un esquema explícito (Zod, valibot, etc.) **antes** de lógica de negocio o acceso a datos.
- Respuestas de error de validación: códigos HTTP coherentes (400), sin filtrar stack traces al cliente.
- Rechaza payloads con campos extra no esperados cuando el esquema lo permita (`strict` / `strip` según convención del proyecto).

## Endpoints públicos

- Aplica **rate limiting** (middleware, edge, o proveedor) en login, registro, recuperación de contraseña y webhooks expuestos.
- En formularios orientados a bots, usa **honeypot** u otra señal barata además del rate limit cuando el producto lo requiera.
- No confíes en cabeceras como `X-Forwarded-For` sin entender la cadena de proxies del despliegue.

## Secretos y autenticación

- **Cero** secretos de producción en código fuente, commits o logs. Usa variables de entorno y el gestor de secretos del entorno (Vercel, etc.).
- Compara tokens, API keys y HMAC con **`crypto.timingSafeEqual`** (o equivalente) sobre buffers de igual longitud; no uses `===` en strings secretos.
- Rota y acota el alcance de claves; no reutilices un mismo secreto para varios propósitos.

## Llamadas externas y webhooks

- Toda llamada saliente (`fetch`, clientes HTTP, SDKs) debe tener **timeout corto** (p. ej. `AbortSignal.timeout(...)` o cliente configurado).
- Reintentos solo donde sea idempotente; con backoff y tope máximo.
- Verifica firmas de webhooks antes de procesar el body.

## TypeScript

- Mantén **tipado estricto** (`strict` en `tsconfig`); evita `any` en bordes públicos (handlers, DTOs, respuestas JSON).
- Tipos compartidos entre cliente y servidor solo cuando exista un paquete o contrato explícito; no dupliques tipos divergentes.

## Antes de dar por cerrado un cambio

- `tsc --noEmit` o el script `typecheck` del proyecto sin errores.
- Lint del stack (ESLint u otro) en 0 errores si el proyecto lo define.
- Pruebas relevantes de handlers o servicios tocados, cuando el repo las tenga.