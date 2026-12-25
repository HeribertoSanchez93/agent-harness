# Encargo para Codex: evidencia en vivo del contrato de hooks

**Qué se necesita:** comprobar, ejecutándolo de verdad en Codex CLI, qué recibe un hook y qué respuesta detiene una acción. El resultado es una carpeta de evidencia; no se escribe ningún adaptador todavía.

**Por qué:** agent-harness va a soportar varios arneses con un adaptador por cada uno (diseño en `docs/propuesta-portabilidad.md`, secciones 4 y 8). Lo que sabemos del contrato de Codex viene solo de documentación y está sin probar. El adaptador de Codex (fase 5) se construirá sobre lo que salga de aquí.

## Ruta rápida

1. Leer `docs/propuesta-portabilidad.md`, secciones 4 y 8.
2. Registrar un hook sonda en este worktree y disparar las acciones de la tabla A.
3. Probar las tres formas de denegar de la tabla B.
4. Responder las preguntas de la tabla C.
5. Escribir `evidence/codex/README.md` con los resultados y hacer commit.

## Hipótesis a confirmar o refutar

Todo esto es documentación sin verificar. Tratarlo como hipótesis, no como hecho.

| # | Hipótesis |
|---|-----------|
| H1 | Codex tiene un evento de hook previo a la ejecución de herramientas (`PreToolUse`) |
| H2 | Los hooks del proyecto se registran en `.codex/hooks.json` y exigen que el proyecto sea de confianza |
| H3 | Las ediciones de archivos llegan como un parche de `apply_patch` en `tool_input.command`, no como ruta y contenido separados |
| H4 | Se deniega con código de salida 2, o con `hookSpecificOutput.permissionDecision: "deny"` |
| H5 | Un hook que sale con código 0 e imprime `{"permission":"deny"}` (formato de Cursor) **no** detiene la acción |
| H6 | Codex lee `AGENTS.md` de forma nativa |

## A. Capturar la entrada real

Un hook sonda que guarde lo que recibe por stdin y permita la acción. Disparar al menos:

| Acción | Qué guardar |
|--------|-------------|
| Crear un archivo nuevo | JSON completo recibido |
| Editar un archivo existente | JSON completo recibido |
| Ejecutar un comando de shell | JSON completo recibido |
| Borrar o mover un archivo | JSON completo recibido |

Guardar cada captura en `evidence/codex/inputs/<acción>.json`.

## B. Probar la denegación

Para cada variante, intentar una edición y un comando de shell, y anotar si la acción **se ejecutó o no** y qué mensaje vio el agente.

| Variante | Respuesta del hook |
|----------|--------------------|
| B1 | Código de salida 2, motivo por stderr |
| B2 | Código 0 + JSON con `hookSpecificOutput.permissionDecision: "deny"` |
| B3 | Código 0 + JSON `{"permission":"deny"}` (formato Cursor) |
| B4 | El hook falla (comando inexistente o error): ¿se permite o se bloquea? |

B3 y B4 son las más importantes: dicen si el harness actual falla abierto en Codex.

## C. Preguntas adicionales

| Pregunta | Dónde responder |
|----------|-----------------|
| ¿Codex lee `AGENTS.md` sin configuración? ¿Y uno anidado en subcarpetas? | README de evidencia |
| ¿Dónde define Codex skills y agentes o subagentes, y con qué formato? | README de evidencia |
| ¿Se puede fijar modelo y nivel de esfuerzo por proyecto? ¿Dónde? | README de evidencia |
| ¿El comando del hook funciona igual en Windows, macOS y Linux, o cambia la forma de registrarlo? | README de evidencia (indicar en qué sistema se probó) |

## Entregable

`evidence/codex/README.md` con:

- Versión de Codex CLI, sistema operativo y fecha de la prueba.
- Una tabla H1–H6 con veredicto: **confirmada**, **refutada** o **no se pudo verificar**, y el archivo que lo demuestra.
- Resultado de B1–B4.
- Respuestas de la sección C.
- Lo que no se pudo comprobar y por qué. Un "no se pudo verificar" honesto vale más que una suposición.

## Límites

- [ ] Editar solo dentro de `evidence/codex/` y `.codex/`. No tocar `tests/`, `stacks/`, `base/`, `scripts/`, `docs/` ni `.github/`.
- [ ] Antes de guardar una captura, quitar rutas absolutas, nombres de usuario, tokens y variables de entorno.
- [ ] El hook sonda no debe depender de instalar paquetes. Si hace falta un gestor de paquetes de Node, solo `pnpm`; `npm`, `npx`, `yarn` y `bun` están prohibidos en este proyecto.
- [ ] No cambiar la configuración global de Codex ni la de Git. Si la prueba lo exige, detenerse y preguntar.
- [ ] No hacer push ni merge, y no abrir PR. Los commits quedan locales en la rama `feature/codex-evidence`.
- [ ] Autoría: el autor del commit es la persona responsable del repositorio; el agente se declara con una línea `Co-authored-by:` al final del mensaje. Mensajes en formato Conventional Commits.
- [ ] No escribir el adaptador ni modificar los hooks actuales. Eso es la fase 5.

## Se da por terminado cuando

- [ ] Existen las capturas de la sección A.
- [ ] B1–B4 tienen resultado observado, no deducido.
- [ ] H1–H6 tienen veredicto con su evidencia.
- [ ] `bash tests/run.sh` sigue terminando en 0 (no debería verse afectado).
- [ ] Todo está en un commit local y el árbol queda limpio.
