# Reglas del stack Node.js / TypeScript

Estas reglas se fusionan con `base/AGENTS.md` al aplicar el harness. Aplican a **backend Node**, **TypeScript** y **funciones serverless** (p. ej. Vercel Functions, rutas API).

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