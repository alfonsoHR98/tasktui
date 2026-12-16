package tui

import (
	"fmt"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/alfonsoHR98/tasktui/internal/core"
	"github.com/alfonsoHR98/tasktui/internal/store"
)

func newTestModel(t *testing.T, w, h int) *model {
	t.Helper()
	s, err := store.OpenFiles(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"Pagar luz mañana 18:00 p1 +Finanzas #casa limit 20/11", "Revisar contrato hoy cada lunes", "Llamar al dentista"} {
		q := core.ParseQuick(text, core.Today())
		tk := q.IntoTask(core.Inbox)
		if _, err := s.Add(tk, tk.Project); err != nil {
			t.Fatal(err)
		}
	}
	m := newModel(s)
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return m
}

func key(m *model, k string) {
	switch k {
	case "enter":
		m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	case "esc":
		m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	case "backspace":
		m.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	case "tab":
		m.Update(tea.KeyMsg{Type: tea.KeyTab})
	case "space":
		m.Update(tea.KeyMsg{Type: tea.KeySpace})
	default:
		m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)})
	}
}

func typeText(m *model, s string) {
	for _, r := range s {
		if r == ' ' {
			key(m, "space")
		} else {
			key(m, string(r))
		}
	}
}

func screen(m *model) string { return ansi.Strip(m.View()) }

func TestPantallaBasica(t *testing.T) {
	m := newTestModel(t, 130, 30)
	out := screen(m)
	for _, want := range []string{"tasktui", "Inbox", "Hoy", "Revisar contrato", "Detalle", "a añadir"} {
		if !strings.Contains(out, want) {
			t.Errorf("falta %q en la pantalla:\n%s", want, out)
		}
	}
	if os.Getenv("TT_SHOW") != "" {
		t.Log("\n" + out)
	}
}

func TestEscribirLlavesYTNoCierra(t *testing.T) {
	m := newTestModel(t, 100, 30)
	key(m, "a")
	typeText(m, "t {} t { } {t} limit {")
	if m.quitting || m.mode != modeInput {
		t.Fatalf("la captura se cerró: quitting=%v mode=%v", m.quitting, m.mode)
	}
	if !strings.Contains(screen(m), "Nueva tarea") {
		t.Error("no se ve la ventana de captura")
	}
	key(m, "esc")
}

func TestAnadirCompletarYBorrar(t *testing.T) {
	m := newTestModel(t, 100, 30)
	key(m, "g")
	key(m, "i") // ir a Inbox
	key(m, "a")
	typeText(m, "Nueva tarea de prueba p2")
	key(m, "enter")
	if !strings.Contains(screen(m), "Nueva tarea de prueba") {
		t.Fatalf("no apareció la tarea:\n%s", screen(m))
	}
	key(m, "x") // abre «¿Cómo se cerró?»; Enter vacío cierra sin comentario
	if m.mode != modeInput || m.inKind != inClose {
		t.Fatalf("x debía abrir la ventana de cierre: %v", m.mode)
	}
	key(m, "enter")
	if !strings.Contains(m.msg, "Completada") {
		t.Errorf("msg = %q", m.msg)
	}
	key(m, "u") // deshacer
	if m.msg != "Deshecho" {
		t.Errorf("msg = %q", m.msg)
	}
	key(m, "d")
	if m.mode != modeConfirm {
		t.Fatal("debía pedir confirmación")
	}
	key(m, "n")
	if m.mode != modeNormal {
		t.Error("n debía cancelar")
	}
}

func TestVariosTamanos(t *testing.T) {
	for _, sz := range [][2]int{{20, 6}, {40, 10}, {80, 24}, {119, 30}, {120, 30}, {200, 50}} {
		m := newTestModel(t, sz[0], sz[1])
		key(m, "a")
		typeText(m, "x +")
		_ = m.View()
		key(m, "esc")
		key(m, "?")
		_ = m.View()
		key(m, "esc")
	}
}

