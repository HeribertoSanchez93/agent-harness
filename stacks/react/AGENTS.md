# Reglas del stack React

Estas reglas se fusionan con `base/AGENTS.md` al aplicar el harness. El stack **react** prioriza UI predecible sin efectos secundarios implícitos en `src/`.

## Prohibición de `useEffect` y `useLayoutEffect` en `src/`

En archivos bajo `src/` con extensión `.ts`, `.tsx`, `.js` o `.jsx`:

- **Prohibido:** `useEffect`, `useLayoutEffect`, importaciones desde `react` de esos símbolos, y llamadas del estilo `React.useEffect` / `React.useLayoutEffect`.
- **Permitido:** `useState` y demás hooks que no sean efectos de montaje/actualización para lógica que deba vivir en render, manejadores de eventos o APIs declarativas (CSS, props derivadas, etc.).

### Capas de enforcement (deterministas)

`harness apply` instala los checks del binario. Un proyecto instalado con el script anterior puede seguir teniendo los scripts `.sh`; el nombre del check es el que cuenta.

1. **preToolUse** (`harness check use-effect`): bloquea la escritura antes de que el agente persista código prohibido.
2. **preToolUse** y **beforeShellExecution** (`harness check pnpm-only`): bloquea `npm`, `npx` y la creación o edición de `package-lock.json`.
3. **preToolUse** y **beforeShellExecution** (`harness check lint-config`): bloquea crear, editar, sobrescribir o borrar `eslint.config.*` y `.eslintrc*` (fail-closed).
4. **beforeShellExecution** (`harness check shell-bypass`): bloquea `--no-verify`, cambiar `core.hooksPath` y escribir por shell en zonas protegidas o en código de producto.
5. **beforeShellExecution** y **preToolUse** (`harness check pnpm-version`): bloquea otra versión de pnpm que la del arnés.
6. **postToolUse** (`.cursor/hooks/post-edit-lint.sh`): ejecuta ESLint sobre el archivo editado y devuelve contexto si falla.
7. **ESLint** (`eslint.config.js` en la raíz del proyecto): falla en CI y local con las mismas reglas.
8. **pre-commit** (`.githooks/pre-commit`): ejecuta `pnpm run lint` y rechaza el commit si hay errores.
9. **CI** (`.github/workflows/ci.yml`): `pnpm run lint` y `pnpm run build` en PRs y pushes a **`develop` y `main`**, y `typecheck` y pruebas si el proyecto define esos scripts.

No entregues trabajo en React sin que las capas sean coherentes (0 errores de lint, build, typecheck y pruebas).

## Cadena de suministro: pnpm obligatorio (npm / npx prohibidos)

En proyectos React queda prohibido usar **`npm`**, **`npx`** y **`package-lock.json`**. El gestor obligatorio es **pnpm v10+**.

### Hook determinista

`harness check pnpm-only` (fail-closed) se registra en `beforeShellExecution` y `preToolUse`:

- Deniega invocaciones reales de `npm` y `npx` (`npm install`, `npm ci`, `npm i`, `npm run`, `npm exec`, `npx create-vite`, rutas como `/usr/bin/npm`, encadenados `&&` / `;` / `|`, subshells y `bash -c`).
- Deniega crear o editar `package-lock.json` (redirecciones de shell y herramientas Write/Edit/StrReplace).
- Si la entrada no se puede evaluar, **deniega** (nunca abre por defecto).
- Permite `pnpm`, `pnpm dlx`, `pnpm exec`, `pnpm run` y menciones de la palabra `npm` en texto que no ejecuta el binario (p. ej. `git commit -m "..."`).

Sustituye `npx <pkg>` por `pnpm dlx <pkg>` o `pnpm exec <pkg>` y `npm run <script>` por `pnpm run <script>`.

### Regla de revisión (Reviewer)

El Reviewer y el agente deben comprobar en proyectos nuevos (y al migrar):

