package tui

import (
	"fmt"
	"strings"
	"testing"
)

func textosNotas(m *model) []string {
	var out []string
	for _, n := range m.selected().Notes {
		out = append(out, n.Text)
	}
	return out
}

func TestNotasNumeradasEnDetalle(t *testing.T) {
	m := modeloConNotas(t, 130, 30, 3)
	out := screen(m)
	for _, want := range []string{"1 · ", "2 · ", "3 · ", "nota número 02"} {
		if !strings.Contains(out, want) {
			t.Errorf("falta %q en el panel Detalle:\n%s", want, out)
		}
	}
}

func TestEditarNotaDesdeDetalle(t *testing.T) {
	m := modeloConNotas(t, 110, 30, 3)
	key(m, "o")
	key(m, "e") // sin nota elegida: solo pista
	if m.mode != modeDetail || !strings.Contains(screen(m), "] elegir nota") {
		t.Fatalf("sin selección debe mostrar la pista:\n%s", screen(m))
	}
	key(m, "]")
	key(m, "]")
	if m.noteSel != 2 || !strings.Contains(screen(m), "▌") {
		t.Fatalf("la nota 2 debía quedar resaltada (noteSel=%d)", m.noteSel)
	}
	key(m, "e")
	if m.mode != modeInput || m.inKind != inEditNote || m.input.text() != "nota número 02" {
		t.Fatalf("la captura debía abrir prellenada: modo %v texto %q", m.mode, m.input.text())
	}
	if !strings.Contains(screen(m), "Editar nota 2") {
		t.Errorf("título de la captura:\n%s", screen(m))
	}
	typeText(m, " editada")
	key(m, "enter")
	if m.mode != modeDetail {
		t.Fatalf("debía volver al detalle, hay %v", m.mode)
	}
	if got := fmt.Sprint(textosNotas(m)); got != "[nota número 01 nota número 02 editada nota número 03]" {
		t.Errorf("notas: %v", got)
	}
	if m.noteSel != 2 {
		t.Errorf("la nota elegida debe seguir siendo la 2: %d", m.noteSel)
	}
	// Vaciar el texto no borra ni guarda.
	key(m, "e")
	for i := 0; i < 40; i++ {
		key(m, "backspace")
	}
	key(m, "enter")
	if len(textosNotas(m)) != 3 || !strings.Contains(screen(m), "vacía") {
		t.Errorf("un texto vacío no debe cambiar nada:\n%s", screen(m))
	}
	// Esc cancela.
	key(m, "e")
	typeText(m, "zzz")
	key(m, "esc")
	if m.mode != modeDetail || strings.Contains(fmt.Sprint(textosNotas(m)), "zzz") {
		t.Error("esc debe cancelar y volver al detalle")
	}
}

func TestBorrarNotaDesdeDetalleYDeshacer(t *testing.T) {
	m := modeloConNotas(t, 110, 30, 3)
	key(m, "o")
	key(m, "d") // sin selección: pista, no confirma
	if m.mode != modeDetail || m.msg != "] elegir nota" {
		t.Fatal("sin nota elegida d no debe abrir confirmación")
	}
	key(m, "]")
	key(m, "]")
	key(m, "x")
	if m.mode != modeConfirm || !strings.Contains(screen(m), "¿Borrar nota 2?") {
		t.Fatalf("debía pedir confirmación:\n%s", screen(m))
	}
	if !strings.Contains(screen(m), "Detalle") {
		t.Error("la pantalla completa debe seguir de fondo")
	}
	key(m, "n")
	if m.mode != modeDetail || len(textosNotas(m)) != 3 {
		t.Fatal("n cancela y vuelve al detalle")
	}
	key(m, "d")
	key(m, "y")
	if m.mode != modeDetail {
		t.Fatalf("tras borrar vuelve al detalle, hay %v", m.mode)
	}
	if got := fmt.Sprint(textosNotas(m)); got != "[nota número 01 nota número 03]" {
		t.Fatalf("notas tras borrar: %v", got)
	}
	// Deshacer: la nota vuelve.
	key(m, "esc")
	key(m, "u")
	if got := fmt.Sprint(textosNotas(m)); got != "[nota número 01 nota número 02 nota número 03]" {
		t.Errorf("notas tras deshacer: %v", got)
	}
}

func TestBorrarUltimaNotaAjustaSeleccion(t *testing.T) {
	m := modeloConNotas(t, 110, 30, 2)
	key(m, "o")
	key(m, "]")
	key(m, "]")
	key(m, "x")
	key(m, "y")
	if m.noteSel != 1 {
		t.Errorf("noteSel = %d, quería 1", m.noteSel)
	}
	key(m, "[")
	key(m, "[")
	if m.noteSel != 0 {
		t.Errorf("[ debe poder quitar la selección: %d", m.noteSel)
	}
}

func TestSeleccionDeNotaDesplazaLaVista(t *testing.T) {
	m := modeloConNotas(t, 100, 20, 40)
	key(m, "o")
	for i := 0; i < 30; i++ {
		key(m, "]")
	}
	out := screen(m)
	if !strings.Contains(out, "nota número 30") {
		t.Fatalf("la nota elegida debe estar a la vista:\n%s", out)
	}
	for i := 0; i < 29; i++ {
		key(m, "shift+tab")
	}
	if !strings.Contains(screen(m), "nota número 01") {
		t.Errorf("al volver a la primera debe verse:\n%s", screen(m))
	}
	// Al reabrir el detalle no queda nada elegido.
	key(m, "esc")
	key(m, "o")
	if m.noteSel != 0 {
		t.Errorf("noteSel = %d al reabrir", m.noteSel)
	}
}

func TestTarjetaDetalleSinNotas(t *testing.T) {
	m := newTestModel(t, 110, 30)
	key(m, "o")
	key(m, "]")
	if !strings.Contains(screen(m), "no tiene notas") {
		t.Errorf("sin notas debe avisar:\n%s", screen(m))
	}
}
