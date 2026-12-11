package store

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/alfonsoHR98/tasktui/internal/core"
	"github.com/alfonsoHR98/tasktui/internal/server"
)

func tarea(t *testing.T, s Store, id string) *core.Task {
	t.Helper()
	p, ok := s.Find(id)
	if !ok {
		t.Fatalf("no existe %s", id)
	}
	return s.TaskAt(p)
}

func hechas(s Store) []*core.Task {
	var out []*core.Task
	for _, e := range s.Tasks() {
		if e.Task.Done {
			out = append(out, e.Task)
		}
	}
	return out
}

func notasTexto(t *core.Task) []string {
	var out []string
	for _, n := range t.Notes {
		out = append(out, n.Text)
	}
	return out
}

// ---------- archivos ----------

func TestArchivosCierreSimpleIdaYVuelta(t *testing.T) {
	s := tempStore(t)
	id, _ := s.Add(core.NewTask("Pagar luz"), core.Inbox)
	if err := s.AddNote(id, "llamé a la compañía"); err != nil {
		t.Fatal(err)
	}
	done, err := s.Toggle(id, "Pagado\ncon tarjeta")
	if err != nil || !done {
		t.Fatalf("%v %v", done, err)
	}
	hoy := core.Today()
	// En memoria, sin Reload: la nota está bajo la tarea.
	tk := tarea(t, s, id)
	if !tk.Done || tk.ClosingComment() != "Pagado con tarjeta" || len(tk.Notes) != 2 {
		t.Fatalf("memoria: %+v", tk.Notes)
	}
	// En disco: al final del bloque, una sola línea con fecha.
	content := read(t, filepath.Join(s.dir, "Inbox.md"))
	if !strings.Contains(content, "    - "+hoy.String()+": llamé a la compañía\n    - "+hoy.String()+": ✓ Pagado con tarjeta\n") {
		t.Errorf("disco:\n%s", content)
	}
	if err := s.Reload(); err != nil {
		t.Fatal(err)
	}
	tk = tarea(t, s, id)
	if !tk.Done || tk.ClosingComment() != "Pagado con tarjeta" || len(tk.Notes) != 2 || tk.Notes[1].Date == nil || !tk.Notes[1].Date.Equal(hoy) {
		t.Errorf("tras Reload: %+v", tk.Notes)
	}
}

func TestArchivosCierreSinComentarioNoCreaNota(t *testing.T) {
	s := tempStore(t)
	id, _ := s.Add(core.NewTask("X"), core.Inbox)
	if _, err := s.Toggle(id, "   "); err != nil {
		t.Fatal(err)
	}
	if tk := tarea(t, s, id); !tk.Done || len(tk.Notes) != 0 {
		t.Errorf("%+v", tk.Notes)
	}
}

