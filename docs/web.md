# Página web (celular y cualquier navegador)

El mismo servidor sirve una página en la raíz del dominio (por ejemplo
`https://tareas.tu-dominio.com`). La primera vez pide el token del servidor y lo
guarda solo en ese navegador; «Cerrar sesión» en el menú `⋯` lo borra.

- Vistas Hoy, Próximos, Inbox y Proyectos (con etiquetas), y búsqueda. La búsqueda mira también descripción y notas.
- **Registro:** primera fila de la pantalla Proyectos. Lista lo hecho, de lo más reciente a lo más antiguo, con el comentario de cierre atenuado bajo cada tarea.
- Captura rápida con la misma sintaxis que la TUI. Al escribir `+` o `#`
  sugiere proyectos y etiquetas (toca la sugerencia o pulsa Tab). Dentro de un
  proyecto, las tareas nuevas van a ese proyecto.
- Toca el círculo para completar (con «Deshacer», también en las recurrentes).
  Toca la tarea para ver el detalle. En una pendiente, el campo «¿Cómo se cerró?
  (opcional)» y el botón Completar la cierran con ese comentario (también con
  Enter); en una hecha, el detalle lo muestra como «Cierre» y la nota se ve con
  una barra verde en la lista de notas. Además: cambiar fecha con botones o con captura
  rápida, editar la descripción, añadir notas con fecha y eliminar. Cada nota
  va numerada y tiene `✎` (editar en el sitio) y `✕` (borrar; toca otra vez para
  confirmar).
- **En vivo:** la lista se recarga sola cuando alguien cambia algo (otro
  dispositivo, la TUI o el MCP de Claude) mediante `/api/events` (Server-Sent
  Events, autenticado con el mismo token). Se pausa cuando la pestaña está oculta y
  se reanuda al volver. Con un servidor sin ese endpoint (el Worker de Cloudflare, [heredado](cloudflare.md)) se
  recarga al volver a la app, como antes.
- Sin conexión muestra la última copia de cada vista (solo lectura).
- **iPhone:** ábrela en Safari → Compartir → «Agregar a pantalla de inicio».
  Se abre como app, sin barra del navegador, y recibe los cambios en vivo.
  (La app nativa de `ios/` aún no los recibe en vivo.)

No tiene paso de compilación: son archivos estáticos en
`internal/server/web/` (HTML, CSS y JavaScript sin dependencias) que el servidor
incrusta en su binario. Las cabeceras de seguridad (CSP) están en `internal/server/server.go`.
