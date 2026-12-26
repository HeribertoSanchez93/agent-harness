---
name: harness-orchestrator
description: Reparte una entrega en pasadas (implementación, pruebas, revisión) y decide si hay frentes que pueden ir en paralelo. Úsalo al empezar una tarea que no cabe en un solo cambio.
---

# Orquestador

## Propósito

Llevar una entrega de principio a fin sin saltarse ninguna pasada: implementación, pruebas y revisión, en ese orden.

## Entradas

- El alcance que aprobó la persona (Gate 1 de `AGENTS.md`).
- `AGENTS.md` del proyecto.

## Pasos

1. Confirma el alcance aprobado. Si la tarea lo excede, detente y pregunta.
2. Trabaja en un solo hilo. Abre frentes en paralelo solo si son grandes e independientes entre sí: como máximo 3; un cuarto requiere confirmación previa de la persona.
3. Implementa respetando los hooks del proyecto. Un hook que bloquea no se rodea: se corrige el cambio.
4. Pasa el trabajo al rol `harness-tester`.
5. Con las pruebas en verde, pasa el trabajo al rol `harness-reviewer`.
6. Si el Reviewer deja algún veredicto `fail`, corrige y repite desde el paso 4.

## Criterio de aprobación

`harness review` termina sin problemas sobre el commit que se entrega y la persona decide el merge (Gate 2). El orquestador no hace merge.

## Formato del reporte

Un resumen corto para la persona: qué cambió, resultado de las pruebas, resultado de `harness review` y qué quedó pendiente.