func TestArchivosCierreRecurrenteConSangria(t *testing.T) {
	s := tempStore(t)
	write(t, filepath.Join(s.dir, "Inbox.md"),
		"# Inbox\n\n  - [ ] Gym 🔁 every day 📅 2026-12-10 🆔 aaaaa\n      - 2026-12-01: nota previa\n- [ ] Otra 🆔 bbbbb\n")
	if err := s.Reload(); err != nil {
		t.Fatal(err)
	}
	if done, err := s.Toggle("aaaaa", "Hice rutina B"); err != nil || !done {
		t.Fatalf("%v %v", done, err)
	}
	comprobar := func(donde string) {
		t.Helper()
		pend := tarea(t, s, "aaaaa")
		if pend.Done || len(pend.Notes) != 1 || pend.ClosingComment() != "" {
			t.Errorf("%s: la pendiente debe conservar solo sus notas: %+v", donde, pend.Notes)
		}
		hs := hechas(s)
		if len(hs) != 1 {
			t.Fatalf("%s: hechas = %d", donde, len(hs))
		}
		h := hs[0]
		if h.Text != "Gym" || h.Indent != "  " || h.ClosingComment() != "Hice rutina B" || len(h.Notes) != 1 {
			t.Errorf("%s: ocurrencia: indent=%q notas=%+v", donde, h.Indent, h.Notes)
		}
		if tarea(t, s, "bbbbb").Done {
			t.Errorf("%s: la otra tarea no debe cambiar", donde)
		}
	}
	comprobar("memoria")
	content := read(t, filepath.Join(s.dir, "Inbox.md"))
	hoy := core.Today().String()
	// La línea hecha (con su sangría) seguida de su nota, y antes de «Otra».
	i := strings.Index(content, "  - [x] Gym")
	j := strings.Index(content, "      - "+hoy+": ✓ Hice rutina B\n")
	k := strings.Index(content, "- [ ] Otra")
	if i < 0 || j < i || k < j {
		t.Errorf("disco:\n%s", content)
	}
	if err := s.Reload(); err != nil {
		t.Fatal(err)
	}
	comprobar("tras Reload")
	// Y el archivo no cambia al recargar (ida y vuelta estable).
	if after := read(t, filepath.Join(s.dir, "Inbox.md")); after != content {
		t.Errorf("el archivo cambió al recargar:\n%s\n---\n%s", content, after)
	}
}

func TestArchivosConComentarioNuncaReabre(t *testing.T) {
	s := tempStore(t)
	id, _ := s.Add(core.NewTask("Enviar informe"), core.Inbox)
	if _, err := s.Toggle(id, ""); err != nil {
		t.Fatal(err)
	}
	// Ya hecha (p. ej. por otro dispositivo): con comentario solo añade la nota.
	done, err := s.Toggle(id, "Lo mandé por correo")
	if err != nil || !done {
		t.Fatalf("%v %v", done, err)
	}
	tk := tarea(t, s, id)
	if !tk.Done || tk.ClosingComment() != "Lo mandé por correo" || tk.DoneDate == nil {
		t.Errorf("%+v", tk)
	}
	// Otro comentario: la última nota de cierre manda y sigue hecha.
	if done, _ := s.Toggle(id, "Corrección: era el de ayer"); !done {
		t.Error("debía seguir hecha")
	}
	if err := s.Reload(); err != nil {
		t.Fatal(err)
	}
	if tk := tarea(t, s, id); !tk.Done || len(tk.Notes) != 2 || tk.ClosingComment() != "Corrección: era el de ayer" {
		t.Errorf("%+v", tk.Notes)
	}
	// Sin comentario sí reabre, como siempre.
	if done, _ := s.Toggle(id, ""); done {
		t.Error("sin comentario debía reabrir")
	}
}

func TestArchivosDeshacerCierre(t *testing.T) {
	for _, recurrente := range []bool{false, true} {
		s := tempStore(t)
		tk := core.NewTask("Gym")
		if recurrente {
			tk.Recurrence, _ = core.ParseObsidian("every day")
			tk.Due = core.Today().Ptr()
		}
		id, _ := s.Add(tk, core.Inbox)
		antes := read(t, filepath.Join(s.dir, "Inbox.md"))
		before, _ := s.Snapshot()
		if _, err := s.Toggle(id, "hecho"); err != nil {
			t.Fatal(err)
		}
		after, _ := s.Snapshot()
		if read(t, filepath.Join(s.dir, "Inbox.md")) == antes {
			t.Fatal("el cierre debía cambiar el archivo")
		}
		skipped, err := s.Undo(before, after)
		if err != nil || skipped != 0 {
			t.Fatalf("recurrente=%v: skipped=%d err=%v", recurrente, skipped, err)
		}
		if got := read(t, filepath.Join(s.dir, "Inbox.md")); got != antes {
			t.Errorf("recurrente=%v: no volvió al estado anterior:\n%s", recurrente, got)
		}
		if tk := tarea(t, s, id); tk.Done || len(tk.Notes) != 0 || len(hechas(s)) != 0 {
			t.Errorf("recurrente=%v: %+v", recurrente, tk)
		}
	}
}

