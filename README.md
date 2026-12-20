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
│   │   └── .githooks/
│   │       └── pre-commit
│   ├── python/               # Espacio para Ruff, mypy y hooks futuros
│   │   └── README.md
│   └── java/                 # Espacio para Checkstyle, SpotBugs y hooks futuros
│       └── README.md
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
3. Copia la configuración del stack (`eslint.config.js`, `.cursor/hooks.json`, scripts en `.cursor/hooks/`, `.githooks/`).
4. Indica cómo activar los hooks de Git:

```bash
cd <ruta-proyecto>
git config core.hooksPath .githooks
```

Asegúrate de que el proyecto destino tenga las dependencias del stack (por ejemplo `eslint` y scripts `lint`/`build` en React).

## Stacks disponibles

| Stack | Estado |
|-------|--------|
| **react** | Reglas contra `useEffect`/`useLayoutEffect`, hooks Cursor, ESLint, pre-commit |
| **python** | Reservado (Ruff, mypy) |
| **java** | Reservado (Checkstyle, SpotBugs) |

## Contribuir

Añade reglas en `base/AGENTS.md` solo si aplican a **todas** las tecnologías. Las reglas específicas van en `stacks/<tecnología>/AGENTS.md` y en hooks o linters del stack.