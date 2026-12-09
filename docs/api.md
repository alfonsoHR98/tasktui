# API

La API del servidor (`tasktui-server`).

Todas las rutas salvo `/api/health` piden `Authorization: Bearer <API_TOKEN>`.

| Método | Ruta | Qué hace |
|---|---|---|
| GET | `/api/tasks?view=today&all=1&q=texto&today=AAAA-MM-DD` | vista agrupada (`today`, `inbox`, `upcoming`, `all`, `+Proyecto`, `#etiqueta`) |
| GET | `/api/tasks/:id` | una tarea |
| POST | `/api/tasks` `{"text": "Pagar luz mañana 18:00 p1 +Finanzas limit 20/11", "description": "…"}` | añadir con captura rápida (`"project"` opcional; `"strict_project": true` responde 400 si el proyecto no existe en vez de crearlo) |
| PATCH | `/api/tasks/:id` `{"text": "viernes p2"}` | cambia solo lo escrito (`"full": true` reemplaza todo; `"no_date"`, `"no_deadline"`, `"description"`, `"project"` para mover, `"strict_project"`) |
| PUT | `/api/tasks/:id` (tarea completa en JSON) | crear o reemplazar (lo usa la TUI) |
| POST | `/api/tasks/:id/done` | completar / reabrir |
| POST | `/api/tasks/:id/notes` `{"text": "…"}` | añadir nota con la fecha de hoy |
| PATCH | `/api/tasks/:id/notes/:n` `{"text": "…", "date": "AAAA-MM-DD"}` | editar la nota `n` (posición desde 1, en el orden de `notes`); `date` es opcional y, si falta, conserva la fecha. 404 si `n` no existe, 400 si el texto queda vacío o `n` no es número. Devuelve la tarea |
| DELETE | `/api/tasks/:id/notes/:n` | eliminar la nota `n`; mismos errores. Devuelve la tarea |
| DELETE | `/api/tasks/:id` | eliminar |
| GET | `/api/events` | eventos en tiempo real (SSE), ver abajo |
| GET / POST | `/api/projects` | listar / crear `{"name": "…"}` (si ya hay uno equivalente, sin distinguir mayúsculas ni acentos, devuelve ese con `"existed": true`) |
| DELETE | `/api/projects?name=…` | elimina el proyecto **y todas sus tareas** (Inbox no se puede) |
| GET | `/api/labels` | etiquetas con pendientes |
| GET | `/api/export` · POST `/api/import` | respaldo y carga (conserva ids) |

## Eventos en tiempo real (`GET /api/events`)

Flujo `text/event-stream` con el mismo token Bearer:

```sh
curl -N -H "Authorization: Bearer $T" https://tu-dominio/api/events
```

- Al conectar: `event: hello` con `data: {"rev":N}`.
- Tras cada escritura exitosa (POST, PUT, PATCH, DELETE con 2xx, también las
  hechas por el MCP): `event: change` con `data: {"rev":N}`. `N` es un contador
  en memoria que sube con cada escritura (se reinicia al reiniciar el servidor).
- Cada 20 s, un comentario `: ping` para que Cloudflare no corte la conexión.
- Máximo 32 conexiones simultáneas; después responde 503. Si un cliente va lento
  se le coalescen los eventos (recibe al menos el último `change`).

«Hoy» usa `TZ_OFFSET_MINUTES` si el cliente no manda `?today=`.
Los nombres anteriores en español (`vista`, `texto`…) se aceptan como alias.
Los errores devuelven `{"error": "mensaje en español"}`.

```sh
curl -H "Authorization: Bearer $API_TOKEN" "$SERVIDOR/api/tasks?view=today"
curl -H "Authorization: Bearer $API_TOKEN" -X POST "$SERVIDOR/api/tasks" \
     -d '{"text": "Pagar luz mañana 18:00 p1 +Finanzas"}'
```
