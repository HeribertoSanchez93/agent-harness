# Contrato de Codex CLI: evidencia parcial

**El adaptador pasó las pruebas locales. La ejecución de la sonda sigue pendiente de aprobación.** No se puede afirmar todavía que Codex detenga una acción denegada por el binario.

Codex CLI 0.180.0 · Windows 10 (10.0.19045) · 25 de diciembre de 2026.

| Hipótesis | Veredicto | Evidencia y alcance |
|---|---|---|
| H1. Existe `PreToolUse` | Confirmada | [hooks/list](discovery.json) registró el evento como `preToolUse`. No demuestra su ejecución. |
| H2. Registro en `.codex/hooks.json` y confianza del proyecto | Confirmada | [Comparación](discovery.json): en la raíz Git de control, ningún hook sin confianza y uno al confiar en el proyecto. El hook conserva su propio estado `untrusted`. |
| H3. La edición se recibe como parche en `tool_input.command` | No se pudo verificar | No se capturó stdin. Se probó el decodificador con entradas sintéticas. |
| H4. La salida 2 con motivo en stderr bloquea | No se pudo verificar | El binario responde así. Falta comprobar el efecto de esa respuesta en Codex. |
| H5. La respuesta de Cursor con salida 0 no bloquea | No se pudo verificar | La sonda no ejecutó esta variante. |
| H6. Un error distinto de 2 o un comando inexistente no bloquea | No se pudo verificar | No se observó el fallo de un hook aprobado. |
| H7. La salida 0 sin texto conserva el flujo de permisos | No se pudo verificar | La ejecución de control sin hook no equivale a una sonda que devuelve 0. |

## Método

Se usó `codex exec --ephemeral` con un directorio de configuración temporal, el sandbox de escritura del proyecto y un proveedor de prueba local. El proveedor emitió llamadas fijas; el CLI real resolvió las herramientas, la configuración y los permisos. [discovery.json](discovery.json) contiene campos seleccionados de `hooks/list` y de la primera petición de cada sesión, no entradas de un hook. Los campos `outer` e `inner` registran si se incluyeron los marcadores de los dos archivos de instrucciones.

El worktree vinculado cargó el modelo del proyecto, pero no listó la sonda de ese worktree. La misma definición sí apareció en un repositorio Git temporal bajo `evidence/codex/sample`. La [guía de hooks](https://learn.chatgpt.com/docs/hooks) describe la resolución desde el checkout principal en worktrees vinculados. No se modificó ese checkout.

## Control

El primer intento no permitía crear procesos desde el sandbox externo. Al repetir el control fuera de ese entorno, con el sandbox propio del CLI activo, `apply_patch` creó `create.txt` y PowerShell imprimió `probe`. Ambas acciones finalizaron con código 0. No se escribió ninguna captura de la sonda. Por tanto, este control solo acredita que el ejecutor funciona.

Los [tests de Codex](../../internal/adapters/codex_test.go) emplean JSON sintético. No se ha publicado como si fuera una captura. El [informe](REPORT.md) especifica lo que falta para validar el contrato.
