# portable-harness

Objetivo: que las reglas y cercas de agent-harness se cumplan igual en cualquier arnés (Cursor / Grok Build, Claude Code, Codex, Gemini CLI). Diseño completo: `docs/propuesta-portabilidad.md`.
Rama: `feature/conformance-tests` (fase 1). Entrega: `ask-on-risk`, un PR por fase. Pruebas: `./tests/run.sh`.

## Specs

- **S1** Las pruebas de hooks salen del YAML de CI a `tests/` y se pueden ejecutar en local con un solo comando.
- **S2** Los casos de fuga conocidos quedan registrados y "fallan de forma reproducible": la suite demuestra que hoy se permiten y avisa cuando dejan de reproducirse.
- **S3** CI ejecuta el mismo punto de entrada que el uso local.
- **S4** Sin cambios de comportamiento en hooks ni en `apply-harness.sh` durante la fase 1.

Fases siguientes (specs por definir al abrir cada una, ver sección 10 de la propuesta): 2 checks en Go + adaptador Cursor · 3 cierre de fugas · 4 adaptador Claude Code · 5 adaptadores Codex y Gemini CLI · 6 núcleo neutral y perfiles · 7 roles como archivos · 8 capa de portafolio.

## Tasks

- [x] **T1** (S1, S2, S4) Tablas `cases.jsonl` (59) y `bypass.jsonl` (10) + corredor en Go — inline — commit: ver L3
- [x] **T2** (S1, S4) Escenarios de `apply-harness.sh` y `post-edit-lint.sh` en `tests/scenarios.sh` — inline — commit: ver L3
- [x] **T3** (S3) CI llama a `./tests/run.sh` — inline — commit: ver L3
- [ ] **T4** (S3) Confirmar la ejecución en GitHub Actions (Linux) tras el push — pendiente de decisión del usuario

## Log

- **L1** (2026-12-25, usuario, por voz) "Ok, sí, sí, adelante y vamos arrancando la primera fase con Cloud."
- **L2** (2026-12-25) Decisiones del usuario durante el diseño: runtime único en Go; solo pnpm (yarn y bun prohibidos); autor humano con agente como coautor; autoselección de perfil por archivo de entrada; cada agente valida el adaptador de su propio arnés.
- **L3** (2026-12-25) Fase 1 implementada en un commit de trabajo en `feature/conformance-tests`. Evidencia en Windows (Git Bash, go1.27, node 24): `./tests/run.sh` termina en 0; 59 casos pasan; las 10 fugas se reproducen; al invertir un caso y al cerrar una fuga a mano la suite falla, como se espera. No existe rama `develop` en el remoto, así que la rama parte de `main`.
- **L4** (2026-12-25) Ruta: todo inline (un solo cambio comprendido). Riesgo: ítem 5 (se modifica el workflow de CI); la ejecución en Linux no está verificada hasta el push (T4).
- **L5** (2026-12-25) Se añade `.gitattributes` para forzar finales de línea LF en scripts y tablas; necesario para que las pruebas sean reproducibles en Windows.
