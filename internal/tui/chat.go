package tui

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/alfonsoHR98/tasktui/internal/core"
	"github.com/alfonsoHR98/tasktui/internal/store"
)

// Chat con IA dentro de tasktui: un panel a la derecha con el historial y una
// caja de pregunta. Cada mensaje corre el agente en modo no interactivo
// ([chat] en config.toml) con el contexto de la tarea.

type chatLine struct{ who, text string } // who: "tú", "ia" o "sis"

type chat struct {
	id      string // tarea
	title   string
	agent   string // entrada del selector ([chat])
	session string
	sent    bool // ya se mandó el contexto (siguientes mensajes: --resume)
	msgs    []chatLine
	running bool
	since   time.Time
	scroll  int // líneas por encima del final
	in      input
}

// chatDoneMsg llega cuando el agente contestó (o falló).
type chatDoneMsg struct {
	id, text string
	err      error
	prompt   string // archivo temporal del prompt, para borrarlo
}

type chatTickMsg struct{}

func chatTick() tea.Cmd {
	return tea.Tick(300*time.Millisecond, func(time.Time) tea.Msg { return chatTickMsg{} })
}

func newSession() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6], b[8] = (b[6]&0x0f)|0x40, (b[8]&0x3f)|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func chatNames() []string {
	_, cmds := store.ChatConfig()
	names := make([]string, 0, len(cmds))
	for k := range cmds {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// openChat abre (o retoma) el chat de la tarea y le da el foco.
func (m *model) openChat(t *core.Task) {
	if t.ID == nil {
		m.msg = "Tarea sin id: no se puede abrir el chat"
		return
	}
	c := m.chats[*t.ID]
	if c == nil {
		def, _ := store.ChatConfig()
		c = &chat{id: *t.ID, title: t.Text, agent: def, session: newSession()}
		if m.chats == nil {
			m.chats = map[string]*chat{}
		}
		m.chats[c.id] = c
	}
	m.chatCur, m.chatOn, m.mode, m.pick = c, true, modeChat, false
	m.msg = ""
}

// chatPrompt arma lo que se manda: con sesión, el contexto solo la primera vez;
// sin sesión, contexto + historial cada vez.
func (m *model) chatPrompt(c *chat, tpl, question string) string {
	var b strings.Builder
	withSession := strings.Contains(tpl, "{session")
	if !withSession || !c.sent {
		b.WriteString("Eres un asistente dentro de tasktui, un gestor de tareas en la terminal. ")
		b.WriteString("Responde en español, breve y práctico. Esta es la tarea sobre la que el usuario quiere conversar:\n\n")
		if t := taskByID(m.store, c.id); t != nil {
			b.WriteString(m.agentContext(t))
		} else {
			b.WriteString("# " + c.title + "\n")
		}
		b.WriteString("\n")
	}
	if !withSession && len(c.msgs) > 1 {
		b.WriteString("Conversación hasta ahora:\n")
		for _, l := range c.msgs[:len(c.msgs)-1] {
			switch l.who {
			case "tú":
				b.WriteString("Usuario: " + l.text + "\n")
			case "ia":
				b.WriteString("Asistente: " + l.text + "\n")
			}
		}
		b.WriteString("\n")
	}
	if !withSession || !c.sent {
		b.WriteString("Mensaje del usuario: ")
	}
	b.WriteString(question)
	return b.String()
}

// sendChat manda el texto del usuario al agente (en segundo plano).
func (m *model) sendChat(c *chat, text string) tea.Cmd {
	_, cmds := store.ChatConfig()
	tpl, ok := cmds[c.agent]
	if !ok {
		c.msgs = append(c.msgs, chatLine{"sis", fmt.Sprintf("Agente «%s» sin plantilla en [chat]", c.agent)})
		return nil
	}
	c.msgs = append(c.msgs, chatLine{"tú", text})
	f, err := os.CreateTemp("", "tasktui-chat-*.md")
	if err != nil {
		c.msgs = append(c.msgs, chatLine{"sis", "Error: " + err.Error()})
		return nil
	}
	path := f.Name()
	_, werr := f.WriteString(m.chatPrompt(c, tpl, text))
	f.Close()
	if werr != nil {
		os.Remove(path)
		c.msgs = append(c.msgs, chatLine{"sis", "Error: " + werr.Error()})
		return nil
	}
	flag := "--session-id " + c.session
	if c.sent {
		flag = "--resume " + c.session
	}
	line := strings.NewReplacer(
		"{prompt}", `"$(cat `+shq(path)+`)"`,
		"{session_flag}", flag,
		"{session}", c.session,
	).Replace(tpl)
	_, _, dirs := store.AgentConfig()
	dir := ""
	if t := taskByID(m.store, c.id); t != nil {
		dir = dirs[t.Project]
	}
	c.running, c.since, c.scroll = true, time.Now(), 0
	id := c.id
	run := func() tea.Msg {
		sh := os.Getenv("SHELL")
		if sh == "" {
			sh = "/bin/zsh"
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, sh, "-ic", line)
		cmd.Dir = dir
		out, err := cmd.Output()
		text := strings.TrimSpace(string(out))
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				err = fmt.Errorf("%s", cleanStderr(string(ee.Stderr)))
			}
			if ctx.Err() != nil {
				err = fmt.Errorf("tardó más de 5 minutos")
			}
		}
		return chatDoneMsg{id: id, text: text, err: err, prompt: path}
	}
	return tea.Batch(run, chatTick())
}

