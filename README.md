# agent-harness

**agent-harness** es la fuente única de **reglas duras** y **hooks deterministas** que puedes aplicar por tecnología (stack) a cualquier proyecto nuevo o existente. Su objetivo es que los agentes de IA (Cloud Agents, Cursor, etc.) no entreguen código que viole convenciones críticas del equipo: el bloqueo es mecánico, no solo documental.

## Árbol de carpetas

```
agent-harness/
├── README.md                 # Este documento
├── base/
│   └── AGENTS.md             # Reglas universales (cualquier stack)
├── stacks/
│   ├── react/
│   │   ├── AGENTS.md
│   │   ├── eslint.config.js
│   │   ├── .cursor/
│   │   │   ├── hooks.json
│   │   │   └── hooks/
│   │   │       ├── block-use-effect.sh
│   │   │       └── post-edit-lint.sh
│   │   ├── .github/
│   │   │   └── workflows/
│   │   │       └── ci.yml    # CI de plantilla (npm ci, lint, build)
│   │   └── .githooks/
│   │       └── pre-commit
│   ├── python/               # Espacio para Ruff, mypy y hooks futuros
│   │   └── README.md
│   └── java/                 # Espacio para Checkstyle, SpotBugs y hooks futuros
│       └── README.md
├── .github/
│   └── workflows/
│       └── ci.yml            # CI del repo harness (bash -n + pruebas de hooks)
└── scripts/
    └── apply-harness.sh      # Aplicar un stack a un proyecto destino
```

## Hooks nativos de Cursor (`preToolUse` / `postToolUse`)

Los stacks que incluyen `.cursor/hooks.json` registran hooks **deterministas** que Cursor ejecuta alrededor de cada herramienta de edición del agente:

| Hook | Cuándo | Qué hace |
|------|--------|----------|
| **preToolUse** | Antes de `Write`, `Edit`, `StrReplace`, etc. | Inspecciona la ruta y el contenido que se va a escribir. Si viola una regla dura (por ejemplo `useEffect` en `src/` en React), responde `{"permission":"deny"}` y el agente **no puede** aplicar el cambio. |
| **postToolUse** | Después de la misma clase de herramientas | Verifica el archivo ya modificado (por ejemplo ESLint sobre el fichero editado) y devuelve contexto adicional si hay errores, para forzar corrección inmediata. |

Esto complementa (no sustituye) **ESLint**, **pre-commit** y el **build** del stack: la puerta de entrega exige **0 errores** en todos ellos.

## Cómo aplicar el harness en un proyecto

Desde la raíz de este repositorio:

```bash
./scripts/apply-harness.sh <stack> <ruta-proyecto>
```

Ejemplo para un frontend React en `../mi-app`:

```bash
./scripts/apply-harness.sh react ../mi-app
```

El script:

1. Valida que exista `stacks/<stack>`.
2. Genera `<ruta-proyecto>/AGENTS.md` fusionando `base/AGENTS.md` y `stacks/<stack>/AGENTS.md`.
3. Copia la configuración del stack (`eslint.config.js`, `.cursor/hooks.json`, scripts en `.cursor/hooks/`, `.githooks/`, y plantillas en `.github/workflows/` cuando el stack las incluya).
4. Indica cómo activar los hooks de Git:

```bash
cd <ruta-proyecto>
git config core.hooksPath .githooks
```

Asegúrate de que el proyecto destino tenga las dependencias del stack (por ejemplo `eslint` y scripts `lint`/`build` en React).

## CI/CD (GitHub Actions)

Este repositorio incluye `.github/workflows/ci.yml`, que en cada `push` y `pull_request`:

- Ejecuta `bash -n` sobre todos los scripts `.sh` y `.githooks/pre-commit`.
- Prueba de forma automatizada `stacks/react/.cursor/hooks/block-use-effect.sh` (`deny` con `useEffect`, `allow` con `useState`, `deny` con JSON inválido / fail-closed).
- Prueba `post-edit-lint.sh` sin `node_modules` (debe devolver `additional_context`, no `{}` silencioso).
- Ejecuta `scripts/apply-harness.sh react` en un directorio temporal y verifica que se copien hooks, ESLint y `.github/workflows/ci.yml`.

Los proyectos React a los que aplicas el stack reciben la plantilla `stacks/react/.github/workflows/ci.yml` (`npm ci`, `npm run lint`, `npm run build` en `push`/`pull_request` hacia `main`).

## Stacks disponibles

| Stack | Estado |
|-------|--------|
| **react** | Reglas contra `useEffect`/`useLayoutEffect`, hooks Cursor, ESLint, pre-commit |
| **python** | Reservado (Ruff, mypy) |
| **java** | Reservado (Checkstyle, SpotBugs) |

## Contribuir

Añade reglas en `base/AGENTS.md` solo si aplican a **todas** las tecnologías. Las reglas específicas van en `stacks/<tecnología>/AGENTS.md` y en hooks o linters del stack.