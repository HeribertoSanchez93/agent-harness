# Encargo para Codex: adaptador `codex` del harness

> **Estado (2026-12-26):** este encargo quedó cumplido y ampliado. El adaptador está en `develop` y `harness apply --harness codex` ya instala `.codex/hooks.json`, los roles en `.codex/agents/` y el modelo de cada rol; el límite "No instalar `.codex/hooks.json`" de más abajo ya no rige. Lo que sigue pendiente es la comprobación en vivo con el hook aprobado en `/hooks`: ver la sección Codex del [README](README.md#codex).

**Qué se necesita:** que `harness check <regla> --from codex` lea lo que Codex CLI le envía a un hook y responda de la forma que Codex bloquea. Las reglas ya existen; solo falta el traductor para Codex.

**Por qué lo haces tú:** cada agente construye y valida el adaptador de su propio arnés, porque es el único que puede ejecutarlo de verdad. El de Cursor y el de Claude Code ya están en `develop`. El de Gemini CLI se escribe en paralelo en otra rama.

**Este encargo reemplaza al anterior** (reunir evidencia). La evidencia sigue haciendo falta, pero ahora es el primer paso del adaptador y no un entregable aparte.

## Respuesta a tu informe: el núcleo ya juzga archivo por archivo

El falso bloqueo que reportaste en `evidence/codex/REPORT.md` estaba en el núcleo y quedó corregido en la rama `fix/per-file-content` (commits `efc4d9e` y el siguiente). Falta la mitad que es tuya: que el adaptador entregue el texto de cada archivo por separado.

**Qué cambió en `internal/checks`**

```go
type Action struct {
	Files   []File // cada archivo que la acción cambia, con su propio texto
	Command string
}

type File struct {
	Path    string
	Content string
}
```

- Ya no existen `Action.Paths` ni `Action.Content`. Las rutas se leen con `a.Paths()`.
- `checks.Edit(texto, rutas...)` es para las herramientas que envían un solo texto para las rutas que nombran. **No lo uses para un parche.**
- Una regla ya no recibe la acción: es un `checks.Rule` con una función que juzga un `File` y otra que juzga el comando. El núcleo recorre `Files`, así que una acción se deniega exactamente cuando alguno de sus archivos, por sí solo, se deniega. Para el adaptador eso no cambia nada: sigue devolviendo un `checks.Action`.

**Qué tienes que cambiar en `internal/adapters/codex.go`**

1. Traer el cambio: `git merge fix/per-file-content` (la rama es local; incluye también el adaptador de Gemini y `harness apply`). Habrá un conflicto pequeño en el registro de `adapters.go` y en la lista de ejecutores de `tests/conformance_test.go`; se resuelve conservando ambas líneas.
2. En `decodePatch`, construir un `checks.File` por cada sección del parche, con las líneas añadidas y quitadas **de esa sección** como `Content`.
3. Un renombrado (`*** Move to:`) son dos archivos: el origen y el destino, los dos con el texto de esa sección. Así una regla que mire el destino ve lo que se escribe en él.
4. Un borrado es un `File` con la ruta y sin texto.
5. Si usabas `len(a.Paths) == 0`, ahora es `len(a.Files) == 0`.

**Pruebas que deben quedar en `codex_test.go`**

| Parche | `use-effect` |
|--------|--------------|
| `src/App.tsx` con `render()` + `docs/example.md` con `useEffect(fn)` | permite |
| Lo mismo, con las secciones en el otro orden | permite |
| Lo anterior + `src/Other.tsx` con `useEffect(fn)` | deniega |
| `docs/a.md` con `useEffect(fn)` renombrado a `src/a.tsx` | deniega |

Además, comparar con `reflect.DeepEqual` que `Decode` devuelve exactamente los `Files` esperados, uno por sección.

## Ruta rápida

1. Preparar la rama (sección "Rama de trabajo").
2. Leer el adaptador de Claude Code, que es el modelo a seguir.
3. Comprobar en vivo el contrato de hooks de Codex y guardar la evidencia.
4. Escribir las pruebas, verlas fallar, y después el adaptador.
5. Conectar el adaptador a la tabla de casos compartida.
6. Ejecutar `bash tests/run.sh`, hacer commit local y escribir el informe.

## Rama de trabajo

Este worktree está en `feature/codex-evidence`, que parte de un commit antiguo y no tiene el código Go. Hay que traer `develop`:

```bash
git switch -c feature/codex-adapter
git add CODEX_TASK.md
git commit -m "docs: replace the Codex task brief with the adapter task"
git fetch origin
git merge origin/develop
```

Las carpetas sin seguimiento `.codex/` y `evidence/` no se ven afectadas. Si la fusión da conflictos, detenerse y avisar.

## Lo que ya existe

| Archivo | Qué es |
|---------|--------|
| `internal/adapters/adapters.go` | La interfaz `Adapter` (`Decode` y `Respond`) y el registro por nombre |
| `internal/adapters/claude.go` | El adaptador de Claude Code: 50 líneas. **Es el modelo** |
| `internal/adapters/cursor.go` | `decode`, el lector común: entiende `command`, `file_path`, `content`, `old_string`, `new_string`, `edits`, entre otros |
| `internal/checks` | Las reglas. Reciben una `checks.Action` con `Paths`, `Content` y `Command`. **No se tocan** |
| `tests/conformance_test.go` | Ejecuta `tests/cases.jsonl` y `tests/bypass.jsonl` contra cada ejecutor (`runners`) |
| `README.md`, sección "Un adaptador por arnés" | El contrato de cada adaptador, explicado |

Una `checks.Action` es todo lo que una regla ve:

- `Command`: la línea de shell, si la acción ejecuta un comando.
- `Paths`: cada archivo que la acción crea, edita, mueve o borra.
- `Content`: el texto que la acción escribe o reemplaza.

## Paso 1: comprobar el contrato en vivo

Lo que sabemos de Codex viene de documentación sin verificar. Trátalo como hipótesis.

| # | Hipótesis | Qué decide en el adaptador |
|---|-----------|----------------------------|
| H1 | Existe un evento previo a la ejecución de herramientas (`PreToolUse`) | Si el adaptador es posible |
| H2 | Los hooks del proyecto se registran en `.codex/hooks.json` y exigen proyecto de confianza | La documentación del README |
| H3 | Una edición llega como un parche de `apply_patch` en `tool_input.command`, no como ruta y contenido separados | **`Decode` tiene que leer el parche** |
| H4 | Se deniega con código de salida 2 y el motivo por stderr | `Respond` |
| H5 | Un hook que sale con 0 e imprime `{"permission":"deny"}` **no** bloquea | Por qué no sirve el adaptador de Cursor |
| H6 | Un hook que falla con otro código, o que no existe, **no** bloquea | El riesgo que hay que documentar |
| H7 | Un hook que sale con 0 sin escribir nada deja la decisión al flujo normal de permisos | Qué responde `Respond` al permitir |

Guardar en `evidence/codex/`:

- `inputs/<acción>.json`: el JSON real que recibe el hook al crear un archivo, editarlo, borrarlo o moverlo, y al ejecutar un comando de shell.
- `README.md`: versión de Codex CLI, sistema operativo, fecha, y una tabla con cada hipótesis como **confirmada**, **refutada** o **no se pudo verificar**, con el archivo que lo demuestra.

Antes de guardar una captura, quitar rutas absolutas, nombres de usuario, tokens y variables de entorno.

## Paso 2: el adaptador

**`Decode`**. Si H3 se confirma, este es el trabajo propio de Codex: convertir el parche en una `checks.Action`.

| Del parche | Va a |
|------------|------|
| Ruta de cada archivo añadido, modificado, borrado o renombrado (origen y destino) | `Paths` |
| Líneas añadidas | `Content` |
| Líneas quitadas | `Content` también: así lo hace el lector común con `old_string` |

Un comando de shell normal va a `Command` sin cambios. Si lo que llega no se puede leer (JSON inválido, un parche que no se entiende), `Decode` devuelve un error y el comando lo convierte en denegación. **Nunca permitir lo que no se pudo leer.**

Si H3 se refuta y Codex envía ruta y contenido por separado, probablemente baste con `return decode(input)`, igual que Claude Code.

**`Respond`**. Seguir lo que demuestre la evidencia. Si H4 y H7 se confirman, es el mismo comportamiento que `ClaudeCode.Respond`:

- Denegar: código de salida 2 y el motivo por stderr.
- Permitir: código de salida 0 y ninguna salida, para no saltarse la confirmación que Codex le pediría al usuario.

**Registro**: una línea en el mapa `registry` de `adapters.go`, con el nombre `"codex"`.

## Paso 3: pruebas

Primero las pruebas, verlas fallar, después el código.

| Dónde | Qué probar |
|-------|------------|
| `internal/adapters/codex_test.go` | `Decode` con las capturas reales de `evidence/codex/inputs/`; lo que no se puede leer se rechaza; `Respond` al denegar y al permitir |
| `cmd/harness/main_test.go` | Una función `TestCheckAnswersInTheCodexFormat`, como la de Claude Code: acción permitida, denegada, entrada vacía, JSON roto, regla desconocida |
| `tests/conformance_test.go` | Un ejecutor más en `runners`: `{name: "codex", read: <lector>, command: goCheck("codex")}` |

Sobre el ejecutor de la tabla: las filas de `tests/cases.jsonl` tienen la forma `{"tool_input":{"command":...}}` o `{"tool_input":{"file_path":...,"content":...}}`. Si Codex no envía las ediciones así, el adaptador debe aceptar **también** esa forma (basta con recurrir a `decode` cuando no hay parche), para que la misma tabla dé el mismo veredicto en todos los arneses. No cambiar el esquema de las tablas.

Si el contrato de respuesta resulta idéntico al de Claude Code, reutilizar `claudeCodeVerdict` como lector en vez de copiarlo.

Casos que no pueden faltar en `codex_test.go`:

- Un parche que añade `useEffect` en `src/App.tsx` (la regla `use-effect` debe denegarlo).
- Un parche que crea `package-lock.json` (`pnpm-only`).
- Un parche que modifica `eslint.config.js` (`lint-config`).
- Un parche que toca varios archivos: todas las rutas llegan a `Paths`.
- Un parche que renombra un archivo hacia `src/`.
- Rutas absolutas y con separador de Windows.

## Archivos que puedes tocar

```
internal/adapters/codex.go
internal/adapters/codex_test.go
internal/adapters/adapters.go        (solo la línea del registro)
cmd/harness/main_test.go             (solo añadir la función de Codex)
tests/conformance_test.go            (solo añadir el ejecutor, y su lector si hace falta)
evidence/codex/
.codex/
```

**No tocar** `README.md`, `odd/tasks/portable-harness.md`, `docs/`, `internal/checks/`, `internal/shell/`, `internal/adapters/cursor.go`, `internal/adapters/claude.go`, `stacks/`, `scripts/` ni `.github/`. La rama de Gemini edita el README y el registro de fases al mismo tiempo; la documentación de Codex se integra después a partir de tu informe.

La rama de Gemini también añade una línea al registro y un ejecutor a la tabla. Al fusionar habrá un conflicto pequeño en esas dos líneas; se resuelve conservando ambas.

Si el adaptador necesita cambiar algo fuera de la lista (por ejemplo, una función compartida en `cursor.go`), no lo cambies: explica en el informe qué hace falta y por qué.

## Límites

- [ ] No hacer push ni merge hacia `develop`, y no abrir PR. Los commits quedan locales en `feature/codex-adapter`.
- [ ] Autoría: el autor del commit es la persona responsable del repositorio; el agente se declara con una línea `Co-authored-by:` al final del mensaje. Mensajes en formato Conventional Commits.
- [ ] No cambiar la configuración global de Codex ni la de Git. Si la prueba lo exige, detenerse y preguntar.
- [ ] Sin dependencias nuevas en `go.mod`: el parche se lee con la biblioteca estándar.
- [ ] Si hace falta un gestor de paquetes de Node, solo `pnpm`. `npm`, `npx`, `yarn` y `bun` están prohibidos en este proyecto.
- [ ] No instalar `.codex/hooks.json` en los proyectos destino ni tocar `apply-harness.sh`: el binario todavía no se distribuye. Eso es la fase 6.
- [ ] En esta máquina el antivirus a veces retiene los ejecutables recién compilados y el proceso no termina nunca. Ejecutar la suite con límite de tiempo (`timeout 400 bash tests/run.sh`) y, si algo no termina, no reintentar en bucle: anotarlo en el informe.

## Se da por terminado cuando

- [ ] Cada hipótesis tiene veredicto observado, no deducido, en `evidence/codex/README.md`.
- [ ] `harness check <regla> --from codex` deniega y permite según el contrato comprobado.
- [ ] La tabla de casos y la de fugas dan con `codex` el mismo veredicto que con `cursor` y `claude-code`.
- [ ] `go vet ./...` no informa nada y `bash tests/run.sh` termina en 0.
- [ ] Todo está en commits locales y el árbol queda limpio (salvo `.codex/`, si contiene estado local que no debe subirse).

## Informe final

Escribir `evidence/codex/REPORT.md` con:

- Qué se confirmó y qué se refutó del contrato, en una tabla.
- Cómo se declara un hook en Codex (el fragmento exacto de configuración que funcionó), para llevarlo al README.
- Qué pasa en Codex si el binario no está instalado o el hook agota su tiempo.
- Cualquier cambio que haga falta fuera de los archivos permitidos.
- Lo que no se pudo comprobar y por qué. Un "no se pudo verificar" honesto vale más que una suposición.
