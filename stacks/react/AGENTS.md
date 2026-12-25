# Reglas del stack React

Estas reglas se fusionan con `base/AGENTS.md` al aplicar el harness. El stack **react** prioriza UI predecible sin efectos secundarios implícitos en `src/`.

## Prohibición de `useEffect` y `useLayoutEffect` en `src/`

En archivos bajo `src/` con extensión `.ts`, `.tsx`, `.js` o `.jsx`:

- **Prohibido:** `useEffect`, `useLayoutEffect`, importaciones desde `react` de esos símbolos, y llamadas del estilo `React.useEffect` / `React.useLayoutEffect`.
- **Permitido:** `useState` y demás hooks que no sean efectos de montaje/actualización para lógica que deba vivir en render, manejadores de eventos o APIs declarativas (CSS, props derivadas, etc.).

### Capas de enforcement (deterministas)

1. **preToolUse** (`.cursor/hooks/block-use-effect.sh`): bloquea la escritura antes de que el agente persista código prohibido.
2. **preToolUse** (`.cursor/hooks/block-npm.sh`): bloquea la creación o edición de `package-lock.json`.
3. **postToolUse** (`.cursor/hooks/post-edit-lint.sh`): ejecuta ESLint sobre el archivo editado y devuelve contexto si falla.
4. **ESLint** (`eslint.config.js` en la raíz del proyecto): falla en CI y local con las mismas reglas.
5. **pre-commit** (`.githooks/pre-commit`): ejecuta `pnpm run lint` y rechaza el commit si hay errores.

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
- `package.json` fija `"packageManager": "pnpm@…"`.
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

## ESLint

La configuración flat vive en `eslint.config.js` (copiada desde este stack). No debilitar estas reglas en `src/` sin aprobación explícita del equipo.