- Existe **`pnpm-lock.yaml`** y no hay `package-lock.json`.
- `package.json` fija exactamente `"packageManager": "pnpm@10.34.10"`. Es la versión de pnpm de todos los proyectos y la decide agent-harness: no la cambies. El hook `pnpm-version` bloquea otra versión en `package.json` y los comandos que eligen otra (`corepack use pnpm@…`, `pnpm dlx pnpm@…`, `pnpm self-update`).
- Lifecycle scripts bloqueados: `onlyBuiltDependencies` auditado (lista explícita; vacía hasta revisar el árbol) y/o `ignoreScripts`.
- `minimumReleaseAge` (recomendado `1440`) en `pnpm-workspace.yaml`.

Plantillas de referencia: `stacks/react/pnpm-workspace.yaml` y `stacks/react/.npmrc`.

## Comandos obligatorios antes de dar por cerrado un cambio

```bash
pnpm run lint       # debe terminar con 0 errores
pnpm run build      # debe terminar con 0 errores
pnpm run typecheck  # debe terminar con 0 errores
pnpm test           # o el script de pruebas del proyecto; 0 errores
```

Si el proyecto aún no define estos scripts, créalos o documenta la excepción acordada con el equipo; por defecto el harness asume que existen. Un comando que no existe no cuenta como aprobado.

## Pruebas de interfaz en el navegador

Todo cambio de interfaz (UI, layout, estilos, rutas, estado de cliente o datos renderizados) se prueba en un **navegador real** con **Playwright**. Lo ejecuta `harness-tester` desde la terminal. No uses subagentes de navegador ni de uso del escritorio.

Usa solo pnpm: `pnpm exec playwright`, nunca `npx`. Respeta lifecycle scripts bloqueados y `minimumReleaseAge`.

### Si el proyecto todavía no tiene Playwright

Quien implementa, **antes** de lanzar al Tester:

1. Añade la dependencia de desarrollo con `pnpm add -D @playwright/test`. Si pnpm rechaza la versión por `minimumReleaseAge`, espera o elige una versión que ya tenga más de 24 horas publicada. No bajes esa política.
2. Como `ignoreScripts` está activo, el postinstall no descarga el navegador. Instálalo con `pnpm exec playwright install chromium`. No hace falta añadir Playwright a `onlyBuiltDependencies` solo por esto.
3. Escribe `playwright.config` y la prueba que cubre el cambio. El Tester no escribe código de producto ni la prueba.
4. Deja un script `test:e2e` (`playwright test`) o el equivalente del proyecto.

Si falta el paquete, el navegador o la prueba, el Tester lo reporta y **no aprueba**. El Tester puede ejecutar `pnpm exec playwright install chromium` si el paquete ya está y solo falta el navegador; no añade dependencias ni escribe la prueba.

### Cómo se ejecuta

```bash
pnpm exec playwright test
```

o `pnpm run test:e2e` si el proyecto ya lo define. El reporte del Tester dice qué se probó en el navegador y con qué resultado. Si no se pudo ejecutar, no cuenta como aprobado.

## Patrones preferidos en lugar de efectos

- Valores derivados: calcúlalos en el cuerpo del componente durante el render.
- Reacción a usuario: `onClick`, `onSubmit`, `onChange`, etc.
- Sincronización con URL o servidor: patrones declarativos del framework (loaders, Server Components, etc.) según la versión de React del proyecto.
- Estilos y layout: CSS, variables CSS, clases condicionales en render.

## Anti-pisado de la configuración de ESLint

La config del linter es zona protegida. Un agente **no** debe debilitar, desactivar ni reescribir `eslint.config.js` / `eslint.config.mjs` / `eslint.config.cjs` / `eslint.config.ts` ni `.eslintrc*` para hacer pasar un check o sustituir reglas propias del proyecto.

### Hook determinista

`harness check lint-config` (fail-closed) se registra en `preToolUse` (`Write|Edit|StrReplace|MultiEdit`) y `beforeShellExecution`:

- Deniega escritura o edición de esos archivos.
- Entrada vacía o malformada → **deny**.
- `harness check shell-bypass` impide además sobrescribirlos o borrarlos por shell (`sed`, redirecciones, `tee`, `rm`, `cp`).

`harness apply` conserva un `eslint.config.*` / `.eslintrc*` ya presente en el destino (aviso en consola). Solo copia la plantilla del stack si no hay config; `--force-eslint-config` fuerza la copia.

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
