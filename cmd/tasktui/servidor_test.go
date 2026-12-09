package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/alfonsoHR98/tasktui/internal/server"
	"github.com/alfonsoHR98/tasktui/internal/store"
)

const (
	tokenPrueba  = "pruebapruebaprueba1"
	secretPrueba = "secretosecretosecreto"
)

func TestNormalizarURL(t *testing.T) {
	casos := []struct {
		in       string
		insecure bool
		want     string
		err      bool
	}{
		{"https://tareas.ejemplo.com/", false, "https://tareas.ejemplo.com", false},
		{"tareas.ejemplo.com", false, "https://tareas.ejemplo.com", false},
		{"  https://a.com///", false, "https://a.com", false},
		{"localhost:8787", false, "http://localhost:8787", false},
		{"http://127.0.0.1:8787/", false, "http://127.0.0.1:8787", false},
		{"http://[::1]:8787", false, "http://[::1]:8787", false},
		{"http://100.101.2.3:8787", false, "http://100.101.2.3:8787", false},
		{"http://mi-mac.tail1234.ts.net", false, "http://mi-mac.tail1234.ts.net", false},
		{"http://tareas.ejemplo.com", false, "", true},
		{"http://100.10.2.3", false, "", true}, // fuera de 100.64.0.0/10
		{"http://tareas.ejemplo.com", true, "http://tareas.ejemplo.com", false},
		{"ftp://x.com", false, "", true},
		{"", false, "", true},
	}
	for _, c := range casos {
		got, err := normalizeURL(c.in, c.insecure)
		if (err != nil) != c.err || got != c.want {
			t.Errorf("normalizeURL(%q, %v) = %q, %v; quería %q (error=%v)", c.in, c.insecure, got, err, c.want, c.err)
		}
	}
}

func TestMinorDiffiere(t *testing.T) {
	if minorDiffiere("0.3.1", "v0.3.9") || !minorDiffiere("0.3.1", "0.4.0") {
		t.Error("comparación de minor incorrecta")
	}
}

// servidorDePrueba levanta un servidor Go real; sinEventos simula uno antiguo.
func servidorDePrueba(t *testing.T, sinEventos bool) *httptest.Server {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("TASKTUI_SERVER", "")
	t.Setenv("TASKTUI_TOKEN", "")
	t.Setenv("TASKTUI_DIR", "")
	db, err := server.Open(t.TempDir() + "/t.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	var h http.Handler = server.New(db, server.Config{APIToken: tokenPrueba, MCPSecret: secretPrueba})
	if sinEventos {
		inner := h
		h = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/events" {
				http.NotFound(w, r)
				return
			}
			inner.ServeHTTP(w, r)
		})
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func ejecutar(args ...string) error {
	root := newRoot()
	root.SetArgs(args)
	return root.Execute()
}

func TestConnectOK(t *testing.T) {
	srv := servidorDePrueba(t, false)
	if err := ejecutar("server", "connect", srv.URL+"/", "--token", tokenPrueba); err != nil {
		t.Fatal(err)
	}
	s := store.LoadServer()
	if s == nil || s.URL != srv.URL || s.Token != tokenPrueba {
		t.Fatalf("servidor.toml mal guardado: %+v", s)
	}
	if st, _ := os.Stat(store.ServerPath()); st.Mode().Perm() != 0o600 {
		t.Errorf("permisos %v", st.Mode().Perm())
	}
	if m, _ := store.CurrentMode(); m.Server == nil {
		t.Error("debía quedar en modo remoto")
	}
}

func TestConnectTokenIncorrecto(t *testing.T) {
	srv := servidorDePrueba(t, false)
	err := ejecutar("server", "connect", srv.URL, "--token", "incorrectoincorrecto")
	if err == nil || !strings.Contains(err.Error(), "rechazó el token") {
		t.Fatalf("esperaba rechazo del token, obtuve %v", err)
	}
	if store.LoadServer() != nil {
		t.Error("no debe guardar nada con token inválido")
	}
}

func TestConnectNoEsTasktui(t *testing.T) {
	servidorDePrueba(t, false)
	otro := httptest.NewServer(http.NotFoundHandler())
	defer otro.Close()
	err := ejecutar("server", "connect", otro.URL, "--token", tokenPrueba)
	if err == nil || !strings.Contains(err.Error(), "No parece un servidor de tasktui") {
		t.Fatalf("obtuve %v", err)
	}
}

