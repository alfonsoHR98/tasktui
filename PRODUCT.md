# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Stack
Página estática en `site/` (HTML, CSS y JavaScript a mano, sin build), publicada en Vercel con el dominio `tasktui.madara.dev`. Las tipografías se sirven desde `site/fonts/` (sin peticiones a terceros).

## Users
- Gente que vive en la terminal (desarrolladores, sysadmins, power users) y quiere sus tareas ahí, con atajos de teclado.
- Quien trabaja con IA (Claude por MCP, agentes) y quiere que vean y manejen sus tareas, o chatear con IA sobre una tarea dentro de la TUI.
- Quien quiere tener sus datos en un servidor propio (Docker, VPS, casa) en vez de una nube ajena.
- También cualquiera que no sepa qué es una TUI: la página debe explicarse sola.

## Product Purpose
tasktui es un gestor de tareas para la terminal: TUI y CLI en Go, captura rápida en lenguaje natural (`Pagar luz mañana 18:00 p1 +Finanzas #casa cada mes`) y, si se quiere, un servidor propio que mantiene en vivo la terminal, la web instalable, el iPhone y Claude. La página existe para que quien llega entienda qué es en segundos, pruebe la demo en el navegador y lo instale.

## Positioning
Tus tareas viven en tu terminal y siguen siendo tuyas: Markdown en una carpeta o SQLite en tu servidor, sin cuenta ni nube ajena. Lo que Claude (o tu iPhone) cambia aparece en vivo en tu terminal, y la propia TUI trae un chat con IA que conoce la tarea.

## Operating Context
Instalación en una línea (`curl … install.sh | sh`) en macOS y Linux; binario único en Go; modo local (archivos Markdown, compatible con Obsidian Tasks) o remoto (servidor con Docker, API, SSE y MCP). Licencia MIT, código en GitHub (`alfonsoHR98/tasktui`). La página vive en `tasktui.madara.dev`.

## Capabilities and Constraints
- TUI de tres paneles con atajos tipo vim, deshacer de 50 pasos, detalle desplazable, notas editables, cierre con comentario, Registro de lo hecho, selección múltiple, mover y posponer.
- Captura rápida en lenguaje natural (fecha, hora, límite, prioridad, proyecto, etiqueta, repetición).
- Chat con IA en la TUI (`c`) y agente interactivo (`C`), con el agente que ya tenga el usuario.
- Servidor propio (Docker), web instalable (PWA), avisos en la Mac, MCP con 14 herramientas, CLI con `--json`.
- Brew todavía no existe («próximamente»); los avisos push en la web y la app de iPhone en vivo están en hoja de ruta.
- Idioma de la página: español.

## Brand Commitments
Nombre «tasktui» (minúsculas) y lema «Tus tareas viven en tu terminal.». Identidad actual: terminal, acento verde (Aurora), tipografías Departure Mono y JetBrains Mono. El usuario fijó como referencia de estructura y estilo la página de getartcraft.com: secciones numeradas, tipografía grande, tarjetas con capturas reales, principios numerados, tira de iconos, pie de cuatro columnas.

## Evidence on Hand
Capturas reales de la TUI en `docs/img/` (`hoy`, `captura`, `todas`, `lateral`, `estrecha`, `ayuda`, `vacia`). Demo interactiva y playground de captura rápida ya construidos en `site/app.js`. No hay testimonios, clientes, cifras de uso ni benchmarks: no se inventan.

## Product Principles
1. Tuyo: tus datos en archivos o en tu servidor, exportables cuando quieras.
2. Rápido: todo a una tecla, escribir como hablas.
3. Vivo: lo que cambia otro cliente (Claude, iPhone, web) aparece al instante.
4. Se explica solo: la demo y las capturas reales muestran el producto antes que cualquier promesa.
5. Honesto: lo que no existe aún se dice como hoja de ruta.

## Accessibility & Inclusion
Contenido en español, navegable con teclado (la demo y el playground incluidos), contraste suficiente y movimiento reducido respetado.
