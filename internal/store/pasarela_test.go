package store

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func servidor530(t *testing.T, code int) Server {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "error code: 1033", code)
	}))
	t.Cleanup(srv.Close)
	return Server{URL: srv.URL, Token: "tok"}
}

func TestPasarelaEsNetError(t *testing.T) {
	for _, code := range []int{502, 503, 504, 520, 530} {
		s := servidor530(t, code)
		_, err := NewClient(s).Get("tasks")
		var ne *NetError
		if !errors.As(err, &ne) || !strings.Contains(err.Error(), "no responde") {
			t.Fatalf("HTTP %d: se esperaba NetError, llegó %v", code, err)
		}
	}
}

func TestPasarelaConErrorJSONPropioNoEsNetError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(503)
		w.Write([]byte(`{"error":"Demasiadas conexiones"}`))
	}))
	defer srv.Close()
	_, err := NewClient(Server{URL: srv.URL}).Get("x")
	var ne *NetError
	if err == nil || errors.As(err, &ne) || err.Error() != "Demasiadas conexiones" {
		t.Fatalf("inesperado: %v", err)
	}
}

func TestOpenRemote530ConCacheAbreOffline(t *testing.T) {
	s := servidor530(t, 530)
	c := cachePath(s.URL)
	os.MkdirAll(filepath.Dir(c), 0o755)
	os.WriteFile(c, []byte(`{"projects":["A"],"tasks":[]}`), 0o644)
	r, err := OpenRemote(s)
	if err != nil || !r.Offline {
		t.Fatalf("err=%v offline=%v", err, r != nil && r.Offline)
	}
}

func TestOpenRemote530SinCacheDaError(t *testing.T) {
	s := servidor530(t, 530)
	if _, err := OpenRemote(s); err == nil || !strings.Contains(err.Error(), "530") {
		t.Fatalf("se esperaba error con 530: %v", err)
	}
}

func TestWatcherReintentaConPasarela530(t *testing.T) {
	rapido(t)
	var n atomic.Int32
	r, _ := remotoFalso(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		http.Error(w, "x", 530)
	}))
	l := r.Watch(t.Context())
	dl := time.Now().Add(3 * time.Second)
	for n.Load() < 3 {
		if time.Now().After(dl) {
			t.Fatal("no hubo reintentos")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if l.Stopped() {
		t.Fatal("un 530 no debe parar la escucha")
	}
}
