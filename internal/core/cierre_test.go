package core

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNotaDeCierre(t *testing.T) {
	n := NewClosingNote("  Pagado\ncon tarjeta  ", d("2026-12-09").Ptr())
	if n.Text != "✓ Pagado con tarjeta" {
		t.Errorf("texto: %q", n.Text)
	}
	if c, ok := n.Closing(); !ok || c != "Pagado con tarjeta" {
		t.Errorf("Closing: %q %v", c, ok)
	}
	// No duplica la marca.
	if n := NewClosingNote("✓ ya traía marca", nil); n.Text != "✓ ya traía marca" {
		t.Errorf("duplicó la marca: %q", n.Text)
	}
	if _, ok := NewNote("una nota normal", nil).Closing(); ok {
		t.Error("una nota normal no es de cierre")
	}
	tk := NewTask("X")
	tk.Notes = []Note{NewClosingNote("primero", nil), NewNote("seguimiento", nil), NewClosingNote("último", nil), NewNote("otra", nil)}
	if c := tk.ClosingComment(); c != "último" {
		t.Errorf("ClosingComment = %q", c)
	}
	if NewTask("Y").ClosingComment() != "" {
		t.Error("sin notas no hay comentario")
	}
}

func TestCompletarConComentario(t *testing.T) {
	hoy := d("2026-12-09")
	id := "aaaaa"
	tk := NewTask("Pagar luz")
	tk.ID = &id
	tk.Notes = []Note{NewNote("llamé", nil)}

	// Simple: la nota va a la tarea hecha, después de las anteriores.
	c := tk.Complete(hoy, "bbbbb", "Pagado en línea")
	if c.Recurring() || len(c.Simple.Notes) != 2 || c.Simple.ClosingComment() != "Pagado en línea" || !c.Simple.Notes[1].Date.Equal(hoy) {
		t.Errorf("simple: %+v", c.Simple.Notes)
	}
	// Comentario en blanco = sin nota.
	if c := tk.Complete(hoy, "bbbbb", "  \n "); len(c.Simple.Notes) != 1 {
		t.Errorf("en blanco creó nota: %+v", c.Simple.Notes)
	}
	if len(tk.Notes) != 1 {
		t.Error("Complete no debe modificar la tarea original")
	}

	// Recurrente: la nota va a la ocurrencia hecha, no a la pendiente.
	tk.Recurrence, _ = ParseObsidian("every week")
	tk.Due = hoy.Ptr()
	c = tk.Complete(hoy, "bbbbb", "Hecho")
	if !c.Recurring() || len(c.Done.Notes) != 1 || c.Done.ClosingComment() != "Hecho" {
		t.Errorf("done: %+v", c.Done.Notes)
	}
	if len(c.Next.Notes) != 1 || c.Next.ClosingComment() != "" || c.Next.Done {
		t.Errorf("next: %+v", c.Next.Notes)
	}
	c = tk.Complete(hoy, "bbbbb", "")
	if len(c.Done.Notes) != 0 {
		t.Errorf("sin comentario no hay nota: %+v", c.Done.Notes)
	}
}

func items(ts ...*Task) []Item {
	out := make([]Item, len(ts))
	for i, t := range ts {
		out[i] = Item{Key: i, Task: t}
	}
	return out
}

func hecha(texto, fecha string) *Task {
	t := NewTask(texto)
	t.SetDone(true, d(fecha))
	return t
}

