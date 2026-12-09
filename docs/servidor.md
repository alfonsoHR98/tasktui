# Tenerlo en línea

Con un servidor tuyo, tus tareas están en la terminal, el navegador, el iPhone y
Claude, y todo se actualiza **en vivo**. Esta es la guía principal; la
[referencia de Docker](docker.md) tiene las variables y el volumen.

El servidor es un solo contenedor (imagen `ghcr.io/alfonsohr98/tasktui:latest`)
con la API, la página web, el MCP y los eventos en vivo. Las tareas viven en un
archivo SQLite dentro de un volumen.

> **No expongas el puerto 8787 sin HTTPS.** El token y el secreto del MCP
> viajarían en claro. Por defecto el compose solo escucha en `127.0.0.1`; pon
> delante uno de los accesos de abajo.

## Elegir una opción

| Opción | Cuándo | Puertos | Claude (claude.ai) |
|---|---|---|---|
| [Docker + Cloudflare Tunnel](#docker--cloudflare-tunnel-recomendado) | Recomendada en casa o en una mini PC | ninguno | sí |
| [Dokploy](#dokploy) (o Coolify) | Ya tienes un panel en tu servidor | los del panel | sí |
| [VPS + Caddy](#vps-con-caddy) | Un VPS con un dominio apuntando a él | 80 y 443 | sí |
| [Tailscale](#tailscale) | Solo tus dispositivos | ninguno | no, salvo con Funnel |

## Antes de empezar

```sh
git clone https://github.com/alfonsoHR98/tasktui.git && cd tasktui
cp .env.example .env
```

Edita `.env`:

```sh
API_TOKEN=...          # openssl rand -hex 24  (mínimo 16 caracteres)
MCP_SECRET=...         # opcional, para Claude: openssl rand -hex 32
TZ_OFFSET_MINUTES=-360 # tu zona respecto a UTC (México = -360)
```

Prueba local sin HTTPS:

```sh
docker compose up -d
curl http://127.0.0.1:8787/api/health      # {"ok":true,"version":"…"}
```

`docker-compose.yml` usa la imagen publicada. Si prefieres compilarla tú, quita
el comentario de `build:` en ese archivo y usa `docker compose up -d --build`.

## Docker + Cloudflare Tunnel (recomendado)

Cloudflare Tunnel saca tu servidor a internet con HTTPS y un dominio tuyo, sin
abrir puertos en el router ni tener IP pública. Necesitas una cuenta de
Cloudflare con un dominio.

1. **Crea el túnel.** En el panel de Cloudflare entra a Zero Trust → Networks →
   Tunnels → Create a tunnel → Cloudflared. Ponle nombre (por ejemplo
   `tasktui`).
2. **Copia el token** que aparece en el comando de instalación (la cadena larga
   después de `--token`).
3. **Añade un host público** (Public Hostname): subdominio `tareas`, tu dominio,
   y como servicio `HTTP` → `tasktui:8787`. (`tasktui` es el nombre del servicio
   en el compose del túnel.)
4. **Pon el token en `.env`:**

   ```sh
   TUNNEL_TOKEN=eyJh...
   PUBLIC_URL=https://tareas.tu-dominio.com   # opcional
   ```

   Con `PUBLIC_URL`, el servidor imprime al arrancar la URL web, la del MCP
   (con el secreto oculto) y el comando `connect`.
5. **Arranca tasktui y cloudflared juntos:**

   ```sh
   docker compose -f docker-compose.tunnel.yml up -d
   ```
6. **Comprueba:**

   ```sh
   curl https://tareas.tu-dominio.com/api/health
   ```
7. **Conecta la terminal:**

   ```sh
   tasktui server connect https://tareas.tu-dominio.com
   tasktui server status
   ```
8. **Conecta Claude (opcional).** En claude.ai: Ajustes → Conectores → Añadir
   conector personalizado → `https://tareas.tu-dominio.com/mcp/<MCP_SECRET>`.
   Detalle en [mcp.md](mcp.md).

Para actualizar: `docker compose -f docker-compose.tunnel.yml pull && docker compose -f docker-compose.tunnel.yml up -d`.

## Dokploy

Ejemplo práctico: el autor lo corre así, en un servidor casero con Dokploy y un
Cloudflare Tunnel, sin abrir puertos.

1. **Crea la aplicación** en un proyecto de Dokploy. Hay dos orígenes:
   - **Desde Git:** repositorio `https://github.com/alfonsoHR98/tasktui.git`,
     rama `main`, tipo de build `Dockerfile`.
   - **Desde imagen:** `ghcr.io/alfonsohr98/tasktui:latest`.
2. **Variables de entorno** (pestaña Environment): `API_TOKEN`, `MCP_SECRET` y
   `TZ_OFFSET_MINUTES`.
3. **Volumen:** monta uno persistente en `/data` (pestaña Volumes / Mounts).
   Sin él pierdes la base al redesplegar.
4. **Dominio:** pestaña Domains, tu host, puerto `8787`. Si el acceso público
   va detrás de un Cloudflare Tunnel, **desactiva HTTPS** en el dominio de
   Dokploy: el túnel ya pone el HTTPS y Traefik solo recibe HTTP. Si no usas
   túnel, activa HTTPS con Let's Encrypt.
5. **Cloudflared como compose** en Dokploy (un servicio Compose aparte) en la
   misma red que Traefik:

   ```yaml
   services:
     cloudflared:
       image: cloudflare/cloudflared:latest
       restart: unless-stopped
       command: tunnel --no-autoupdate run
       environment:
         TUNNEL_TOKEN: ${TUNNEL_TOKEN}
       networks:
         - dokploy-network

   networks:
     dokploy-network:
       external: true
   ```

   En Cloudflare, el host público apunta a `http://dokploy-traefik:80`, y
   Traefik lo reparte por el nombre del dominio.
6. **Comprueba** con `curl https://tareas.tu-dominio.com/api/health` y conecta
   con `tasktui server connect`.

Coolify es parecido: aplicación desde la imagen, variables, almacenamiento
persistente en `/data` y dominio con puerto `8787`.

## VPS con Caddy

Con un VPS y el dominio apuntando a él (registro A), Caddy obtiene el
certificado solo.

```
tareas.tu-dominio.com {
    reverse_proxy 127.0.0.1:8787
}
```

Arranca tasktui con `docker compose up -d` (escucha solo en `127.0.0.1`) y
abre en el firewall únicamente los puertos 80 y 443. Si Caddy se pone delante
de tasktui, no hace falta configuración extra para los eventos en vivo.

## Tailscale

Para usarlo solo desde tus dispositivos, sin dominio:

```sh
tailscale serve --bg 8787
```

Te da una URL `https://…ts.net` privada: úsala con `tasktui server connect`.
Sirve para la TUI, la CLI y la web desde tus equipos con Tailscale. **claude.ai
no puede llegar** a una URL privada; para eso necesitas `tailscale funnel`, que
la hace pública (protegida solo por el token y el secreto del MCP).

## Conectar

Con cualquiera de las opciones:

```sh
tasktui server connect https://tareas.tu-dominio.com   # pide el token, sin eco
tasktui server status                                  # diagnóstico ✓/✗
tasktui server status --mcp-secret S                   # prueba también el MCP
```

`connect` comprueba `/api/health`, la versión, el token y si hay eventos en
vivo, y guarda la configuración. Rechaza `http://` salvo localhost y Tailscale
(o `--insecure`). En la TUI verás `● en vivo` en la barra.

## Migrar desde otro servidor

Del servidor viejo al nuevo, conservando los ids:

```sh
curl -H "Authorization: Bearer $TOKEN_ORIGEN" https://origen/api/export > respaldo.json
curl -H "Authorization: Bearer $TOKEN_DESTINO" -X POST https://destino/api/import \
     -H 'Content-Type: application/json' --data @respaldo.json
```

Desde el Worker de Cloudflare ([heredado](cloudflare.md)) es lo mismo: exporta
con `/api/export` e importa en el servidor Go.

Si tus tareas están en archivos `.md` (modo local), conéctate al servidor nuevo y
súbelas:

```sh
tasktui server connect https://tareas.tu-dominio.com
tasktui server push
```

## Respaldos

El servidor guarda todo en `/data/tasktui.db`. La copia más portable es el JSON
de la API:

```sh
curl -H "Authorization: Bearer $API_TOKEN" https://tareas.tu-dominio.com/api/export > respaldo.json
```

Una copia diaria con cron (`crontab -e`):

```sh
0 3 * * * /home/tu-usuario/bin/respaldo-tasktui.sh
```

```sh
#!/bin/sh
# respaldo-tasktui.sh — guarda /api/export y conserva los últimos 30 días
set -eu
DESTINO="$HOME/Respaldos/tasktui"
mkdir -p "$DESTINO"
ARCHIVO="$DESTINO/tasktui-$(date +%F).json"
curl -fsS -H "Authorization: Bearer $TASKTUI_TOKEN" \
     https://tareas.tu-dominio.com/api/export > "$ARCHIVO.tmp"
mv "$ARCHIVO.tmp" "$ARCHIVO"
find "$DESTINO" -name 'tasktui-*.json' -mtime +30 -delete
```

Guarda `TASKTUI_TOKEN` fuera del script (en el entorno del cron o en un archivo
con permisos 600). También sirve `tasktui export ~/Respaldo/Tareas`, que escribe
Markdown. Para restaurar, usa `/api/import` como en la sección anterior.
