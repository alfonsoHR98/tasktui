#!/bin/sh
# Instalador de tasktui.
#   curl -fsSL https://raw.githubusercontent.com/alfonsoHR98/tasktui/main/install.sh | sh
#   curl -fsSL .../install.sh | sh -s -- --server     # instala también tasktui-server
#
# Variables:
#   TASKTUI_VERSION      versión a instalar (por defecto, la última; p. ej. 0.4.0 o v0.4.0)
#   TASKTUI_INSTALL_DIR  carpeta de destino (por defecto ~/.local/bin)
set -eu

REPO="alfonsoHR98/tasktui"
DIR="${TASKTUI_INSTALL_DIR:-$HOME/.local/bin}"
CON_SERVIDOR=0

for arg in "$@"; do
  case "$arg" in
    --server) CON_SERVIDOR=1 ;;
    -h | --help)
      sed -n '2,9p' "$0" 2>/dev/null | sed 's/^# \{0,1\}//'
      exit 0
      ;;
    *)
      echo "Opción desconocida: $arg (usa --server o --help)" >&2
      exit 1
      ;;
  esac
done

fallo() {
  echo "Error: $*" >&2
  exit 1
}

TMP="$(mktemp -d 2>/dev/null || mktemp -d -t tasktui)"
trap 'rm -rf "$TMP"' EXIT INT TERM HUP

# Descarga una URL a un archivo (curl o wget).
bajar() {
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL "$1" -o "$2"
  elif command -v wget >/dev/null 2>&1; then
    wget -q "$1" -O "$2"
  else
    fallo "Hace falta curl o wget."
  fi
}

# Sistema y arquitectura
case "$(uname -s)" in
  Darwin) SO=darwin ;;
  Linux) SO=linux ;;
  *) fallo "Sistema no soportado: $(uname -s). Hay binarios para macOS y Linux." ;;
esac
case "$(uname -m)" in
  x86_64 | amd64) ARCH=amd64 ;;
  arm64 | aarch64) ARCH=arm64 ;;
  *) fallo "Arquitectura no soportada: $(uname -m). Hay binarios para amd64 y arm64." ;;
esac

# Versión
VERSION="${TASKTUI_VERSION:-}"
if [ -z "$VERSION" ]; then
  echo "Buscando la última versión..."
  bajar "https://api.github.com/repos/$REPO/releases/latest" "$TMP/latest.json" ||
    fallo "No se pudo consultar la última versión en GitHub (¿límite de la API o sin red?). Define TASKTUI_VERSION."
  VERSION="$(sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$TMP/latest.json" | head -n 1)"
  [ -n "$VERSION" ] || fallo "No se pudo leer la versión de la respuesta de GitHub."
fi
VERSION="${VERSION#v}"

ARCHIVO="tasktui_${VERSION}_${SO}_${ARCH}.tar.gz"
BASE="https://github.com/$REPO/releases/download/v$VERSION"

echo "Descargando tasktui $VERSION ($SO/$ARCH)..."
bajar "$BASE/$ARCHIVO" "$TMP/$ARCHIVO" || fallo "No se pudo descargar $BASE/$ARCHIVO (¿existe la versión $VERSION?)."
bajar "$BASE/checksums.txt" "$TMP/checksums.txt" || fallo "No se pudo descargar checksums.txt."

# Verificación SHA-256
ESPERADO="$(grep "  $ARCHIVO\$" "$TMP/checksums.txt" | awk '{print $1}' | head -n 1)"
[ -n "$ESPERADO" ] || fallo "$ARCHIVO no aparece en checksums.txt."
if command -v sha256sum >/dev/null 2>&1; then
  REAL="$(sha256sum "$TMP/$ARCHIVO" | awk '{print $1}')"
elif command -v shasum >/dev/null 2>&1; then
  REAL="$(shasum -a 256 "$TMP/$ARCHIVO" | awk '{print $1}')"
else
  fallo "Hace falta sha256sum o shasum para verificar la descarga."
fi
[ "$ESPERADO" = "$REAL" ] || fallo "La suma SHA-256 no coincide (esperada $ESPERADO, obtenida $REAL). No se instala nada."
echo "Suma SHA-256 verificada."

mkdir -p "$TMP/x"
tar -xzf "$TMP/$ARCHIVO" -C "$TMP/x" tasktui || fallo "El paquete no contiene el binario tasktui."
BINARIOS="tasktui"
if [ "$CON_SERVIDOR" = 1 ]; then
  if tar -xzf "$TMP/$ARCHIVO" -C "$TMP/x" tasktui-server 2>/dev/null; then
    BINARIOS="tasktui tasktui-server"
  else
    echo "Aviso: este paquete no incluye tasktui-server; solo se instala tasktui." >&2
    echo "       Para el servidor usa Docker: ghcr.io/alfonsohr98/tasktui" >&2
  fi
fi

# Instalación (sudo solo si la carpeta elegida no admite escritura)
SUDO=""
if ! mkdir -p "$DIR" 2>/dev/null || [ ! -w "$DIR" ]; then
  if command -v sudo >/dev/null 2>&1; then
    echo "No hay permisos de escritura en $DIR: se usará sudo."
    SUDO="sudo"
    $SUDO mkdir -p "$DIR"
  else
    fallo "No se puede escribir en $DIR. Usa TASKTUI_INSTALL_DIR con otra carpeta."
  fi
fi
for b in $BINARIOS; do
  $SUDO install -m 755 "$TMP/x/$b" "$DIR/$b"
  echo "Instalado: $DIR/$b"
done

case ":$PATH:" in
  *":$DIR:"*) ;;
  *)
    echo
    echo "Aviso: $DIR no está en tu PATH. Añade esta línea a tu ~/.zshrc o ~/.bashrc:"
    echo "  export PATH=\"$DIR:\$PATH\""
    ;;
esac

echo
echo "Listo. Siguientes pasos:"
echo "  tasktui                                       # modo local: tareas en archivos .md"
echo "  tasktui server connect https://tu-servidor    # o conecta con tu servidor"
if [ "$BINARIOS" != "tasktui" ]; then
  echo "  API_TOKEN=\$(openssl rand -hex 24) tasktui-server   # arranca tu servidor"
fi
