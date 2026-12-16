# DESIGN.md — página de tasktui (tasktui.madara.dev)

Referencia fijada por el usuario: getartcraft.com (estructura y ritmo). Identidad propia: terminal, verde Aurora.

## Estructura
- Cabecera fija de 56 px: logo, **título de sección actual** (cambia con el scroll), enlaces, GitHub; línea de progreso en el borde inferior.
- Héroe de pantalla completa: wordmark `tasktui` en Departure Mono (96 px máx.), lema, CTA «Probar la demo» + «Instalar», comando de instalación con copiar. Alrededor, **órbita**: cuatro arcos SVG que giran con el scroll y *tokens* flotantes (p1, +Finanzas, #casa, mañana 18:00, teclas) con parallax por scroll y por puntero.
- Tira (marquee) con ejemplos reales de captura rápida.
- Marco central de 1080 px con líneas laterales y cruces en las esquinas. Cada sección: cabecera `NN / TÍTULO` + descriptor a la derecha, h2 grande y contenido.
- Secciones: 01 Demo en vivo, 02 Captura rápida, 03 Las vistas (galería con visor), 04 Principios (rejilla de 6), 05 Chat con IA, 06 Instalar, 07 Servidor propio, 08 Tus datos, 09 Atajos, 10 Empezar. Pie de 4 columnas.
- ≥1280 px: regla de scroll a la derecha con marcador y %. ≥1400 px: navegación fija abajo a la derecha.

## Interacción de scroll (scroll.js; app.js conserva scroll-spy, % y `--p`)
- Los h2 (`.rv`) se llenan palabra por palabra al leerlos (sin JS o con movimiento reducido: todo visible).
- Título de la cabecera con transición al cambiar de sección.
- Héroe: `--h` (0–1) desplaza tokens y atenúa el wordmark; `--p` gira los arcos.
- Visor `<dialog>` para las capturas.
- `prefers-reduced-motion`: sin animaciones ni parallax.

## Tokens
- Fondo `#0a0a0c`, superficie `#111114`, líneas `#26262b`/`#3a3a44`, texto `#dfede5`.
- Acento verde `#59c98d` (hover `#8fe7ab`); apoyo: rojo `#e0607f`, amarillo `#c5d98a`, azul `#9aa8dc`, malva `#c58ad6`, cian `#6fd9c4`.
- Tipografía: Departure Mono (títulos, solo para display) y JetBrains Mono (texto). Ver licencias en `site/fonts/`.
- Bordes de 1 px, esquinas rectas (4 px en ventanas). Sin cristal/blur ni degradados de texto.

## Contenido real
Capturas de `docs/img/` (copias de 1400 px en `site/img/`), la demo y el playground de `app.js`. No hay testimonios ni cifras inventadas.
