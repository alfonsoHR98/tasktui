package store

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alfonsoHR98/tasktui/internal/core"
)

// remotoFalso abre un RemoteStore contra un handler HTTP falso (sin servidor real).
func remotoFalso(t *testing.T, h http.Handler) (*RemoteStore, *httptest.Server) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &RemoteStore{client: NewClient(Server{URL: srv.URL, Token: "tok"}), cache: t.TempDir() + "/c.json"}, srv
}

func rapido(t *testing.T) {
	t.Helper()
	a, b, c := liveBackoffMin, liveBackoffMax, liveIdle
	liveBackoffMin, liveBackoffMax, liveIdle = 10*time.Millisecond, 40*time.Millisecond, time.Second
	t.Cleanup(func() { liveBackoffMin, liveBackoffMax, liveIdle = a, b, c })
}

func espera(t *testing.T, l *Live, cond func() bool, qué string) {
	t.Helper()
	dl := time.After(3 * time.Second)
	for !cond() {
		select {
		case _, ok := <-l.C:
			if !ok && !cond() {
				t.Fatalf("la escucha terminó antes de: %s", qué)
			}
		case <-dl:
			t.Fatalf("tiempo agotado esperando: %s", qué)
		}
	}
}

// sseFalso envía los eventos que se le pasan por el canal y cierra al cerrarse.
func sseFalso(auth *atomic.Value, conexiones *atomic.Int32, evs chan string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/events" {
			http.NotFound(w, r)
			return
		}
		auth.Store(r.Header.Get("Authorization"))
		conexiones.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		fl := w.(http.Flusher)
		fl.Flush()
		for {
			select {
			case <-r.Context().Done():
				return
			case e, ok := <-evs:
				if !ok {
					return
				}
				fmt.Fprint(w, e)
				fl.Flush()
			}
		}
	})
}

func TestWatcherHelloYChange(t *testing.T) {
	rapido(t)
	var auth atomic.Value
	var n atomic.Int32
	evs := make(chan string, 8)
	r, _ := remotoFalso(t, sseFalso(&auth, &n, evs))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var w Watcher = r
	l := w.Watch(ctx)

	evs <- ": ping\n\n" + "event: hello\ndata: {\"rev\":3}\n\n"
	espera(t, l, func() bool { return l.Connected() && l.Changes() == 1 }, "hello")
	if auth.Load() != "Bearer tok" {
		t.Errorf("cabecera Authorization: %v", auth.Load())
	}
	evs <- "event: change\r\ndata: {\"rev\":4}\r\n\r\n"
	espera(t, l, func() bool { return l.Changes() == 2 }, "change")
	// Latidos y eventos desconocidos no cuentan.
	evs <- ": ping\n\nevent: otro\ndata: x\n\n"
	time.Sleep(50 * time.Millisecond)
	if l.Changes() != 2 {
		t.Errorf("solo hello y change deben contar: %d", l.Changes())
	}
	cancel()
	espera(t, l, l.Stopped, "cierre")
	if l.Connected() {
		t.Error("tras cancelar no debe estar conectado")
	}
}

func TestWatcherSeñalesCoalescidas(t *testing.T) {
	l := NewLive()
	for i := 0; i < 5; i++ {
		l.Notify() // no debe bloquear aunque nadie lea
	}
	if l.Changes() != 5 || len(l.C) != 1 {
		t.Errorf("cambios %d, señales pendientes %d", l.Changes(), len(l.C))
	}
}

func TestWatcher404NoReintenta(t *testing.T) {
	rapido(t)
	var hits atomic.Int32
	r, _ := remotoFalso(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		http.NotFound(w, nil)
	}))
	l := r.Watch(context.Background())
	espera(t, l, l.Stopped, "parada por 404")
	time.Sleep(150 * time.Millisecond) // con reintentos habría varios más
	if hits.Load() != 1 || l.Connected() || l.Changes() != 0 {
		t.Errorf("intentos %d, conectado %v", hits.Load(), l.Connected())
	}
}

