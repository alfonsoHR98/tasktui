package tui

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/alfonsoHR98/tasktui/internal/core"
	"github.com/alfonsoHR98/tasktui/internal/store"
)

// agentMsg llega cuando el agente termina y se vuelve a la TUI.
type agentMsg struct {
	name, path string
	err        error
}

// agentContext arma el Markdown con la tarea y las demás abiertas de su proyecto.
func (m *model) agentContext(t *core.Task) string {
	var b strings.Builder
	id := ""
	if t.ID != nil {
		id = *t.ID
	}
	fmt.Fprintf(&b, "# Tarea de tasktui: %s\n\n", t.Text)
	fmt.Fprintf(&b, "- id: %s\n- proyecto: %s\n", id, t.Project)
	if t.Due != nil {
		d := t.Due.String()
		if t.Time != nil {
			d += " " + t.Time.String()
		}
		fmt.Fprintf(&b, "- fecha: %s\n", d)
	}
	if t.Deadline != nil {
		fmt.Fprintf(&b, "- límite: %s\n", t.Deadline.String())
	}
	fmt.Fprintf(&b, "- prioridad: p%d\n", t.Priority)
	if len(t.Labels) > 0 {
		fmt.Fprintf(&b, "- etiquetas: #%s\n", strings.Join(t.Labels, " #"))
	}
	if d := strings.TrimSpace(t.Description); d != "" {
		fmt.Fprintf(&b, "\n## Descripción\n\n%s\n", d)
	}
	if len(t.Notes) > 0 {
		b.WriteString("\n## Notas\n\n")
		for _, n := range t.Notes {
			if n.Date != nil {
				fmt.Fprintf(&b, "- %s: %s\n", n.Date.String(), n.Text)
			} else {
				fmt.Fprintf(&b, "- %s\n", n.Text)
			}
		}
	}
	var others []string
	for _, e := range m.store.Tasks() {
		o := e.Task
		if o.Project == t.Project && !o.Done && (o.ID == nil || *o.ID != id) {
			others = append(others, "- "+o.Text)
		}
	}
	if len(others) > 0 {
		fmt.Fprintf(&b, "\n## Otras tareas abiertas en %s\n\n%s\n", t.Project, strings.Join(others, "\n"))
	}
	if id != "" {
		fmt.Fprintf(&b, "\n---\nPara dejar seguimiento en la tarea: `tasktui note %s \"texto\"`; para cerrarla: `tasktui done %s -m \"cómo se cerró\"`.\n", id, id)
	}
	return b.String()
}

