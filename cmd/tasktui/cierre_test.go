package main

import (
	"io"
	"os"
	"strings"
	"testing"

	"github.com/alfonsoHR98/tasktui/internal/core"
	"github.com/alfonsoHR98/tasktui/internal/store"
)

// carpetaLocal deja la CLI en modo local sobre una carpeta temporal (nunca el
// servidor ni las tareas reales).
func carpetaLocal(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("TASKTUI_SERVER", "")
	t.Setenv("TASKTUI_TOKEN", "")
	t.Setenv("TASKTUI_DIR", dir)
	return dir
}

// salida ejecuta la CLI y devuelve lo que imprimió en stdout.
func salida(t *testing.T, args ...string) (string, error) {
	t.Helper()
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	err := ejecutar(args...)
	w.Close()
	os.Stdout = old
	b, _ := io.ReadAll(r)
	return string(b), err
}

func idDe(t *testing.T, dir, texto string) string {
	t.Helper()
	s, err := store.OpenFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range s.Tasks() {
		if e.Task.Text == texto && e.Task.ID != nil {
			return *e.Task.ID
		}
	}
	t.Fatalf("no encontré %q", texto)
	return ""
}

func TestCLIDoneConMensaje(t *testing.T) {
	dir := carpetaLocal(t)
	for _, tx := range []string{"Uno", "Dos", "Tres"} {
		if _, err := salida(t, "add", tx); err != nil {
			t.Fatal(err)
		}
	}
	a, b := idDe(t, dir, "Uno"), idDe(t, dir, "Dos")
	out, err := salida(t, "done", a, b, "-m", "Resuelto con Ana")
	if err != nil || strings.Count(out, "✓ completada") != 2 {
		t.Fatalf("%q %v", out, err)
	}
	s, _ := store.OpenFiles(dir)
	for _, e := range s.Tasks() {
		switch e.Task.Text {
		case "Uno", "Dos":
			if !e.Task.Done || e.Task.ClosingComment() != "Resuelto con Ana" {
				t.Errorf("%s: %+v", e.Task.Text, e.Task.Notes)
			}
		case "Tres":
			if e.Task.Done {
				t.Error("Tres no debía cerrarse")
			}
		}
	}
	// Con -m nunca reabre.
	if out, err := salida(t, "done", a, "--message", "Otra cosa"); err != nil || !strings.Contains(out, "✓ completada") {
		t.Errorf("%q %v", out, err)
	}
	// Sin -m reabre.
	if out, _ := salida(t, "done", a); !strings.Contains(out, "reabierta") {
		t.Errorf("sin -m debía reabrir: %q", out)
	}
}

func TestCLIListLogYLog(t *testing.T) {
	dir := carpetaLocal(t)
	salida(t, "add", "Enviar factura +Finanzas")
	salida(t, "add", "Pendiente +Finanzas")
	salida(t, "add", "Sin comentario")
	salida(t, "done", idDe(t, dir, "Enviar factura"), "-m", "Enviada por correo")
	salida(t, "done", idDe(t, dir, "Sin comentario"))

	out, err := salida(t, "list", "log")
	if err != nil || !strings.Contains(out, "Registro") && !strings.Contains(out, "hoy") {
		t.Fatalf("%q %v", out, err)
	}
	if !strings.Contains(out, "Enviar factura — Enviada por correo") || strings.Contains(out, "Pendiente") || !strings.Contains(out, "Sin comentario") {
		t.Errorf("list log:\n%s", out)
	}
	if strings.Contains(out, "Sin comentario —") {
		t.Errorf("sin comentario no lleva «—»:\n%s", out)
	}
	if _, err := salida(t, "list", "nada"); err == nil || !strings.Contains(err.Error(), "log") {
		t.Errorf("el error debe listar la vista log: %v", err)
	}

	out, err = salida(t, "log")
	if err != nil || !strings.Contains(out, "# Hecho · "+core.Today().String()) || !strings.Contains(out, "## Finanzas") ||
		!strings.Contains(out, "- Enviar factura — Enviada por correo (") || !strings.Contains(out, "Total: 2 tareas") {
		t.Errorf("log:\n%s", out)
	}
	out, _ = salida(t, "log", "--project", "finanzas", "--week")
	if !strings.Contains(out, "Total: 1 tarea\n") || strings.Contains(out, "Sin comentario") {
		t.Errorf("log --project:\n%s", out)
	}
	out, err = salida(t, "log", "--month", "--json")
	if err != nil || !strings.Contains(out, `"total": 2`) || !strings.Contains(out, `"comment": "Enviada por correo"`) {
		t.Errorf("log --json:\n%s", out)
	}
	out, _ = salida(t, "log", "--from", "2020-01-01", "--to", "2020-01-02")
	if !strings.Contains(out, "No hay tareas hechas") {
		t.Errorf("vacío:\n%s", out)
	}
}

func TestCLILogErrores(t *testing.T) {
	carpetaLocal(t)
	casos := [][]string{
		{"log", "--week", "--month"},
		{"log", "--week", "--from", "2026-12-01"},
		{"log", "--month", "--to", "2026-12-01"},
		{"log", "--from", "mañana"},
		{"log", "--to", "2026-02-31"},
		{"log", "--from", "2026-12-10", "--to", "2026-12-01"},
		{"log", "--project", "NoExiste"},
	}
	for _, args := range casos {
		if _, err := salida(t, args...); err == nil || err.Error() == "" {
			t.Errorf("%v: debía fallar", args)
		}
	}
	if _, err := salida(t, "log", "--project", "NoExiste"); !strings.Contains(err.Error(), "No existe el proyecto") {
		t.Errorf("mensaje: %v", err)
	}
}
