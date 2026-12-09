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

func TestEditarYBorrarNotaEnArchivos(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	id, err := s.Add(core.NewTask("Tarea"), "casa")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"uno", "dos", "tres"} {
		if err := s.AddNote(id, n); err != nil {
			t.Fatal(err)
		}
	}
	textos := func(s *FileStore) []string {
		p, _ := s.Find(id)
		var out []string
		for _, n := range s.TaskAt(p).Notes {
			out = append(out, n.Text)
		}
		return out
	}
	if err := s.EditNote(id, 2, "DOS\neditada"); err != nil {
		t.Fatal(err)
	}
	// Memoria al día sin recargar.
	if got := textos(s); fmt.Sprint(got) != "[uno DOS editada tres]" {
		t.Fatalf("memoria tras editar: %v", got)
	}
	p, _ := s.Find(id)
	if s.TaskAt(p).Notes[1].Date == nil {
		t.Error("editar debe conservar la fecha")
	}
	if err := s.DeleteNote(id, 1); err != nil {
		t.Fatal(err)
	}
	if got := textos(s); fmt.Sprint(got) != "[DOS editada tres]" {
		t.Fatalf("memoria tras borrar: %v", got)
	}
	// Persistencia: un almacén nuevo lee lo mismo.
	s2, err := OpenFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := textos(s2); fmt.Sprint(got) != "[DOS editada tres]" {
		t.Fatalf("tras reabrir: %v", got)
	}
	for _, n := range []int{0, 4} {
		if err := s.DeleteNote(id, n); err == nil {
			t.Errorf("DeleteNote(%d) debe fallar", n)
		}
	}
	if err := s.EditNote(id, 1, "  "); err == nil {
		t.Error("texto vacío debe fallar")
	}
	if err := s.EditNote("zzzzz", 1, "x"); err == nil {
		t.Error("tarea inexistente debe fallar")
	}
}

func TestDeshacerBorradoDeNota(t *testing.T) {
	s := tempStore(t)
	id, _ := s.Add(core.NewTask("Tarea"), "casa")
	_ = s.AddNote(id, "uno")
	_ = s.AddNote(id, "dos")
	before, _ := s.Snapshot()
	if err := s.DeleteNote(id, 1); err != nil {
		t.Fatal(err)
	}
	after, _ := s.Snapshot()
	skipped, err := s.Undo(before, after)
	if err != nil || skipped != 0 {
		t.Fatalf("deshacer: %d %v", skipped, err)
	}
	p, _ := s.Find(id)
	if n := s.TaskAt(p).Notes; len(n) != 2 || n[0].Text != "uno" {
		t.Errorf("notas tras deshacer: %+v", n)
	}
}
