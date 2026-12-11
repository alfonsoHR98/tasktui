# Servidor MCP (para Claude y otras IAs)

El servidor expone `POST /mcp/<MCP_SECRET>` (MCP por HTTP,
solo JSON). Así una IA puede consultar y manejar tus tareas con las mismas
reglas que la TUI (captura rápida, repeticiones…).

Son **14 herramientas**: `list_tasks`, `get_task`, `add_task`, `update_task`,
`complete_task`, `delete_task`, `add_note`, `edit_note`, `delete_note`,
`list_projects`, `create_project`, `delete_project`, `list_labels` y `work_log`.

Los cambios que haga Claude por el MCP llegan **en vivo** a la TUI
(`● en vivo`) y a la web, sin recargar.

`edit_note` (`id`, `n`, `text`) y `delete_note` (`id`, `n`): `n` es la posición
de la nota empezando en 1, en el orden en que `get_task` las devuelve.

`complete_task` acepta `comment`: cómo se cerró la tarea. Se guarda como nota de
cierre (`✓ …`) y, con comentario, nunca reabre una tarea hecha.

`work_log` (`from`, `to`, `project`, todos opcionales) devuelve lo hecho en un
rango, por proyecto y con el comentario de cierre; sin fechas, solo hoy. Sirve
para pedir resúmenes: «¿qué hice esta semana en Trabajo?». `list_tasks` también
acepta la vista `log`.

> **El secreto va en la URL** porque los conectores de claude.ai no envían
> cabeceras personalizadas. Trátalo como una contraseña: usa siempre HTTPS, no
> lo compartas y genera uno largo (`openssl rand -hex 32`). Si se filtra,
> cámbialo y vuelve a desplegar.

## Activarlo

- **Docker:** pon `MCP_SECRET=…` en `.env` y `docker compose up -d` (guía completa: [servidor.md](servidor.md)).

Sin `MCP_SECRET`, el MCP está apagado (la ruta responde 404).

## Conectarlo

- **claude.ai:** Ajustes → Conectores → Añadir conector personalizado →
  `https://tu-servidor/mcp/<MCP_SECRET>`. (En planes de equipo, un administrador
  debe permitir los conectores personalizados.)
- **Claude Code:**
  `claude mcp add --transport http tasktui https://tu-servidor/mcp/<MCP_SECRET>`

Prueba desde la terminal: `tasktui server status --mcp-secret <MCP_SECRET>`
llama al MCP y dice con ✓/✗ si responde.

Prueba en Claude: «¿Qué tengo para hoy?» o «Añade pagar luz mañana 18:00 p1 en Finanzas».

## Proyectos sin duplicados

La IA elige el proyecto con el parámetro `project` y el nombre exacto que da
`list_projects` (con espacios, sin `_`). Por el MCP, `add_task` y `update_task`
**no crean proyectos**: si el nombre no existe responden con un error que
sugiere los parecidos, y la IA corrige o, si de verdad es nuevo, llama antes a
`create_project`. Los nombres se comparan sin mayúsculas, acentos ni `_`.

Comprueba qué versión responde (debe coincidir con la del repo):

```sh
curl -s -X POST "https://tu-servidor/mcp/<MCP_SECRET>" \
  -H 'content-type: application/json' \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}'
```

El Worker de Cloudflare ([heredado](cloudflare.md)) no tiene `edit_note`,
`delete_note` ni `work_log`, y `complete_task` ignora `comment`.

Después de actualizar el servidor, en claude.ai desconecta y vuelve a conectar
el conector para que recargue la lista de herramientas.