func TestVistaRegistro(t *testing.T) {
	for _, s := range []string{"log", "registro", "Registro", "done", "hechas"} {
		if v, ok := ParseView(s); !ok || v.Kind != ViewLog || v.Title() != "Registro" {
			t.Errorf("ParseView(%q) = %+v %v", s, v, ok)
		}
	}
	a, b, c, sin := hecha("A", "2026-12-08"), hecha("B", "2026-12-09"), hecha("C", "2026-12-08"), hecha("Sin fecha", "2026-12-01")
	sin.DoneDate = nil
	pend := NewTask("Pendiente")
	ts := items(a, pend, b, sin, c)
	// showDone=false: el registro no depende de él.
	groups := BuildView(ts, nil, View{Kind: ViewLog}, d("2026-12-10"), false, "")
	var got [][]string
	var titles []string
	for _, g := range groups {
		titles = append(titles, *g.Title)
		var names []string
		for _, k := range g.Items {
			names = append(names, ts[k].Task.Text)
		}
		got = append(got, names)
	}
	wantTitles := []string{"mié 9 dic", "mar 8 dic", "Sin fecha de cierre"}
	if strings.Join(titles, "|") != strings.Join(wantTitles, "|") {
		t.Errorf("títulos: %v", titles)
	}
	if len(got) != 3 || strings.Join(got[1], ",") != "A,C" || got[0][0] != "B" || got[2][0] != "Sin fecha" {
		t.Errorf("grupos: %v", got)
	}
	// Respeta la búsqueda (también en el comentario de cierre).
	b.Notes = []Note{NewClosingNote("Se arregló el CÁLCULO", nil)}
	groups = BuildView(ts, nil, View{Kind: ViewLog}, d("2026-12-10"), false, "calculo")
	if len(groups) != 1 || len(groups[0].Items) != 1 || ts[groups[0].Items[0]].Task.Text != "B" {
		t.Errorf("búsqueda: %+v", groups)
	}
}

func TestBusquedaEnNotasDescripcionEId(t *testing.T) {
	id := "q7x2z"
	tk := NewTask("Renovar dominio")
	tk.ID = &id
	tk.Description = "Pagar con la tarjeta de Débito"
	tk.Notes = []Note{NewNote("Llamó el proveedor, quedó PENDIENTE", nil)}
	tk.Project = "Administración"
	for _, q := range []string{"debito", "débito", "proveedor", "pendiente", "q7x2z", "Q7X2", "administracion", "dominio", "tarjeta de debito"} {
		if !matchesQuery(tk, foldText(q)) {
			t.Errorf("«%s» debía coincidir", q)
		}
	}
	for _, q := range []string{"zzz", "debito proveedor"} {
		if matchesQuery(tk, foldText(q)) {
			t.Errorf("«%s» no debía coincidir", q)
		}
	}
	// Con BuildView: sin acentos ni mayúsculas.
	g := BuildView(items(tk), []string{"Administración"}, View{Kind: ViewAll}, hoy, false, "DEBITO")
	if len(g) != 1 {
		t.Errorf("BuildView: %+v", g)
	}
}

func TestReporte(t *testing.T) {
	mk := func(texto, proyecto, fecha, comentario string) *Task {
		tk := hecha(texto, fecha)
		tk.Project = proyecto
		id := strings.ToLower(texto)
		tk.ID = &id
		if comentario != "" {
			tk.Notes = []Note{NewNote("seguimiento", nil), NewClosingNote(comentario, nil)}
		}
		return tk
	}
	pend := NewTask("Pendiente")
	pend.Project = "Casa"
	tasks := []*Task{
		mk("Tres", "Trabajo", "2026-12-09", "Enviado"),
		mk("Uno", "Casa", "2026-12-07", ""),
		mk("Dos", "Trabajo", "2026-12-07", ""),
		mk("Fuera", "Casa", "2026-12-06", "no entra"),
		pend,
		mk("Tarde", "Casa", "2026-12-10", ""),
	}
	projects := []string{Inbox, "Casa", "Trabajo"}
	r := BuildReport(tasks, projects, d("2026-12-07"), d("2026-12-09"), "")
	if r.Total != 3 || len(r.Projects) != 2 || r.Projects[0].Name != "Casa" || r.Projects[1].Name != "Trabajo" {
		t.Fatalf("reporte: %+v", r)
	}
	if ts := r.Projects[1].Tasks; ts[0].Text != "Dos" || ts[1].Text != "Tres" || ts[1].Comment != "Enviado" {
		t.Errorf("orden/comentario: %+v", ts)
	}
	md := r.Markdown()
	for _, want := range []string{"# Hecho · 2026-12-07 → 2026-12-09", "## Casa", "## Trabajo", "- Uno (lun 7 dic)", "- Tres — Enviado (mié 9 dic)", "Total: 3 tareas"} {
		if !strings.Contains(md, want) {
			t.Errorf("falta %q en:\n%s", want, md)
		}
	}
	// Filtro de proyecto (sin distinguir acentos ni mayúsculas).
	r = BuildReport(tasks, projects, d("2026-12-01"), d("2026-12-31"), "casa")
	if r.Total != 3 || len(r.Projects) != 1 || r.Projects[0].Name != "Casa" {
		t.Errorf("filtro: %+v", r)
	}
	if !strings.Contains(r.Markdown(), "Total: 3 tareas") {
		t.Error("total")
	}
	// Vacío: listas vacías en JSON y mensaje claro.
	r = BuildReport(tasks, projects, d("2026-01-01"), d("2026-01-02"), "")
	if r.Total != 0 || r.Projects == nil {
		t.Errorf("vacío: %+v", r)
	}
	if md := r.Markdown(); !strings.Contains(md, "# Hecho · 2026-01-01 → 2026-01-02") || !strings.Contains(md, "No hay tareas hechas") {
		t.Errorf("markdown vacío: %s", md)
	}
	// Un solo día y una sola tarea.
	r = BuildReport(tasks, projects, d("2026-12-09"), d("2026-12-09"), "")
	if md := r.Markdown(); !strings.HasPrefix(md, "# Hecho · 2026-12-09\n") || !strings.Contains(md, "Total: 1 tarea\n") {
		t.Errorf("un día: %s", md)
	}
}