// cleanStderr quita el ruido de la shell interactiva y deja las últimas líneas.
func cleanStderr(s string) string {
	var keep []string
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.Contains(l, "can't change option") || strings.Contains(l, "no job control") {
			continue
		}
		keep = append(keep, l)
	}
	if len(keep) == 0 {
		return "el agente terminó con error"
	}
	if len(keep) > 3 {
		keep = keep[len(keep)-3:]
	}
	return strings.Join(keep, " · ")
}

func (m *model) finishChat(d chatDoneMsg) tea.Cmd {
	os.Remove(d.prompt)
	c := m.chats[d.id]
	if c == nil {
		return nil
	}
	c.running = false
	switch {
	case d.err != nil:
		c.msgs = append(c.msgs, chatLine{"sis", "Error: " + d.err.Error()})
		if !c.sent {
			c.session = newSession() // la primera falló: una sesión nueva para reintentar
		}
	case d.text == "":
		c.msgs = append(c.msgs, chatLine{"sis", "(respuesta vacía)"})
	default:
		c.sent = true
		c.msgs = append(c.msgs, chatLine{"ia", d.text})
	}
	if !m.chatOn || m.chatCur != c {
		m.msg = "Respuesta lista en el chat de «" + truncate(c.title, 30) + "» (c)"
	}
	// El agente pudo cambiar tareas con la CLI: sincroniza.
	return m.sync(false)
}

func (m *model) anyChatRunning() bool {
	for _, c := range m.chats {
		if c.running {
			return true
		}
	}
	return false
}

// ---------- teclado ----------

func (m *model) onChatKey(k tea.KeyMsg) tea.Cmd {
	c := m.chatCur
	if c == nil {
		m.mode = modeNormal
		return nil
	}
	if m.pick {
		names := chatNames()
		switch k.String() {
		case "esc", "ctrl+g":
			m.pick = false
		case "up", "k":
			m.pickSel = max(m.pickSel-1, 0)
		case "down", "j":
			m.pickSel = min(m.pickSel+1, len(names)-1)
		case "enter":
			if m.pickSel < len(names) && names[m.pickSel] != c.agent {
				c.agent, c.session, c.sent = names[m.pickSel], newSession(), false
				c.msgs = append(c.msgs, chatLine{"sis", "Agente: " + c.agent + " (conversación nueva en el agente)"})
			}
			m.pick = false
		}
		return nil
	}
	switch k.Type {
	case tea.KeyEsc:
		if len(c.in.buf) > 0 {
			c.in.set("")
			return nil
		}
		m.chatOn, m.mode = false, modeNormal
	case tea.KeyTab:
		m.mode = modeNormal // el panel se queda; c vuelve a darle el foco
	case tea.KeyCtrlG:
		m.pick, m.pickSel = true, 0
		for i, n := range chatNames() {
			if n == c.agent {
				m.pickSel = i
			}
		}
	case tea.KeyEnter:
		text := strings.TrimSpace(c.in.text())
		if text == "" || c.running {
			return nil
		}
		c.in.set("")
		return m.sendChat(c, text)
	case tea.KeyUp:
		c.scroll++
	case tea.KeyDown:
		c.scroll = max(c.scroll-1, 0)
	case tea.KeyPgUp:
		c.scroll += 10
	case tea.KeyPgDown:
		c.scroll = max(c.scroll-10, 0)
	default:
		c.in.handle(k)
	}
	return nil
}

