# Despliegue: Vercel

| Qué | Cómo |
|-----|------|
| Entorno previo | Preview Deployment automático de `develop` |
| Producción | Despliegue automático al hacer merge a `main` |
| Secretos | Environment Variables del proyecto en Vercel; nunca en el repositorio |
| Postgres | Funciones de corta vida: driver serverless o pool con máximo bajo |
