# Propuesta: agent-harness portable (núcleo neutral + perfiles)

**Decisión propuesta:** separar la *política* (qué se exige) de la *implementación* (cómo lo exige cada herramienta). La política vive en un núcleo que no nombra a ningún proveedor; cada arnés, proveedor de modelos, destino de despliegue y plataforma de CI es un perfil intercambiable. El mismo conjunto de pruebas debe demostrar el mismo bloqueo en todos los arneses soportados.

Estado de partida (auditoría del 25-dic-2026 sobre `main`, commit `8255e12`): las reglas en texto son casi portables; los hooks, la matriz de modelos, el Gitflow y la plantilla de CI están atados a Cursor / Grok Build, Grok, Vercel y GitHub Actions respectivamente. No existen skills ni agentes como archivos.

---

## 1. Ruta rápida

1. Sacar las pruebas del YAML de CI a `tests/` y añadir los casos de fuga conocidos (deben fallar hoy).
2. Reescribir la lógica de cada hook como un *check* neutral en un binario Go, con el arnés actual como primer adaptador. Sin cambio de comportamiento.
3. Añadir adaptadores para Claude Code, Codex y Gemini CLI, y correr la misma tabla de casos contra los cuatro.
4. Neutralizar `base/AGENTS.md` y mover Grok, Vercel y GitHub Actions a perfiles.
5. Convertir Orquestador, Tester y Reviewer en archivos de rol generables por arnés.

Resultado esperado: `apply-harness.sh --harness claude,codex --deploy vps --ci gitlab react node postgres ../mi-app` deja un proyecto con las mismas cercas, sin tocar las reglas.

---

## 2. Qué va en el núcleo y qué en un perfil

| Tema | Núcleo (neutral) | Perfil (intercambiable) |
|------|------------------|-------------------------|
| Reglas | Texto de las reglas, gates, puerta de entrega | Nombre y ubicación del archivo que lee cada arnés |
| Hooks | Lógica de decisión de cada check | Forma del JSON de entrada y contrato de respuesta |
| Roles | Qué hace el Reviewer, el Tester, el Orquestador | Formato de agente o skill de cada arnés |
| Modelos | Niveles 1–4: cuándo aplica y qué esfuerzo pide | Qué modelo y parámetro concreto es cada nivel |
| Despliegue | "Validar en un entorno previo antes de producción" | Cómo se obtiene ese entorno (Vercel, VPS) |
| Datos | SQL parametrizado, paginación, migraciones | Estrategia de conexiones (serverless o proceso persistente) |
| CI | Pasos de verificación y su orden | Sintaxis de la plataforma (GitHub Actions, GitLab CI) |

Regla de diseño: si una línea del núcleo nombra un producto, está en el lugar equivocado.

---

## 3. Estructura de carpetas

```text
agent-harness/
├── core/
│   ├── rules/
│   │   ├── base.md                  # reglas universales, sin proveedores
│   │   └── stacks/{react,node,postgres}.md
│   ├── roles/                       # orquestador.md, tester.md, reviewer.md
│   └── policy/tiers.md              # niveles 1–4 sin nombres de modelo
├── cmd/harness/                     # binario único en Go: check · apply · verify
├── internal/
│   ├── checks/                      # lógica de decisión, una sola copia
│   │   └── {useeffect,pnpmonly,lintconfig,shellbypass}.go
│   └── adapters/                    # entrada y salida por arnés
├── profiles/
│   ├── harness/{cursor,claude-code,codex,gemini-cli}/
│   ├── models/{xai,anthropic,openai,google}.yaml
│   ├── deploy/{vercel,vps}.md
│   └── ci/{github-actions,gitlab-ci}/
├── tests/
│   ├── cases.jsonl                  # casos compartidos: entrada → veredicto esperado
│   ├── bypass.jsonl                 # intentos de evasión
│   └── run.sh                       # corre los casos contra cada adaptador
├── docs/decisions/                  # ADRs: por qué se eligió cada cosa
└── scripts/apply-harness.sh
```

