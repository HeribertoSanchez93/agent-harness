# portable-harness

Objetivo: que las reglas y cercas de agent-harness se cumplan igual en cualquier arnés (Cursor / Grok Build, Claude Code, Codex, Gemini CLI). Diseño completo: `docs/propuesta-portabilidad.md`.
Ramas: `feature/conformance-tests` (fase 1, fusionada en el PR 14) · `feature/go-checks` (fase 2, fusionada en el PR 15) · `feature/close-leaks` (fase 3, desde `develop`). Entrega: `ask-on-risk`, un PR por fase. Pruebas: `./tests/run.sh`.

## Specs

- **S1** Las pruebas de hooks salen del YAML de CI a `tests/` y se pueden ejecutar en local con un solo comando.
- **S2** Los casos de fuga conocidos quedan registrados y "fallan de forma reproducible": la suite demuestra que hoy se permiten y avisa cuando dejan de reproducirse.
- **S3** CI ejecuta el mismo punto de entrada que el uso local.
- **S4** Sin cambios de comportamiento en hooks ni en `apply-harness.sh` durante la fase 1.

Fase 2 (checks en Go + adaptador Cursor):

- **S5** Los cuatro checks (`use-effect`, `pnpm-only`, `lint-config`, `shell-bypass`) existen una sola vez, en Go, en `internal/checks`, sin depender de Node ni de Python.
- **S6** `harness check <nombre> --from cursor` lee por stdin el JSON de Cursor y responde con su contrato: `{"permission":"allow"|"deny"}` con salida 0. Entrada vacía, JSON inválido, check desconocido o adaptador desconocido = denegar.
- **S7** "La tabla de casos da el mismo veredicto que los scripts actuales": cada fila de `cases.jsonl` y de `bypass.jsonl` se ejecuta contra los scripts bash y contra el binario. Las fugas conocidas deben seguir reproduciéndose en ambos; se cierran en la fase 3.
- **S8** "en macOS, Linux y Windows": el CI ejecuta la suite en los tres sistemas.
- **S9** (suposición) Los hooks instalados y `apply-harness.sh` no cambian en esta fase: el binario todavía no se distribuye, así que los proyectos destino siguen usando los scripts bash. `post-edit-lint.sh` no es un check de permiso y queda fuera.

Fase 3 (cierre de fugas, sección 7 de la propuesta):

- **S10** "Fugas de la sección 7 corregidas": las 17 fugas registradas en `bypass.jsonl` al abrir la fase se deniegan en el binario y pasan a `cases.jsonl`.
- **S11** "Bloquear `yarn` y `bun` igual que `npm` / `npx`": `pnpm-only` deniega `npm`, `npx`, `yarn`, `bun`, `bunx` y sus lockfiles (`package-lock.json`, `yarn.lock`, `bun.lock*`).
- **S12** "Rutas de producto configurables por proyecto": `use-effect` y `shell-bypass` reciben las carpetas de producto por `--product-dirs`; sin la opción siguen siendo `src` y `app`.
- **S13** (suposición) Las correcciones se hacen solo en Go. Los scripts bash no se tocan: cada fila cerrada lleva `"legacy":"allow"`, que fija que el script todavía la permite. Los proyectos destino no reciben las correcciones hasta que se distribuya el binario.
- **S14** Las fugas que se descubran y no se cierren en esta fase quedan registradas en `bypass.jsonl`.

Fases siguientes (specs por definir al abrir cada una, ver sección 10 de la propuesta): 4 adaptador Claude Code · 5 adaptadores Codex y Gemini CLI · 6 núcleo neutral y perfiles · 7 roles como archivos · 8 capa de portafolio.

## Tasks

