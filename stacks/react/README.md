# Stack React

Este directorio concentra **reglas duras**, **hooks deterministas** y plantillas de toolchain del stack **React**.

## Capas de enforcement

| Capa | Dónde vive | Qué hace |
|------|------------|----------|
| **Hook determinista** | `.cursor/hooks.json` + `.cursor/hooks/` | Bloqueo mecánico fail-closed: `useEffect` en `src/`/`app/`, bypass de shell, **`npm` / `npx` / `package-lock.json`**, anti-pisado de `eslint.config.*` / `.eslintrc*`. |
| **Regla de revisión (Reviewer)** | `AGENTS.md` | En proyectos nuevos: `pnpm-lock.yaml`, `packageManager` fijado a pnpm, `onlyBuiltDependencies` auditado y `minimumReleaseAge`. |
| **ESLint + git hooks + CI** | `eslint.config.js`, `.githooks/`, `.github/workflows/ci.yml` | Lint y build con **pnpm** (`pnpm run lint`, `pnpm run build`). CI en `push`/`pull_request` sobre **`develop` y `main`**. |

## Cadena de suministro (pnpm v10+)

Queda prohibido `npm`, `npx` y `package-lock.json`. Usa:

```bash
pnpm install
pnpm run lint
pnpm run build
pnpm dlx <paquete>
```

El hook `block-npm.sh` aplica el bloqueo determinista. El Reviewer verifica el lockfile de pnpm, el campo `packageManager` y la política de scripts / `minimumReleaseAge`.

Plantillas de referencia (se copian al aplicar el harness si el destino aún no las tiene):

- [`pnpm-workspace.yaml`](./pnpm-workspace.yaml) — `minimumReleaseAge: 1440`, `onlyBuiltDependencies`, `ignoreScripts`
- [`.npmrc`](./.npmrc) — `engine-strict` e `ignore-scripts`

En `package.json` del proyecto:

```json
{
  "packageManager": "pnpm@10.33.4"
}
```

## Aplicar

```bash
./scripts/apply-harness.sh react <ruta-proyecto>
```

Fullstack: `./scripts/apply-harness.sh react node postgres <ruta-proyecto>`. El script **fusiona** `.cursor/hooks.json` y conserva los hooks de React junto con `block-npm.sh`.
