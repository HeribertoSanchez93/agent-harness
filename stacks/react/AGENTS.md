# Reglas del stack React

Estas reglas se fusionan con `base/AGENTS.md` al aplicar el harness. El stack **react** prioriza UI predecible sin efectos secundarios implícitos en `src/`.

## Prohibición de `useEffect` y `useLayoutEffect` en `src/`

En archivos bajo `src/` con extensión `.ts`, `.tsx`, `.js` o `.jsx`:

- **Prohibido:** `useEffect`, `useLayoutEffect`, importaciones desde `react` de esos símbolos, y llamadas del estilo `React.useEffect` / `React.useLayoutEffect`.
- **Permitido:** `useState` y demás hooks que no sean efectos de montaje/actualización para lógica que deba vivir en render, manejadores de eventos o APIs declarativas (CSS, props derivadas, etc.).

### Capas de enforcement (deterministas)

1. **preToolUse** (`.cursor/hooks/block-use-effect.sh`): bloquea la escritura antes de que el agente persista código prohibido.
2. **postToolUse** (`.cursor/hooks/post-edit-lint.sh`): ejecuta ESLint sobre el archivo editado y devuelve contexto si falla.
3. **ESLint** (`eslint.config.js` en la raíz del proyecto): falla en CI y local con las mismas reglas.
4. **pre-commit** (`.githooks/pre-commit`): ejecuta `npm run lint` y rechaza el commit si hay errores.

No entregues trabajo en React sin que las cuatro capas sean coherentes (0 errores de lint y build).

## Comandos obligatorios antes de dar por cerrado un cambio

```bash
npm run lint    # debe terminar con 0 errores
npm run build   # debe terminar con 0 errores
```

Si el proyecto aún no define estos scripts, créalos o documenta la excepción acordada con el equipo; por defecto el harness asume que existen.

## Patrones preferidos en lugar de efectos

- Valores derivados: calcúlalos en el cuerpo del componente durante el render.
- Reacción a usuario: `onClick`, `onSubmit`, `onChange`, etc.
- Sincronización con URL o servidor: patrones declarativos del framework (loaders, Server Components, etc.) según la versión de React del proyecto.
- Estilos y layout: CSS, variables CSS, clases condicionales en render.

## ESLint

La configuración flat vive en `eslint.config.js` (copiada desde este stack). No debilitar estas reglas en `src/` sin aprobación explícita del equipo.