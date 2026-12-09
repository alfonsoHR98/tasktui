# Referencia de Docker

Un solo contenedor con la API, la página web (PWA), el MCP y los eventos en
vivo. Las tareas viven en un archivo SQLite dentro de un volumen. Esta página es
la referencia (variables, volumen, imagen); la guía paso a paso está en
[servidor.md](servidor.md).

## Arranque rápido

```sh
git clone https://github.com/alfonsoHR98/tasktui.git && cd tasktui
cp .env.example .env          # pon API_TOKEN (openssl rand -hex 24)
docker compose up -d
curl http://127.0.0.1:8787/api/health      # → {"ok":true,"version":"…"}
```

Para usarlo fuera de casa (HTTPS, Cloudflare Tunnel, Dokploy, Caddy,
Tailscale), conectar los clientes, migrar y respaldar, sigue la guía
[Tenerlo en línea](servidor.md). **No expongas el puerto 8787 sin HTTPS.**

## Imagen y archivos de Compose

- Imagen publicada: `ghcr.io/alfonsohr98/tasktui:latest` (también hay una
  etiqueta por versión, por ejemplo `:0.4.0`). Pesa unos 30 MB: un binario en
  Go sin cgo.
- `docker-compose.yml`: tasktui con la imagen publicada, escuchando solo en
  `127.0.0.1:8787`. Si prefieres compilarla, usa la opción `build:` del archivo
  y `docker compose up -d --build`.
- `docker-compose.tunnel.yml`: tasktui + cloudflared, sin abrir puertos
  (`TUNNEL_TOKEN` en `.env`). Ver [servidor.md](servidor.md#docker--cloudflare-tunnel-recomendado).

## Datos

La base está en el volumen `tasktui-data` (`/data/tasktui.db`). Respaldos
y migración, en [servidor.md](servidor.md#respaldos). Para copiar el archivo
SQLite tal cual:

```sh
docker run --rm -v tasktui_tasktui-data:/data -v "$PWD":/out alpine cp /data/tasktui.db /out/
```

(El nombre del volumen lleva el prefijo del proyecto de compose; míralo con
`docker volume ls`.)

## Actualizar

```sh
docker compose pull && docker compose up -d
# o, si compilas tú:  git pull && docker compose up -d --build
```

Las migraciones de la base se aplican solas al arrancar.

## Variables de entorno

| Variable | Por defecto | Qué hace |
|---|---|---|
| `API_TOKEN` | — (obligatoria) | token Bearer de la API |
| `MCP_SECRET` | vacía (MCP apagado) | secreto de la URL del MCP |
| `TZ_OFFSET_MINUTES` | `0` | zona horaria para «hoy» cuando el cliente no manda `?today=` |
| `DATABASE_PATH` | `/data/tasktui.db` | archivo SQLite |
| `PUBLIC_URL` | vacía | URL pública (`https://tareas.tu-dominio.com`); al arrancar imprime la URL web, la del MCP (con el secreto oculto) y el comando `tasktui server connect` |
| `TUNNEL_TOKEN` | — | solo en `docker-compose.tunnel.yml`: token del Cloudflare Tunnel |
| `PORT` · `BIND` | `8787` · `0.0.0.0` | dónde escucha dentro del contenedor |

## Sin Docker

```sh
go build -o tasktui-server ./cmd/tasktui-server
API_TOKEN=… DATABASE_PATH=./tasktui.db ./tasktui-server
```

## Y si quiero Postgres u otra base

Hoy solo hay SQLite (una persona, un archivo: no necesita más). El acceso a
datos está aislado en `internal/server/db.go`, así que añadir otra
base es cambiar ese archivo. Ideas y pull requests, bienvenidos.
