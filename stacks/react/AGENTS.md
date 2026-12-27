# Reglas del stack React

Estas reglas se fusionan con `base/AGENTS.md` al aplicar el harness. El stack **react** prioriza UI predecible sin efectos secundarios implícitos en `src/`.

## Prohibición de `useEffect` y `useLayoutEffect` en `src/`

En archivos bajo `src/` con extensión `.ts`, `.tsx`, `.js` o `.jsx`:

- **Prohibido:** `useEffect`, `useLayoutEffect`, importaciones desde `react` de esos símbolos, y llamadas del estilo `React.useEffect` / `React.useLayoutEffect`.
- **Permitido:** `useState` y demás hooks que no sean efectos de montaje/actualización para lógica que deba vivir en render, manejadores de eventos o APIs declarativas (CSS, props derivadas, etc.).

### Capas de enforcement (deterministas)

1. **preToolUse** (`.cursor/hooks/block-use-effect.sh`): bloquea la escritura antes de que el agente persista código prohibido.
2. **preToolUse** (`.cursor/hooks/block-npm.sh`): bloquea la creación o edición de `package-lock.json`.
3. **preToolUse** + **beforeShellExecution** (`.cursor/hooks/block-eslint-config-edit.sh`): bloquea crear, editar, sobrescribir o borrar `eslint.config.*` y `.eslintrc*` (fail-closed).
4. **postToolUse** (`.cursor/hooks/post-edit-lint.sh`): ejecuta ESLint sobre el archivo editado y devuelve contexto si falla.
5. **ESLint** (`eslint.config.js` en la raíz del proyecto): falla en CI y local con las mismas reglas.
6. **pre-commit** (`.githooks/pre-commit`): ejecuta `pnpm run lint` y rechaza el commit si hay errores.
7. **CI** (`.github/workflows/ci.yml`): `pnpm run lint` y `pnpm run build` en PRs y pushes a **`develop` y `main`**.

No entregues trabajo en React sin que las capas sean coherentes (0 errores de lint y build).

## Cadena de suministro: pnpm obligatorio (npm / npx prohibidos)

En proyectos React queda prohibido usar **`npm`**, **`npx`** y **`package-lock.json`**. El gestor obligatorio es **pnpm v10+**.

### Hook determinista

`.cursor/hooks/block-npm.sh` (fail-closed) se registra en `beforeShellExecution` y `preToolUse`:

- Deniega invocaciones reales de `npm` y `npx` (`npm install`, `npm ci`, `npm i`, `npm run`, `npm exec`, `npx create-vite`, rutas como `/usr/bin/npm`, encadenados `&&` / `;` / `|`, subshells y `bash -c`).
- Deniega crear o editar `package-lock.json` (redirecciones de shell y herramientas Write/Edit/StrReplace).
- Si falta `node` y `python3`, o el JSON del hook está vacío o malformado, **deniega** (nunca abre por defecto).
- Permite `pnpm`, `pnpm dlx`, `pnpm run` y menciones de la palabra `npm` en texto que no ejecuta el binario (p. ej. `git commit -m "..."`).

Sustituye `npx <pkg>` por `pnpm dlx <pkg>` y `npm run <script>` por `pnpm run <script>`.

### Regla de revisión (Reviewer)

El Reviewer y el agente deben comprobar en proyectos nuevos (y al migrar):

- Existe **`pnpm-lock.yaml`** y no hay `package-lock.json`.
- `package.json` fija exactamente `"packageManager": "pnpm@10.34.10"`. Es la versión de pnpm de todos los proyectos y la decide agent-harness: no la cambies. El hook `pnpm-version` bloquea otra versión en `package.json` y los comandos que eligen otra (`corepack use pnpm@…`, `pnpm dlx pnpm@…`, `pnpm self-update`).
- Lifecycle scripts bloqueados: `onlyBuiltDependencies` auditado (lista explícita; vacía hasta revisar el árbol) y/o `ignoreScripts`.
- `minimumReleaseAge` (recomendado `1440`) en `pnpm-workspace.yaml`.

Plantillas de referencia: `stacks/react/pnpm-workspace.yaml` y `stacks/react/.npmrc`.

## Comandos obligatorios antes de dar por cerrado un cambio

```bash
pnpm run lint    # debe terminar con 0 errores
pnpm run build   # debe terminar con 0 errores
```

Si el proyecto aún no define estos scripts, créalos o documenta la excepción acordada con el equipo; por defecto el harness asume que existen.

## Patrones preferidos en lugar de efectos

- Valores derivados: calcúlalos en el cuerpo del componente durante el render.
- Reacción a usuario: `onClick`, `onSubmit`, `onChange`, etc.
- Sincronización con URL o servidor: patrones declarativos del framework (loaders, Server Components, etc.) según la versión de React del proyecto.
- Estilos y layout: CSS, variables CSS, clases condicionales en render.

## Anti-pisado de la configuración de ESLint

La config del linter es zona protegida. Un agente **no** debe debilitar, desactivar ni reescribir `eslint.config.js` / `eslint.config.mjs` / `eslint.config.cjs` / `eslint.config.ts` ni `.eslintrc*` para hacer pasar un check o sustituir reglas propias del proyecto.

### Hook determinista

`.cursor/hooks/block-eslint-config-edit.sh` (fail-closed) se registra en `preToolUse` (`Write|Edit|StrReplace|MultiEdit`) y `beforeShellExecution`:

- Deniega escritura o edición de esos archivos.
- JSON vacío o malformado → **deny**.
- `block-shell-bypass.sh` impide además sobrescribirlos o borrarlos por shell (`sed`, redirecciones, `tee`, `rm`, `cp`).

`apply-harness.sh` conserva un `eslint.config.*` / `.eslintrc*` ya presente en el destino (aviso en consola). Solo copia la plantilla del stack si no hay config; `--force-eslint-config` fuerza la copia.

## ESLint

La configuración flat vive en `eslint.config.js` (copiada desde este stack solo si el proyecto aún no tiene config de ESLint). No debilitar estas reglas en `src/` sin aprobación explícita del equipo.

La plantilla analiza JavaScript y JSX sin nada más. Para TypeScript usa el parser de Babel, que lee la sintaxis sin depender de la versión de TypeScript del proyecto. Va como dependencia de desarrollo:

```bash
pnpm add -D @babel/core @babel/eslint-parser
```

Esos paquetes piden Node 22.18 o superior; el CI del stack usa Node 22.

Si `pnpm run lint` falla con `Parsing error` en archivos `.ts` o `.tsx`, faltan esas dependencias. Instalarlas es el arreglo: no edites la configuración ni crees otra.

## CI en `develop` y `main`

El workflow copiado desde este stack dispara en `push` y `pull_request` sobre **`develop` y `main`**, alineado con el Gitflow (`feature` → `develop` → Preview → `main`). Así los PRs de features hacia `develop` también pasan lint y build con **pnpm** antes del Preview.
