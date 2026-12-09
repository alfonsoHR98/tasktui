package store

import (
	"fmt"
	"testing"

	"github.com/alfonsoHR98/tasktui/internal/core"
)

// contarNotas añade n notas a una tarea y comprueba, tras recargar desde disco,
// que no se perdió ninguna ni se alteró el orden o el texto.
func contarNotas(t *testing.T, mk func() *core.Task, textos func(i int) string, n int) {
	t.Helper()
	s := tempStore(t)
	id, err := s.Add(mk(), "casa")
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= n; i++ {
		if err := s.AddNote(id, textos(i)); err != nil {
			t.Fatal(err)
		}
	}
	s2, err := OpenFiles(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range s2.Tasks() {
		if e.Task.ID != nil && *e.Task.ID == id {
			if len(e.Task.Notes) != n {
				t.Fatalf("n=%d: quedaron %d notas: %+v", n, len(e.Task.Notes), e.Task.Notes)
			}
			for i, nt := range e.Task.Notes {
				if nt.Text != textos(i+1) {
					t.Errorf("nota %d = %q, quería %q", i+1, nt.Text, textos(i+1))
				}
			}
			return
		}
	}
	t.Fatal("tarea no encontrada")
}

func TestNotasNoSePierden(t *testing.T) {
	simple := func(i int) string { return fmt.Sprintf("nota número %02d", i) }
	raras := func(i int) string {
		return []string{"vence 2026-11-06", "- [ ] otra", "📅 2026-01-01 algo", "#12 y #casa", "🔁 every day"}[i%5]
	}
	tareas := map[string]func() *core.Task{
		"sin descripción": func() *core.Task { return core.NewTask("Tarea") },
		"con descripción": func() *core.Task {
			tk := core.NewTask("Tarea")
			tk.Description = "descripción larga"
			return tk
		},
		"recurrente": func() *core.Task {
			q := core.ParseQuick("Revisar contrato hoy cada lunes", core.Today())
			return q.IntoTask(core.Inbox)
		},
	}
	for nombre, mk := range tareas {
		for _, n := range []int{1, 2, 40} {
			t.Run(fmt.Sprintf("%s/simple/%d", nombre, n), func(t *testing.T) { contarNotas(t, mk, simple, n) })
			t.Run(fmt.Sprintf("%s/raras/%d", nombre, n), func(t *testing.T) { contarNotas(t, mk, raras, n) })
		}
	}
}

// Varias tareas en el mismo archivo: las notas deben quedar bajo su tarea.
func TestNotasConVariasTareas(t *testing.T) {
	s := tempStore(t)
	var ids []string
	for _, txt := range []string{"Pagar luz mañana 18:00 p1 +Finanzas #casa limit 20/11", "Revisar contrato hoy cada lunes", "Llamar al dentista"} {
		tk := core.ParseQuick(txt, core.Today()).IntoTask(core.Inbox)
		id, err := s.Add(tk, tk.Project)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	for _, id := range ids {
		for i := 1; i <= 40; i++ {
			if err := s.AddNote(id, fmt.Sprintf("nota número %02d", i)); err != nil {
				t.Fatal(err)
			}
		}
	}
	s2, err := OpenFiles(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range s2.Tasks() {
		if len(e.Task.Notes) != 40 {
			t.Errorf("%q: %d notas", e.Task.Text, len(e.Task.Notes))
		}
	}
}

// Regresión: tras AddNote, la tarea en memoria (sin recargar) ya debe incluir
// la nota recién añadida; antes faltaba siempre la última.
func TestAddNoteActualizaMemoria(t *testing.T) {
	s := tempStore(t)
	id, err := s.Add(core.NewTask("Tarea"), "casa")
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		if err := s.AddNote(id, fmt.Sprintf("nota %d", i)); err != nil {
			t.Fatal(err)
		}
		p, _ := s.Find(id)
		if got := len(s.TaskAt(p).Notes); got != i {
			t.Fatalf("tras %d AddNote hay %d notas en memoria", i, got)
		}
	}
}