Esto elimina además la duplicación actual: `block-npm.sh` y `block-eslint-config-edit.sh` existen idénticos en `stacks/node` y `stacks/react` (unas 950 líneas repetidas).

---

## 4. Hooks: un check, cuatro adaptadores

**Contrato del check (neutral).** Recibe por stdin un JSON normalizado y responde con código de salida:

```json
{ "event": "pre_edit", "path": "src/App.tsx", "content": "...", "command": null }
```

- `0` = permitir.
- `2` = denegar; el motivo va por stderr.
- Cualquier otro caso (entrada vacía, JSON inválido, forma desconocida, falta el runtime) = denegar.

**Adaptador por arnés.** Hace solo dos cosas: traduce la entrada del arnés al JSON normalizado y traduce el veredicto al contrato del arnés.

| Arnés | Configuración | Forma de denegar | Particularidad | Verificación |
|-------|---------------|------------------|----------------|--------------|
| Cursor / Grok Build | `.cursor/hooks.json` | `{"permission":"deny"}` con salida 0 | Comportamiento actual del repo | Documentación de Cursor no accesible (redirige a Grok Build, cuyo contrato coincide) |
| Claude Code | `.claude/settings.json` | Salida 2, o `hookSpecificOutput.permissionDecision: "deny"` | `Write` da `file_path` + `content`; `Edit` da `old_string` / `new_string` | Verificado en documentación oficial |
| Codex CLI | `.codex/hooks.json` | Salida 2, o `hookSpecificOutput.permissionDecision: "deny"` | Las ediciones llegan como parche en `tool_input.command` | Verificado en parte; lectura nativa de `AGENTS.md` sin confirmar |
| Gemini CLI | `settings.json` → `hooks` (`BeforeTool`) | `decision: "deny"` + `reason`, o salida 2 | — | Verificado en su mayor parte |

**Por qué importa:** hoy los hooks salen siempre con código 0 e imprimen `{"permission":"deny"}`. Fuera de Cursor / Grok Build esa clave no se reconoce, así que el control *fail-closed* se convierte en *fail-open* sin aviso. Confirmado para Claude Code; inferido de la documentación para Codex y Gemini. La tabla de casos de la sección 8 convierte esa inferencia en prueba.

**Caso Codex.** El adaptador debe extraer rutas y líneas añadidas del parche antes de llamar al check. Probado hoy: un parche con `useEffect` en `src/` devuelve `allow`.

**Un solo runtime: Go (decidido).** Cada script actual lleva la lógica dos veces (Node y Python) dentro de un envoltorio bash, que además no corre en Windows sin Git Bash. Se reescribe como un único binario en Go, compilado para macOS, Linux y Windows, sin dependencias en la máquina destino. El harness deja de exigir Node o Python, lo que lo hace válido para proyectos Java o Python.

Un binario, varios subcomandos:

| Subcomando | Reemplaza |
|------------|-----------|
| `harness check <nombre> --from <arnés>` | Los 5 scripts de `.cursor/hooks/` y los adaptadores de entrada y salida |
| `harness apply` | `scripts/apply-harness.sh` (hoy solo bash) |
| `harness verify` | Los pasos de lint, build, typecheck y tests de `.githooks` y de CI |

Costos que se aceptan con esta decisión:

- **Distribución.** Hay que publicar un binario por sistema y arquitectura (unos 5 o 6) en cada release, con sus sumas de verificación. `harness apply` debe comprobar la suma antes de instalar: un harness de cadena de suministro no puede descargar ejecutables sin verificar.
- **Sin binarios en Git.** El proyecto destino guarda la versión fijada y su suma, no el ejecutable.
- **Ruta del comando por sistema.** En Windows el ejecutable termina en `.exe`; cada perfil de arnés debe registrar el comando de forma que funcione en los tres sistemas. A confirmar por arnés al implementar.
- **Compilación.** El CI del harness necesita la toolchain de Go; quien solo usa el harness, no.

