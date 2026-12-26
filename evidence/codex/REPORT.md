# Puerta Codex: informe de integración

**Estado: implementada y probada en el binario; validación en vivo pendiente.** No instalar el hook en proyectos de destino como si su bloqueo estuviera comprobado.

| Hipótesis | Veredicto | Evidencia y alcance |
|---|---|---|
| H1. Existe `PreToolUse` | Confirmada | [hooks/list](discovery.json) registró el evento como `preToolUse`. No demuestra su ejecución. |
| H2. Registro en `.codex/hooks.json` y confianza del proyecto | Confirmada | [Comparación](discovery.json): en la raíz Git de control, ningún hook sin confianza y uno al confiar en el proyecto. El hook conserva su propio estado `untrusted`. |
| H3. La edición se recibe como parche en `tool_input.command` | No se pudo verificar | No se capturó stdin. Se probó el decodificador con entradas sintéticas. |
| H4. La salida 2 con motivo en stderr bloquea | No se pudo verificar | El binario responde así. Falta comprobar el efecto de esa respuesta en Codex. |
| H5. La respuesta de Cursor con salida 0 no bloquea | No se pudo verificar | La sonda no ejecutó esta variante. |
| H6. Un error distinto de 2 o un comando inexistente no bloquea | No se pudo verificar | No se observó el fallo de un hook aprobado. |
| H7. La salida 0 sin texto conserva el flujo de permisos | No se pudo verificar | La ejecución de control sin hook no equivale a una sonda que devuelve 0. |

## Configuración detectada

El CLI detectó esta definición de prueba en `.codex/hooks.json` en una raíz Git independiente de confianza. Es la sonda temporal, no una configuración de distribución. No llegó a ejecutarse.

```json
{
  "hooks": {
    "PreToolUse": [
      {
        "hooks": [
          {
            "type": "command",
            "commandWindows": "python -B .codex/lab/probe.py",
            "command": "python -B .codex/lab/probe.py"
          }
        ]
      }
    ]
  }
}
```

La sonda solo reconoce las acciones programadas para el experimento. La [referencia de Codex](https://learn.chatgpt.com/docs/hooks) documenta la aprobación independiente de cada definición en `/hooks`, el campo `tool_input.command` y la denegación por salida 2. Estas referencias no sustituyen a las capturas.

## Qué se comprobó

- `harness check <regla> --from codex` devuelve 2 con motivo en stderr y stdout vacío al denegar. Devuelve 0 sin texto al permitir. Las pruebas del comando incluyen entrada vacía, JSON roto, regla desconocida y parche truncado.
- El traductor recoge las rutas de origen y destino, el texto añadido y eliminado, y conserva los comandos de shell. Las ediciones de la tabla común usan el lector existente. Los parches sintéticos cubren múltiples archivos, rutas absolutas y de Windows, archivos de bloqueo y configuración de lint.
- `go vet ./...` y `timeout 400 bash tests/run.sh` terminaron con código 0. Los tres adaptadores Go coinciden en los 186 casos y reproducen las 11 fugas conocidas de la tabla de regresión. La suite espera que esas fugas se reproduzcan; no son protecciones superadas.

## Riesgo pendiente

No se observó el resultado de un binario ausente, una excepción o un tiempo de espera agotado. Cuando el binario no arranca o no llega a responder, no se puede contar con su salida 2. Antes de distribuir la puerta deben probarse esos casos comparando el resultado devuelto por el CLI con el efecto real en disco.

Falta aprobar la sonda temporal, guardar sus entradas saneadas, usarlas en las pruebas de decodificación y repetir los ensayos de denegación y permiso. No se requiere modificar las reglas comunes, los otros adaptadores ni el instalador para el cambio actual.
