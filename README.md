<div align="center">

# tasktui

**Tus tareas viven en tu terminal.**

Herramienta de trabajo en terminal: TUI y CLI en Go, captura rápida en lenguaje
natural y, si quieres, un servidor propio que mantiene en vivo la terminal, el
navegador, el iPhone y Claude.

[![CI](https://github.com/alfonsoHR98/tasktui/actions/workflows/ci.yml/badge.svg)](https://github.com/alfonsoHR98/tasktui/actions/workflows/ci.yml)
[![Go](https://img.shields.io/github/go-mod/go-version/alfonsoHR98/tasktui?color=6FD9C4)](go.mod)
[![Licencia MIT](https://img.shields.io/badge/licencia-MIT-C5D98A)](LICENSE)

[**Página y demo en vivo**](https://tasktui.madara.dev/) · [Instalar](#instalar) · [Guía de uso](docs/uso.md) · [Tenerlo en línea](docs/servidor.md) · [MCP](docs/mcp.md)

![tasktui en la vista Hoy](docs/img/hoy.png)

</div>

## Por qué tasktui

- **Rápido de verdad.** Atajos estilo vim, deshacer de 50 pasos y todo a una tecla.
- **Escribe como hablas.** `Pagar luz mañana 18:00 p1 +Finanzas #casa cada mes`
  lleva fecha, hora, prioridad, proyecto, etiqueta y repetición en una línea.
- **En vivo con Claude.** Le pides a Claude «añade esto a Finanzas» y la tarea
  aparece al instante en tu terminal (`● en vivo`), en la web y en tus otros
  dispositivos. Sin recargar, sin esperar.
- **Tuyo.** Sin cuenta ni nube ajena: Markdown en una carpeta o SQLite en tu
  servidor. Exportas todo cuando quieras.
- **Bonito por defecto.** Tema Aurora en color verdadero, o los colores de tu
  terminal con `theme = "ansi"`.

El camino es corto y cada paso sirve por sí solo:

1. [Instalar](#instalar) en una línea.
2. [Usarla sola](#primeros-pasos-en-la-terminal) en la terminal.
3. [Tenerla en línea](#tenerlo-en-línea) en un servidor tuyo.
4. [Conectar](#conectar) la TUI, la CLI, la web, el iPhone y Claude.

## Instalar

```sh
curl -fsSL https://raw.githubusercontent.com/alfonsoHR98/tasktui/main/install.sh | sh
```

Funciona en macOS y Linux (amd64 y arm64), descarga el binario de la última
versión en `~/.local/bin` y no pide `sudo`. Variables opcionales:
`TASKTUI_INSTALL_DIR` (otra carpeta) y `TASKTUI_VERSION` (una versión concreta).

Otras formas:

- **Binarios:** en [GitHub Releases](https://github.com/alfonsoHR98/tasktui/releases).
- **Con Go 1.27 o superior:**
  `go install github.com/alfonsoHR98/tasktui/cmd/tasktui@latest`
- **Desde el código:** `git clone https://github.com/alfonsoHR98/tasktui.git && cd tasktui && make install`

¿Sin instalar nada? `tasktui demo` abre la TUI con tareas de ejemplo (no toca
nada tuyo), y la [página del proyecto](https://tasktui.madara.dev/)
tiene una réplica interactiva en el navegador.

## Primeros pasos en la terminal

```sh
tasktui                                            # abre la TUI
tasktui add Pagar luz mañana 18:00 p1 +Finanzas    # o desde la CLI
tasktui list                                       # hoy y vencidas
```

Sin servidor, las tareas se guardan como Markdown compatible con
[Obsidian Tasks](https://publish.obsidian.md/tasks/) en `~/.local/share/tasktui`.
Para verlas en Obsidian, apunta la carpeta a tu vault:
`tasktui dir ~/ruta/a/tu/vault/Tareas`. Más en [docs/modos.md](docs/modos.md).

### Atajos clave

| Tecla | Acción | Tecla | Acción |
|---|---|---|---|
| `j` `k` | moverse | `a` | añadir |
| `h` `l` | barra lateral ↔ lista | `x` | cerrar con comentario (espacio: al instante) |
| `gi` `gt` `gu` `ga` | Inbox · Hoy · Próximos · Todas | `e` | editar |
| `gr` | Registro (lo hecho) | `s` | fecha, hora y límite |
| `/` | buscar | `t` `T` `+` `-` | hoy · mañana · un día más / menos |
| `o` | detalle a pantalla completa (notas: `]` `[` `e` `x`) | `n` | añadir nota |
| `J` `K` | desplazar el panel Detalle | `r` | recargar |
| `v` `V` | marcar (varias tareas a la vez) | `m` | mover de proyecto |
| `u` | deshacer | `?` | todos los atajos |

![Vista de todas las tareas](docs/img/todas.png)

### Captura rápida

![Ventana de captura con vista previa](docs/img/captura.png)

| Escribe | Significa |
|---|---|
| `#casa` | etiqueta |
| `+Trabajo` · `+Mis_Cuentas` · `+"Mis Cuentas"` | proyecto (si ya existe, sin importar mayúsculas ni acentos, se usa ese; si no, se crea) |
| `p1` … `p4` | prioridad |
| `hoy`, `mañana`, `viernes`, `en 3 días`, `15/11` | fecha |
| `18:00`, `9am` | hora |
| `limit 20/11` | fecha límite |
| `cada mes`, `cada lunes`, `cada 2 semanas` | repetición |

La misma sintaxis sirve en la TUI, la CLI, la web, la API y el MCP.
Tabla completa en [docs/uso.md](docs/uso.md).

## Tenerlo en línea

Con un servidor tuyo, las mismas tareas están en todas partes y se actualizan
en vivo. Es un solo contenedor con la API, la página web y el MCP; las tareas
viven en un archivo SQLite dentro de un volumen. Imagen:
`ghcr.io/alfonsohr98/tasktui:latest`.

Pruébalo primero en tu máquina:

```sh
git clone https://github.com/alfonsoHR98/tasktui.git && cd tasktui
cp .env.example .env        # pon un API_TOKEN:  openssl rand -hex 24
docker compose up -d
curl http://127.0.0.1:8787/api/health
```

Para usarlo fuera de casa necesitas HTTPS. Elige una opción:

| Opción | Cuándo | Puertos | Guía |
|---|---|---|---|
| **Docker + Cloudflare Tunnel** | Recomendada si es en casa o en una mini PC: HTTPS y dominio propio sin abrir puertos | ninguno | [servidor.md](docs/servidor.md#docker--cloudflare-tunnel-recomendado) |
| **Dokploy o Coolify** | Ya tienes un panel de despliegue en tu servidor | los del panel | [servidor.md](docs/servidor.md#dokploy) |
| **VPS + Caddy** | Un VPS con el dominio apuntando a él | 80 y 443 | [servidor.md](docs/servidor.md#vps-con-caddy) |
| **Tailscale** | Solo tus dispositivos; claude.ai no llega, salvo con Funnel | ninguno | [servidor.md](docs/servidor.md#tailscale) |

No expongas el puerto 8787 sin HTTPS: el token viajaría en claro.

Ejemplo real: el autor lo corre en un servidor casero con Dokploy y un
Cloudflare Tunnel, sin abrir puertos en el router.

<details>
<summary>Sin Docker: el servidor como binario</summary>

```sh
make server
API_TOKEN=$(openssl rand -hex 24) DATABASE_PATH=./tasktui.db ./tasktui-server
```

Go puro, sin cgo: corre igual en un VPS, una Raspberry Pi o tu Mac.
</details>

## Conectar

Un servidor es la fuente de verdad y todos los clientes hablan la misma API.

```
 TUI / CLI ─┐
 Web (PWA) ─┼──  HTTPS + token  ──►  tasktui-server  ──►  SQLite
 Claude    ─┘  (MCP)                 API · web · MCP · eventos en vivo
```

### TUI y CLI

```sh
tasktui server connect https://tareas.tu-dominio.com    # pide el token (sin eco)
```

Comprueba la salud del servidor, su versión y el token, avisa si hay
sincronización en vivo y guarda la configuración. Rechaza `http://` salvo en
localhost o Tailscale (o con `--insecure`). Para pasar tus tareas locales al
servidor: `tasktui server push`.

### Web e iPhone

Abre la URL en el navegador, entra con tu token y, en el iPhone, Safari →
Compartir → «Agregar a pantalla de inicio»: se instala como app (PWA). Se
actualiza sola en vivo. La app nativa (`ios/`) sigue en desarrollo y todavía no
recibe cambios en vivo. Ver [docs/web.md](docs/web.md).

### Claude (MCP)

Define `MCP_SECRET` en `.env` y añade en claude.ai (Ajustes → Conectores) la
URL `https://tareas.tu-dominio.com/mcp/<MCP_SECRET>`, o en Claude Code:

```sh
claude mcp add --transport http tasktui https://tareas.tu-dominio.com/mcp/<MCP_SECRET>
```

Son 14 herramientas: listar, crear, editar, completar y borrar tareas, notas y
proyectos, y `work_log` para resumir lo hecho. Lo que haga Claude llega en vivo a tu terminal y a la web.
Ver [docs/mcp.md](docs/mcp.md).

### En vivo

El servidor avisa de cada cambio por SSE (`GET /api/events`). La TUI muestra
`● en vivo` y se actualiza al instante cuando Claude, la web u otro dispositivo
cambian algo. Si la conexión se cae, sondea cada 10 s; `r` recarga a mano.

### Diagnóstico

```sh
tasktui server status                 # alias: doctor
tasktui server status --mcp-secret S  # prueba también el MCP
tasktui server status --json
```

Muestra con ✓/✗ la configuración, sus permisos, la salud, el token, si hay en
vivo y la latencia.

## Qué incluye

| | | Guía |
|---|---|---|
| **TUI** | tres paneles, detalle desplazable con descripción y notas editables, avance del día | [uso](docs/uso.md) |
| **Chat con IA** | `c` abre un chat sobre la tarea con tu agente (claude, codex…); `C`, el agente completo | [uso](docs/uso.md#chat-con-ia) |
| **CLI** | cada comando acepta `--json`, para scripts y agentes | [uso](docs/uso.md#cli-scripts-y-claude) |
| **Servidor** | API JSON con SQLite y eventos en vivo, en Docker o como binario | [servidor](docs/servidor.md) · [docker](docs/docker.md) · [API](docs/api.md) |
| **Página web** | PWA instalable servida por el mismo binario; en vivo y lee sin conexión | [web](docs/web.md) |
| **MCP** | Claude y otras IAs manejan tus tareas con las mismas reglas (14 herramientas) | [MCP](docs/mcp.md) |
| **Avisos en la Mac** | alerta nativa a la hora de la tarea, con Completar y Posponer | [abajo](#avisos-en-la-mac) |
| **Respaldo** | `tasktui export` a Markdown y `/api/export` en JSON | [servidor](docs/servidor.md#respaldos) |

La lógica (captura rápida, vistas, repeticiones) vive en un núcleo compartido,
`internal/core`, así que una tarea se interpreta igual en todas partes.

### Avisos en la Mac

```sh
tasktui notify install     # arranca al iniciar sesión (launchd)
tasktui notify test        # muestra una alerta de prueba
tasktui notify uninstall
```

Al llegar la hora de una tarea (9:00 si solo tiene fecha) aparece una alerta que
se queda en pantalla hasta que la cierras, con **Completar**, **Posponer 10 min**
y **Cerrar**. Con [terminal-notifier](https://github.com/julienXX/terminal-notifier)
instalado (`brew install terminal-notifier`) la alerta es nativa; sin él se usa
un diálogo del sistema.

## Personalización

```toml
# ~/.config/tasktui/config.toml
theme = "aurora"   # o "ansi": usa los 16 colores de tu terminal
```

También `TASKTUI_THEME=ansi tasktui`. Todas las opciones y variables están en
[docs/modos.md](docs/modos.md#archivos-de-configuración).

## Documentación

| | |
|---|---|
| [docs/uso.md](docs/uso.md) | captura rápida, atajos de la TUI, tema y CLI |
| [docs/servidor.md](docs/servidor.md) | **tenerlo en línea**: Cloudflare Tunnel, Dokploy, Caddy, Tailscale, migrar y respaldar |
| [docs/docker.md](docs/docker.md) | referencia de Docker: variables, volumen, imagen, actualizar |
| [docs/mcp.md](docs/mcp.md) | conectar Claude u otra IA |
| [docs/modos.md](docs/modos.md) | modo local y remoto, configuración, formato Markdown |
| [docs/web.md](docs/web.md) | la página web / PWA |
| [docs/api.md](docs/api.md) | rutas de la API |
| [docs/ios.md](docs/ios.md) | la app de iPhone (en desarrollo) |
| [docs/cloudflare.md](docs/cloudflare.md) | Worker de Cloudflare (heredado, obsoleto) |
| [docs/desarrollo.md](docs/desarrollo.md) | estructura del código, pruebas y versiones |

## Seguridad

- El token es la única llave: genera uno largo y no lo subas a ningún repo
  (`.env` está en `.gitignore`).
- Usa siempre HTTPS fuera de tu red. El secreto del MCP va en la URL; trátalo
  como una contraseña.
- Es una herramienta **personal** (un usuario, un token), no un servicio
  multiusuario.

Para reportar una vulnerabilidad, lee [SECURITY.md](SECURITY.md).

## Hoja de ruta

- **Siguiente:** instalación con `brew` (próximamente), avisos push en la
  página web, sincronización en vivo en la app de iPhone.
- **Después:** filtros guardados (`(hoy | vencidas) & #work`), subtareas y
  reordenar desde la TUI, más temas de color.
- **Ideas abiertas:** otras bases además de SQLite, abrir la tarea en Obsidian.

Ya publicado: binarios en GitHub Releases, imagen en GHCR, `install.sh`,
`server connect` y `server status`, sincronización en vivo, notas editables,
comentario de cierre y Registro.
Todo el detalle está en [CHANGELOG.md](CHANGELOG.md).

## Contribuir

Las ideas, los reportes y los pull requests son bienvenidos. Empieza por
[CONTRIBUTING.md](CONTRIBUTING.md); la estructura del código está en
[docs/desarrollo.md](docs/desarrollo.md).

## Licencia

[MIT](LICENSE) © alfonsoHR98
