package core

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Parte común del servidor MCP (JSON-RPC sobre HTTP): herramientas, su traducción
// a llamadas de la API y las respuestas del protocolo. No hace E/S.

// Version es la versión de tasktui (la sobrescribe el build con -ldflags).
var Version = "0.5.0"

const sintaxis = "Captura rápida: fecha («hoy», «mañana», «viernes», «20/11»), hora («18:00»), " +
	"prioridad p1 (máxima) a p4, #etiqueta, fecha límite con «limit 20/11» y repetición " +
	"(«cada lunes», «cada mes»). Ejemplo: «Pagar luz mañana 18:00 p1 #casa»."

// proyectoMCP explica cómo elegir proyecto sin crear duplicados.
const proyectoMCP = " Proyecto: pásalo en `project` con el nombre exacto de list_projects " +
	"(admite espacios: «Niuko Consultores»); no lo escribas en `text`. Si el proyecto no existe, " +
	"la herramienta falla y sugiere los parecidos: créalo con create_project solo si de verdad es nuevo."

// instrucciones es la guía general del servidor para la IA (initialize).
const instrucciones = "Tareas personales del usuario (tasktui). Consulta con list_tasks y get_task. " +
	"Antes de crear o mover tareas, llama a list_projects y usa el nombre exacto en `project` " +
	"(nunca inventes un proyecto ni lo escribas como «+Proyecto» en el texto). " +
	"Usa create_project solo si el usuario pide un proyecto nuevo. " +
	"Las fechas, horas y prioridades van en `text` con captura rápida («mañana 18:00 p1»). " +
	"Para seguimiento de una tarea existente usa add_note en vez de crear otra; " +
	"para corregir o quitar una nota usa edit_note o delete_note. " +
	"Al completar una tarea con complete_task, pasa `comment` si el usuario explicó cómo se resolvió. " +
	"Para informes de lo hecho (con sus comentarios de cierre) usa work_log."

type obj = map[string]any

func str(d string) obj { return obj{"type": "string", "description": d} }

// MCPTools devuelve la lista de herramientas (para tools/list).
func MCPTools() []obj {
	schema := func(props obj, required ...string) obj {
		s := obj{"type": "object", "properties": props}
		if len(required) > 0 {
			s["required"] = required
		}
		return s
	}
	id := str("Id de la tarea")
	return []obj{
		{"name": "list_tasks",
			"description": "Lista tareas agrupadas. Vistas: today, inbox, upcoming, all, log (Registro: solo las hechas, por fecha de cierre, con la más reciente primero), un proyecto con «+» delante (p. ej. «+Niuko Consultores») o una etiqueta («#casa»). Por defecto solo pendientes.",
			"inputSchema": schema(obj{
				"view":         str("today (por defecto), inbox, upcoming, all, log, +Nombre del proyecto o #etiqueta"),
				"query":        str("Texto a buscar"),
				"include_done": obj{"type": "boolean", "description": "Incluir las completadas"}})},
		{"name": "get_task", "description": "Devuelve una tarea completa (descripción y notas incluidas).",
			"inputSchema": schema(obj{"id": id}, "id")},
		{"name": "add_task",
			"description": "Crea una tarea. " + sintaxis + proyectoMCP + " Sin `project` va a Inbox.",
			"inputSchema": schema(obj{
				"text":        str("Título con captura rápida (fecha, hora, prioridad, #etiqueta)"),
				"project":     str("Nombre exacto de un proyecto de list_projects (opcional; por defecto Inbox)"),
				"description": str("Descripción larga (opcional)")}, "text")},
		{"name": "update_task",
			"description": "Edita una tarea. `text` cambia solo lo que escribas (p. ej. «viernes p2» solo cambia fecha y prioridad). " + sintaxis + " Para moverla de proyecto usa `project`.",
			"inputSchema": schema(obj{
				"id":          id,
				"text":        str("Cambios en captura rápida"),
				"project":     str("Mueve la tarea a este proyecto (nombre exacto de list_projects)"),
				"description": str("Reemplaza la descripción"),
				"no_date":     obj{"type": "boolean", "description": "Quita fecha, hora y repetición"},
				"no_deadline": obj{"type": "boolean", "description": "Quita la fecha límite"}}, "id")},
		{"name": "complete_task",
			"description": "Completa una tarea, o la reabre si ya estaba completada. Si es recurrente crea la siguiente. Con `comment` se guarda como nota de cierre y nunca reabre.",
			"inputSchema": schema(obj{"id": id,
				"comment": str("Cómo se cerró la tarea; se guarda como nota de cierre. Con comentario nunca reabre")}, "id")},
		{"name": "add_note", "description": "Añade una nota de seguimiento con la fecha de hoy.",
			"inputSchema": schema(obj{"id": id, "text": str("Nota")}, "id", "text")},
		{"name": "edit_note", "description": "Cambia el texto de una nota de una tarea (conserva su fecha). n es la posición de la nota empezando en 1, en el orden en que get_task las devuelve.",
			"inputSchema": schema(obj{"id": id, "n": obj{"type": "integer", "description": "Posición de la nota, empezando en 1"}, "text": str("Nuevo texto de la nota")}, "id", "n", "text")},
		{"name": "delete_note", "description": "Elimina una nota de una tarea. n es la posición de la nota empezando en 1, en el orden en que get_task las devuelve.",
			"inputSchema": schema(obj{"id": id, "n": obj{"type": "integer", "description": "Posición de la nota, empezando en 1"}}, "id", "n")},
		{"name": "delete_task", "description": "Elimina una tarea definitivamente.",
			"inputSchema": schema(obj{"id": id}, "id")},
		{"name": "list_projects", "description": "Lista los proyectos con su número de tareas pendientes.",
			"inputSchema": schema(obj{})},
		{"name": "create_project", "description": "Crea un proyecto nuevo. Si ya existe uno equivalente (sin distinguir mayúsculas ni acentos) devuelve ese, con existed=true.",
			"inputSchema": schema(obj{"name": str("Nombre")}, "name")},
		{"name": "delete_project", "description": "Elimina un proyecto y todas sus tareas definitivamente. Inbox no se puede eliminar. Confirma con el usuario antes si el proyecto tiene tareas.",
			"inputSchema": schema(obj{"name": str("Nombre")}, "name")},
		{"name": "list_labels", "description": "Lista las etiquetas con tareas pendientes.",
			"inputSchema": schema(obj{})},
		{"name": "work_log",
			"description": "Informe de lo hecho: tareas completadas en un rango de fechas, agrupadas por proyecto, con su comentario de cierre; sirve para resúmenes de trabajo. Sin fechas devuelve solo hoy; si solo das `from`, hasta hoy.",
			"inputSchema": schema(obj{
				"from":    str("Primer día, AAAA-MM-DD (opcional; por defecto hoy)"),
				"to":      str("Último día, AAAA-MM-DD (opcional; por defecto hoy)"),
				"project": str("Solo este proyecto (nombre exacto de list_projects; opcional)")})},
	}
}

