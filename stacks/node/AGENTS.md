# Reglas del stack Node.js / TypeScript

Estas reglas se fusionan con `base/AGENTS.md` al aplicar el harness. Aplican a **backend Node**, **TypeScript** y **funciones serverless** (rutas API, funciones de corta vida).

## Naturaleza de estas reglas (revisión del arnés, no hooks)

Las secciones de **arquitectura y seguridad** de este archivo son **reglas de revisión del arnés** (Reviewer / `AGENTS.md`): el agente y los revisores humanos deben aplicarlas con **semántica y contexto** al leer o escribir código. No son equivalentes a los **hooks deterministas de sintaxis** del stack (por ejemplo, el bloqueo mecánico de `useEffect` en `stacks/react/` vía `preToolUse`, o el bloqueo de `npm` / `npx` / `package-lock.json` vía `block-npm.sh`).

El cumplimiento de las reglas de arquitectura y seguridad se valida en **revisión de código**, **CI del proyecto destino** y la puerta de entrega del harness — no por un script que escanee cada patrón posible. Los hooks `block-npm.sh` y `block-eslint-config-edit.sh` cubren solo políticas mecánicas: cadena de suministro (`npm`, `npx`, `package-lock.json`) y anti-pisado de la configuración de ESLint.

## Arquitectura y seguridad (revisión obligatoria)

### Sin fallbacks de credenciales en producción (fail-closed)

- **Prohibido** usar contraseñas, PINs, API keys o tokens **por defecto** o de “demo” cuando falte configuración (`process.env.ADMIN_TOKEN ?? 'dev123'`, `|| 'changeme'`, literales tipo `const ADMIN_PIN = 1234` en código de producto, etc.).
- Toda ruta **autenticada** o **de administración** debe **fallar cerrado** (*fail-closed*) si la variable de entorno o el secreto requerido no está definido o es inválido: responde **503** o **401** coherente con el contrato de la API, **sin** degradar a modo abierto ni a credenciales embebidas.
- **No** dejar pistas visibles en el frontend (texto de ayuda, placeholders, consola, comentarios en bundles) que revelen PINs demo, tokens de prueba o nombres de variables secretas.

### Rate limiting en rutas sensibles y autenticadas

- **Obligatorio** rate limiting no solo en endpoints públicos de escritura (`POST` login, registro, webhooks), sino también en rutas **autenticadas** y de **admin** en **lectura y modificación** (`GET`, `PATCH`, `DELETE`, etc.) para frenar fuerza bruta, enumeración y abuso de sesiones.
- Ante exceso de solicitudes: responde **`429 Too Many Requests`** e incluye cabecera **`Retry-After`** (segundos o fecha HTTP) cuando el middleware o el edge lo permitan.
- Ajusta ventanas y límites según el riesgo (panel admin más estricto que listados públicos cacheables).

### Cero secretos y archivos `.env` en Git

- **Ningún** secreto de producción en el repositorio: ni en código, ni en commits, ni en artefactos de build.
- El **`.gitignore`** del proyecto debe ignorar `.env` y `.env.*`, permitiendo **solo** `.env.example` (o equivalente) con **placeholders vacíos** o valores ficticios claramente no secretos — nunca valores reales.
- Los secretos viven **únicamente** en el proveedor de despliegue (variables de entorno del proveedor, vault del equipo, secretos de CI). No confíes en `.env` commiteado “solo para desarrollo” con claves reales.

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
- `package.json` fija exactamente `"packageManager": "pnpm@10.34.10"`. Es la versión de pnpm de todos los proyectos y la decide agent-harness: no la cambies. El hook `pnpm-version` bloquea otra versión en `package.json` y los comandos que eligen otra (`corepack use pnpm@…`, `pnpm dlx pnpm@…`, `pnpm self-update`).
- Lifecycle scripts bloqueados: `onlyBuiltDependencies` auditado (lista explícita) y/o `ignoreScripts`.
- `minimumReleaseAge` (recomendado `1440`) en `pnpm-workspace.yaml`.

Plantillas de referencia: `stacks/node/pnpm-workspace.yaml` y `stacks/node/.npmrc`.

## Anti-pisado de la configuración de ESLint

En proyectos Node la config del linter (`eslint.config.js|mjs|cjs|ts` y `.eslintrc*`) es zona protegida. Un agente **no** debe debilitarla, desactivarla ni pisarla para hacer pasar un check o romper reglas propias del servicio.

### Hook determinista

`.cursor/hooks/block-eslint-config-edit.sh` (fail-closed) se registra en `preToolUse` (`Write|Edit|StrReplace|MultiEdit`) y `beforeShellExecution`:

- Deniega crear, editar, sobrescribir o borrar esos archivos (también por redirección o `rm`/`cp` en shell).
- JSON vacío o malformado → **deny**.

`apply-harness.sh` no pisa un `eslint.config.*` / `.eslintrc*` ya existente en el destino.

## CI en `develop` y `main`

Los workflows de CI del harness y la plantilla React disparan en `push` y `pull_request` sobre **`develop` y `main`** (Gitflow: `feature` → `develop` → Preview → `main`). En Node, lint, typecheck y tests del proyecto deben ejecutarse en esos mismos eventos cuando el repo tenga workflow.

## Validación de entradas

- Toda ruta pública o autenticada debe validar **body**, **query** y parámetros de ruta con un esquema explícito (Zod, valibot, etc.) **antes** de lógica de negocio o acceso a datos.
- Respuestas de error de validación: códigos HTTP coherentes (400), sin filtrar stack traces al cliente.
- Rechaza payloads con campos extra no esperados cuando el esquema lo permita (`strict` / `strip` según convención del proyecto).

## Endpoints públicos

- Complementa la sección **Rate limiting** anterior: en rutas públicas, prioriza login, registro, recuperación de contraseña y webhooks expuestos.
- En formularios orientados a bots, usa **honeypot** u otra señal barata además del rate limit cuando el producto lo requiera.
- No confíes en cabeceras como `X-Forwarded-For` sin entender la cadena de proxies del despliegue.

## Secretos y autenticación

- **Cero** secretos de producción en código fuente, commits o logs. Usa variables de entorno y el gestor de secretos del entorno.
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
