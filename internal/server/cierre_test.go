package server

import (
	"net/http"
	"strings"
	"testing"
)

func notasDe(v map[string]any) []string {
	var out []string
	ns, _ := v["notes"].([]any)
	for _, n := range ns {
		out = append(out, n.(map[string]any)["text"].(string))
	}
	return out
}

func TestHechaConComentario(t *testing.T) {
	srv := newTestServer(t)
	_, task := call(t, srv, "POST", "/api/tasks?today=2026-11-10", `{"text":"Pagar luz +Finanzas"}`)
	id := task["id"].(string)
	s, d := call(t, srv, "POST", "/api/tasks/"+id+"/done?today=2026-11-10", `{"comment":"  Pagado\nen línea "}`)
	tk := d["task"].(map[string]any)
	if s != 200 || d["completed"] != true || tk["done"] != true || strings.Join(notasDe(tk), "|") != "✓ Pagado en línea" {
		t.Fatalf("%d %v", s, d)
	}
	if fecha := tk["notes"].([]any)[0].(map[string]any)["date"]; fecha != "2026-11-10" {
		t.Errorf("fecha de la nota: %v", fecha)
	}
	// Con comentario nunca reabre, y responde completed: true con la tarea.
	s, d = call(t, srv, "POST", "/api/tasks/"+id+"/done?today=2026-11-11", `{"comentario":"Aclaración"}`)
	tk = d["task"].(map[string]any)
	if s != 200 || d["completed"] != true || tk["done"] != true || strings.Join(notasDe(tk), "|") != "✓ Pagado en línea|✓ Aclaración" {
		t.Fatalf("segunda vez: %d %v", s, d)
	}
	// Cuerpo vacío en una ya hecha: reabre, como siempre.
	_, d = call(t, srv, "POST", "/api/tasks/"+id+"/done", "")
	if d["completed"] != false || d["task"].(map[string]any)["done"] != false {
		t.Errorf("sin comentario debía reabrir: %v", d)
	}
}

func TestHechaCuerpoVacioNullEInvalido(t *testing.T) {
	srv := newTestServer(t)
	_, task := call(t, srv, "POST", "/api/tasks", `{"text":"A"}`)
	id := task["id"].(string)
	for _, body := range []string{"", "null", "  \n", "{}", `{"comment":""}`, `{"comment":"   "}`} {
		s, d := call(t, srv, "POST", "/api/tasks/"+id+"/done", body)
		if s != 200 || d["completed"] != true || len(notasDe(d["task"].(map[string]any))) != 0 {
			t.Errorf("cuerpo %q: %d %v", body, s, d)
		}
		call(t, srv, "POST", "/api/tasks/"+id+"/done", "") // reabre para la siguiente vuelta
	}
	for _, body := range []string{"{", "no es json", `"texto"`, `{"comment": 5}`} {
		if s, e := call(t, srv, "POST", "/api/tasks/"+id+"/done", body); s != 400 || e["error"] == nil {
			t.Errorf("cuerpo %q: debía ser 400: %d %v", body, s, e)
		}
	}
	if s, _ := call(t, srv, "POST", "/api/tasks/noexiste/done", `{"comment":"x"}`); s != 404 {
		t.Errorf("tarea inexistente: %d", s)
	}
}

func TestHechaRecurrenteConComentario(t *testing.T) {
	srv := newTestServer(t)
	_, task := call(t, srv, "POST", "/api/tasks?today=2026-11-10", `{"text":"Regar cada lunes"}`)
	_, d := call(t, srv, "POST", "/api/tasks/"+task["id"].(string)+"/done?today=2026-11-10", `{"comment":"Con agua de lluvia"}`)
	next, occ := d["task"].(map[string]any), d["occurrence"].(map[string]any)
	if len(notasDe(next)) != 0 || next["done"] != false || strings.Join(notasDe(occ), "|") != "✓ Con agua de lluvia" || occ["done"] != true {
		t.Errorf("next=%v occ=%v", next, occ)
	}
}

func TestVistaRegistroAPI(t *testing.T) {
	srv := newTestServer(t)
	for _, tx := range []string{"Uno", "Dos", "Tres"} {
		_, task := call(t, srv, "POST", "/api/tasks", `{"text":"`+tx+`"}`)
		fecha := map[string]string{"Uno": "2026-11-08", "Dos": "2026-11-09", "Tres": "2026-11-09"}[tx]
		call(t, srv, "POST", "/api/tasks/"+task["id"].(string)+"/done?today="+fecha, `{"comment":"ok `+tx+`"}`)
	}
	call(t, srv, "POST", "/api/tasks", `{"text":"Pendiente"}`)
	for _, v := range []string{"log", "registro", "hechas", "done"} {
		s, l := call(t, srv, "GET", "/api/tasks?view="+v+"&today=2026-11-10", "")
		if s != 200 || l["view"] != "Registro" {
			t.Fatalf("%s: %d %v", v, s, l)
		}
		groups := l["groups"].([]any)
		if len(groups) != 2 || groups[0].(map[string]any)["title"] != "lun 9 nov" || len(groups[0].(map[string]any)["tasks"].([]any)) != 2 {
			t.Errorf("%s: grupos %v", v, groups)
		}
	}
	_, l := call(t, srv, "GET", "/api/tasks?view=log&q=OK+uno", "")
	if g := l["groups"].([]any); len(g) != 1 {
		t.Errorf("búsqueda en notas: %v", g)
	}
	if s, e := call(t, srv, "GET", "/api/tasks?view=nada", ""); s != 400 || !strings.Contains(e["error"].(string), "log") {
		t.Errorf("el mensaje debe listar la vista log: %v", e)
	}
}

