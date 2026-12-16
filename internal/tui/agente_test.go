package tui

import (
	"strings"
	"testing"

	"github.com/alfonsoHR98/tasktui/internal/core"
	"github.com/alfonsoHR98/tasktui/internal/store"
)

func TestAgentShell(t *testing.T) {
	got := agentShell("clp {prompt}", "/tmp/it's.md")
	want := "clp \"$(cat '/tmp/it'\\''s.md')\""
	if got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestAgentContext(t *testing.T) {
	t.Setenv("HERDR_ENV", "")
	m := newTestModel(t, 100, 30)
	id := "a1b2c"
	task := core.NewTask("Revisar reporte")
	task.ID, task.Project, task.Description = &id, "Cliente", "Ver logs"
	task.Notes = []core.Note{core.NewNote("Llamó", nil)}
	out := m.agentContext(task)
	for _, want := range []string{"Revisar reporte", "a1b2c", "Ver logs", "Llamó", "tasktui note a1b2c"} {
		if !strings.Contains(out, want) {
			t.Errorf("falta %q en:\n%s", want, out)
		}
	}
}

func TestDestinoAutomatico(t *testing.T) {
	t.Setenv("HERDR_ENV", "")
	t.Setenv("TERM_PROGRAM", "xterm")
	if d := store.AgentDestino(); d != "aqui" {
		t.Fatalf("fuera de herdr y Ghostty debe ser aqui, fue %s", d)
	}
	t.Setenv("TERM_PROGRAM", "ghostty")
	if d := store.AgentDestino(); d != "ghostty" {
		t.Fatalf("en Ghostty debe ser ghostty, fue %s", d)
	}
}