func TestEliminarProyectoDesdePanel(t *testing.T) {
	m := newTestModel(t, 100, 30)
	key(m, "h") // foco al panel
	for i := 0; i < 10 && m.view.Kind != core.ViewProject; i++ {
		key(m, "j")
	}
	if m.view.Kind != core.ViewProject || m.view.Name != "Finanzas" {
		t.Fatalf("vista = %+v", m.view)
	}
	key(m, "d")
	if m.mode != modeConfirm || !strings.Contains(screen(m), "proyecto «Finanzas»") {
		t.Fatalf("debía pedir confirmación:\n%s", screen(m))
	}
	key(m, "n")
	if len(m.store.Projects()) != 2 {
		t.Error("cancelar no debía borrar")
	}
	key(m, "d")
	key(m, "y")
	for _, p := range m.store.Projects() {
		if p == "Finanzas" {
			t.Error("Finanzas sigue existiendo")
		}
	}
	if m.view.Kind != core.ViewToday {
		t.Errorf("debía volver a Hoy: %+v", m.view)
	}
	key(m, "u")
	if len(m.store.Projects()) != 2 {
		t.Error("deshacer debía devolver el proyecto")
	}
}

// TestCapturas escribe pantallas de ejemplo con color (ANSI) en la carpeta
// TT_SHOT, para las imágenes de la documentación: ver scripts/capturas.sh.
func TestCapturas(t *testing.T) {
	dir := os.Getenv("TT_SHOT")
	if dir == "" {
		t.Skip("define TT_SHOT=<carpeta> para generar las capturas")
	}
	lipgloss.SetColorProfile(termenv.TrueColor)
	applyTheme(os.Getenv("TASKTUI_THEME"))
	shot := func(name string, w, h int, keys ...string) {
		s, err := store.OpenFiles(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if err := store.SeedDemo(s, core.Today()); err != nil {
			t.Fatal(err)
		}
		m := newModel(s)
		m.Update(tea.WindowSizeMsg{Width: w, Height: h})
		for _, k := range keys {
			if len([]rune(k)) > 1 && k != "enter" && k != "esc" && k != "tab" && k != "space" {
				typeText(m, k)
			} else {
				key(m, k)
			}
		}
		if err := os.WriteFile(dir+"/"+name+".ansi", []byte(m.View()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	shot("hoy", 150, 34)
	shot("captura", 150, 34, "a", "Mandar el reporte viernes 9:00 p1 +Trabajo #cliente cada mes")
	shot("ayuda", 150, 34, "?")
	shot("todas", 150, 34, "g", "a", "j", "j")
	shot("estrecha", 84, 30, "j")
	shot("vacia", 150, 34, "/", "zzz", "enter")
	shot("lateral", 150, 34, "h", "j", "j", "j", "j")
}

// modeloConNotas crea una tarea con muchas notas y la deja seleccionada.
func modeloConNotas(t *testing.T, w, h, n int) *model {
	t.Helper()
	m := newTestModel(t, w, h)
	id := m.selID
	if id == "" {
		t.Fatal("sin tarea seleccionada")
	}
	for i := 1; i <= n; i++ {
		if err := m.store.AddNote(id, fmt.Sprintf("nota número %02d", i)); err != nil {
			t.Fatal(err)
		}
	}
	m.refresh()
	return m
}

// ultimaNota es el texto de la última nota de la tarea seleccionada.
func ultimaNota(m *model) string {
	n := m.selected().Notes
	return n[len(n)-1].Text
}

func TestDetalleScroll(t *testing.T) {
	for _, w := range []int{130, 90} {
		m := modeloConNotas(t, w, 30, 40)
		last := ultimaNota(m)
		if out := screen(m); strings.Contains(out, last) || !strings.Contains(out, "más") {
			t.Fatalf("w=%d: no debería verse la última nota y sí el indicador:\n%s", w, out)
		}
		for i := 0; i < 40 && !strings.Contains(screen(m), last); i++ {
			m.Update(tea.KeyMsg{Type: tea.KeyCtrlD})
		}
		if !strings.Contains(screen(m), last) {
			t.Fatalf("w=%d: ctrl+d no llegó a la última nota", w)
		}
		for i := 0; i < 200; i++ {
			key(m, "K")
		}
		if m.dScroll != 0 {
			t.Errorf("w=%d: dScroll = %d, quería 0", w, m.dScroll)
		}
		for i := 0; i < 200; i++ {
			key(m, "J")
		}
		if !strings.Contains(screen(m), last) {
			t.Errorf("w=%d: J no llegó a la última nota", w)
		}
		// Cambiar de tarea reinicia el desplazamiento.
		if m.dScroll == 0 {
			t.Fatalf("w=%d: dScroll debería ser > 0", w)
		}
		key(m, "g")
		key(m, "a") // ga: cambia de vista y de tarea
		if m.dScroll != 0 {
			t.Errorf("w=%d: dScroll tras cambiar de tarea = %d", w, m.dScroll)
		}
	}
}

func TestDetallePantallaCompleta(t *testing.T) {
	m := modeloConNotas(t, 100, 20, 40)
	key(m, "o")
	if m.mode != modeDetail {
		t.Fatal("o debería abrir el detalle")
	}
	if out := screen(m); strings.Contains(out, ultimaNota(m)) || !strings.Contains(out, "1-") {
		t.Fatalf("pantalla completa inicial incorrecta:\n%s", out)
	}
	key(m, "G")
	if out := screen(m); !strings.Contains(out, ultimaNota(m)) {
		t.Fatalf("G debería mostrar el final:\n%s", out)
	}
	key(m, "g")
	key(m, "j")
	if m.fScroll != 1 {
		t.Errorf("fScroll = %d, quería 1", m.fScroll)
	}
	key(m, "esc")
	if m.mode != modeNormal {
		t.Error("esc debería cerrar el detalle")
	}
	// Nota desde el detalle: se vuelve a él.
	key(m, "o")
	key(m, "n")
	typeText(m, "hola")
	key(m, "enter")
	if m.mode != modeDetail {
		t.Errorf("tras la nota se esperaba modeDetail, hay %v", m.mode)
	}
	key(m, "q")
	if m.mode != modeNormal || m.quitting {
		t.Error("q en el detalle solo debe cerrarlo")
	}
}

func TestProyectoNuevoPideConfirmar(t *testing.T) {
	m := newTestModel(t, 120, 30)
	n := len(m.store.Tasks())
	key(m, "a")
	typeText(m, "Prueba +Zzzz")
	key(m, "enter")
	if m.mode != modeInput || len(m.store.Tasks()) != n || !strings.Contains(m.msg, "NUEVO") {
		t.Fatalf("la primera vez debe avisar y no crear: mode=%v n=%d msg=%q", m.mode, len(m.store.Tasks()), m.msg)
	}
	key(m, "enter")
	if len(m.store.Tasks()) != n+1 {
		t.Fatalf("el segundo Enter debe crear la tarea")
	}
	// Un proyecto que ya existe no pide nada.
	key(m, "a")
	typeText(m, "Otra +Finanzas")
	key(m, "enter")
	if len(m.store.Tasks()) != n+2 {
		t.Fatalf("un proyecto existente se guarda directo")
	}
}

func TestEditarProyectoNuevoPideConfirmar(t *testing.T) {
	m := newTestModel(t, 120, 30)
	key(m, "e")
	m.input.set("Pagar luz +Finanzasxit") // como si «xit» se pegara al nombre
	key(m, "enter")
	for _, p := range m.store.Projects() {
		if strings.HasSuffix(p, "xit") {
			t.Fatalf("no debe crear el proyecto %q sin confirmar", p)
		}
	}
	if m.mode != modeInput {
		t.Fatal("debe quedar la captura abierta esperando confirmación")
	}
}