---

## 5. Reglas, roles y skills

**Reglas.** El núcleo se escribe una vez y el generador emite lo que cada arnés lee:

| Arnés | Archivo generado |
|-------|------------------|
| Codex, Cursor | `AGENTS.md` |
| Claude Code | `CLAUDE.md` que importa `@AGENTS.md` (lee `AGENTS.md` directo solo si no hay `CLAUDE.md`) |
| Gemini CLI | `context.fileName: ["AGENTS.md"]` en su configuración (por defecto lee `GEMINI.md`) |

**Autoselección de perfil (decidido).** El harness no debe depender de que alguien elija el arnés a mano: cada agente entra por el archivo que ya lee y ese archivo le dice qué instalar y qué modelos usar.

| Quién llega | Archivo de entrada | Qué le indica |
|-------------|--------------------|---------------|
| Claude Code | `CLAUDE.md` | Ejecutar `harness apply --harness claude-code`; niveles de modelo del perfil Anthropic |
| Gemini CLI | `GEMINI.md` | Ejecutar `harness apply --harness gemini-cli`; niveles del perfil Google |
| Codex, Cursor / Grok Build | `AGENTS.md` | Ejecutar `harness apply` con su propio arnés; niveles del perfil de su proveedor |

Dos salvaguardas, porque la instalación de las cercas no puede depender de que el modelo obedezca:

- **`AGENTS.md` no identifica al arnés.** Lo leen varios (Codex, Cursor / Grok Build, y Claude Code cuando no hay `CLAUDE.md`). Por eso el archivo de entrada solo *orienta*; la instalación la hace `harness apply`, que es determinista.
- **Por defecto se instalan todos los perfiles de arnés.** Sus configuraciones conviven sin conflicto (`.cursor/`, `.claude/`, `.codex/`, `.gemini/`), y así el proyecto queda protegido también si mañana se abre con otro agente. `--harness` sirve para acotar, no para habilitar.

El perfil de modelos sí es por agente: cada archivo de entrada trae solo la tabla de niveles de su proveedor.

**Roles.** Orquestador, Tester y Reviewer pasan de párrafos a archivos en `core/roles/`, cada uno con: propósito, entradas, pasos, criterio de aprobación y formato del reporte. El generador los coloca donde cada arnés define agentes o skills (por ejemplo `.claude/agents/` y `.claude/skills/<nombre>/SKILL.md` en Claude Code; las ubicaciones equivalentes en Codex y Gemini deben confirmarse en su documentación antes de implementar).

**Evidencia de las pasadas.** El Reviewer deja un reporte con veredicto por regla. Así la "auditoría semántica" deja de ser una instrucción que nadie puede comprobar.

**Palabras clave.** `swarm it`, `zerg it`, `mega swarm` y `deep think` se reemplazan por una regla neutral ("máximo N frentes paralelos; más de N requiere confirmación") y, donde el arnés lo permita, por configuración real.

---

## 6. Modelos, despliegue y CI

**Modelos.** `core/policy/tiers.md` conserva los cuatro niveles con su criterio y esfuerzo relativo (bajo / medio / alto). Cada `profiles/models/<proveedor>.yaml` traduce el nivel a un modelo y parámetro concretos. Cambiar de proveedor o de versión es editar un archivo de perfil.

Límite honesto: la matriz hoy es una recomendación y nada la hace cumplir. Solo se vuelve obligatoria donde el arnés permita fijar el modelo en la definición del agente; en el resto debe documentarse como guía.

**Despliegue.** La regla del núcleo es "todo cambio se valida en un entorno previo antes de producción".

| Perfil | Entorno previo | Producción | Secretos |
|--------|----------------|------------|----------|
| `vercel` | Preview automático de `develop` | Merge a `main` | Variables del proveedor |
| `vps` | Staging definido por el equipo (no existe por defecto) | Despliegue explícito | Gestor o archivo fuera del repositorio |