func TestReporteJSON(t *testing.T) {
	tk := hecha("A", "2026-12-09")
	tk.Project = "Casa"
	b, err := jsonMarshal(BuildReport([]*Task{tk}, []string{"Casa"}, d("2026-12-09"), d("2026-12-09"), ""))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"from":"2026-12-09","to":"2026-12-09","total":1,"projects":[{"name":"Casa","tasks":[{"id":null,"text":"A","done_date":"2026-12-09","comment":"","labels":[]}]}]}`
	if b != want {
		t.Errorf("json:\n%s\nquería:\n%s", b, want)
	}
	b, _ = jsonMarshal(BuildReport(nil, nil, d("2026-12-09"), d("2026-12-09"), ""))
	if !strings.Contains(b, `"projects":[]`) {
		t.Errorf("vacío debe ser []: %s", b)
	}
}

func TestRangosDelReporte(t *testing.T) {
	hoy := d("2026-12-11") // viernes
	if f, to := WeekRange(hoy); f.String() != "2026-12-07" || !to.Equal(hoy) {
		t.Errorf("semana %s..%s", f, to)
	}
	if f, _ := WeekRange(d("2026-12-07")); f.String() != "2026-12-07" {
		t.Errorf("lunes: %s", f)
	}
	if f, _ := WeekRange(d("2026-12-13")); f.String() != "2026-12-07" { // domingo
		t.Errorf("domingo: %s", f)
	}
	if f, to := MonthRange(hoy); f.String() != "2026-12-01" || !to.Equal(hoy) {
		t.Errorf("mes %s..%s", f, to)
	}
	casos := []struct {
		week, month bool
		from, to    string
		wf, wt      string
		err         bool
	}{
		{wf: "2026-12-11", wt: "2026-12-11"},
		{week: true, wf: "2026-12-07", wt: "2026-12-11"},
		{month: true, wf: "2026-12-01", wt: "2026-12-11"},
		{from: "2026-12-01", wf: "2026-12-01", wt: "2026-12-11"},
		{to: "2026-12-05", wf: "2026-12-05", wt: "2026-12-05"},
		{from: "2026-12-01", to: "2026-12-05", wf: "2026-12-01", wt: "2026-12-05"},
		{week: true, month: true, err: true},
		{week: true, from: "2026-12-01", err: true},
		{month: true, to: "2026-12-01", err: true},
		{from: "ayer", err: true},
		{from: "2026-13-40", err: true},
		{to: "nada", err: true},
		{from: "2026-12-10", to: "2026-12-01", err: true},
		{from: "2026-12-20", err: true}, // posterior a hoy (to = hoy)
	}
	for _, c := range casos {
		f, to, err := LogRange(c.week, c.month, c.from, c.to, hoy)
		if (err != nil) != c.err {
			t.Errorf("%+v: err=%v", c, err)
			continue
		}
		if err == nil && (f.String() != c.wf || to.String() != c.wt) {
			t.Errorf("%+v: %s..%s", c, f, to)
		}
	}
}

func TestMCPCierreYRegistro(t *testing.T) {
	c, err := PlanTool("complete_task", map[string]any{"id": "ab"})
	if err != nil || c.Method != "POST" || c.Path != "/api/tasks/ab/done" || c.Body != nil {
		t.Errorf("sin comentario: %+v %v", c, err)
	}
	c, _ = PlanTool("complete_task", map[string]any{"id": "ab", "comment": "   "})
	if c.Body != nil {
		t.Errorf("comentario en blanco no va en el cuerpo: %+v", c.Body)
	}
	c, err = PlanTool("complete_task", map[string]any{"id": "ab", "comment": "Hecho con Ana"})
	if err != nil || c.Body == nil || c.Body.(obj)["comment"] != "Hecho con Ana" {
		t.Errorf("con comentario: %+v %v", c, err)
	}
	c, err = PlanTool("work_log", map[string]any{})
	if err != nil || c.Method != "GET" || c.Path != "/api/log" {
		t.Errorf("work_log vacío: %+v %v", c, err)
	}
	c, _ = PlanTool("work_log", map[string]any{"from": "2026-12-01", "to": "2026-12-07", "project": "Niuko Consultores"})
	if c.Path != "/api/log?from=2026-12-01&to=2026-12-07&project=Niuko+Consultores" {
		t.Errorf("work_log: %s", c.Path)
	}
	if !strings.Contains(instrucciones, "comment") || !strings.Contains(instrucciones, "work_log") {
		t.Error("las instrucciones deben mencionar comment y work_log")
	}
	found := false
	for _, tl := range MCPTools() {
		if tl["name"] == "complete_task" {
			props := tl["inputSchema"].(obj)["properties"].(obj)
			_, found = props["comment"]
		}
	}
	if !found {
		t.Error("complete_task debe declarar `comment`")
	}
}

func jsonMarshal(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

func TestComentarioDeCierreViejoSeIgnora(t *testing.T) {
	tk := NewTask("X")
	tk.Notes = []Note{NewClosingNote("cierre viejo", d("2026-12-01").Ptr())}
	tk.SetDone(true, d("2026-12-05")) // reabierta y vuelta a cerrar otro día, sin comentario
	if c := tk.ClosingComment(); c != "" {
		t.Errorf("el cierre anterior no debe valer: %q", c)
	}
	tk.Notes = append(tk.Notes, NewClosingNote("cierre nuevo", d("2026-12-05").Ptr()))
	if c := tk.ClosingComment(); c != "cierre nuevo" {
		t.Errorf("c = %q", c)
	}
	// Sin fecha en la nota o en DoneDate, vale como antes.
	tk.Notes = []Note{NewClosingNote("sin fecha", nil)}
	if tk.ClosingComment() != "sin fecha" {
		t.Error("nota sin fecha debe valer")
	}
	tk.Notes = []Note{NewClosingNote("viejo", d("2026-12-01").Ptr())}
	tk.DoneDate = nil
	if tk.ClosingComment() != "viejo" {
		t.Error("sin DoneDate debe valer")
	}
	// El mismo día vale.
	tk.SetDone(true, d("2026-12-01"))
	if tk.ClosingComment() != "viejo" {
		t.Error("el mismo día debe valer")
	}
}

func TestPosponerFechas(t *testing.T) {
	hoy := d("2026-12-11")
	casos := []struct {
		due       string
		fwd, back string
	}{
		{"", "2026-12-12", "2026-12-11"},
		{"2026-12-11", "2026-12-12", "2026-12-11"},
		{"2026-12-15", "2026-12-16", "2026-12-14"},
		{"2026-12-12", "2026-12-13", "2026-12-11"},
		{"2026-12-01", "2026-12-12", "2026-12-11"}, // vencida
		{"2026-12-10", "2026-12-12", "2026-12-11"},
	}
	for _, c := range casos {
		var due *Date
		if c.due != "" {
			due = d(c.due).Ptr()
		}
		if got := PostponeForward(due, hoy).String(); got != c.fwd {
			t.Errorf("adelante %q: %s, quería %s", c.due, got, c.fwd)
		}
		if got := PostponeBack(due, hoy).String(); got != c.back {
			t.Errorf("atrás %q: %s, quería %s", c.due, got, c.back)
		}
	}
	if Tomorrow(hoy).String() != "2026-12-12" {
		t.Error("mañana")
	}
}