func TestArchivosBatchEsDirecto(t *testing.T) {
	s := tempStore(t)
	a, _ := s.Add(core.NewTask("A"), core.Inbox)
	b, _ := s.Add(core.NewTask("B"), core.Inbox)
	err := s.Batch(func() error {
		if _, err := s.Toggle(a, "uno"); err != nil {
			return err
		}
		_, err := s.Toggle(b, "dos")
		return err
	})
	if err != nil || tarea(t, s, a).ClosingComment() != "uno" || tarea(t, s, b).ClosingComment() != "dos" {
		t.Errorf("err=%v", err)
	}
}

func TestDemoTieneCierre(t *testing.T) {
	s := tempStore(t)
	if err := SeedDemo(s, core.Today()); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, tk := range hechas(s) {
		if tk.ClosingComment() != "" {
			n++
		}
	}
	if n == 0 {
		t.Error("la demo debía incluir una tarea hecha con comentario de cierre")
	}
}

// ---------- remoto ----------

// contador cuenta las peticiones por «MÉTODO ruta».
type contador struct {
	mu sync.Mutex
	n  map[string]int
}

func (c *contador) add(k string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.n == nil {
		c.n = map[string]int{}
	}
	c.n[k]++
}

func (c *contador) get(k string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n[k]
}

func (c *contador) reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.n = map[string]int{}
}