El stack de Postgres se divide igual: el núcleo exige usar pool y devolver conexiones; el perfil decide el tipo. Serverless usa pool mínimo o driver serverless; un proceso persistente en VPS usa un pool normal de larga vida.

**CI.** `harness verify` es el único punto de entrada de verificación. Lo invocan el `pre-push` y cualquier plataforma de CI. Cada perfil de CI es un archivo corto que solo llama a ese script.

---

## 7. Fugas a cerrar y qué se promete

Casos que hoy devuelven `allow` (probados contra los hooks de `stacks/react`):

| Caso | Corrección |
|------|------------|
| `git commit -n` | Detectar la forma corta de `--no-verify` |
| `git -c core.hooksPath=/dev/null commit` | Detectar `core.hooksPath` en cualquier posición |
| `printf "..." >src/A.tsx` | Redirecciones sin espacios |
| `cp /tmp/A.tsx src/A.tsx` | Tratar `cp` y `mv` hacia código de producto como escritura |
| `useEffect` en `components/` | Rutas de producto configurables por proyecto |
| `yarn add` | Bloquear `yarn` y `bun` igual que `npm` / `npx` (ver "Solo pnpm") |

**Estado (fase 3):** las seis están corregidas en el binario, junto con otras once encontradas al escribir las pruebas. Las rutas de producto se indican con `--product-dirs` en el comando del hook. Los scripts bash no se corrigen: se retiran cuando se distribuya el binario. Las fugas que siguen abiertas están en `tests/bypass.jsonl`.

Filtrar shell con expresiones regulares nunca es completo. Por eso el README debe separar dos niveles:

| Nivel | Mecanismo | Promesa |
|-------|-----------|---------|
| Garantizado | `harness verify` en CI y `pre-push` | Nada que viole las reglas llega a la rama protegida |
| Mejor esfuerzo | Hooks del arnés | Corta el error temprano; puede evadirse |

Decir esto de forma explícita es más sólido que afirmar "fail-closed" sin matices.

### Solo pnpm (decidido)

La regla existe por seguridad de la cadena de suministro. `yarn` y `bun` no usan el CLI de npm, pero instalan desde el mismo registro y **no leen** las defensas que el harness configura en `pnpm-workspace.yaml` (`minimumReleaseAge`, `onlyBuiltDependencies`, `strictDepBuilds`, `ignoreScripts`). Usarlos equivale a instalar sin esas defensas, por lo que quedan prohibidos.

| Capa | Mecanismo |
|------|-----------|
| Hook del arnés | El check `no-npm` pasa a ser "solo pnpm": deniega `npm`, `npx`, `yarn`, `bun`, `bunx` y sus lockfiles (`package-lock.json`, `yarn.lock`, `bun.lock*`) |
| Proyecto | `devEngines.packageManager` en `package.json` fija pnpm sin depender de scripts; se mantiene `"packageManager": "pnpm@…"` |
| CI (garantizado) | `harness verify` falla si existe un lockfile distinto de `pnpm-lock.yaml` e instala con `pnpm install --frozen-lockfile` |

No se propone el script `preinstall: "npx only-allow pnpm"` que documenta pnpm: usa `npx`, que el harness prohíbe, y con `ignore-scripts=true` no se ejecutaría. Pendiente de confirmar al implementar: cómo reaccionan `yarn` y `bun` ante `devEngines.packageManager`.

### Autoría de commits

Hoy la regla de autoría no existe en el repositorio, así que ningún arnés la recibe: los 15 commits de contenido tienen al agente como autor y a la persona como coautora (los otros 13 son merges de PR hechos por la persona). Es el orden inverso al deseado. Se propone fijarla en dos capas, como el resto del harness:

| Capa | Dónde | Qué hace |
|------|-------|----------|
| Regla | `core/rules/base.md` | El autor del commit es siempre la persona responsable; el agente que participó se declara con una línea `Co-authored-by:` al final del mensaje |
| Hook de git | `.githooks/commit-msg` | Rechaza el commit si la identidad del autor no está en la lista de personas del proyecto |
| CI | `harness verify` sobre los commits del PR | Repite la misma comprobación; es la capa garantizada |

Límite: un hook puede comprobar quién es el autor, pero no detectar si un agente participó. La línea de coautoría depende de la regla escrita, por lo que es de mejor esfuerzo.

---

## 8. Pruebas de conformidad

- `tests/cases.jsonl`: cada línea es una acción y su veredicto esperado. `tests/run.sh` la ejecuta contra los cuatro adaptadores; un caso que bloquea en uno y pasa en otro rompe la build.
- `tests/bypass.jsonl`: los intentos de evasión de la sección 7 y los que se descubran. Toda fuga nueva entra primero aquí como caso que falla.
- Las pruebas se pueden correr en local, no solo dentro del YAML de CI como hoy.

Esta matriz es la pieza que respalda la afirmación "funciona con cualquier arnés".

**Cada agente valida su propia puerta (decidido).** El adaptador de cada arnés lo construye o lo valida el agente de ese arnés (Grok Build el suyo, Codex el suyo, Gemini el suyo), porque es el único que puede probarlo en vivo: confirmar qué JSON recibe realmente el hook y que la denegación detiene la acción. Eso cubre lo que la documentación no permitió verificar.

Condición: ningún adaptador se acepta si no pasa la misma tabla de casos que los demás. El agente aporta la prueba en vivo; la tabla impide que introduzca reglas propias o relaje las comunes. La evidencia de la prueba en vivo (entrada capturada y resultado) se guarda junto al adaptador.

---

## 9. Capa de portafolio

- [ ] Repositorio público y con licencia.
- [ ] README en inglés (con versión en español) que abra con el problema, la matriz de conformidad y la tabla "garantizado / mejor esfuerzo".
- [ ] `docs/decisions/` con un ADR por decisión relevante: qué se eligió, qué se descartó y por qué. Es donde queda visible el criterio propio frente al trabajo del agente.
- [ ] PRs con la revisión humana por escrito: qué se pidió cambiar y qué se rechazó.
- [ ] Caso de estudio accesible (demo pública o capturas), ya que hoy enlaza a un repositorio privado.

---

## 10. Plan de entrega

| Fase | Entregable | Se da por buena cuando |
|------|------------|------------------------|
| 1 | Pruebas en `tests/` + casos de fuga | Los casos de fuga fallan de forma reproducible |
| 2 | Checks reescritos en Go + adaptador Cursor | La tabla de casos da el mismo veredicto que los scripts actuales, en macOS, Linux y Windows |
| 3 | Fugas de la sección 7 corregidas | `bypass.jsonl` en verde |
| 4 | Adaptador Claude Code | Misma tabla de casos, mismo veredicto |
| 5 | Adaptadores Codex y Gemini CLI | Ídem, con el parche de Codex cubierto |
| 6 | Núcleo neutral + perfiles de modelos, despliegue y CI | Ninguna mención a proveedores en `core/` |
| 7 | Roles como archivos + reporte del Reviewer | Un MVP de prueba deja el reporte como evidencia |
| 8 | Capa de portafolio | Lista de la sección 9 completa |

Cada fase es un PR independiente y revisable por separado.

**Decisiones tomadas:** runtime único en Go; solo pnpm; autor humano con agente como coautor; autoselección de perfil por archivo de entrada. No quedan decisiones abiertas de diseño.

**Nota de secuencia:** los cuatro arneses se entregan; el orden en que se programan los adaptadores (fases 4 y 5) es un detalle de ejecución y no afecta al resultado. Se empieza por Claude Code por ser el contrato mejor verificado.

**Fuera de alcance:** hooks nuevos para Java y Python, y cualquier cambio en el proyecto del caso de estudio.
