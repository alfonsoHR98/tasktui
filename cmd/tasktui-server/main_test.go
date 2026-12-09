package main

import (
	"strings"
	"testing"
)

func TestBanner(t *testing.T) {
	s := banner("0.0.0.0:8787", "/data/tasktui.db", true, "https://tareas.ejemplo.com/")
	for _, want := range []string{"https://tareas.ejemplo.com/", "/mcp/••••", "tasktui server connect https://tareas.ejemplo.com", "/api/events"} {
		if !strings.Contains(s, want) {
			t.Errorf("falta %q en:\n%s", want, s)
		}
	}
	s = banner("0.0.0.0:8787", "x.db", false, "")
	if !strings.Contains(s, "define MCP_SECRET") || !strings.Contains(s, "http://0.0.0.0:8787") || strings.Contains(s, "Conectar") {
		t.Errorf("banner sin MCP ni URL pública:\n%s", s)
	}
}
