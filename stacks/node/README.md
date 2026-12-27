[← Volver al README principal](../../README.md) · Reglas para agentes: [AGENTS.md](./AGENTS.md)

# Stack Node.js / TypeScript

Este directorio concentra **`AGENTS.md`** (reglas para agentes y humanos), hooks deterministas de cadena de suministro y anti-pisado ESLint, y espacio para hooks futuros en **Node.js**, **TypeScript**, APIs backend, workers y **funciones serverless**.

## Reglas de revisión vs hooks deterministas

El harness distingue **dos capas** de enforcement:

| Capa | Dónde vive | Qué hace | Ejemplo en el repo |
|------|------------|----------|-------------------|
| **Reglas de revisión del arnés (Reviewer)** | `AGENTS.md` del stack (+ fusión con `base/AGENTS.md`) | Obligan a aplicar **criterio semántico**: fail-closed sin tokens fallback, rate limits en admin, `.gitignore` de `.env`, `pnpm-lock.yaml`, `packageManager` fijado a pnpm, `onlyBuiltDependencies` auditado y `minimumReleaseAge`. El agente y el revisor las comprueban al implementar o al revisar PRs. | Secciones *Arquitectura y seguridad* y *Cadena de suministro* (Reviewer) en [`AGENTS.md`](./AGENTS.md) |
| **Hooks deterministas de sintaxis** | `.cursor/hooks.json` + scripts en `.cursor/hooks/` | Bloquean **patrones mecánicos** antes o después de escribir (JSON malformado → deny, literales prohibidos en rutas concretas). | `block-npm.sh`; `block-eslint-config-edit.sh` |

**Por qué la seguridad va en Reviewer y no en hooks:** las reglas de arquitectura (fail-closed en auth/admin, rate limit, `.env` fuera de Git) exigen **semántica y contexto**. Un hook puede denegar una cadena concreta; las reglas de revisión exigen que el diseño del handler (variables de entorno, límites, secretos) sea correcto aunque el diff sea sintácticamente válido. Reducir todo a grep o AST genera falsos positivos y no captura “modo abierto” con sintaxis válida.

Los hooks `block-npm.sh` y `block-eslint-config-edit.sh` cubren **solo** políticas mecánicas; no sustituyen la auditoría de [AGENTS.md](./AGENTS.md).

---

## Seguridad en capa Reviewer

Estas políticas viven en [`AGENTS.md`](./AGENTS.md) y se validan en **implementación + Gate 2 (PR)**, no con un grep universal:

| Tema | Qué exige el Reviewer |
|------|------------------------|
| **Auth fail-closed** | Sin contraseñas, PINs ni tokens por defecto en producción (`?? 'dev'`, `|| 'changeme'`). Rutas admin/autenticadas deben responder **503/401** si falta secreto válido, sin “modo abierto”. |
| **Rate limiting** | No solo en `POST` públicos: también en rutas **autenticadas/admin** (`GET`, `PATCH`, …). Exceso → **429** + **`Retry-After`** cuando aplique. |
| **Secretos y `.env`** | Cero secretos reales en Git; `.gitignore` de `.env` / `.env.*`; solo `.env.example` con placeholders vacíos; secretos en el proveedor de despliegue o un vault. |
| **Comparación de tokens** | `crypto.timingSafeEqual` (u equivalente) en secretos; timeouts en `fetch` saliente; validación de esquema antes de negocio. |

Resumen extendido en el mismo archivo: validación de entradas, endpoints públicos, webhooks y TypeScript estricto en fronteras públicas.

---

## Cadena de suministro (pnpm v10+)

**Riesgo:** `npm`/`npx` facilitan ejecución de scripts de lifecycle en dependencias transitivas, lockfiles heterogéneos y installs sin política de “edad” de paquetes.

**Política determinista:** `block-npm.sh` (fail-closed) en `beforeShellExecution` y `preToolUse`:

- Deniega invocaciones reales de `npm` y `npx` (incl. rutas absolutas, pipelines `&&` / `|`, subshells).
- Deniega crear o editar `package-lock.json`.
- JSON vacío/malformado o ausencia de `node`/`python3` → **deny**.
- Permite `pnpm`, `pnpm dlx`, `pnpm run`.

