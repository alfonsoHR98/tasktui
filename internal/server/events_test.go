package server

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// sseClient lee eventos de /api/events.
type sseClient struct {
	lines chan string
	resp  *http.Response
}

func subscribe(t *testing.T, base string) *sseClient {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", base+"/api/events", nil)
	req.Header.Set("Authorization", "Bearer pruebapruebaprueba1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("SSE: %d %v", resp.StatusCode, resp.Header)
	}
	c := &sseClient{lines: make(chan string, 64), resp: resp}
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			c.lines <- sc.Text()
		}
		close(c.lines)
	}()
	t.Cleanup(func() { cancel(); resp.Body.Close() })
	return c
}

// next devuelve el siguiente evento (nombre y rev); name=="" para un latido.
func (c *sseClient) next(t *testing.T) (string, uint64) {
	t.Helper()
	var name string
	var rev uint64
	for {
		select {
		case l, ok := <-c.lines:
			if !ok {
				t.Fatal("conexión SSE cerrada")
			}
			switch {
			case strings.HasPrefix(l, "event: "):
				name = strings.TrimPrefix(l, "event: ")
			case strings.HasPrefix(l, "data: "):
				var d struct{ Rev uint64 }
				_ = json.Unmarshal([]byte(strings.TrimPrefix(l, "data: ")), &d)
				rev = d.Rev
			case strings.HasPrefix(l, ": ping"):
				return "", 0
			case l == "":
				if name != "" {
					return name, rev
				}
			}
		case <-time.After(3 * time.Second):
			t.Fatal("sin evento SSE")
		}
	}
}

func TestSSEHelloYChange(t *testing.T) {
	srv := newTestServer(t)
	c := subscribe(t, srv.URL)
	if n, rev := c.next(t); n != "hello" || rev != 0 {
		t.Fatalf("hello: %s %d", n, rev)
	}
	call(t, srv, "POST", "/api/tasks", `{"text":"Uno"}`)
	n, r1 := c.next(t)
	if n != "change" || r1 == 0 {
		t.Fatalf("change: %s %d", n, r1)
	}
	// Una lectura no genera evento; una escritura vía MCP sí.
	call(t, srv, "GET", "/api/tasks", "")
	resp, err := http.Post(srv.URL+"/mcp/secretosecretosecreto", "application/json",
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"add_task","arguments":{"text":"Dos"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if n, r2 := c.next(t); n != "change" || r2 <= r1 {
		t.Fatalf("change MCP: %s %d (antes %d)", n, r2, r1)
	}
}

func TestSSESinTokenYLimite(t *testing.T) {
	srv := newTestServer(t)
	resp, err := http.Get(srv.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Errorf("sin token: %d", resp.StatusCode)
	}
	b := newBroker()
	for i := 0; i < maxSubscribers; i++ {
		if _, _, ok := b.subscribe(); !ok {
			t.Fatal("debía caber")
		}
	}
	if _, _, ok := b.subscribe(); ok {
		t.Error("debía rechazar por límite")
	}
	for i := 0; i < 5; i++ { // un suscriptor lento no bloquea
		b.publish()
	}
}

func TestSSELatido(t *testing.T) {
	old := heartbeatInterval
	heartbeatInterval = 30 * time.Millisecond
	defer func() { heartbeatInterval = old }()
	srv := newTestServer(t)
	c := subscribe(t, srv.URL)
	c.next(t) // hello
	if n, _ := c.next(t); n != "" {
		t.Errorf("se esperaba latido, llegó %q", n)
	}
}

func TestEditarYBorrarNotas(t *testing.T) {
	srv := newTestServer(t)
	_, task := call(t, srv, "POST", "/api/tasks", `{"text":"Con notas"}`)
	id := task["id"].(string)
	base := "/api/tasks/" + id + "/notes"
	call(t, srv, "POST", base, `{"text":"a"}`)
	call(t, srv, "POST", base, `{"text":"b"}`)
	_, v := call(t, srv, "POST", base, `{"text":"c"}`)
	date0 := v["notes"].([]any)[1].(map[string]any)["date"]

	s, v := call(t, srv, "PATCH", base+"/2", `{"text":"  B2  "}`)
	notes := v["notes"].([]any)
	if s != 200 || notes[1].(map[string]any)["text"] != "B2" || notes[1].(map[string]any)["date"] != date0 {
		t.Fatalf("PATCH: %d %v", s, v)
	}
	s, v = call(t, srv, "PATCH", base+"/1", `{"text":"A2","date":"2020-01-02"}`)
	if n := v["notes"].([]any)[0].(map[string]any); s != 200 || n["date"] != "2020-01-02" {
		t.Fatalf("PATCH fecha: %d %v", s, v)
	}
	s, v = call(t, srv, "DELETE", base+"/2", "")
	notes = v["notes"].([]any)
	if s != 200 || len(notes) != 2 || notes[1].(map[string]any)["text"] != "c" {
		t.Fatalf("DELETE: %d %v", s, v)
	}
	if s, _ := call(t, srv, "PATCH", base+"/3", `{"text":"x"}`); s != 404 {
		t.Errorf("fuera de rango: %d", s)
	}
	if s, _ := call(t, srv, "DELETE", base+"/0", ""); s != 404 {
		t.Errorf("n=0: %d", s)
	}
	if s, _ := call(t, srv, "PATCH", "/api/tasks/nope/notes/1", `{"text":"x"}`); s != 404 {
		t.Errorf("tarea inexistente: %d", s)
	}
	if s, _ := call(t, srv, "PATCH", base+"/1", `{"text":"   "}`); s != 400 {
		t.Errorf("texto vacío: %d", s)
	}
	if s, _ := call(t, srv, "PATCH", base+"/x", `{"text":"x"}`); s != 400 {
		t.Errorf("n no numérico: %d", s)
	}
	if s, _ := call(t, srv, "DELETE", base+"/x", ""); s != 400 {
		t.Errorf("DELETE n no numérico: %d", s)
	}
}

func TestMCPNotas(t *testing.T) {
	srv := newTestServer(t)
	_, task := call(t, srv, "POST", "/api/tasks", `{"text":"Con notas"}`)
	id := task["id"].(string)
	call(t, srv, "POST", "/api/tasks/"+id+"/notes", `{"text":"uno"}`)
	call(t, srv, "POST", "/api/tasks/"+id+"/notes", `{"text":"dos"}`)
	tool := func(name, args string) string {
		resp, err := http.Post(srv.URL+"/mcp/secretosecretosecreto", "application/json",
			strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+name+`","arguments":`+args+`}}`))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return string(b)
	}
	if b := tool("edit_note", `{"id":"`+id+`","n":2,"text":"dos editada"}`); strings.Contains(b, "isError") || !strings.Contains(b, "dos editada") {
		t.Fatalf("edit_note: %s", b)
	}
	if b := tool("delete_note", `{"id":"`+id+`","n":1}`); strings.Contains(b, "isError") {
		t.Fatalf("delete_note: %s", b)
	}
	_, v := call(t, srv, "GET", "/api/tasks/"+id, "")
	notes := v["notes"].([]any)
	if len(notes) != 1 || notes[0].(map[string]any)["text"] != "dos editada" {
		t.Fatalf("estado final: %v", notes)
	}
	if b := tool("delete_note", `{"id":"`+id+`","n":5}`); !strings.Contains(b, "isError") {
		t.Errorf("fuera de rango debía fallar: %s", b)
	}
}