// remotoContado levanta un servidor real; antiguo simula uno sin «comment» en /done
// (descarta el cuerpo, como hacía antes: alterna y no guarda comentario).
func remotoContado(t *testing.T, antiguo bool) (*RemoteStore, *Client, *contador) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	db, err := server.Open(t.TempDir() + "/t.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	inner := server.New(db, server.Config{APIToken: tokenPrueba, MCPSecret: "secretosecretosecreto", TZOffsetMinutes: -360})
	c := &contador{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.add(r.Method + " " + r.URL.Path)
		if antiguo && r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/done") {
			r.Body = http.NoBody
			r.ContentLength = 0
		}
		inner.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	cfg := Server{URL: srv.URL, Token: tokenPrueba}
	r, err := OpenRemote(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return r, NewClient(cfg), c
}

func TestRemotoCierreSimpleYRecurrente(t *testing.T) {
	for _, antiguo := range []bool{false, true} {
		r, _, _ := remotoContado(t, antiguo)
		simple, _ := r.Add(core.NewTask("Pagar luz"), core.Inbox)
		rec := core.NewTask("Gym")
		rec.Recurrence, _ = core.ParseObsidian("every day")
		rec.Due = core.Today().Ptr()
		recID, _ := r.Add(rec, core.Inbox)

		if done, err := r.Toggle(simple, "Pagado en línea"); err != nil || !done {
			t.Fatalf("antiguo=%v: %v %v", antiguo, done, err)
		}
		if tk := tarea(t, r, simple); !tk.Done || tk.ClosingComment() != "Pagado en línea" || len(tk.Notes) != 1 {
			t.Errorf("antiguo=%v simple: %+v", antiguo, tk.Notes)
		}
		if done, err := r.Toggle(recID, "Rutina B"); err != nil || !done {
			t.Fatalf("antiguo=%v: %v %v", antiguo, done, err)
		}
		pend := tarea(t, r, recID)
		hs := 0
		for _, h := range hechas(r) {
			if h.Text == "Gym" {
				hs++
				if h.ClosingComment() != "Rutina B" || len(h.Notes) != 1 {
					t.Errorf("antiguo=%v ocurrencia: %+v", antiguo, h.Notes)
				}
			}
		}
		if hs != 1 || pend.Done || len(pend.Notes) != 0 {
			t.Errorf("antiguo=%v: hechas=%d pendiente=%+v", antiguo, hs, pend)
		}
	}
}

func TestRemotoServidorAntiguoNoReabreYaHecha(t *testing.T) {
	r, _, c := remotoContado(t, true)
	id, _ := r.Add(core.NewTask("Enviar informe"), core.Inbox)
	if _, err := r.Toggle(id, ""); err != nil { // sin comentario: el servidor alterna
		t.Fatal(err)
	}
	c.reset()
	done, err := r.Toggle(id, "Ya estaba enviado")
	if err != nil || !done {
		t.Fatalf("%v %v", done, err)
	}
	if n := c.get("POST /api/tasks/" + id + "/done"); n != 0 {
		t.Errorf("no debía llamar a /done (un servidor antiguo reabriría): %d", n)
	}
	if tk := tarea(t, r, id); !tk.Done || tk.ClosingComment() != "Ya estaba enviado" {
		t.Errorf("%+v", tk)
	}
}

func TestRemotoConComentarioNuncaReabre(t *testing.T) {
	r, _, _ := remotoContado(t, false)
	id, _ := r.Add(core.NewTask("Enviar informe"), core.Inbox)
	_, _ = r.Toggle(id, "")
	done, err := r.Toggle(id, "Comentario tardío")
	if err != nil || !done || !tarea(t, r, id).Done || tarea(t, r, id).ClosingComment() != "Comentario tardío" {
		t.Fatalf("done=%v err=%v %+v", done, err, tarea(t, r, id))
	}
	// Carrera: otro dispositivo la cierra después de nuestra última lectura. El
	// servidor nuevo recibe el comentario y tampoco reabre.
	id2, _ := r.Add(core.NewTask("Otra"), core.Inbox)
	other := NewClient(Server{URL: r.client.URL(), Token: tokenPrueba})
	if _, err := other.Post("tasks/"+id2+"/done", nil); err != nil {
		t.Fatal(err)
	}
	r.hold = true // simula memoria desactualizada: no ve que ya está hecha
	done, err = r.Toggle(id2, "Gracias")
	r.hold = false
	if err != nil || !done {
		t.Fatalf("%v %v", done, err)
	}
	_ = r.Reload()
	if tk := tarea(t, r, id2); !tk.Done || tk.ClosingComment() != "Gracias" {
		t.Errorf("%+v", tk)
	}
}

func TestRemotoSinComentarioEnviaCuerpoNil(t *testing.T) {
	var cuerpos []string
	var mu sync.Mutex
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	db, _ := server.Open(t.TempDir() + "/t.db")
	t.Cleanup(func() { db.Close() })
	inner := server.New(db, server.Config{APIToken: tokenPrueba, TZOffsetMinutes: -360})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/done") {
			b := make([]byte, 100)
			n, _ := r.Body.Read(b)
			mu.Lock()
			cuerpos = append(cuerpos, string(b[:n]))
			mu.Unlock()
			r.Body = http.NoBody
		}
		inner.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	r, err := OpenRemote(Server{URL: srv.URL, Token: tokenPrueba})
	if err != nil {
		t.Fatal(err)
	}
	a, _ := r.Add(core.NewTask("A"), core.Inbox)
	b, _ := r.Add(core.NewTask("B"), core.Inbox)
	_, _ = r.Toggle(a, "")
	_, _ = r.Toggle(b, " \n ")
	if len(cuerpos) != 2 || cuerpos[0] != "" || cuerpos[1] != "" {
		t.Errorf("sin comentario no debe enviar cuerpo: %q", cuerpos)
	}
}