func TestWatcherReconectaTrasCierre(t *testing.T) {
	rapido(t)
	var n atomic.Int32
	cierra := make(chan struct{})
	r, _ := remotoFalso(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		k := n.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: hello\ndata: {}\n\n")
		w.(http.Flusher).Flush()
		if k == 1 {
			return // el servidor corta la primera conexión
		}
		<-cierra
	}))
	defer close(cierra)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	l := r.Watch(ctx)
	espera(t, l, func() bool { return n.Load() >= 2 && l.Changes() >= 2 && l.Connected() }, "reconexión")
}

func TestWatcherReconectaSiServidorCaeYVuelve(t *testing.T) {
	rapido(t)
	var up atomic.Bool
	up.Store(true)
	var hello atomic.Int32
	r, srv := remotoFalso(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !up.Load() {
			http.Error(w, "caído", 503)
			return
		}
		hello.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: hello\ndata: {}\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	l := r.Watch(t.Context())
	espera(t, l, l.Connected, "conexión inicial")
	up.Store(false)
	srv.CloseClientConnections()
	espera(t, l, func() bool { return !l.Connected() }, "caída")
	if l.Stopped() {
		t.Fatal("un 503 no debe parar la escucha")
	}
	up.Store(true)
	espera(t, l, l.Connected, "vuelta")
}

func TestWatcherInactividadReconecta(t *testing.T) {
	rapido(t)
	liveIdle = 80 * time.Millisecond
	var n atomic.Int32
	r, _ := remotoFalso(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		fmt.Fprint(w, "event: hello\ndata: {}\n\n") // y se queda mudo
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	l := r.Watch(t.Context())
	espera(t, l, func() bool { return n.Load() >= 2 }, "reconexión por silencio")
}

// ---------- notas contra un servidor falso ----------

func TestRemotoEditarYBorrarNota(t *testing.T) {
	var mu sync.Mutex
	notas := []string{"uno", "dos", "tres"}
	var llamadas []string
	r, _ := remotoFalso(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if req.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(401)
			return
		}
		llamadas = append(llamadas, req.Method+" "+req.URL.Path)
		dto := func() core.TaskDTO {
			id := "abcde"
			d := core.TaskDTO{ID: &id, Text: "T", Project: "Inbox", Priority: 4, Notes: []core.NoteDTO{}}
			for _, n := range notas {
				d.Notes = append(d.Notes, core.NoteDTO{Text: n})
			}
			return d
		}
		switch {
		case req.URL.Path == "/api/export":
			json.NewEncoder(w).Encode(Export{Projects: []string{"Inbox"}, Tasks: []core.TaskDTO{dto()}})
		case req.Method == "PATCH" && req.URL.Path == "/api/tasks/abcde/notes/2":
			var b struct{ Text string }
			json.NewDecoder(req.Body).Decode(&b)
			notas[1] = b.Text
			json.NewEncoder(w).Encode(dto())
		case req.Method == "DELETE" && req.URL.Path == "/api/tasks/abcde/notes/1":
			notas = notas[1:]
			json.NewEncoder(w).Encode(dto())
		default:
			w.WriteHeader(404)
			fmt.Fprint(w, `{"error":"No existe la nota"}`)
		}
	}))
	if err := r.Reload(); err != nil {
		t.Fatal(err)
	}
	if err := r.EditNote("abcde", 2, "DOS"); err != nil {
		t.Fatal(err)
	}
	if got := r.TaskAt(Pos{0, 0}).Notes[1].Text; got != "DOS" {
		t.Errorf("tras editar: %q", got)
	}
	if err := r.DeleteNote("abcde", 1); err != nil {
		t.Fatal(err)
	}
	if got := r.TaskAt(Pos{0, 0}).Notes; len(got) != 2 || got[0].Text != "DOS" {
		t.Errorf("tras borrar: %+v", got)
	}
	if err := r.DeleteNote("abcde", 9); err == nil {
		t.Error("una nota inexistente debe fallar")
	}
	if err := r.EditNote("abcde", 1, "  "); err == nil {
		t.Error("un texto vacío debe fallar sin llamar al servidor")
	}
	if err := r.EditNote("abcde", 0, "x"); err == nil {
		t.Error("n=0 debe fallar")
	}
}
