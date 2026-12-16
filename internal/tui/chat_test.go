package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// chatModel prepara un modelo con un agente falso (sin llamar a ninguna IA).
func chatModel(t *testing.T, tpl string) *model {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("HERDR_ENV", "")
	os.MkdirAll(filepath.Join(home, ".config/tasktui"), 0o755)
	cfg := "[chat]\nfake = '" + tpl + "'\nother = 'echo otro {prompt}'\n"
	if err := os.WriteFile(filepath.Join(home, ".config/tasktui/config.toml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	return newTestModel(t, 160, 40)
}

func runCmd(m *model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			if r := c(); r != nil {
				if _, ok := r.(chatDoneMsg); ok {
					m.Update(r)
				}
			}
		}
	case chatDoneMsg:
		m.Update(msg)
	}
}

func TestChatEnviaYMuestraRespuesta(t *testing.T) {
	m := chatModel(t, "echo RESP {session_flag}")
	key(m, "c")
	if m.mode != modeChat || !m.chatOn {
		t.Fatalf("c debe abrir el chat: mode=%v on=%v", m.mode, m.chatOn)
	}
	typeText(m, "hola")
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !m.chatCur.running {
		t.Fatal("debe quedar pensando")
	}
	runCmd(m, cmd)
	c := m.chatCur
	if c.running || len(c.msgs) != 2 || c.msgs[1].who != "ia" || !strings.Contains(c.msgs[1].text, "--session-id "+c.session) {
		t.Fatalf("respuesta inesperada: %+v", c.msgs)
	}
	if !strings.Contains(screen(m), "Chat · fake") || !strings.Contains(screen(m), "RESP") {
		t.Fatalf("el panel no muestra el chat:\n%s", screen(m))
	}
	// Segundo mensaje: ya usa --resume.
	typeText(m, "otra")
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	runCmd(m, cmd)
	if last := m.chatCur.msgs[len(m.chatCur.msgs)-1]; !strings.Contains(last.text, "--resume") {
		t.Fatalf("debía reanudar la sesión: %q", last.text)
	}
}

func TestChatErrorYSelector(t *testing.T) {
	m := chatModel(t, "echo falla >&2; exit 3")
	key(m, "c")
	typeText(m, "x")
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	runCmd(m, cmd)
	c := m.chatCur
	if last := c.msgs[len(c.msgs)-1]; last.who != "sis" || !strings.Contains(last.text, "falla") {
		t.Fatalf("debía mostrar el error: %+v", c.msgs)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlG})
	if !m.pick || !strings.Contains(screen(m), "Agente / modelo") {
		t.Fatalf("Ctrl+G debe abrir el selector:\n%s", screen(m))
	}
	key(m, "down")
	m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.pick {
		t.Fatal("Enter debe cerrar el selector")
	}
}

func TestChatEscYTab(t *testing.T) {
	m := chatModel(t, "echo ok")
	key(m, "c")
	m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.mode != modeNormal || !m.chatOn {
		t.Fatal("Tab devuelve el foco a la lista y deja el panel")
	}
	key(m, "c")
	if m.mode != modeChat {
		t.Fatal("c vuelve al chat")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.mode != modeNormal || m.chatOn {
		t.Fatal("Esc con la caja vacía cierra el panel")
	}
}