func argStr(a obj, k string) (string, bool) {
	s, ok := a[k].(string)
	return s, ok
}

func need(a obj, k string) (string, error) {
	s, ok := argStr(a, k)
	if !ok || strings.TrimSpace(s) == "" {
		return "", fmt.Errorf("Falta «%s»", k)
	}
	return s, nil
}

// noteIndex lee «n» (entero ≥ 1; acepta número JSON o texto numérico).
func noteIndex(a obj) (int, error) {
	var n int
	switch v := a["n"].(type) {
	case float64:
		if v != float64(int(v)) {
			return 0, fmt.Errorf("«n» debe ser un entero")
		}
		n = int(v)
	case int:
		n = v
	case string:
		x, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return 0, fmt.Errorf("«n» debe ser un entero")
		}
		n = x
	default:
		return 0, fmt.Errorf("Falta «n»")
	}
	if n < 1 {
		return 0, fmt.Errorf("«n» empieza en 1")
	}
	return n, nil
}

// MCPCall es la llamada a la API que corresponde a una herramienta.
type MCPCall struct {
	Method string
	Path   string
	Body   any // nil si no hay cuerpo
}

// PlanTool traduce una herramienta MCP a una llamada de la API.
func PlanTool(name string, a obj) (MCPCall, error) {
	enc := url.QueryEscape
	pathEnc := func(s string) string { return strings.ReplaceAll(url.QueryEscape(s), "+", "%20") }
	withID := func(f func(id string) MCPCall) (MCPCall, error) {
		id, err := need(a, "id")
		if err != nil {
			return MCPCall{}, err
		}
		return f(id), nil
	}
	switch name {
	case "list_tasks":
		view, ok := argStr(a, "view")
		if !ok {
			view = "today"
		}
		p := "/api/tasks?view=" + enc(view)
		if q, ok := argStr(a, "query"); ok {
			p += "&q=" + enc(q)
		}
		if b, _ := a["include_done"].(bool); b {
			p += "&all=1"
		}
		return MCPCall{"GET", p, nil}, nil
	case "get_task":
		return withID(func(id string) MCPCall { return MCPCall{"GET", "/api/tasks/" + pathEnc(id), nil} })
	case "add_task":
		text, err := need(a, "text")
		if err != nil {
			return MCPCall{}, err
		}
		b := obj{"text": text, "strict_project": true}
		for _, k := range []string{"project", "description"} {
			if v, ok := argStr(a, k); ok {
				b[k] = v
			}
		}
		return MCPCall{"POST", "/api/tasks", b}, nil
	case "update_task":
		b := obj{"strict_project": true}
		for _, k := range []string{"text", "description", "project"} {
			if v, ok := argStr(a, k); ok {
				b[k] = v
			}
		}
		for _, k := range []string{"no_date", "no_deadline"} {
			if v, ok := a[k].(bool); ok {
				b[k] = v
			}
		}
		return withID(func(id string) MCPCall { return MCPCall{"PATCH", "/api/tasks/" + pathEnc(id), b} })
	case "complete_task":
		var body any
		if c, ok := argStr(a, "comment"); ok && strings.TrimSpace(c) != "" {
			body = obj{"comment": c}
		}
		return withID(func(id string) MCPCall { return MCPCall{"POST", "/api/tasks/" + pathEnc(id) + "/done", body} })
	case "add_note":
		text, err := need(a, "text")
		if err != nil {
			return MCPCall{}, err
		}
		return withID(func(id string) MCPCall {
			return MCPCall{"POST", "/api/tasks/" + pathEnc(id) + "/notes", obj{"text": text}}
		})
	case "edit_note", "delete_note":
		n, err := noteIndex(a)
		if err != nil {
			return MCPCall{}, err
		}
		if name == "delete_note" {
			return withID(func(id string) MCPCall {
				return MCPCall{"DELETE", fmt.Sprintf("/api/tasks/%s/notes/%d", pathEnc(id), n), nil}
			})
		}
		text, err := need(a, "text")
		if err != nil {
			return MCPCall{}, err
		}
		return withID(func(id string) MCPCall {
			return MCPCall{"PATCH", fmt.Sprintf("/api/tasks/%s/notes/%d", pathEnc(id), n), obj{"text": text}}
		})
	case "delete_task":
		return withID(func(id string) MCPCall { return MCPCall{"DELETE", "/api/tasks/" + pathEnc(id), nil} })
	case "list_projects":
		return MCPCall{"GET", "/api/projects", nil}, nil
	case "create_project":
		n, err := need(a, "name")
		if err != nil {
			return MCPCall{}, err
		}
		return MCPCall{"POST", "/api/projects", obj{"name": n}}, nil
	case "delete_project":
		n, err := need(a, "name")
		if err != nil {
			return MCPCall{}, err
		}
		return MCPCall{"DELETE", "/api/projects?name=" + pathEnc(n), nil}, nil
	case "list_labels":
		return MCPCall{"GET", "/api/labels", nil}, nil
	case "work_log":
		var qs []string
		for _, k := range []string{"from", "to", "project"} {
			if v, ok := argStr(a, k); ok && strings.TrimSpace(v) != "" {
				qs = append(qs, k+"="+enc(strings.TrimSpace(v)))
			}
		}
		p := "/api/log"
		if len(qs) > 0 {
			p += "?" + strings.Join(qs, "&")
		}
		return MCPCall{"GET", p, nil}, nil
	}
	return MCPCall{}, fmt.Errorf("Herramienta desconocida «%s»", name)
}

