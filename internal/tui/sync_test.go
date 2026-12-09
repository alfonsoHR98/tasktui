package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/alfonsoHR98/tasktui/internal/store"
)

// falsoRemoto simula un almacén remoto: Dir vacío y Fetch/Apply controlables.
type falsoRemoto struct {
	*store.FileStore
	err     error
	fetches int
	changed bool
}

func (f *falsoRemoto) Dir() string { return "" }
func (f *falsoRemoto) Fetch() (store.Fetched, error) {
	f.fetches++
	return nil, f.err
}
func (f *falsoRemoto) Apply(store.Fetched) bool { return f.changed }

func modeloRemoto(t *testing.T) (*model, *falsoRemoto) {
	t.Helper()
	base := newTestModel(t, 120, 30)
	fs := base.store.(*store.FileStore)
	f := &falsoRemoto{FileStore: fs}
	m := newModel(f)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	return m, f
}

// ejecuta corre el Cmd devuelto (si es una sincronización) y entrega su mensaje.
func ejecuta(m *model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	if msg, ok := cmd().(syncedMsg); ok {
		m.Update(msg)
	}
}

func TestTickSincronizaSinDependerDeTeclas(t *testing.T) {
	m, f := modeloRemoto(t)
	key(m, "j") // actividad reciente: antes bloqueaba la recarga
	m.Update(tickMsg(time.Now()))
	if !m.syncing {
		t.Fatal("el tick debía lanzar una sincronización")
	}
	// Con una en curso no se lanza otra.
	m.Update(tickMsg(time.Now()))
	m.Update(tea.FocusMsg{})
	if m.syncGen != 0 || f.fetches != 0 {
		t.Fatal("aún no se debía haber ejecutado el fetch")
	}
}

func TestTickNoSincronizaEscribiendo(t *testing.T) {
	m, _ := modeloRemoto(t)
	key(m, "a")
	m.Update(tickMsg(time.Now()))
	if m.syncing {
		t.Error("no debe sincronizar durante la captura")
	}
}

func TestTeclaRSincronizaYMuestraMensaje(t *testing.T) {
	m, f := modeloRemoto(t)
	f.changed = true
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	if !strings.Contains(screen(m), "↻ sincronizando…") {
		t.Errorf("faltó el indicador:\n%s", screen(m))
	}
	ejecuta(m, cmd)
	if m.syncing {
		t.Error("debió terminar")
	}
	s := screen(m)
	if !strings.Contains(s, "✓ sincronizado") || !strings.Contains(s, "☁ remoto · ahora") {
		t.Errorf("mensaje de éxito:\n%s", s)
	}
	// Sin cambios.
	f.changed = false
	key(m, "esc")
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	ejecuta(m, cmd)
	if !strings.Contains(screen(m), "✓ sin cambios") {
		t.Errorf("faltó «sin cambios»:\n%s", screen(m))
	}
}

func TestErrorDeSincronizacionVisible(t *testing.T) {
	m, f := modeloRemoto(t)
	f.err = &store.NetError{Msg: "Sin conexión: dial tcp"}
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	ejecuta(m, cmd)
	s := screen(m)
	if !strings.Contains(s, "⚠ sin conexión: ") || !strings.Contains(s, "☁ sin conexión") {
		t.Errorf("error no visible:\n%s", s)
	}
	// Al recuperarse vuelve el indicador normal.
	f.err = nil
	key(m, "esc")
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	ejecuta(m, cmd)
	if strings.Contains(screen(m), "☁ sin conexión") {
		t.Errorf("debió recuperarse:\n%s", screen(m))
	}
}

func TestLecturaViejaSeDescarta(t *testing.T) {
	m, f := modeloRemoto(t)
	f.changed = true
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	m.syncGen++ // una mutación ocurrió mientras la lectura estaba en vuelo
	ejecuta(m, cmd)
	if m.syncing || strings.Contains(screen(m), "✓ sincronizado") {
		t.Errorf("la lectura vieja no debía aplicarse:\n%s", screen(m))
	}
}

func TestRLocalRecarga(t *testing.T) {
	m := newTestModel(t, 120, 30)
	key(m, "r")
	if !strings.Contains(screen(m), "Recargado") {
		t.Errorf("modo local debía recargar:\n%s", screen(m))
	}
}