- [x] **T1** (S1, S2, S4) Tablas `cases.jsonl` (59) y `bypass.jsonl` (10) + corredor en Go — inline — commit: ver L3
- [x] **T2** (S1, S4) Escenarios de `apply-harness.sh` y `post-edit-lint.sh` en `tests/scenarios.sh` — inline — commit: ver L3
- [x] **T3** (S3) CI llama a `./tests/run.sh` — inline — commit: ver L3
- [x] **T4** (S3) Ejecución en GitHub Actions (Linux) confirmada en el PR 14 — commit `9dbd985`
- [x] **T5** (S6, S7) Corredor de conformidad contra el binario, junto al de bash — inline — commit `a316985`
- [x] **T6** (S5, S6) Analizador de shell, checks, adaptador Cursor y `cmd/harness` — inline — commit `5ae836d`
- [x] **T7** (S8) CI en los tres sistemas — inline — commit `da3e3b2`; confirmado en el PR 15 (`a89066e`) y en `develop` (`759306e`)
- [x] **T8** (S5–S9) README al día — inline — commit de documentación siguiente a `da3e3b2`
- [x] **T9** (S10) Analizador de shell: comillas dentro de una palabra, sustituciones entre comillas dobles, `#`, lanzadores con opciones, `-lc`, rutas de Windows — inline — commit `c72a998`
- [x] **T10** (S10, S13) Esquema de las tablas: `legacy` y `productDirs` — inline — commit `6c90ff0`
- [x] **T11** (S10, S11) `pnpm-only`: yarn, bun y sus lockfiles — inline — commit `98eae8a`
- [x] **T12** (S10) `shell-bypass`: `git commit -n`, `core.hooksPath` en cualquier posición, redirecciones, `cp` / `mv` — inline — commit `98eae8a`
- [x] **T13** (S10, S12) Carpetas de producto configurables — inline — commit `98eae8a`
- [x] **T14** (S10–S14) README y propuesta al día — inline — commit de documentación siguiente a `98eae8a`

## Log

