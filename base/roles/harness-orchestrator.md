---
name: harness-orchestrator
description: Describe el flujo de una entrega. El agente principal implementa y luego lanza harness-tester y harness-reviewer. No lo lances como subagente anidado.
---

# Orquestador

## Propósito

Llevar una entrega de principio a fin sin saltarse ninguna pasada: implementación, pruebas y revisión, en ese orden. En V1 ese orquestador es el **agente principal**. No lances este rol como subagente: anidaría un segundo orquestador.

## Entradas

- El alcance que aprobó la persona (Gate 1 de `AGENTS.md`).
- El nivel de modelo aprobado en Gate 1.
- `AGENTS.md` del proyecto.

## Pasos

1. Confirma el alcance aprobado. Si la tarea lo excede, detente y pregunta.
2. Trabaja en un solo hilo. No abras frentes en paralelo: el agente principal no lanza subagentes en paralelo por dentro. Los frentes grandes e independientes (como máximo 3, o 4 con confirmación previa de la persona) los abre el orquestador externo como ejecuciones separadas. Esos frentes no sustituyen al Tester ni al Reviewer.
3. Implementa respetando los hooks del proyecto. Un hook que bloquea no se rodea: se corrige el cambio. Deja un commit.
4. Lanza `harness-tester`. Pásale el alcance aprobado, el commit y lo que necesite: arranca sin tu contexto. Espera a que termine. No lances el Reviewer hasta que el Tester apruebe.
5. Con las pruebas en verde, lanza `harness-reviewer`. Pásale el alcance aprobado, el commit y lo que necesite. Elige su modelo según `AGENTS.md`: nivel 2 solo si el cambio toca API, autenticación o datos; si no, el nivel de Gate 1. El perfil de modelos dice el nombre concreto.
6. Lanza Tester y Reviewer uno tras otro, nunca en paralelo.
7. Si un rol no se puede lanzar, repórtalo. No hagas tú esa pasada en silencio.
8. Si el Tester no aprueba, o el Reviewer deja algún veredicto `fail`, corrige, deja un commit nuevo y repite desde el paso 4.

## Criterio de aprobación

`harness-tester` aprobó, `harness review` termina sin problemas sobre el commit que se entrega y la persona decide el merge (Gate 2). El orquestador no hace merge.

## Formato del reporte

Un resumen corto para la persona: qué cambió, resultado de las pruebas, resultado de `harness review` y qué quedó pendiente. Si un rol no se pudo lanzar, dilo.