// ---------- dibujo ----------

func (m *model) chatLines(c *chat, w int) []string {
	var out []string
	for _, l := range c.msgs {
		label, color := "tú", cyanC
		switch l.who {
		case "ia":
			label, color = "ia", greenC
		case "sis":
			label, color = "··", dimC
		}
		for i, part := range strings.Split(l.text, "\n") {
			for j, seg := range wrap(part, max(w-5, 8)) {
				lead := "    "
				if i == 0 && j == 0 {
					lead = st(fmt.Sprintf("%-3s ", label), color, true, false, false)
				}
				txt := seg
				if l.who == "sis" {
					txt = st(seg, dimC, false, false, false)
				}
				out = append(out, lead+txt)
			}
		}
		out = append(out, "")
	}
	if c.running {
		dots := strings.Repeat("·", int(time.Since(c.since)/(300*time.Millisecond))%4)
		out = append(out, st("ia  ", greenC, true, false, false)+st(fmt.Sprintf("pensando%s (%ds)", dots, int(time.Since(c.since).Seconds())), dimC, false, false, false))
	}
	return out
}

func (m *model) drawChat(w, h int) []string {
	c := m.chatCur
	inner := w - 2
	vis := max(h-2-4, 1)
	var lines []string
	if len(c.msgs) == 0 && !c.running {
		lines = []string{"", center(st("Pregunta sobre esta tarea", dimC, false, false, false), inner),
			center(st(truncate(c.title, inner-4), hintC, false, false, false), inner)}
	} else {
		lines = m.chatLines(c, inner)
	}
	c.scroll = min(max(c.scroll, 0), max(len(lines)-vis, 0))
	end := len(lines) - c.scroll
	start := max(end-vis, 0)
	body := append([]string(nil), lines[start:end]...)
	for len(body) < vis {
		body = append(body, "")
	}
	hint := " Enter enviar · Ctrl+G agente · Tab lista · Esc cerrar"
	if m.mode != modeChat {
		hint = " c: volver al chat"
	}
	body = append(body, st(truncate(hint, inner), dimC, false, false, false))
	prompt := st("❯ ", accent, true, false, false)
	field := m.chatField(c, inner-6)
	if m.mode != modeChat {
		field = st(truncate("…", inner-6), dimC, false, false, false)
	}
	body = append(body, box("Pregunta", inner, 3, []string{" " + prompt + field}, m.mode == modeChat)...)
	title := "Chat · " + c.agent
	if len(lines) > vis {
		title = scrollTitle(title, start, len(lines), vis)
	}
	return box(title, w, h, body, m.mode == modeChat)
}

func (m *model) chatField(c *chat, avail int) string {
	saved := m.input
	m.input = c.in
	s := m.inputLine(avail)
	m.input = saved
	return s
}

// drawPicker dibuja el diálogo de agente/modelo sobre el marco.
func (m *model) drawPicker(frame []string) []string {
	names := chatNames()
	def, _ := store.ChatConfig()
	w := 46
	for _, n := range names {
		w = max(w, width(n)+14)
	}
	w = min(w, m.w-4)
	lines := []string{""}
	for i, n := range names {
		mark := "  "
		if i == m.pickSel {
			mark = st("› ", accent, true, false, false)
		}
		label := n
		if n == m.chatCur.agent {
			label += st("  (actual)", dimC, false, false, false)
		} else if n == def {
			label += st("  (por defecto)", dimC, false, false, false)
		}
		lines = append(lines, " "+mark+plain(label, i == m.pickSel))
	}
	lines = append(lines, "", st(" ↑↓ elegir · Enter aceptar · Esc cancelar", dimC, false, false, false))
	h := min(len(lines)+2, m.h-2)
	return overlay(frame, box(" Agente / modelo ", w, h, lines, true), (m.w-w)/2, max((m.h-h)/3, 0))
}