- **L1** (2026-12-25, usuario, por voz) "Ok, sí, sí, adelante y vamos arrancando la primera fase con Cloud."
- **L2** (2026-12-25) Decisiones del usuario durante el diseño: runtime único en Go; solo pnpm (yarn y bun prohibidos); autor humano con agente como coautor; autoselección de perfil por archivo de entrada; cada agente valida el adaptador de su propio arnés.
- **L3** (2026-12-25) Fase 1 implementada en un commit de trabajo en `feature/conformance-tests`. Evidencia en Windows (Git Bash, go1.27, node 24): `./tests/run.sh` termina en 0; 59 casos pasan; las 10 fugas se reproducen; al invertir un caso y al cerrar una fuga a mano la suite falla, como se espera. No existe rama `develop` en el remoto, así que la rama parte de `main`.
- **L4** (2026-12-25) Ruta: todo inline (un solo cambio comprendido). Riesgo: ítem 5 (se modifica el workflow de CI); la ejecución en Linux no está verificada hasta el push (T4).
- **L5** (2026-12-25) Se añade `.gitattributes` para forzar finales de línea LF en scripts y tablas; necesario para que las pruebas sean reproducibles en Windows.
- **L6** (2026-12-25) Fase 1 revisada (dos rondas aprobadas), publicada en el PR 14 y fusionada en `main` (`6b5283f`). CI en Linux en verde sobre `9dbd985`. Se añadió el commit `9dbd985` con el esquema estricto de las tablas.
- **L7** (2026-12-25, usuario) "el pr 1 ya quedo, empecemos con eso de la rama de develop y la fase dos de go"
- **L8** (2026-12-25) Se crea `develop` desde `main` y se publica. Ruta de la fase 2: inline; los cuatro checks comparten el adaptador y el analizador de shell, así que no son unidades independientes. Previsión: unas 700 líneas, por encima de 400; la estrategia de entrega se decide al publicar.
- **L9** (2026-12-25) Decisiones de diseño de la fase 2: (a) un solo analizador de shell para `pnpm-only` y `lint-config`, tomando el más completo de los dos scripts (subshells, comillas invertidas, `bash -c`, `eval`, prefijos como `sudo` o `env`); (b) el adaptador reúne todas las rutas que nombra la herramienta y todos los checks las ven. Ambas cosas pueden hacer al binario más estricto que los scripts en casos que no están en las tablas, nunca más permisivo en los casos registrados.
- **L10** (2026-12-25) Fase 2 implementada. Evidencia en Windows (Git Bash, go1.27, node 24): RED observado (la suite fallaba al no existir `cmd/harness`); después `go test ./...` en verde: 59 casos y 11 fugas con el mismo veredicto en bash y en Go, más 57 entradas de paridad fuera de las tablas. Mutación: cambiar `npx` en `pnpm-only` hizo fallar 3 casos del corredor Go; restaurado.
- **L11** (2026-12-25) Fuga nueva encontrada al escribir las pruebas del analizador y registrada en `bypass.jsonl` (ahora 11): una ruta de Windows a npm sin comillas (`C:\tools\npm.cmd install`) se lee con escapes de shell y deja de parecer npm. Se reproduce igual en los scripts y en Go; se cierra en la fase 3.
- **L12** (2026-12-25) Diferencias deliberadas donde Go es más estricto que los scripts, fijadas con `goStricter` en `tests/parity_test.go`: rutas anidadas en `edits` y `files`, la clave `targetFile`, y en `lint-config` los prefijos (`sudo`, `env`), `bash -c` y las comillas invertidas. Riesgo: ítem 5 (el CI pasa a tres sistemas; macOS y Windows en GitHub Actions sin verificar hasta el push).
- **L13** (2026-12-25) Revisión nativa de la fase 2 (lentes de riesgo, legibilidad y confiabilidad): aprobada y cerrada, sin bloqueantes. Correcciones aplicadas a partir de sus advertencias: (a) una línea anidada más allá del límite del analizador ahora se deniega en lugar de permitirse; (b) un `tool_input` que no es un objeto se deniega; (c) la regla de "programa que escribe un archivo protegido" es una sola función compartida por `pnpm-only` y `lint-config`. Seis fugas heredadas de los scripts quedan registradas en `bypass.jsonl` (ahora 17): sustitución dentro de comillas dobles, `#` tras una comilla, valor de una bandera de prefijo (`sudo -u root`), `bash -lc`, comillas dentro del nombre del programa y programas lanzadores fuera de la lista (`timeout`). Pendiente sin aplicar: separar del check `use-effect` la protección de zonas del harness.
- **L14** (2026-12-25, usuario) "ya hice el merge en develop sigamos con la fase 3 veamos si todo bien con el CI"
- **L15** (2026-12-25) CI de `develop` en verde tras fusionar el PR 15 (`759306e`, tres sistemas). Fase 3 en `feature/close-leaks`. Ruta: inline; todas las correcciones comparten el analizador de shell y las tablas, así que no son unidades independientes. Riesgo: ítem 2 (son los guardas de permiso), por lo que la fase lleva verificación independiente al final.
- **L16** (2026-12-25) Fase 3 implementada. Evidencia en Windows (Git Bash, go1.27, node 24): RED observado en el analizador (28 casos nuevos fallaban) y, para los checks, en la lista de fugas de `tests/run.sh` (las 17 daban `allow` en el binario). Después `bash tests/run.sh` termina en 0: 102 casos, de ellos 29 con `legacy` (las 17 fugas registradas más 12 variantes), y 6 fugas abiertas. La suite pasó en cada uno de los tres commits de código.
- **L17** (2026-12-25) Comprobación diferencial contra el binario de `develop` (`759306e`) con 476 entradas (tablas anteriores más unos 100 comandos habituales por check): 20 diferencias, todas de `allow` a `deny` y todas pedidas (fugas cerradas, `yarn`, `bun run dev`, edición de `yarn.lock` y `bun.lock`). Ninguna pasó de `deny` a `allow`.
- **L18** (2026-12-25) Decisiones de la fase 3: (a) una barra invertida es escape en un shell POSIX y separador en uno de Windows, así que el analizador entrega el comando en las dos lecturas; (b) `-n` solo cuenta como `--no-verify` en `git commit` (en `push` es `--dry-run`); (c) `cp` / `mv` / `install` solo se deniegan cuando el destino es una ruta protegida, no al copiar desde ella; (d) las carpetas de producto van en el comando del hook (`--product-dirs`), que vive en una zona protegida, en lugar de en un archivo de configuración nuevo; (e) cierres añadidos fuera de las 17: `xargs`, `find -exec`, `corepack`, `cmd /c` y PowerShell `-Command`. Fugas abiertas registradas (S14): script enviado a un shell por tubería, programa nombrado con una variable, `env -S`, otro intérprete (`python -c`), `pnpm dlx npm`, y programas que escriben el archivo de una opción (`curl -o`, `dd of=`).
- **L19** (2026-12-25) Verificación independiente de la fase 3 (S10 parcial, S11 y S14 fallidas, S12 y S13 correctas). Hallazgos, todos reproducidos antes de corregir (41 de 53 sondas daban el veredicto equivocado): (1) regresión de `deny` a `allow`: un apóstrofo en el cuerpo de un here-document, un `$'...'` con comilla escapada o un paréntesis entre comillas dentro de `$(...)` escondían los comandos siguientes. **Esto corrige L17**: aquella comparación no incluía here-documents ni comillas sueltas, y su conclusión "ninguna pasó de deny a allow" era falsa; (2) falsos positivos: cualquier mención de `core.hooksPath` en un comando de git se denegaba (`git grep core.hooksPath`); (3) `core.hooksPath` por `export GIT_CONFIG_*` seguía pasando; (4) `cp -rt src/`, `cp -t.githooks` y copiar hacia una zona del harness escrita sin barra final; (5) palabras clave del shell (`if ...; then npm install; fi`, `{ ...; }`, `!`); (6) otras formas: `cmd //c`, `powershell` sin `-Command` o abreviado, `2>/dev/null npm i`, `bash <<<`, `su -c`, `winpty`, `sed -E -i`, `sed --in-place`, `tee s""rc/a.ts`, `>&archivo`, `SRC/`, `ln -sf`, `rm -rf .githooks`.
- **L20** (2026-12-25) Correcciones: los here-documents se leen línea por línea; una comilla que nunca se cierra se lee como texto (regla general, encontrada al repetir la comparación: también fallaban `cd C:\repo\it's && npm i` y un here-document dentro de `$(...)`); `core.hooksPath` solo se deniega cuando se fija (opción de git o variable `GIT_CONFIG_*`), no cuando se menciona; el destino de `cp` / `mv` / `install` / `ln` se lee con `-t` agrupado o pegado; las zonas del harness valen con o sin barra final. Evidencia: 53 sondas del verificador correctas salvo una expectativa mía equivocada (`cp .githooks/pre-commit /tmp/x` ya se denegaba en `develop`); comparación contra el binario de `develop` con 756 líneas (cada comando prohibido detrás de 42 envoltorios): 0 de `deny` a `allow`; 351 ejecuciones de comandos habituales: 0 denegadas; 89.373 líneas compuestas sin bloqueo del analizador. Tablas: 153 casos y 10 fugas abiertas (S14: se añaden alias de git en línea, `powershell -EncodedCommand`, funciones declaradas con `function`, `dd of=`).
- **L21** (2026-12-25) Nota de entorno: el antivirus de la máquina retiene a ratos los ejecutables recién compilados en la carpeta temporal; un proceso retenido no termina ni se puede cerrar. Colgó la primera verificación y una comparación. No afecta al resultado de las pruebas, solo a su duración.