func TestConnectRechazaHTTP(t *testing.T) {
	servidorDePrueba(t, false)
	if err := ejecutar("server", "connect", "http://tareas.ejemplo.com", "--token", tokenPrueba); err == nil || !strings.Contains(err.Error(), "http://") {
		t.Fatalf("obtuve %v", err)
	}
}

func TestEventosEnVivo(t *testing.T) {
	nuevo := servidorDePrueba(t, false)
	if !probeEvents(store.Server{URL: nuevo.URL, Token: tokenPrueba}) {
		t.Error("el servidor nuevo debía anunciar eventos")
	}
	viejo := servidorDePrueba(t, true)
	if probeEvents(store.Server{URL: viejo.URL, Token: tokenPrueba}) {
		t.Error("servidor sin /api/events debía dar en vivo: no")
	}
	// y connect sigue funcionando contra el antiguo
	if err := ejecutar("server", "connect", viejo.URL, "--token", tokenPrueba); err != nil {
		t.Fatal(err)
	}
}

func busca(r *statusReport, nombre string) *statusCheck {
	for i := range r.Checks {
		if r.Checks[i].Name == nombre {
			return &r.Checks[i]
		}
	}
	return nil
}

func TestStatusRemoto(t *testing.T) {
	srv := servidorDePrueba(t, false)
	if err := store.SaveServer(store.Server{URL: srv.URL, Token: tokenPrueba}); err != nil {
		t.Fatal(err)
	}
	r, err := buildStatus(secretPrueba)
	if err != nil {
		t.Fatal(err)
	}
	if !r.OK || r.Mode != "remoto" {
		t.Fatalf("status no OK: %+v", r)
	}
	for _, n := range []string{"health", "token", "en vivo", "mcp"} {
		if c := busca(r, n); c == nil || !c.OK || c.Warn {
			t.Errorf("%s: %+v", n, c)
		}
	}
	if c := busca(r, "mcp"); !strings.Contains(c.Detail, "herramientas") || strings.Contains(c.Detail, "0 herramientas") {
		t.Errorf("mcp: %s", c.Detail)
	}
}

func TestStatusFallos(t *testing.T) {
	srv := servidorDePrueba(t, true)
	if err := store.SaveServer(store.Server{URL: srv.URL, Token: "malmalmalmalmalmal"}); err != nil {
		t.Fatal(err)
	}
	r, _ := buildStatus("")
	if r.OK || busca(r, "token").OK {
		t.Fatalf("token inválido debía fallar: %+v", r)
	}
	// token correcto, MCP con secreto malo y servidor antiguo: en vivo es solo aviso
	_ = store.SaveServer(store.Server{URL: srv.URL, Token: tokenPrueba})
	r, _ = buildStatus("incorrectoincorrecto")
	if c := busca(r, "en vivo"); c == nil || !c.Warn {
		t.Errorf("en vivo debía ser aviso: %+v", c)
	}
	if r.OK || busca(r, "mcp").OK {
		t.Error("MCP con secreto malo debía fallar")
	}
	// permisos
	_ = os.Chmod(store.ServerPath(), 0o644)
	r, _ = buildStatus("")
	if c := busca(r, "servidor.toml"); c == nil || !c.Warn {
		t.Errorf("debía avisar de permisos: %+v", c)
	}
}

func TestStatusLocal(t *testing.T) {
	servidorDePrueba(t, false)
	t.Setenv("TASKTUI_DIR", t.TempDir())
	r, err := buildStatus("")
	if err != nil || !r.OK || r.Mode != "local" {
		t.Fatalf("%+v %v", r, err)
	}
	if c := busca(r, "tareas"); c == nil || c.Detail != "0" {
		t.Errorf("tareas: %+v", c)
	}
}

func TestProbeHealthPasarela(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "error code: 1033", 530)
	}))
	defer srv.Close()
	_, _, err := probeHealth(srv.URL)
	if err == nil || !strings.Contains(err.Error(), "proxy/túnel no llega al servidor (HTTP 530)") {
		t.Fatalf("mensaje inesperado: %v", err)
	}
}