// RPC es el resultado de interpretar un mensaje JSON-RPC.
type RPC struct {
	// Notification: se responde 202 sin cuerpo.
	Notification bool
	// Reply: respuesta lista (si no es nil).
	Reply any
	// Si Call != nil hay que ejecutar la herramienta y responder con ToolReply.
	Call *RPCCall
}

// RPCCall es una herramienta pedida por la IA.
type RPCCall struct {
	ID   json.RawMessage
	Name string
	Args obj
}

// Dispatch interpreta un mensaje JSON-RPC.
func Dispatch(msg map[string]json.RawMessage) RPC {
	id, hasID := msg["id"]
	if !hasID {
		return RPC{Notification: true}
	}
	var method string
	_ = json.Unmarshal(msg["method"], &method)
	var params obj
	_ = json.Unmarshal(msg["params"], &params)
	reply := func(result any) RPC {
		return RPC{Reply: obj{"jsonrpc": "2.0", "id": id, "result": result}}
	}
	switch method {
	case "initialize":
		v, ok := params["protocolVersion"].(string)
		if !ok {
			v = "2025-03-26"
		}
		return reply(obj{
			"protocolVersion": v,
			"capabilities":    obj{"tools": obj{"listChanged": false}},
			"serverInfo":      obj{"name": "tasktui", "version": Version},
			"instructions":    instrucciones,
		})
	case "ping":
		return reply(obj{})
	case "tools/list":
		return reply(obj{"tools": MCPTools()})
	case "tools/call":
		name, _ := params["name"].(string)
		args, _ := params["arguments"].(map[string]any)
		if args == nil {
			args = obj{}
		}
		return RPC{Call: &RPCCall{ID: id, Name: name, Args: args}}
	}
	return RPC{Reply: obj{"jsonrpc": "2.0", "id": id,
		"error": obj{"code": -32601, "message": "Método desconocido: " + method}}}
}

// ToolReply es la respuesta JSON-RPC al resultado de una herramienta (err = error para la IA).
func ToolReply(id json.RawMessage, out string, err error) any {
	var result obj
	if err != nil {
		result = obj{"isError": true, "content": []obj{{"type": "text", "text": err.Error()}}}
	} else {
		result = obj{"content": []obj{{"type": "text", "text": out}}}
	}
	return obj{"jsonrpc": "2.0", "id": id, "result": result}
}

// MCPParseError es la respuesta para un cuerpo que no es JSON.
func MCPParseError() any {
	return obj{"jsonrpc": "2.0", "id": nil, "error": obj{"code": -32700, "message": "JSON inválido"}}
}
