package tui

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/alfonsoHR98/tasktui/internal/store"
)

// vivoFalso es un remoto falso que además ofrece la conexión en vivo.
type vivoFalso struct {
	*falsoRemoto
	live *store.Live
}

func (v *vivoFalso) Watch(ctx context.Context) *store.Live { return v.live }

func modeloVivo(t *testing.T) (*model, *vivoFalso) {
	t.Helper()
	_, f := modeloRemoto(t)
	v := &vivoFalso{falsoRemoto: f, live: store.NewLive()}
	m := newModel(v)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	return m, v
}

func TestEnVivoIndicadorYRespaldo(t *testing.T) {
	m, v := modeloVivo(t)
	if cmd := m.startLive(); cmd == nil {
		t.Fatal("startLive debía devolver la espera de eventos")
	}
	if strings.Contains(screen(m), "● en vivo") {
		t.Error("sin conexión no debe decir «en vivo»")
	}
	v.live.SetConnected(true)
	if s := screen(m); !strings.Contains(s, "● en vivo") || strings.Contains(s, "☁ remoto") {
		t.Errorf("con conexión debe mostrar «● en vivo»:\n%s", s)
	}
	// Tick de respaldo: reciente → no sincroniza; viejo (>60 s) → sí.
	m.Update(tickMsg(time.Now()))
	if m.syncing {
		t.Error("en vivo y con sync reciente el tick no debe sincronizar")
	}
	m.lastSync = time.Now().Add(-2 * liveBackup)
	m.Update(tickMsg(time.Now()))
	if !m.syncing {
		t.Error("pasado el respaldo de 60 s sí debe sincronizar")
	}
	// Se cae: vuelve el indicador de siempre y el tick de 10 s.
	m.syncing = false
	v.live.SetConnected(false)
	if s := screen(m); !strings.Contains(s, "☁ remoto") || strings.Contains(s, "● en vivo") {
		t.Errorf("caída:\n%s", s)
	}
	m.lastSync = time.Now().Add(-syncInterval)
	m.Update(tickMsg(time.Now()))
	if !m.syncing {
		t.Error("sin conexión en vivo el tick vuelve a sincronizar")
	}
}

func TestEnVivoCambioDisparaSync(t *testing.T) {
	m, v := modeloVivo(t)
	m.startLive()
	v.live.SetConnected(true)
	v.live.Notify()
	_, cmd := m.Update(liveMsg{})
	if !m.syncing {
		t.Fatal("un change debía lanzar sync")
	}
	if cmd == nil {
		t.Fatal("debe re-emitir la espera")
	}
	// Una señal solo de estado (sin cambios nuevos) no sincroniza.
	m.syncing = false
	m.Update(liveMsg{})
	if m.syncing {
		t.Error("sin cambios nuevos no debe sincronizar")
	}
	// Cerrada: no re-emite.
	if _, cmd := m.Update(liveMsg{closed: true}); cmd != nil {
		t.Error("cerrada no debe re-emitirse")
	}
}

func TestEnVivoChangeDuranteSyncSeRelanza(t *testing.T) {
	m, v := modeloVivo(t)
	m.startLive()
	v.live.SetConnected(true)
	v.live.Notify()
	m.Update(liveMsg{})
	if !m.syncing {
		t.Fatal("sync en curso esperada")
	}
	fetches := v.fetches
	// Llega otro cambio mientras la descarga sigue en vuelo.
	v.live.Notify()
	m.Update(liveMsg{})
	if !m.pending || v.fetches != fetches {
		t.Fatalf("debía quedar pendiente (pending=%v)", m.pending)
	}
	// Al terminar la primera se lanza la segunda.
	done := syncedMsg{gen: m.syncGen}
	_, next := m.Update(done)
	if !m.syncing || m.pending || next == nil {
		t.Errorf("debía relanzar: syncing=%v pending=%v", m.syncing, m.pending)
	}
}

func TestEnVivoNoSincronizaEscribiendoYSigueAlSalir(t *testing.T) {
	m, v := modeloVivo(t)
	m.startLive()
	key(m, "a")
	v.live.Notify()
	m.Update(liveMsg{})
	if m.syncing || !m.pending {
		t.Fatalf("escribiendo debe quedar pendiente (syncing=%v pending=%v)", m.syncing, m.pending)
	}
	key(m, "esc")
	if !m.syncing || m.pending {
		t.Errorf("al salir de la captura debe sincronizar (syncing=%v pending=%v)", m.syncing, m.pending)
	}
}

func TestSinWatcherNoHayVivo(t *testing.T) {
	m, _ := modeloRemoto(t)
	if m.startLive() != nil || m.liveOn() {
		t.Error("un almacén sin Watcher no tiene conexión en vivo")
	}
	m.stopLive() // no debe fallar
}
