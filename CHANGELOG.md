# Cambios

Los cambios que nota quien usa tasktui. El formato sigue
[Keep a Changelog](https://keepachangelog.com/es/1.1.0/) y las versiones,
[SemVer](https://semver.org/lang/es/).

## Sin publicar

### Página
- La página del proyecto pasa a **https://tasktui.madara.dev** (Vercel, carpeta
  `site/`) y deja GitHub Pages. SEO: título y descripción, URL canónica, Open Graph
  y Twitter con imagen absoluta, datos estructurados `SoftwareApplication`,
  `robots.txt` y `sitemap.xml`. Sección nueva sobre el chat con IA.

### Añadido
- **Chat con IA en la TUI.** `c` abre, a la derecha y en lugar del Detalle, un chat
  sobre la tarea seleccionada: historial, caja de pregunta y selector de agente o
  modelo (`Ctrl+G`). Cada mensaje corre tu agente en modo no interactivo (por
  ejemplo `claude -p`) con la tarea como contexto; `--session-id` y `--resume`
  conservan la conversación. Se configura en `[chat]` de `config.toml`.
- **Agente interactivo.** `C` abre el agente completo con el contexto de la tarea:
  en un popup de herdr (plugin local), en un split de herdr o de Ghostty, o
  suspendiendo la TUI. El destino se detecta solo.
- **Aviso de proyecto nuevo.** Al añadir o editar con un `+Proyecto` que no existe,
  el primer `Enter` pide confirmar, para que un error de tecleo no cree proyectos.

## 0.5.0 — 2026-12-11

Cerrar una tarea ahora puede llevar un comentario, y hay un Registro de lo hecho.

### Añadido
- **Comentario de cierre.** Al completar una tarea puedes decir cómo se cerró. Se
  guarda como una nota con fecha que empieza por `✓ `; no cambia el formato de los
  archivos ni la base. En la TUI, `x` pide el comentario (Enter vacío cierra sin
  comentario). En la CLI, `tasktui done <id> -m "…"`. En la web, el detalle de una
  tarea pendiente tiene el campo «¿Cómo se cerró? (opcional)». Claude lo recibe
  con `comment` en `complete_task`.
- **Registro.** Vista de lo hecho, de lo más reciente a lo más antiguo, con el
  comentario de cierre (en la TUI, en la misma línea tras el título; en la web,
  debajo de cada tarea): `gr` en la TUI, `view=log` en la API y
  Registro en la pantalla Proyectos de la web.
- **Informe de lo hecho.** `tasktui log` (`--week`, `--month`, `--from`, `--to`,
  `--project`, `--json`), `GET /api/log` y la herramienta MCP `work_log` (ya son
  14 herramientas) agrupan lo hecho por proyecto, en Markdown o JSON.
- **TUI:** `m` mueve la tarea a otro proyecto; `+` y `-` suman o restan un día;
  `T` la pasa a mañana. `v` marca tareas (`V` todas las visibles, `Esc` quita las
  marcas) y las acciones se aplican a todas las marcadas; un solo `u` deshace el
  lote.
- La búsqueda mira también la descripción, las notas y el id, sin importar
  acentos.

### Cambiado
- En la TUI, `x` cierra con comentario y el espacio completa o reabre al instante.
  En el detalle, `x` sin nota elegida cierra la tarea; con nota elegida, la borra.
- La API `POST /api/tasks/:id/done` acepta `{"comment"}`. Con comentario nunca
  reabre una tarea hecha: solo añade la nota.

## 0.4.1 — 2026-12-09

### Corregido
- Si el servidor está detrás de un proxy o túnel (Cloudflare Tunnel) y está apagado,
  el proxy responde 502/503/504 o 520–530. Antes tasktui salía con «Error 530 del
  servidor»; ahora abre sin conexión con la última copia (solo lectura) y la
  conexión en vivo sigue reintentando.
- `tasktui server status` explica ese caso: «el proxy/túnel no llega al servidor
  (HTTP 530): el servidor está apagado o sin red».

## 0.4.0 — 2026-12-09

Lo más importante: tasktui se instala en una línea y se mantiene **en vivo** entre
la terminal, la web y Claude.

### Instalación
- `install.sh`: `curl -fsSL https://raw.githubusercontent.com/alfonsoHR98/tasktui/main/install.sh | sh`
  instala el binario en `~/.local/bin` (macOS y Linux, amd64 y arm64;
  `TASKTUI_INSTALL_DIR` y `TASKTUI_VERSION`).
- Imagen de Docker en `ghcr.io/alfonsohr98/tasktui:latest`; `docker-compose.yml`
  usa la imagen y `docker-compose.tunnel.yml` levanta tasktui con cloudflared,
  sin abrir puertos. `PUBLIC_URL` hace que el servidor imprima al arrancar la
  URL web, la del MCP (oculta) y el comando `connect`.
- `tasktui server connect <url>` comprueba la salud, la versión, el token y si
  hay eventos en vivo antes de guardar; rechaza `http://` salvo localhost o
  Tailscale (o `--insecure`).
- `tasktui server status` (alias `doctor`): diagnóstico ✓/✗ de configuración,
  permisos, salud, token, en vivo y latencia; `--mcp-secret` prueba el MCP y
  `--json` da la salida para scripts.

### Documentación
- Nueva guía [Tenerlo en línea](docs/servidor.md) (Cloudflare Tunnel, Dokploy,
  Caddy, Tailscale, migrar y respaldar); `docs/docker.md` queda como referencia.
- README y página del proyecto reorganizados: instalar, usar en la terminal,
  tenerlo en línea y conectar.

### TUI
- El panel Detalle se desplaza (`J`/`K`, `ctrl+d`/`ctrl+u`, `pgup`/`pgdown`) e
  indica cuánto contenido queda; `o` abre la tarea a pantalla completa.
- **En vivo:** con el servidor Go la barra muestra `● en vivo` y la lista se
  actualiza al instante cuando Claude u otro dispositivo cambian algo. De
  respaldo hay sondeo cada 10 s (60 s si está en vivo), al recuperar el foco y
  con `r`; la descarga es asíncrona y la barra muestra la antigüedad de los
  datos y los errores de conexión.
- Notas editables y borrables: en `o`, `]`/`[` eligen, `e` edita y `x` borra.
  CLI: `tasktui note <id> --edit N texto` y `--rm N`.
- Deshacer (`u`) solo revierte lo que hizo la acción y no pisa tareas creadas o
  editadas por otros (p. ej. el MCP).

### Modo local
- La nota recién añadida aparece al momento (antes faltaba hasta la siguiente
  acción).

### Servidor
- Eventos en tiempo real: `GET /api/events` (SSE) avisa con `change` tras cada
  escritura, incluidas las del MCP; latido cada 20 s. La web también se
  actualiza en vivo.
- Editar y borrar notas: `PATCH` y `DELETE /api/tasks/:id/notes/:n`, en la web
  y en las herramientas MCP `edit_note` y `delete_note` (ya son 13).
- El **Worker de Cloudflare** (Rust, en `worker/`) queda como **heredado y
  obsoleto**: no tiene sincronización en vivo ni editar o borrar notas. La
  opción recomendada es el servidor Go en Docker (`docs/servidor.md`).

### Corregido
- Ya no se duplican proyectos al capturar: `+Niuko Consultores` (con espacio)
  llega al proyecto que existe en vez de crear «Niuko» y dejar «Consultores» en
  el título; `+"Niuko Consultores"` ya no crea el proyecto `"Niuko`; y los
  nombres se comparan sin mayúsculas, acentos ni `_` («ramirez medellin» es
  «Ramírez Medellín»), en la TUI, la CLI, el servidor y el modo local.
- Un proyecto que se creó de paso al guardar una tarea desaparece cuando se
  queda sin tareas; solo se conservan vacíos los creados a propósito.
- `create_project` con un nombre equivalente devuelve el que ya existe.

### MCP
- `add_task` y `update_task` ya no crean proyectos: si el proyecto no existe
  responden con un error que sugiere los parecidos («¿Quisiste decir «Niuko
  Consultores»?»). Los nuevos se crean con `create_project`.
- `update_task` acepta `project` para mover una tarea.
- Instrucciones y descripciones más claras para la IA: el proyecto va en
  `project` con el nombre exacto de `list_projects`, no en el texto.

### Interfaz
- Al escribir una tarea, la vista previa marca en amarillo «proyecto nuevo»
  cuando `+Proyecto` no existe, antes de guardarla.
- El autocompletado de `+proyecto` no distingue acentos.

## 0.3.0 — 2026-11-11 (primera versión pública)

### Interfaz
- TUI rediseñada: marcos redondeados, tema **Aurora** en color verdadero, barra
  de estado con el modo (`NORMAL`, `ESCRIBIR`, `BUSCAR`, `ELIMINAR`), grupos
  con regla, marca de selección y avance del día en la barra lateral.
- Tema `ansi` para seguir los colores de la terminal (`theme` en
  `config.toml` o `TASKTUI_THEME`).
- La fecha límite se marca con `⚑` en lugar de un emoji, para que las columnas
  queden alineadas en cualquier terminal.
- `tasktui demo`: abre la TUI con tareas de ejemplo sin tocar las tuyas.

### Proyecto
- Página del proyecto con una réplica interactiva de la TUI (`site/`).
- Flujos para publicar binarios y la imagen de Docker con cada versión.

### Lo que ya traía
- TUI y CLI con captura rápida, proyectos, secciones, etiquetas, prioridades,
  repeticiones, vistas, búsqueda y deshacer.
- Descripción, notas con fecha, hora y fecha límite en las tareas.
- Modo local sobre archivos Markdown compatibles con Obsidian Tasks, y modo
  remoto con caché sin conexión.
- Servidor autoalojado (Docker o binario) con SQLite, API JSON, página web
  instalable (PWA) y servidor MCP.
- Avisos en la Mac con `tasktui notify`.
- `tasktui export` a Markdown y respaldo en JSON por la API.

### Historia
- El proyecto empezó en Rust con un servidor en Cloudflare Workers; se migró
  por completo a Go; el Worker de Cloudflare se conservó un tiempo y hoy es
  heredado.
- Se retiró la sincronización con Recordatorios de Apple.