func TestLogAPI(t *testing.T) {
	srv := newTestServer(t)
	hecha := func(texto, proyecto, fecha, comentario string) {
		_, task := call(t, srv, "POST", "/api/tasks", `{"text":"`+texto+`","project":"`+proyecto+`"}`)
		body := ""
		if comentario != "" {
			body = `{"comment":"` + comentario + `"}`
		}
		call(t, srv, "POST", "/api/tasks/"+task["id"].(string)+"/done?today="+fecha, body)
	}
	hecha("Uno", "Casa", "2026-12-07", "")
	hecha("Dos", "Trabajo", "2026-12-08", "Enviado")
	hecha("Tres", "Trabajo", "2026-12-12", "fuera")

	s, r := call(t, srv, "GET", "/api/log?from=2026-12-07&to=2026-12-09", "")
	if s != 200 || r["from"] != "2026-12-07" || r["to"] != "2026-12-09" || r["total"] != float64(2) {
		t.Fatalf("%d %v", s, r)
	}
	ps := r["projects"].([]any)
	if len(ps) != 2 || ps[0].(map[string]any)["name"] != "Casa" {
		t.Errorf("proyectos: %v", ps)
	}
	tk := ps[1].(map[string]any)["tasks"].([]any)[0].(map[string]any)
	if tk["text"] != "Dos" || tk["comment"] != "Enviado" || tk["done_date"] != "2026-12-08" || tk["id"] == nil {
		t.Errorf("tarea: %v", tk)
	}
	if md, _ := r["markdown"].(string); !strings.Contains(md, "- Dos — Enviado (mar 8 dic)") || !strings.Contains(md, "# Hecho · 2026-12-07 → 2026-12-09") {
		t.Errorf("markdown: %v", r["markdown"])
	}
	// Filtro de proyecto (sin acentos ni mayúsculas) y vacío con listas [].
	_, r = call(t, srv, "GET", "/api/log?from=2026-12-01&to=2026-12-31&project=trabajo", "")
	if r["total"] != float64(2) || len(r["projects"].([]any)) != 1 {
		t.Errorf("filtro: %v", r)
	}
	_, r = call(t, srv, "GET", "/api/log?from=2026-01-01&to=2026-01-02", "")
	if ps, ok := r["projects"].([]any); !ok || len(ps) != 0 || r["total"] != float64(0) || !strings.Contains(r["markdown"].(string), "No hay tareas hechas") {
		t.Errorf("vacío: %v", r)
	}
	// Por defecto, hoy..hoy.
	if s, r := call(t, srv, "GET", "/api/log?today=2026-12-08", ""); s != 200 || r["from"] != "2026-12-08" || r["to"] != "2026-12-08" || r["total"] != float64(1) {
		t.Errorf("por defecto: %d %v", s, r)
	}
	// Solo from: hasta hoy.
	if _, r := call(t, srv, "GET", "/api/log?from=2026-12-08&today=2026-12-30", ""); r["to"] != "2026-12-30" || r["total"] != float64(2) {
		t.Errorf("solo from: %v", r)
	}
	for _, q := range []string{"from=ayer", "to=2026-13-01", "from=2026-12-10&to=2026-12-01", "project=NoExiste"} {
		if s, e := call(t, srv, "GET", "/api/log?"+q, ""); s != http.StatusBadRequest || e["error"] == nil {
			t.Errorf("%s: debía ser 400: %d %v", q, s, e)
		}
	}
	if s, _ := call(t, srv, "GET", "/api/log?from=2026-12-08&to=2026-12-09", ""); s != 200 {
		t.Error("rango válido")
	}
}

func TestMCPCompletarConComentarioYRegistro(t *testing.T) {
	srv := newTestServer(t)
	_, task := call(t, srv, "POST", "/api/tasks", `{"text":"Pagar"}`)
	id := task["id"].(string)
	respuesta := func(nombre, args string) string {
		resp, err := http.Post(srv.URL+"/mcp/secretosecretosecreto", "application/json",
			strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+nombre+`","arguments":`+args+`}}`))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b := new(strings.Builder)
		buf := make([]byte, 4096)
		for {
			n, e := resp.Body.Read(buf)
			b.Write(buf[:n])
			if e != nil {
				break
			}
		}
		return b.String()
	}
	if out := respuesta("complete_task", `{"id":"`+id+`","comment":"Pagado con tarjeta"}`); !strings.Contains(out, "✓ Pagado con tarjeta") || strings.Contains(out, "isError") {
		t.Errorf("complete_task: %s", out)
	}
	if out := respuesta("work_log", `{}`); !strings.Contains(out, "Pagado con tarjeta") || !strings.Contains(out, "markdown") {
		t.Errorf("work_log: %s", out)
	}
}
