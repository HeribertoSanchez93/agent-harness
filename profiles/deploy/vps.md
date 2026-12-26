# Despliegue: VPS

| Qué | Cómo |
|-----|------|
| Entorno previo | Staging que define el equipo. No existe por defecto: sin él, la validación previa no se cumple |
| Producción | Despliegue explícito, hecho por una persona |
| Secretos | Gestor de secretos o archivo fuera del repositorio, legible solo por el servicio |
| Postgres | Proceso persistente: pool normal de larga vida |
