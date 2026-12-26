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
- `go vet ./...` y `timeout 400 bash tests/run.sh` terminaron con código 0. Los cuatro adaptadores Go (Cursor, Claude Code, Codex y Gemini) coinciden en los 186 casos y reproducen las 11 fugas conocidas de la tabla de regresión. La suite espera que esas fugas se reproduzcan; no son protecciones superadas.

## Parches de varios archivos: falso positivo corregido

Con el núcleo de `fix/per-file-content` (`3f127de`), el [adaptador de Codex](../../internal/adapters/codex.go) entrega un [`checks.File`](../../internal/checks/checks.go) por sección del parche. Cada ruta conserva solo las líneas añadidas y eliminadas de su sección. En un renombrado, origen y destino reciben ese mismo texto. Un borrado solo aporta la ruta.

Para repetir la prueba, enviar esta línea por stdin a `harness check use-effect --from codex`:

```json
{"tool_name":"apply_patch","tool_input":{"command":"*** Begin Patch\n*** Add File: src/App.tsx\n+render()\n*** Add File: docs/example.md\n+useEffect(fn)\n*** End Patch"}}
```

| Parche sintético | Antes (`2526c03`) | Con contenido por archivo |
|---|---|---|
| Solo `src/App.tsx` con `render()` | 0 | 0 |
| Solo `docs/example.md` con `useEffect(fn)` | 0 | 0 |
| Ambos, primero el código | 2 | 0 |
| Ambos, primero la documentación | 2 | 0 |
| Ambos y `src/Other.tsx` con `useEffect(fn)` | 2 | 2 |
| Renombrar `docs/a.md` a `src/a.tsx` añadiendo `useEffect(fn)` | 2 | 2 |

Se compararon los dos binarios con las mismas entradas. El código 0 dejó ambos canales vacíos; el 2 devolvió el motivo por stderr sin escribir en stdout. [TestCodexDecode](../../internal/adapters/codex_test.go) comprueba la lista exacta de archivos, su orden, el texto y el veredicto. Estas pruebas no requieren ejecutar el hook en Codex CLI.

## Revisión de la integración `21a72d1`

**Codex: corregido (R1-002, R2-1, R3-1).** El lector compartido conserva el texto sin destino en un `File` sin ruta. Contar archivos permitía que `{"tool_input":{"content":"render()"}}` pasara sin indicar qué se iba a modificar. El adaptador ahora exige al menos una ruta identificada por `Action.Paths()` o un comando no vacío.

Se compararon los binarios antes y después con las cuatro reglas y los cuatro adaptadores. Las tres entradas sin destino ni comando cambiaron de 0 a 2 para las cuatro reglas de Codex (12 denegaciones, stdout vacío y motivo en stderr). Las otras 100 comparaciones conservaron el código de salida y ambos canales. La suite no reemplaza la prueba del hook en vivo.

### Bloqueos para los responsables del instalador y Gemini

La revisión conjunta identificó estos problemas en código incorporado desde `3f127de`. No se modificaron esos componentes ni se validaron sus correcciones en esta rama.

| Componente y hallazgos | Qué comprobar antes de cerrar la integración |
|---|---|
| `internal/apply/apply.go` · R1-001 | Rechazar destinos enlazados fuera del proyecto antes de escribir. Una prueba con `AGENTS.md` enlazado debe conservar el documento externo y el proyecto sin cambios. |
| `internal/apply/harnesses.go` · R1-003, R2-2, R3-2, R4-2 | Distinguir una configuración ausente de una existente vacía o con espacios. En los dos últimos casos, rechazar la instalación sin escrituras. |
| `internal/apply/harnesses.go` · R4-1 | Si falla la escritura de la configuración, conservar el JSON anterior y sus permisos. Probar el reemplazo con un fallo de escritura controlado. |
| `internal/apply/harnesses.go` · R3-3 | En Unix, reinstalar el script de lint de Cursor sobre una copia sin permiso de ejecución y comprobar que vuelve a ser ejecutable. |
| `internal/adapters/gemini.go` · R3-4 | Un evento `run_shell_command` sin comando válido debe devolver 2, motivar la denegación por stderr y dejar stdout vacío. |

## Riesgo pendiente

No se observó el resultado de un binario ausente, una excepción o un tiempo de espera agotado. Cuando el binario no arranca o no llega a responder, no se puede contar con su salida 2. Antes de distribuir la puerta deben probarse esos casos comparando el resultado devuelto por el CLI con el efecto real en disco.

Falta aprobar la sonda temporal, guardar sus entradas saneadas, usarlas en las pruebas de decodificación y repetir los ensayos de denegación y permiso. No se requiere modificar las reglas comunes, los otros adaptadores ni el instalador para el cambio actual.