// shq entrecomilla un texto para la shell (comillas simples).
func shq(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// agentShell sustituye {prompt} y {file} en la plantilla. El contexto nunca se
// pega en la línea de comandos: {prompt} se convierte en "$(cat 'archivo')", así
// que el texto de una tarea no puede ejecutar nada. La plantilla corre en una
// shell interactiva, por eso valen tus alias (clp, cln…).
func agentShell(tpl, file string) string {
	tpl = strings.ReplaceAll(tpl, "{prompt}", `"$(cat `+shq(file)+`)"`)
	return strings.ReplaceAll(tpl, "{file}", shq(file))
}

// agentNames lista los agentes configurados, en orden alfabético.
func agentNames() []string {
	_, cmds, _ := store.AgentConfig()
	names := make([]string, 0, len(cmds))
	for k := range cmds {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// herdrWorkspace es el workspace de herdr donde corre esta TUI ("" si no es herdr).
func herdrWorkspace() string {
	if os.Getenv("HERDR_ENV") == "" {
		return ""
	}
	ws, _, _ := strings.Cut(os.Getenv("HERDR_PANE_ID"), ":")
	return ws
}

// chatPane es el último panel de chat abierto; las siguientes tareas se apilan
// debajo de él en vez de abrir otra columna.
var chatPane string

// herdrPaneExists dice si el panel sigue abierto.
func herdrPaneExists(id string) bool {
	return id != "" && exec.Command("herdr", "pane", "get", id).Run() == nil
}

// openPopup abre el agente en un popup flotante de herdr (plugin local.tasktui-chat,
// en ~/.config/herdr/local-plugins/tasktui-chat). La línea viaja por entorno.
func openPopup(dir, line string) error {
	args := []string{"plugin", "pane", "open", "--plugin", "local.tasktui-chat", "--entrypoint", "chat", "--focus",
		"--env", "TASKTUI_CHAT_LINE=" + line}
	if dir != "" {
		args = append(args, "--cwd", dir)
	}
	if out, err := exec.Command("herdr", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("herdr popup: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

// openInHerdr abre un panel de chat a la derecha de tasktui, en la misma
// ventana (si ya hay uno, parte ese hacia abajo) y le manda el comando: el panel
// tiene tu shell interactiva, así que valen tus alias.
func openInHerdr(dir, line string) error {
	if store.AgentPopup() {
		if err := openPopup(dir, line); err == nil {
			return nil
		}
		// Sin el plugin (o si falla): cae al split.
	}
	args := []string{"pane", "split", "--focus"}
	if herdrPaneExists(chatPane) {
		args = append(args, "--pane", chatPane, "--direction", "down")
	} else {
		args = append(args, "--current", "--direction", "right")
	}
	if dir != "" {
		args = append(args, "--cwd", dir)
	}
	out, err := exec.Command("herdr", args...).Output()
	if err != nil {
		return fmt.Errorf("herdr pane split: %w", err)
	}
	var r struct {
		Result struct {
			Pane struct {
				PaneID string `json:"pane_id"`
			} `json:"pane"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &r); err != nil || r.Result.Pane.PaneID == "" {
		return fmt.Errorf("herdr no devolvió el panel creado: %s", strings.TrimSpace(string(out)))
	}
	chatPane = r.Result.Pane.PaneID
	if err := exec.Command("herdr", "pane", "run", chatPane, line).Run(); err != nil {
		return fmt.Errorf("herdr pane run: %w", err)
	}
	return nil
}

// ghosttyScript parte un terminal de Ghostty y escribe el comando en el nuevo.
// Recibe tty de tasktui, el id del último chat y la línea; devuelve el id nuevo.
const ghosttyScript = `on run argv
	set ttyPath to item 1 of argv
	set lastId to item 2 of argv
	set cmdLine to item 3 of argv
	tell application "Ghostty"
		set n to missing value
		if lastId is not "" then
			try
				set prev to first terminal whose id is lastId
				set n to split prev direction down
			end try
		end if
		if n is missing value then
			set base to first terminal whose tty is ttyPath
			set n to split base direction right
		end if
		input text cmdLine & return to n
		return id of n
	end tell
end run`

var ghosttyChat string

// openInGhostty abre el chat en un split de Ghostty de la misma ventana: a la
// derecha de tasktui, y los siguientes apilados debajo del anterior.
func openInGhostty(dir, line string) error {
	if dir != "" {
		line = "cd " + shq(dir) + " && " + line
	}
	tty, err := exec.Command("ps", "-o", "tty=", "-p", strconv.Itoa(os.Getpid())).Output()
	if err != nil || strings.TrimSpace(string(tty)) == "" {
		return fmt.Errorf("no pude saber el tty de tasktui")
	}
	out, err := exec.Command("osascript", "-e", ghosttyScript, "/dev/"+strings.TrimSpace(string(tty)), ghosttyChat, line).CombinedOutput()
	if err != nil {
		return fmt.Errorf("Ghostty: %s", strings.TrimSpace(string(out)))
	}
	ghosttyChat = strings.TrimSpace(string(out))
	return nil
}

// openAgent abre el agente con el contexto de la tarea. Dentro de herdr abre un
// panel a la derecha (puedes lanzar varias tareas seguidas); si no, suspende la TUI.
// name vacío = el agente por defecto.
func (m *model) openAgent(t *core.Task, name string) tea.Cmd {
	def, cmds, dirs := store.AgentConfig()
	name = strings.TrimSpace(name)
	if name == "" {
		name = def
	}
	tpl, ok := cmds[name]
	if !ok {
		m.msg = fmt.Sprintf("Error: agente «%s» desconocido (hay: %s)", name, strings.Join(agentNames(), ", "))
		return nil
	}
	f, err := os.CreateTemp("", "tasktui-agente-*.md")
	if err != nil {
		m.msg = "Error: " + err.Error()
		return nil
	}
	path := f.Name()
	_, werr := f.WriteString(m.agentContext(t))
	f.Close()
	if werr != nil {
		os.Remove(path)
		m.msg = "Error: " + werr.Error()
		return nil
	}
	line := agentShell(tpl, path)
	dir := dirs[t.Project]
	var perr error
	switch dest := store.AgentDestino(); dest {
	case "herdr":
		perr = openInHerdr(dir, line)
	case "ghostty":
		perr = openInGhostty(dir, line)
	}
	if dest := store.AgentDestino(); dest != "aqui" {
		if perr != nil {
			m.msg = "Error: " + perr.Error()
			return nil
		}
		m.msg = fmt.Sprintf("%s abierto", name)
		return nil
	}
	sh := os.Getenv("SHELL")
	if sh == "" {
		sh = "/bin/zsh"
	}
	c := exec.Command(sh, "-ic", line)
	c.Dir = dir
	return tea.ExecProcess(c, func(err error) tea.Msg { return agentMsg{name: name, path: path, err: err} })
}

func (m *model) finishAgent(a agentMsg) tea.Cmd {
	os.Remove(a.path)
	m.refresh()
	if a.err != nil {
		m.msg = fmt.Sprintf("Error: %s terminó con error", a.name)
		return nil
	}
	m.msg = "Vuelto de " + a.name
	return nil
}