func TestRemotoDeshacerCierre(t *testing.T) {
	for _, antiguo := range []bool{false, true} {
		for _, recurrente := range []bool{false, true} {
			r, _, _ := remotoContado(t, antiguo)
			tk := core.NewTask("Gym")
			if recurrente {
				tk.Recurrence, _ = core.ParseObsidian("every day")
				tk.Due = core.Today().Ptr()
			}
			id, _ := r.Add(tk, core.Inbox)
			before, _ := r.Snapshot()
			if _, err := r.Toggle(id, "hecho"); err != nil {
				t.Fatal(err)
			}
			after, _ := r.Snapshot()
			skipped, err := r.Undo(before, after)
			if err != nil || skipped != 0 {
				t.Fatalf("antiguo=%v rec=%v: skipped=%d err=%v", antiguo, recurrente, skipped, err)
			}
			if got := tarea(t, r, id); got.Done || len(got.Notes) != 0 || len(hechas(r)) != 0 || len(r.Tasks()) != 1 {
				t.Errorf("antiguo=%v rec=%v: %+v tareas=%d", antiguo, recurrente, got, len(r.Tasks()))
			}
		}
	}
}

func TestRemotoBatchCuentaPeticiones(t *testing.T) {
	r, _, c := remotoContado(t, false)
	var ids []string
	for _, n := range []string{"Uno", "Dos", "Tres", "Cuatro"} {
		id, _ := r.Add(core.NewTask(n), core.Inbox)
		ids = append(ids, id)
	}
	c.reset()
	err := r.Batch(func() error {
		for i, id := range ids {
			p := 1 + i%3
			if err := r.Update(id, func(t *core.Task) { t.Priority = p }); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if g := c.get("GET /api/export"); g != 2 {
		t.Errorf("descargas = %d, quería 2", g)
	}
	total := 0
	for k, v := range c.n {
		if strings.HasPrefix(k, "PUT ") {
			total += v
		}
	}
	if total != len(ids) {
		t.Errorf("escrituras = %d, quería %d: %v", total, len(ids), c.n)
	}
	for i, id := range ids {
		if got := tarea(t, r, id).Priority; got != 1+i%3 {
			t.Errorf("%s: prioridad %d", id, got)
		}
	}
	if r.hold {
		t.Error("hold debía quedar apagado")
	}
}

func TestRemotoBatchMismaTareaDosVeces(t *testing.T) {
	r, _, c := remotoContado(t, false)
	id, _ := r.Add(core.NewTask("Base"), core.Inbox)
	c.reset()
	err := r.Batch(func() error {
		if err := r.Update(id, func(t *core.Task) { t.Text = "Cambiada"; t.Priority = 2 }); err != nil {
			return err
		}
		// El segundo cambio parte de lo que dejó el primero, no de la copia vieja.
		if err := r.Update(id, func(t *core.Task) { t.Description = "detalle"; t.Labels = append(t.Labels, "x") }); err != nil {
			return err
		}
		if err := r.AddNote(id, "seguimiento"); err != nil {
			return err
		}
		if err := r.EditNote(id, 1, "seguimiento editado"); err != nil {
			return err
		}
		if _, err := r.Toggle(id, "Cerrada"); err != nil {
			return err
		}
		// Con comentario sobre una ya hecha: solo otra nota, sin reabrir.
		if done, err := r.Toggle(id, "Una aclaración"); err != nil || !done {
			return err
		}
		return r.Update(id, func(t *core.Task) { t.Priority = 3 })
	})
	if err != nil {
		t.Fatal(err)
	}
	tk := tarea(t, r, id)
	if tk.Text != "Cambiada" || tk.Priority != 3 || tk.Description != "detalle" || len(tk.Labels) != 1 || !tk.Done {
		t.Errorf("estado final: %+v", tk)
	}
	got := strings.Join(notasTexto(tk), "|")
	if got != "seguimiento editado|✓ Cerrada|✓ Una aclaración" {
		t.Errorf("notas: %s", got)
	}
	if g := c.get("GET /api/export"); g != 2 {
		t.Errorf("descargas = %d", g)
	}
}

func TestRemotoBatchOtrasOperaciones(t *testing.T) {
	r, _, c := remotoContado(t, false)
	rec := core.NewTask("Gym")
	rec.Recurrence, _ = core.ParseObsidian("every day")
	rec.Due = core.Today().Ptr()
	a, _ := r.Add(rec, core.Inbox)
	b, _ := r.Add(core.NewTask("Borrar"), core.Inbox)
	c.reset()
	var nuevo string
	err := r.Batch(func() error {
		if _, err := r.Toggle(a, "ok"); err != nil {
			return err
		}
		if err := r.Delete(b); err != nil {
			return err
		}
		id, err := r.Add(core.NewTask("Nueva"), "Proyecto Nuevo")
		nuevo = id
		if err != nil {
			return err
		}
		return r.Update(id, func(t *core.Task) { t.Priority = 1 })
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Find(b); ok {
		t.Error("B debía borrarse")
	}
	if tk := tarea(t, r, nuevo); tk.Priority != 1 || tk.Project != "Proyecto Nuevo" {
		t.Errorf("%+v", tk)
	}
	if len(hechas(r)) != 1 {
		t.Errorf("hechas = %d", len(hechas(r)))
	}
	// Add hace su propia lectura al empezar; dentro del lote es no-op.
	if g := c.get("GET /api/export"); g != 2 {
		t.Errorf("descargas = %d", g)
	}
}

func TestRemotoBatchErrorAMedias(t *testing.T) {
	r, _, c := remotoContado(t, false)
	a, _ := r.Add(core.NewTask("A"), core.Inbox)
	b, _ := r.Add(core.NewTask("B"), core.Inbox)
	c.reset()
	err := r.Batch(func() error {
		if err := r.Update(a, func(t *core.Task) { t.Priority = 1 }); err != nil {
			return err
		}
		if err := r.Update("noexiste", func(t *core.Task) {}); err != nil {
			return err
		}
		return r.Update(b, func(t *core.Task) { t.Priority = 1 })
	})
	if err == nil || !strings.Contains(err.Error(), "noexiste") {
		t.Fatalf("debía devolver el error de f: %v", err)
	}
	if r.hold {
		t.Error("hold debía quedar apagado tras el error")
	}
	if g := c.get("GET /api/export"); g != 2 {
		t.Errorf("también con error hay descarga final: %d", g)
	}
	if tarea(t, r, a).Priority != 1 || tarea(t, r, b).Priority == 1 {
		t.Error("lo hecho antes del error se queda; lo posterior no se ejecuta")
	}
	// Un cambio ajeno durante el lote se ve tras él (descarga final real).
	if err := r.Update(a, func(t *core.Task) { t.Priority = 2 }); err != nil {
		t.Fatal(err)
	}
}

func TestRemotoBatchPanicRestauraHold(t *testing.T) {
	r, _, _ := remotoContado(t, false)
	func() {
		defer func() {
			if recover() == nil {
				t.Error("debía propagarse el pánico")
			}
		}()
		_ = r.Batch(func() error { panic("fallo") })
	}()
	if r.hold {
		t.Error("hold debía restaurarse tras el pánico")
	}
	if _, err := r.Add(core.NewTask("Sigue funcionando"), core.Inbox); err != nil {
		t.Fatal(err)
	}
}

func TestRemotoBatchAnidadoYErrorDeDescarga(t *testing.T) {
	r, _, _ := remotoContado(t, false)
	id, _ := r.Add(core.NewTask("A"), core.Inbox)
	err := r.Batch(func() error {
		return r.Batch(func() error { return r.Update(id, func(t *core.Task) { t.Priority = 1 }) })
	})
	if err != nil || r.hold || tarea(t, r, id).Priority != 1 {
		t.Errorf("anidado: err=%v hold=%v", err, r.hold)
	}
	// Sin servidor: el Reload inicial falla y f no se ejecuta.
	r.client = NewClient(Server{URL: "http://127.0.0.1:1", Token: "x"})
	ejecutada := false
	if err := r.Batch(func() error { ejecutada = true; return nil }); err == nil || ejecutada {
		t.Errorf("err=%v ejecutada=%v", err, ejecutada)
	}
}