Queda prohibido `npm`, `npx` y `package-lock.json`. Usa `pnpm install`, `pnpm run` y `pnpm dlx`.

Plantillas de referencia (se copian al aplicar el harness si el destino aún no las tiene):

- [`pnpm-workspace.yaml`](./pnpm-workspace.yaml) — `minimumReleaseAge: 1440`, `onlyBuiltDependencies`, `ignoreScripts`
- [`.npmrc`](./.npmrc) — `engine-strict` e `ignore-scripts`

En `package.json` del proyecto: `"packageManager": "pnpm@10.34.10"`, exactamente. Es la versión de todos los proyectos y la fija agent-harness (`harness pnpm-version` la imprime); el hook `pnpm-version` bloquea otra. Este stack no instala `pre-commit`: la comprobación del archivo entero es `harness pnpm-version --check`, que conviene llamar desde el CI del proyecto.

**Regla Reviewer** (no hook): `pnpm-lock.yaml` presente; `"packageManager"` en la versión del arnés; `onlyBuiltDependencies` auditado y `minimumReleaseAge` en proyectos nuevos.

Detalle de supply-chain también en [stacks/react/README.md](../react/README.md#cadena-de-suministro-pnpm-v10) (mismo hook, stack frontend).

---

## Anti-pisado de configuración ESLint

**Problema:** debilitar o sobrescribir `eslint.config.*` / `.eslintrc*` para obtener lint en verde sin cumplir las reglas del proyecto.

**Política determinista:** `block-eslint-config-edit.sh` (fail-closed) en `preToolUse` (`Write|Edit|StrReplace|MultiEdit`) y `beforeShellExecution`:

- Deniega crear, editar, sobrescribir o borrar los archivos de config ESLint estándar (misma lista que en [stacks/react/README.md](../react/README.md#anti-pisado-de-configuración-eslint)).
- JSON vacío o malformado, o ausencia de `node`/`python3` → **deny**.
- En proyectos con stack React, `block-shell-bypass.sh` refuerza el cierre por shell.

`apply-harness.sh` conserva ESLint existente en el destino salvo `--force-eslint-config`.

---

## CI en `develop` y `main`

Los workflows de CI del harness (`.github/workflows/ci.yml` en este repo y la plantilla React) disparan en `push` y `pull_request` sobre **`develop` y `main`**, alineado con Gitflow (`feature` → `develop` → Preview → `main`). En proyectos Node, lint, typecheck y tests del proyecto deben ejecutarse en esos mismos eventos cuando el repo tenga workflow.

Plantilla de referencia para frontends que comparten monorepo: [stacks/react/.github/workflows/ci.yml](../react/.github/workflows/ci.yml).

---

## Hooks y linters planificados (deterministas)

Además de `block-npm.sh` y `block-eslint-config-edit.sh`, cuando se implementen otros hooks vivirán en `.cursor/hooks.json` y scripts bajo `.cursor/hooks/`:

| Idea | Objetivo |
|------|----------|
| Secretos hardcodeados | Detectar patrones obvios (API keys, JWT en literales, `.env` fuera de `.gitignore`) |
| `fetch` sin timeout | Exigir `AbortSignal` / timeout en llamadas salientes |
| `eval` / `new Function` | Bloquear ejecución dinámica en código de producto |
| Payload sin validación | Alertar handlers que lean `req.body` sin esquema |
| `pre-commit` / CI | `tsc --noEmit`, ESLint server, pruebas de handlers críticos |

---

## Aplicar el stack

```bash
./scripts/apply-harness.sh node <proyecto>
```

Fusiona `AGENTS.md` y registra `block-npm.sh` y `block-eslint-config-edit.sh`. Fullstack:

```bash
./scripts/apply-harness.sh react node postgres <proyecto>
```

La fusión de `.cursor/hooks.json` conserva los hooks de React y añade los de node sin duplicados. Ver [README principal — apply-harness.sh](../../README.md#fusión-multi-stack--scriptsapply-harnesssh).