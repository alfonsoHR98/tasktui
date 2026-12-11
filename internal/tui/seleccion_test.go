package tui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/alfonsoHR98/tasktui/internal/core"
	"github.com/alfonsoHR98/tasktui/internal/store"
)

// modeloCon abre una TUI en la vista Todas con estas tareas (captura rápida).
func modeloCon(t *testing.T, w, h int, quick ...string) *model {
	t.Helper()
	s, err := store.OpenFiles(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range quick {
		tk := core.ParseQuickIn(q, core.Today(), nil).IntoTask(core.Inbox)
		if _, err := s.Add(tk, tk.Project); err != nil {
			t.Fatal(err)
		}
	}
	return modeloSobre(s, w, h)
}

func modeloSobre(s store.Store, w, h int) *model {
	m := newModel(s)
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	key(m, "g")
	key(m, "a") // Todas
	return m
}

func porTexto(m *model, texto string) *core.Task {
	for _, e := range m.store.Tasks() {
		if e.Task.Text == texto {
			return e.Task
		}
	}
	return nil
}

// hechasDe devuelve las tareas hechas con ese texto.
func hechasDe(m *model, texto string) []*core.Task {
	var out []*core.Task
	for _, e := range m.store.Tasks() {
		if e.Task.Text == texto && e.Task.Done {
			out = append(out, e.Task)
		}
	}
	return out
}

func idDe(m *model, texto string) string { return *porTexto(m, texto).ID }

// seleccionaTexto mueve la selección a la tarea con ese texto.
func seleccionaTexto(t *testing.T, m *model, texto string) {
	t.Helper()
	for i := range m.taskRows {
		m.sel = i
		if tk := m.selected(); tk != nil && tk.Text == texto {
			m.syncSel()
			return
		}
	}
	t.Fatalf("no veo %q", texto)
}

func anchoMaximo(t *testing.T, m *model, donde string) {
	t.Helper()
	lines := strings.Split(m.View(), "\n")
	if len(lines) > m.h {
		t.Errorf("%s: %d líneas en %d filas", donde, len(lines), m.h)
	}
	for i, l := range lines {
		if w := width(l); w > m.w {
			t.Errorf("%s: la línea %d mide %d > %d: %q", donde, i, w, m.w, l)
		}
	}
}

// ---------- cerrar con comentario ----------

func TestCerrarConComentario(t *testing.T) {
	m := modeloCon(t, 100, 30, "Pagar luz", "Otra")
	seleccionaTexto(t, m, "Pagar luz")
	id := idDe(m, "Pagar luz")
	key(m, "x")
	out := screen(m)
	for _, want := range []string{"¿Cómo se cerró?", "Enter cerrar (vacío = sin comentario) · Esc cancelar", "Pagar luz"} {
		if !strings.Contains(out, want) {
			t.Errorf("falta %q:\n%s", want, out)
		}
	}
	if tk := taskByID(m.store, id); tk.Done {
		t.Fatal("no debe cerrarse hasta pulsar Enter")
	}
	typeText(m, "Pagado con la tarjeta")
	key(m, "enter")
	tk := taskByID(m.store, id)
	if !tk.Done || tk.ClosingComment() != "Pagado con la tarjeta" || m.msg != "✓ Completada con comentario" {
		t.Errorf("done=%v comentario=%q msg=%q", tk.Done, tk.ClosingComment(), m.msg)
	}
	if m.mode != modeNormal {
		t.Errorf("modo %v", m.mode)
	}
}

func TestCerrarEnterVacioEscYEspacio(t *testing.T) {
	m := modeloCon(t, 100, 30, "Uno", "Dos", "Tres")
	seleccionaTexto(t, m, "Uno")
	key(m, "x")
	key(m, "enter")
	tk := porTexto(m, "Uno")
	if !tk.Done || len(tk.Notes) != 0 || m.msg != "✓ Completada" {
		t.Errorf("Enter vacío: %+v msg=%q", tk, m.msg)
	}
	// Esc no cambia nada.
	seleccionaTexto(t, m, "Dos")
	antes := fmt.Sprint(porTexto(m, "Dos"))
	key(m, "x")
	typeText(m, "no vale")
	key(m, "esc")
	if m.msg != "Cancelado" || m.mode != modeNormal || fmt.Sprint(porTexto(m, "Dos")) != antes || porTexto(m, "Dos").Done {
		t.Errorf("Esc: msg=%q done=%v", m.msg, porTexto(m, "Dos").Done)
	}
	// Espacio alterna al instante, sin ventana.
	key(m, "H")
	seleccionaTexto(t, m, "Dos")
	key(m, "space")
	if m.mode != modeNormal || !porTexto(m, "Dos").Done || m.msg != "✓ Completada" {
		t.Errorf("espacio: modo=%v msg=%q", m.mode, m.msg)
	}
	key(m, "space")
	if porTexto(m, "Dos").Done || m.msg != "Reabierta" {
		t.Errorf("espacio otra vez: %q", m.msg)
	}
}

func TestXSobreHechaReabreSinPreguntar(t *testing.T) {
	m := modeloCon(t, 100, 30, "Uno")
	key(m, "space")
	key(m, "g")
	key(m, "r") // Registro
	if m.view.Kind != core.ViewLog || len(m.taskRows) != 1 {
		t.Fatalf("vista %+v filas %d", m.view, len(m.taskRows))
	}
	key(m, "x")
	if m.mode != modeNormal || porTexto(m, "Uno").Done || m.msg != "Reabierta" {
		t.Errorf("modo=%v done=%v msg=%q", m.mode, porTexto(m, "Uno").Done, m.msg)
	}
}

func TestCerrarRecurrenteConComentario(t *testing.T) {
	m := modeloCon(t, 100, 30, "Gym hoy cada día")
	seleccionaTexto(t, m, "Gym")
	id := idDe(m, "Gym")
	key(m, "x")
	typeText(m, "Rutina B")
	key(m, "enter")
	if !strings.Contains(m.msg, "se repite") {
		t.Errorf("msg = %q", m.msg)
	}
	pend := taskByID(m.store, id)
	hs := hechasDe(m, "Gym")
	if pend.Done || len(pend.Notes) != 0 || len(hs) != 1 || hs[0].ClosingComment() != "Rutina B" {
		t.Errorf("pendiente=%+v hechas=%+v", pend.Notes, hs)
	}
}

func TestCerrarCarreraNoReabre(t *testing.T) {
	m := modeloCon(t, 100, 30, "Uno", "Dos")
	for _, comentario := range []string{"", "gracias"} {
		texto := map[string]string{"": "Uno", "gracias": "Dos"}[comentario]
		seleccionaTexto(t, m, texto)
		id := idDe(m, texto)
		key(m, "x")
		// Otro dispositivo la cierra mientras se escribe.
		if _, err := m.store.Toggle(id, ""); err != nil {
			t.Fatal(err)
		}
		typeText(m, comentario)
		key(m, "enter")
		tk := taskByID(m.store, id)
		if !tk.Done {
			t.Errorf("%s: Enter no debe reabrirla", texto)
		}
		if comentario == "" && m.msg != "Ya estaba completada" {
			t.Errorf("msg = %q", m.msg)
		}
		if comentario != "" && tk.ClosingComment() != "gracias" {
			t.Errorf("con comentario debía añadir solo la nota: %+v", tk.Notes)
		}
	}
	// Y un cierre sin cambios no deja una entrada de deshacer inútil.
	n := len(m.undo)
	m.closeTask(idDe(m, "Uno"), "")
	if len(m.undo) != n {
		t.Error("Ya estaba completada no debe añadir deshacer")
	}
}

func TestCerrarDesdeDetalle(t *testing.T) {
	m := modeloCon(t, 100, 30, "Uno", "Dos")
	seleccionaTexto(t, m, "Uno")
	key(m, "o")
	key(m, "x")
	if m.mode != modeInput || m.inKind != inClose || !m.fromDet {
		t.Fatalf("modo %v kind %v fromDet %v", m.mode, m.inKind, m.fromDet)
	}
	if out := screen(m); !strings.Contains(out, "¿Cómo se cerró?") || !strings.Contains(out, "Detalle") {
		t.Errorf("debe verse el detalle de fondo:\n%s", out)
	}
	typeText(m, "listo")
	key(m, "enter")
	// En Todas la tarea hecha desaparece (showDone=false): vuelve al modo normal y no
	// muestra el detalle de otra tarea.
	if m.mode != modeNormal || porTexto(m, "Uno").ClosingComment() != "listo" {
		t.Errorf("modo %v", m.mode)
	}
	// Con completadas visibles se queda en el detalle y x reabre.
	key(m, "H")
	seleccionaTexto(t, m, "Uno")
	key(m, "o")
	key(m, "x")
	if m.mode != modeDetail || porTexto(m, "Uno").Done {
		t.Errorf("x en una hecha debía reabrir y seguir en el detalle: modo %v", m.mode)
	}
	// Con una nota elegida, x sigue pidiendo borrarla.
	key(m, "n")
	typeText(m, "una nota")
	key(m, "enter")
	key(m, "]")
	key(m, "x")
	if m.mode != modeConfirm || !strings.Contains(screen(m), "¿Borrar nota 1?") {
		t.Errorf("modo %v", m.mode)
	}
}

func TestDetalleMuestraCierre(t *testing.T) {
	m := modeloCon(t, 130, 30, "Uno")
	key(m, "H")
	key(m, "x")
	typeText(m, "Quedó resuelto hablando con Ana en la reunión del jueves por la tarde")
	key(m, "enter")
	out := screen(m)
	if !strings.Contains(out, "✓ Hecha") || !strings.Contains(out, "Cierre") || !strings.Contains(out, "Quedó resuelto") {
		t.Errorf("el panel Detalle debe mostrar el cierre:\n%s", out)
	}
	if strings.Count(out, "Quedó resuelto") < 2 && !strings.Contains(out, "Notas · 1") {
		t.Errorf("la nota debe seguir en Notas:\n%s", out)
	}
}

// ---------- registro ----------

func TestRegistro(t *testing.T) {
	m := modeloCon(t, 120, 30, "Pendiente", "Enviar factura +Finanzas", "Sin comentario")
	out := screen(m)
	if !strings.Contains(out, "✓ Registro") {
		t.Fatalf("falta la entrada en la barra lateral:\n%s", out)
	}
	key(m, "g")
	key(m, "r")
	if m.view.Kind != core.ViewLog {
		t.Fatalf("gr: %+v", m.view)
	}
	if out := screen(m); !strings.Contains(out, "Aún no has completado nada") || strings.Contains(out, "añadir tarea") {
		t.Errorf("vacío:\n%s", out)
	}
	key(m, "g")
	key(m, "a")
	seleccionaTexto(t, m, "Enviar factura")
	key(m, "x")
	typeText(m, "Enviada por correo")
	key(m, "enter")
	seleccionaTexto(t, m, "Sin comentario")
	key(m, "space")
	key(m, "g")
	key(m, "r")
	out = screen(m)
	for _, want := range []string{"Registro · 2", "Enviar factura — Enviada por correo", "Finanzas", "Sin comentario", "hoy"} {
		if !strings.Contains(out, want) {
			t.Errorf("falta %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Pendiente") || strings.Contains(out, "Sin comentario —") {
		t.Errorf("solo hechas y sin «—» sin comentario:\n%s", out)
	}
	// Recorta el comentario para que quepa.
	m2 := modeloCon(t, 100, 20, "Tarea con título normal")
	key(m2, "H")
	key(m2, "x")
	typeText(m2, "un comentario larguísimo que no cabe en una línea de sesenta columnas de ancho")
	key(m2, "enter")
	key(m2, "g")
	key(m2, "r")
	if out := screen(m2); !strings.Contains(out, "—") || !strings.Contains(out, "…") {
		t.Errorf("el comentario debe truncarse:\n%s", out)
	}
	anchoMaximo(t, m2, "registro 100x20")
}

func TestRegistroConHechasSinId(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Inbox.md"), []byte("# Inbox\n\n- [x] Hecha en Obsidian ✅ 2026-12-01\n- [x] Otra sin fecha\n- [ ] Pendiente\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := store.OpenFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	m := modeloSobre(s, 100, 24)
	key(m, "g")
	key(m, "r")
	out := screen(m)
	if !strings.Contains(out, "Hecha en Obsidian") || !strings.Contains(out, "Sin fecha de cierre") {
		t.Fatalf("registro:\n%s", out)
	}
	for _, k := range []string{"x", "v", "V", "t", "+", "-", "m", "d", "n", "e", "s", "space", "o", "esc", "1", "j", "k"} {
		key(m, k)
		_ = m.View()
		if m.mode != modeNormal && m.mode != modeDetail {
			key(m, "esc")
		}
	}
}

// ---------- posponer ----------

func TestPosponer(t *testing.T) {
	m := modeloCon(t, 100, 30, "Reunión mañana 09:30 limit 20/12", "Sin fecha", "Vencida", "Entrega hoy")
	hoy := m.today
	fecha := func(texto string) string {
		if d := porTexto(m, texto).Due; d != nil {
			return d.String()
		}
		return ""
	}
	add := func(n int) string { d, _ := hoy.AddDays(int64(n)); return d.String() }
	seleccionaTexto(t, m, "Reunión")
	key(m, "+")
	tk := porTexto(m, "Reunión")
	if fecha("Reunión") != add(2) || tk.Time == nil || tk.Time.String() != "09:30" || tk.Deadline == nil {
		t.Errorf("+: %+v", tk)
	}
	if want := "→ " + shortDate(*tk.Due, hoy); m.msg != want {
		t.Errorf("msg = %q, quería %q", m.msg, want)
	}
	key(m, "-")
	key(m, "-")
	key(m, "-") // nunca antes de hoy
	if fecha("Reunión") != add(0) {
		t.Errorf("-: %s", fecha("Reunión"))
	}
	seleccionaTexto(t, m, "Sin fecha")
	key(m, "+")
	if fecha("Sin fecha") != add(1) {
		t.Errorf("sin fecha +: %s", fecha("Sin fecha"))
	}
	seleccionaTexto(t, m, "Sin fecha")
	key(m, "-")
	if fecha("Sin fecha") != add(0) {
		t.Errorf("sin fecha -: %s", fecha("Sin fecha"))
	}
	seleccionaTexto(t, m, "Entrega")
	key(m, "T")
	if fecha("Entrega") != add(1) {
		t.Errorf("T: %s", fecha("Entrega"))
	}
	// Una hecha no se toca.
	seleccionaTexto(t, m, "Vencida")
	key(m, "space")
	key(m, "H")
	seleccionaTexto(t, m, "Vencida")
	antes := fecha("Vencida")
	n := len(m.undo)
	key(m, "+")
	if m.msg != "La tarea ya está hecha" || fecha("Vencida") != antes || len(m.undo) != n {
		t.Errorf("hecha: msg=%q", m.msg)
	}
	// «t» sigue igual.
	seleccionaTexto(t, m, "Reunión")
	key(m, "T")
	key(m, "t")
	if fecha("Reunión") != add(0) || m.msg != "Para hoy" {
		t.Errorf("t: %s %q", fecha("Reunión"), m.msg)
	}
}

// ---------- marcas ----------

func TestMarcas(t *testing.T) {
	m := modeloCon(t, 110, 30, "Uno", "Dos", "Tres", "Cuatro")
	seleccionaTexto(t, m, "Uno")
	key(m, "v")
	key(m, "v")
	if len(m.marked) != 2 || m.selected().Text != "Tres" {
		t.Fatalf("marcadas=%d sel=%s", len(m.marked), m.selected().Text)
	}
	out := screen(m)
	if !strings.Contains(out, "2 MARCADAS") || strings.Count(out, "●") != 2 || strings.Contains(out, "NORMAL") {
		t.Errorf("marcas:\n%s", out)
	}
	if !strings.Contains(out, "espacio alternar") {
		t.Errorf("atajos de lote:\n%s", out)
	}
	// La marca se distingue de la selección también sin color.
	if !strings.Contains(out, "▌") {
		t.Error("falta la selección actual")
	}
	key(m, "V") // no estaban todas: marca todas
	if len(m.marked) != 4 {
		t.Errorf("V: %d", len(m.marked))
	}
	key(m, "V") // ya lo estaban: desmarca
	if len(m.marked) != 0 || strings.Contains(screen(m), "MARCADA") {
		t.Errorf("V otra vez: %d", len(m.marked))
	}
	key(m, "v")
	key(m, "esc") // con marcas, Esc las limpia y no la búsqueda
	if len(m.marked) != 0 {
		t.Error("Esc debía limpiar las marcas")
	}
	key(m, "/")
	typeText(m, "Dos")
	key(m, "enter")
	key(m, "esc")
	if m.query != "" {
		t.Error("sin marcas, Esc limpia la búsqueda")
	}
	// Cambiar de vista limpia las marcas.
	key(m, "v")
	key(m, "g")
	key(m, "i")
	if len(m.marked) != 0 {
		t.Error("al cambiar de vista se limpian")
	}
}

func TestMarcasDesaparecenAlSincronizar(t *testing.T) {
	m := modeloCon(t, 110, 30, "Uno", "Dos", "Tres")
	key(m, "V")
	if len(m.marked) != 3 {
		t.Fatal("V")
	}
	// Otro dispositivo borra una y otra se cierra (sale de la vista Todas).
	if err := m.store.Delete(idDe(m, "Dos")); err != nil {
		t.Fatal(err)
	}
	if _, err := m.store.Toggle(idDe(m, "Tres"), ""); err != nil {
		t.Fatal(err)
	}
	m.Update(tickMsg(time.Now())) // en local la sincronización es inmediata
	if len(m.marked) != 1 || !m.marked[idDe(m, "Uno")] {
		t.Errorf("marcas tras sincronizar: %v", m.marked)
	}
	// Con una búsqueda que oculta la marcada, tampoco se actúa sobre ella.
	key(m, "/")
	typeText(m, "zzz")
	key(m, "enter")
	if len(m.marked) != 0 {
		t.Errorf("lo oculto no debe seguir marcado: %v", m.marked)
	}
}

func TestLoteCerrarSoloPendientesYDeshacerDeUnaVez(t *testing.T) {
	m := modeloCon(t, 110, 30, "Uno", "Dos", "Tres")
	seleccionaTexto(t, m, "Dos")
	key(m, "space") // Dos queda hecha
	key(m, "H")
	key(m, "V")
	n := len(m.undo)
	key(m, "x")
	if m.mode != modeInput || !strings.Contains(screen(m), "¿Cómo se cerraron las 3 tareas?") {
		t.Fatalf("ventana de lote:\n%s", screen(m))
	}
	typeText(m, "Todo listo")
	key(m, "enter")
	if len(m.marked) != 0 {
		t.Error("las marcas se limpian tras aplicar")
	}
	for _, x := range []string{"Uno", "Tres"} {
		if tk := porTexto(m, x); !tk.Done || tk.ClosingComment() != "Todo listo" {
			t.Errorf("%s: %+v", x, tk)
		}
	}
	if tk := porTexto(m, "Dos"); len(tk.Notes) != 0 || !tk.Done {
		t.Errorf("la ya hecha no se toca ni se reabre: %+v", tk)
	}
	if !strings.Contains(m.msg, "2 tareas completadas con comentario") || !strings.Contains(m.msg, "1 ya hecha") {
		t.Errorf("msg = %q", m.msg)
	}
	if len(m.undo) != n+1 {
		t.Fatalf("un lote = una entrada de deshacer: %d → %d", n, len(m.undo))
	}
	key(m, "u")
	if porTexto(m, "Uno").Done || porTexto(m, "Tres").Done || !porTexto(m, "Dos").Done || len(porTexto(m, "Uno").Notes) != 0 {
		t.Error("un solo u debe deshacer todo el lote")
	}
	// Todas hechas: x las reabre.
	key(m, "V")
	key(m, "space")
	key(m, "V")
	if got := len(m.marked); got != 3 {
		t.Fatalf("marcadas %d", got)
	}
	key(m, "x")
	if m.mode != modeNormal || !strings.Contains(m.msg, "3 tareas reabiertas") || porTexto(m, "Uno").Done {
		t.Errorf("modo %v msg %q", m.mode, m.msg)
	}
}

func TestLoteEspacioPrioridadYFechas(t *testing.T) {
	m := modeloCon(t, 110, 30, "Uno hoy", "Dos mañana", "Tres")
	key(m, "V")
	key(m, "T")
	for _, x := range []string{"Uno", "Dos", "Tres"} {
		if d := porTexto(m, x).Due; d == nil || !d.Equal(core.Tomorrow(m.today)) {
			t.Errorf("T %s: %v", x, d)
		}
	}
	key(m, "V")
	key(m, "+")
	dos, _ := m.today.AddDays(2)
	if d := porTexto(m, "Uno").Due; d == nil || !d.Equal(dos) {
		t.Errorf("+: %v, quería %s", d, dos)
	}
	if !strings.Contains(m.msg, "3 tareas pospuestas un día") {
		t.Errorf("msg = %q", m.msg)
	}
	key(m, "V")
	key(m, "3")
	if p := porTexto(m, "Dos").Priority; p != 3 || !strings.Contains(m.msg, "prioridad p3") {
		t.Errorf("prioridad %d %q", p, m.msg)
	}
	// s en lote: vacío = cancelar, no quita fechas.
	key(m, "V")
	key(m, "s")
	if !strings.Contains(screen(m), "Fecha para 3 tareas") {
		t.Errorf("título:\n%s", screen(m))
	}
	key(m, "enter")
	if !strings.Contains(m.msg, "Cancelado") || porTexto(m, "Uno").Due == nil {
		t.Errorf("msg = %q", m.msg)
	}
	key(m, "s") // las marcas siguen tras cancelar
	typeText(m, "viernes 18:00")
	key(m, "enter")
	if tk := porTexto(m, "Tres"); tk.Due == nil || tk.Time == nil || tk.Time.String() != "18:00" {
		t.Errorf("s en lote: %+v", tk)
	}
	// espacio cierra sin comentario.
	key(m, "V")
	key(m, "space")
	if !strings.Contains(m.msg, "3 tareas completadas") || !porTexto(m, "Uno").Done {
		t.Errorf("espacio: %q", m.msg)
	}
}

func TestLoteEliminar(t *testing.T) {
	m := modeloCon(t, 110, 30, "Uno", "Dos", "Tres")
	seleccionaTexto(t, m, "Uno")
	key(m, "v")
	key(m, "v")
	key(m, "d")
	if m.mode != modeConfirm || !strings.Contains(screen(m), "¿Eliminar 2 tareas?") {
		t.Fatalf("confirmación:\n%s", screen(m))
	}
	key(m, "n")
	if porTexto(m, "Uno") == nil || len(m.marked) != 2 || m.inIDs != nil {
		t.Error("cancelar no borra ni desmarca")
	}
	key(m, "d")
	key(m, "y")
	if porTexto(m, "Uno") != nil || porTexto(m, "Dos") != nil || porTexto(m, "Tres") == nil {
		t.Error("debía borrar solo las marcadas")
	}
	key(m, "u")
	if porTexto(m, "Uno") == nil || porTexto(m, "Dos") == nil {
		t.Error("un solo u las devuelve")
	}
}

func TestDEnPanelBorraProyectoAunqueHayaMarcas(t *testing.T) {
	m := newTestModel(t, 100, 30)
	key(m, "v") // una marca en la lista
	key(m, "h")
	for i := 0; i < 10 && m.view.Kind != core.ViewProject; i++ {
		key(m, "j")
	}
	if m.view.Kind != core.ViewProject {
		t.Fatalf("vista %+v", m.view)
	}
	key(m, "d")
	if m.mode != modeConfirm || m.inProj == "" || len(m.inIDs) != 0 {
		t.Errorf("debía pedir borrar el proyecto: modo %v proj %q", m.mode, m.inProj)
	}
}

// ---------- mover ----------

func TestMoverAProyecto(t *testing.T) {
	m := modeloCon(t, 110, 30, "Uno +Ramírez", "Dos", "Tres")
	seleccionaTexto(t, m, "Dos")
	key(m, "m")
	if !strings.Contains(screen(m), "Mover a proyecto") {
		t.Fatalf("ventana:\n%s", screen(m))
	}
	typeText(m, "ram")
	out := screen(m)
	if !strings.Contains(out, "Ramírez") {
		t.Errorf("debe sugerir el existente sin acentos:\n%s", out)
	}
	key(m, "tab")
	if m.input.text() != "Ramírez" {
		t.Errorf("autocompletado: %q", m.input.text())
	}
	if !strings.Contains(screen(m), "▸ Ramírez") || strings.Contains(screen(m), "proyecto nuevo") {
		t.Errorf("vista previa:\n%s", screen(m))
	}
	key(m, "enter")
	if porTexto(m, "Dos").Project != "Ramírez" || m.msg != "Movida a Ramírez" {
		t.Errorf("proyecto %q msg %q", porTexto(m, "Dos").Project, m.msg)
	}
	// Sin acentos ni «+», con marcas: va a todas (no crea otro proyecto).
	key(m, "V")
	key(m, "m")
	typeText(m, "+ramirez")
	key(m, "enter")
	for _, x := range []string{"Uno", "Dos", "Tres"} {
		if p := porTexto(m, x).Project; p != "Ramírez" {
			t.Errorf("%s: %q", x, p)
		}
	}
	if n := len(m.store.Projects()); n != 2 {
		t.Errorf("no debe crear proyectos duplicados: %v", m.store.Projects())
	}
	key(m, "u")
	if porTexto(m, "Tres").Project != core.Inbox {
		t.Error("deshacer el lote de mover")
	}
}

func TestMoverProyectoNuevoVacioYEsc(t *testing.T) {
	m := modeloCon(t, 110, 30, "Uno")
	key(m, "m")
	key(m, "enter")
	if m.msg != "Cancelado" || porTexto(m, "Uno").Project != core.Inbox {
		t.Errorf("vacío: %q", m.msg)
	}
	key(m, "m")
	typeText(m, "Niuko_Consultores")
	if !strings.Contains(screen(m), "Niuko Consultores (proyecto nuevo)") {
		t.Errorf("aviso de proyecto nuevo:\n%s", screen(m))
	}
	key(m, "esc")
	if m.msg != "Cancelado" || len(m.store.Projects()) != 1 {
		t.Error("Esc no crea nada")
	}
	key(m, "m")
	typeText(m, "Niuko_Consultores")
	key(m, "enter")
	if porTexto(m, "Uno").Project != "Niuko Consultores" {
		t.Errorf("proyecto %q", porTexto(m, "Uno").Project)
	}
}

// ---------- fallo a medias ----------

type fallaEn struct {
	*store.FileStore
	n, llamadas int
}

func (f *fallaEn) Update(id string, fn func(*core.Task)) error {
	f.llamadas++
	if f.llamadas == f.n {
		return errors.New("disco lleno")
	}
	return f.FileStore.Update(id, fn)
}

func TestLoteFallaAMedias(t *testing.T) {
	s, err := store.OpenFiles(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []string{"Uno", "Dos", "Tres", "Cuatro", "Cinco"} {
		if _, err := s.Add(core.NewTask(x), core.Inbox); err != nil {
			t.Fatal(err)
		}
	}
	f := &fallaEn{FileStore: s, n: 3}
	m := modeloSobre(f, 110, 30)
	key(m, "V")
	n := len(m.undo)
	key(m, "T")
	if want := "Error tras 2 de 5: disco lleno"; m.msg != want {
		t.Errorf("msg = %q, quería %q", m.msg, want)
	}
	if len(m.undo) != n+1 {
		t.Fatalf("lo aplicado debe poder deshacerse: %d", len(m.undo))
	}
	if len(m.marked) != 3 || m.marked[idDe(m, "Uno")] || m.marked[idDe(m, "Dos")] || !m.marked[idDe(m, "Tres")] {
		t.Errorf("deben quedar marcadas las no aplicadas: %v", m.marked)
	}
	if porTexto(m, "Uno").Due == nil || porTexto(m, "Dos").Due == nil || porTexto(m, "Tres").Due != nil {
		t.Error("se aplicaron solo las dos primeras")
	}
	key(m, "u")
	if porTexto(m, "Uno").Due != nil || porTexto(m, "Dos").Due != nil {
		t.Error("u deshace lo aplicado")
	}
	// Reintentar con las que quedaron marcadas.
	f.n = 0
	key(m, "T")
	if !strings.Contains(m.msg, "3 tareas → mañana") || porTexto(m, "Cinco").Due == nil {
		t.Errorf("reintento: %q", m.msg)
	}
}

// ---------- sincronización, tamaños y ayuda ----------

func TestSinAutosyncEscribiendoElComentario(t *testing.T) {
	m, f := modeloRemoto(t)
	key(m, "x")
	if m.mode != modeInput {
		t.Fatal("x debía abrir la ventana")
	}
	typeText(m, "texto")
	m.Update(tickMsg(time.Now()))
	m.Update(tea.FocusMsg{})
	m.pending = true
	m.Update(liveMsg{closed: true})
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	ejecuta(m, cmd)
	if m.syncing || f.fetches != 0 || m.input.text() != "textoy" {
		t.Errorf("no debe sincronizar mientras se escribe: syncing=%v fetches=%d texto=%q", m.syncing, f.fetches, m.input.text())
	}
}

func TestTamanosPequenosSinDesbordar(t *testing.T) {
	for _, sz := range [][2]int{{40, 12}, {80, 24}, {20, 6}, {100, 30}} {
		m := modeloCon(t, sz[0], sz[1], "Uno hoy", "Dos mañana p1 +Finanzas #casa", "Tres")
		donde := fmt.Sprintf("%dx%d", sz[0], sz[1])
		anchoMaximo(t, m, donde+" lista")
		for _, secuencia := range [][]string{
			{"x"}, {"x", "t", "e", "x", "t"}, {"m"}, {"m", "N", "i"}, {"v", "v", "x"}, {"V", "s"}, {"V", "m"}, {"V", "d"}, {"?"}, {"o"}, {"o", "x"},
			{"g", "r"}, {"v", "V", "T", "+", "-", "3"}, {"v", "V", "?"},
		} {
			m2 := modeloCon(t, sz[0], sz[1], "Uno hoy", "Dos mañana p1 +Finanzas #casa", "Tres")
			for _, k := range secuencia {
				if k == "x" && m2.mode == modeInput {
					typeText(m2, "un comentario bastante largo para que no quepa en la ventana pequeña de la terminal")
				}
				key(m2, k)
				anchoMaximo(t, m2, donde+" "+strings.Join(secuencia, ","))
			}
		}
		_ = m
	}
}

func TestAyudaCabeODesplaza(t *testing.T) {
	for _, sz := range [][2]int{{150, 34}, {120, 30}, {100, 40}, {80, 24}, {40, 12}} {
		m := modeloCon(t, sz[0], sz[1], "Uno")
		key(m, "?")
		anchoMaximo(t, m, fmt.Sprintf("ayuda %dx%d", sz[0], sz[1]))
		vistas := map[string]bool{}
		for i := 0; i < 400; i++ {
			out := screen(m)
			for _, want := range []string{"Selección múltiple", "salir", "comentario", "otro proyecto"} {
				if strings.Contains(out, want) {
					vistas[want] = true
				}
			}
			before := m.helpOff
			key(m, "j")
			if m.mode != modeHelp || m.helpOff == before {
				break
			}
		}
		for _, want := range []string{"Selección múltiple", "salir", "comentario"} {
			if !vistas[want] {
				t.Errorf("%dx%d: la ayuda nunca muestra %q", sz[0], sz[1], want)
			}
		}
		if m.mode == modeHelp {
			key(m, "q") // cualquier otra tecla cierra
		}
		if m.mode != modeNormal || m.quitting {
			t.Errorf("%dx%d: otra tecla debía cerrar la ayuda (modo %v)", sz[0], sz[1], m.mode)
		}
	}
	// En un terminal alto cabe en una columna y cualquier tecla cierra (incluida j).
	m := modeloCon(t, 100, 60, "Uno")
	key(m, "?")
	key(m, "j")
	if m.mode != modeNormal {
		t.Error("si cabe, j también cierra")
	}
}

func TestMarcaSeVeEnTemaAnsi(t *testing.T) {
	defer applyTheme("")
	applyTheme("ansi")
	m := modeloCon(t, 100, 24, "Uno", "Dos")
	key(m, "v")
	if out := screen(m); !strings.Contains(out, "●") || !strings.Contains(out, "1 MARCADA") {
		t.Errorf("la marca debe verse sin depender del color:\n%s", out)
	}
}

func TestAyudaCabeEnTerminalesNormales(t *testing.T) {
	for _, sz := range [][2]int{{120, 30}, {150, 34}, {100, 44}} {
		m := modeloCon(t, sz[0], sz[1], "Uno")
		key(m, "?")
		out := screen(m)
		if strings.Contains(out, "j/k desplazar") || !strings.Contains(out, "salir") || !strings.Contains(out, "Selección múltiple") {
			t.Errorf("%dx%d: debía caber entera:\n%s", sz[0], sz[1], out)
		}
		anchoMaximo(t, m, "ayuda")
	}
}

func TestLoteSoloFechaConservaLaHora(t *testing.T) {
	m := modeloCon(t, 110, 30, "Uno mañana 09:30", "Dos mañana 11:00")
	key(m, "V")
	key(m, "s")
	typeText(m, "viernes")
	key(m, "enter")
	for _, x := range []string{"Uno", "Dos"} {
		tk := porTexto(m, x)
		if tk.Time == nil || tk.Due.Weekday() != time.Friday {
			t.Errorf("%s: la hora debe conservarse al escribir solo la fecha: %+v", x, tk)
		}
	}
	if porTexto(m, "Uno").Time.String() != "09:30" || porTexto(m, "Dos").Time.String() != "11:00" {
		t.Error("cada tarea conserva su hora")
	}
	key(m, "V")
	key(m, "s")
	typeText(m, "viernes 10:00")
	key(m, "enter")
	if porTexto(m, "Uno").Time.String() != "10:00" || porTexto(m, "Dos").Time.String() != "10:00" {
		t.Error("con hora escrita, se cambia")
	}
}

// falloLote simula fallos de Reload y de Batch.
type falloLote struct {
	*store.FileStore
	reloadFalla bool
	antes       bool // Batch falla sin ejecutar f
	despues     bool // Batch ejecuta f y falla al final (la descarga)
}

func (f *falloLote) Reload() error {
	if f.reloadFalla {
		return errors.New("sin red")
	}
	return f.FileStore.Reload()
}

func (f *falloLote) Batch(fn func() error) error {
	if f.antes {
		return errors.New("sin red")
	}
	err := fn()
	if err == nil && f.despues {
		return errors.New("no pude descargar")
	}
	return err
}

func TestLoteConservaMarcasSiFallaAntesDeProcesar(t *testing.T) {
	s, _ := store.OpenFiles(t.TempDir())
	for _, x := range []string{"Uno", "Dos"} {
		s.Add(core.NewTask(x), core.Inbox)
	}
	f := &falloLote{FileStore: s}
	m := modeloSobre(f, 110, 30)
	key(m, "V")
	f.antes = true
	key(m, "T")
	if len(m.marked) != 2 || !strings.HasPrefix(m.msg, "Error") || porTexto(m, "Uno").Due != nil {
		t.Errorf("Batch falla antes: marcas=%d msg=%q", len(m.marked), m.msg)
	}
	f.antes, f.reloadFalla = false, true
	key(m, "T")
	if len(m.marked) != 2 || !strings.HasPrefix(m.msg, "Error") {
		t.Errorf("Reload inicial falla: marcas=%d msg=%q", len(m.marked), m.msg)
	}
}

func TestLoteFallaSoloLaDescargaFinal(t *testing.T) {
	s, _ := store.OpenFiles(t.TempDir())
	for _, x := range []string{"Uno", "Dos"} {
		s.Add(core.NewTask(x), core.Inbox)
	}
	f := &falloLote{FileStore: s, despues: true}
	m := modeloSobre(f, 110, 30)
	key(m, "V")
	key(m, "T")
	if len(m.marked) != 0 || porTexto(m, "Uno").Due == nil || len(m.undo) == 0 {
		t.Errorf("se aplicó todo: marcas=%d", len(m.marked))
	}
	if !strings.Contains(m.msg, "cambios aplicados") || !strings.Contains(m.msg, "sincronización") || strings.HasPrefix(m.msg, "Error") {
		t.Errorf("msg = %q", m.msg)
	}
}

func TestTitulosEnSingularConUnaMarca(t *testing.T) {
	m := modeloCon(t, 110, 30, "Uno", "Dos")
	key(m, "v")
	key(m, "x")
	if out := screen(m); !strings.Contains(out, "¿Cómo se cerró?") || strings.Contains(out, "1 tareas") {
		t.Errorf("cierre:\n%s", out)
	}
	key(m, "esc")
	key(m, "s")
	if out := screen(m); !strings.Contains(out, "Fecha para 1 tarea (") || strings.Contains(out, "1 tareas") {
		t.Errorf("fecha:\n%s", out)
	}
	key(m, "esc")
	// Una ya hecha entre las marcadas: «(1 ya hecha)».
	m2 := modeloCon(t, 110, 30, "Uno", "Dos")
	seleccionaTexto(t, m2, "Uno")
	key(m2, "space")
	key(m2, "H")
	key(m2, "V")
	key(m2, "T")
	if !strings.Contains(m2.msg, "(1 ya hecha)") {
		t.Errorf("msg = %q", m2.msg)
	}
}
