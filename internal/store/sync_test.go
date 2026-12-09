package store

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alfonsoHR98/tasktui/internal/core"
	"github.com/alfonsoHR98/tasktui/internal/server"
)

const tokenPrueba = "pruebapruebaprueba1"

// remotoDePrueba levanta un servidor Go real y abre un RemoteStore contra él.
// Devuelve además un cliente aparte que simula al MCP (otro actor).
func remotoDePrueba(t *testing.T) (*RemoteStore, *Client) {
	t.Helper()
	t.Setenv("HOME", t.TempDir()) // la caché va a un sitio temporal
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	db, err := server.Open(t.TempDir() + "/t.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	srv := httptest.NewServer(server.New(db, server.Config{APIToken: tokenPrueba, MCPSecret: "secretosecretosecreto", TZOffsetMinutes: -360}))
	t.Cleanup(srv.Close)
	cfg := Server{URL: srv.URL, Token: tokenPrueba}
	r, err := OpenRemote(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return r, NewClient(cfg)
}

func crearExterno(t *testing.T, c *Client, texto string) string {
	t.Helper()
	v, err := c.Post("tasks", map[string]string{"text": texto})
	if err != nil {
		t.Fatal(err)
	}
	return v["id"].(string)
}

func TestSincronizarVeTareaExterna(t *testing.T) {
	r, mcp := remotoDePrueba(t)
	id := crearExterno(t, mcp, "Creada por MCP")
	if _, ok := r.Find(id); ok {
		t.Fatal("no debería verse antes de sincronizar")
	}
	var f Fetcher = r
	data, err := f.Fetch()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Find(id); ok {
		t.Fatal("Fetch no debe tocar el estado")
	}
	if !f.Apply(data) {
		t.Error("Apply debía informar cambios")
	}
	if _, ok := r.Find(id); !ok {
		t.Fatal("la tarea externa debía aparecer tras sincronizar")
	}
	data, _ = f.Fetch()
	if f.Apply(data) {
		t.Error("sin cambios, Apply debía devolver false")
	}
}

func TestSincronizarSinConexion(t *testing.T) {
	r, _ := remotoDePrueba(t)
	r.client.base = "http://127.0.0.1:1"
	if _, err := r.Fetch(); err == nil {
		t.Fatal("debía fallar sin servidor")
	}
}

func tareaPorTexto(r *RemoteStore, texto string) *core.Task {
	for _, e := range r.Tasks() {
		if strings.Contains(e.Task.Text, texto) {
			return e.Task
		}
	}
	return nil
}

func TestDeshacerNoPisaCambiosAjenos(t *testing.T) {
	r, mcp := remotoDePrueba(t)
	idC := crearExterno(t, mcp, "Tarea C")
	_ = r.Reload()

	// Acción A de la TUI: crear una tarea.
	before, _ := r.Snapshot()
	tk := core.NewTask("Tarea A")
	idA, err := r.Add(tk, core.Inbox)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := r.Snapshot()

	// Otro (MCP): crea B y edita C.
	idB := crearExterno(t, mcp, "Tarea B")
	if err := mcp.Put("tasks/"+idC, map[string]any{"id": idC, "text": "Tarea C editada", "project": "Inbox", "labels": []string{}}); err != nil {
		t.Fatal(err)
	}

	skipped, err := r.Undo(before, after)
	if err != nil || skipped != 0 {
		t.Fatalf("skipped=%d err=%v", skipped, err)
	}
	if _, ok := r.Find(idA); ok {
		t.Error("A debía deshacerse")
	}
	if _, ok := r.Find(idB); !ok {
		t.Error("B (ajena) debía conservarse")
	}
	if c := tareaPorTexto(r, "Tarea C"); c == nil || c.Text != "Tarea C editada" {
		t.Errorf("C debía conservar la edición ajena: %v", c)
	}
}

func TestDeshacerOmiteLoEditadoPorOtro(t *testing.T) {
	r, mcp := remotoDePrueba(t)
	id := crearExterno(t, mcp, "Original")
	_ = r.Reload()
	before, _ := r.Snapshot()
	if err := r.Update(id, func(t *core.Task) { t.Text = "Editada en TUI" }); err != nil {
		t.Fatal(err)
	}
	after, _ := r.Snapshot()
	if err := mcp.Put("tasks/"+id, map[string]any{"id": id, "text": "Editada por MCP", "project": "Inbox", "labels": []string{}}); err != nil {
		t.Fatal(err)
	}
	skipped, err := r.Undo(before, after)
	if err != nil || skipped != 1 {
		t.Fatalf("skipped=%d err=%v", skipped, err)
	}
	if tk := tareaPorTexto(r, "Editada"); tk == nil || tk.Text != "Editada por MCP" {
		t.Errorf("no debía pisar la edición ajena: %v", tk)
	}
}

func TestDeshacerBorradoYEdicion(t *testing.T) {
	r, mcp := remotoDePrueba(t)
	id := crearExterno(t, mcp, "Para borrar")
	_ = r.Reload()
	before, _ := r.Snapshot()
	if err := r.Delete(id); err != nil {
		t.Fatal(err)
	}
	after, _ := r.Snapshot()
	crearExterno(t, mcp, "Otra")
	if _, err := r.Undo(before, after); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Find(id); !ok {
		t.Error("la tarea borrada debía recrearse")
	}
	if tareaPorTexto(r, "Otra") == nil {
		t.Error("la tarea ajena debía conservarse")
	}
}

func TestDeshacerArchivosNoPisaOtros(t *testing.T) {
	s := tempStore(t)
	before, _ := s.Snapshot()
	id, err := s.Add(core.NewTask("Mia"), core.Inbox)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := s.Snapshot()
	if _, err := s.Add(core.NewTask("Ajena"), "Otro"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Undo(before, after); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Find(id); ok {
		t.Error("debió deshacerse")
	}
	found := false
	for _, e := range s.Tasks() {
		found = found || e.Task.Text == "Ajena"
	}
	if !found {
		t.Error("la tarea del otro proyecto debía conservarse")
	}
}
