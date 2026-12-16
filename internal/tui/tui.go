// Package tui es la interfaz de terminal de tasktui (Bubble Tea).
package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/alfonsoHR98/tasktui/internal/core"
	"github.com/alfonsoHR98/tasktui/internal/store"
)

type sideKind int

const (
	sideHeader sideKind = iota
	sideView
)

type sideItem struct {
	label string
	kind  sideKind
	view  core.View
	count int
}

type row struct {
	header string // si no está vacío, es un encabezado de grupo
	pos    store.Pos
}

type focus int

const (
	focusSide focus = iota
	focusList
)

type inputKind int

const (
	inAdd inputKind = iota
	inEdit
	inSchedule
	inNote
	inSearch
	inEditNote // editar la nota m.inNoteN de la tarea inID
	inClose    // comentario de cierre de la tarea inID (o de m.inIDs)
	inMove     // proyecto al que mover la tarea inID (o m.inIDs)
)

type mode int

const (
	modeNormal mode = iota
	modeInput
	modeConfirm
	modeHelp
	modeDetail // detalle de la tarea a pantalla completa
	modeChat   // escribiendo en el panel de chat con IA
)

type model struct {
	store store.Store
	today core.Date
	w, h  int

	side    []sideItem
	sideIdx int
	view    core.View

	rows     []row
	taskRows []int // índices de rows que son tareas
	sel      int
	selID    string
	scroll   int
	dScroll  int    // primera línea visible del panel Detalle
	dID      string // tarea a la que pertenece dScroll
	fScroll  int    // primera línea visible del detalle a pantalla completa
	fromDet  bool   // la captura se abrió desde el detalle a pantalla completa
	noteSel  int    // nota elegida en el detalle a pantalla completa (1-based, 0 = ninguna)
	inNoteN  int    // número de la nota que se edita (inEditNote)
	confNote int    // número de la nota a borrar en Confirm (0 = no es una nota)
	confDet  bool   // la confirmación se abrió desde el detalle a pantalla completa

	focus     focus
	mode      mode
	chats     map[string]*chat // chat con IA por tarea
	chatCur   *chat            // el que muestra el panel
	chatOn    bool             // panel de chat visible (reemplaza al Detalle)
	pick      bool             // selector de agente abierto
	newProjOK string           // proyecto nuevo ya avisado: el siguiente Enter lo crea
	pickSel   int
	inKind    inputKind
	inID      string          // id de la tarea de Edit/Schedule/Note/Confirm
	inProj    string          // proyecto a eliminar en Confirm (vacío si es una tarea)
	inIDs     []string        // tareas de una captura o confirmación de lote (vacío si es una sola)
	marked    map[string]bool // tareas marcadas con «v», por id
	helpOff   int             // desplazamiento de la ayuda cuando no cabe
	input     input
	query     string
	showDone  bool
	msg       string
	pendingG  bool
	sugg      int
	undo      []undoEntry
	quitting  bool

	// Sincronización con el almacén (en remoto, la red va fuera del hilo de la UI).
	syncing    bool      // hay una sincronización en curso
	syncManual bool      // la en curso la pidió el usuario con «r»
	syncGen    int       // se incrementa con cada mutación: descarta lecturas viejas
	lastSync   time.Time // última sincronización correcta
	syncErr    string    // motivo corto del último fallo ("" si la última fue bien)
	pending    bool      // llegó un cambio en vivo durante una sync o escritura: repetir al terminar

	// Conexión en vivo (solo con un almacén que implemente store.Watcher).
	live       *store.Live
	liveCancel context.CancelFunc
	liveSeen   uint64 // cambios en vivo ya atendidos
}

// undoEntry guarda el estado antes y después de una acción para deshacer solo eso.
type undoEntry struct{ before, after store.Snapshot }

// syncInterval es cada cuánto se sincroniza solo.
const syncInterval = 10 * time.Second

// liveBackup es cada cuánto se sincroniza de respaldo cuando la conexión en vivo
// está activa (el tick sigue siendo de syncInterval, pero se omite si hubo una
// sincronización hace menos de esto).
const liveBackup = 60 * time.Second

type tickMsg time.Time

// liveMsg avisa de que la conexión en vivo señalizó algo (cambio o cambio de
// estado). closed indica que la escucha terminó.
type liveMsg struct{ closed bool }

// syncedMsg es el resultado de una sincronización.
type syncedMsg struct {
	data   store.Fetched
	err    error
	manual bool
	gen    int
}

// descMsg llega al terminar de editar la descripción en $EDITOR.
type descMsg struct {
	id, path, before string
	err              error
}

// Run abre la TUI.
func Run(s store.Store) error {
	applyTheme(store.Theme())
	m := newModel(s)
	defer m.stopLive()
	_, err := tea.NewProgram(m, tea.WithAltScreen(), tea.WithReportFocus()).Run()
	return err
}

func newModel(s store.Store) *model {
	m := &model{store: s, today: core.Today(), view: core.View{Kind: core.ViewToday}, focus: focusList, lastSync: time.Now()}
	m.refresh()
	m.msg = s.Notice()
	return m
}

func tick() tea.Cmd { return tea.Tick(syncInterval, func(t time.Time) tea.Msg { return tickMsg(t) }) }

func (m *model) Init() tea.Cmd { return tea.Batch(tick(), m.startLive()) }

// ---------- conexión en vivo ----------

// startLive arranca la escucha de cambios si el almacén la ofrece.
func (m *model) startLive() tea.Cmd {
	w, ok := m.store.(store.Watcher)
	if !ok || m.live != nil {
		return nil
	}
	var ctx context.Context
	ctx, m.liveCancel = context.WithCancel(context.Background())
	m.live = w.Watch(ctx)
	return waitLive(m.live)
}

// stopLive cierra la conexión en vivo.
func (m *model) stopLive() {
	if m.liveCancel != nil {
		m.liveCancel()
	}
}

// waitLive espera la siguiente señal de la conexión en vivo.
func waitLive(l *store.Live) tea.Cmd {
	return func() tea.Msg {
		_, ok := <-l.C
		return liveMsg{closed: !ok}
	}
}

// liveOn indica que la conexión en vivo está activa.
func (m *model) liveOn() bool { return m.live != nil && m.live.Connected() }

// onLive atiende una señal en vivo: si hubo cambios, sincroniza (o lo deja
// pendiente si ya hay una descarga en curso o el usuario está escribiendo).
func (m *model) onLive(msg liveMsg) tea.Cmd {
	if msg.closed {
		return nil // sin eventos (servidor viejo) o cerrada: queda el sondeo de siempre
	}
	cmd := waitLive(m.live)
	if n := m.live.Changes(); n != m.liveSeen {
		m.liveSeen = n
		m.pending = true
	}
	return tea.Batch(cmd, m.flushPending())
}

// flushPending lanza la sincronización pendiente si ya se puede.
func (m *model) flushPending() tea.Cmd {
	if !m.pending || m.syncing || !m.autoSyncOK() {
		return nil
	}
	m.pending = false
	return m.sync(false)
}

// ---------- sincronización ----------

// sync lanza una sincronización. Con un almacén remoto la descarga va en un
// tea.Cmd (fuera del hilo de Update); en local se recarga de disco aquí mismo.
// Si ya hay una en curso no lanza otra (salvo para marcarla como manual).
func (m *model) sync(manual bool) tea.Cmd {
	if m.syncing {
		if manual {
			m.syncManual = true
		}
		return nil
	}
	f, ok := m.store.(store.Fetcher)
	if !ok {
		err := m.store.Reload()
		m.finishSync(syncedMsg{err: err, manual: manual, gen: m.syncGen}, true)
		return nil
	}
	m.syncing, m.syncManual = true, manual
	gen := m.syncGen
	return func() tea.Msg {
		data, err := f.Fetch()
		return syncedMsg{data: data, err: err, manual: manual, gen: gen}
	}
}

// shortErr resume un error de red en pocas palabras para la barra.
func shortErr(err error) string {
	var ne *store.NetError
	s := err.Error()
	switch {
	case strings.Contains(s, "timeout") || strings.Contains(s, "deadline"):
		return "tiempo agotado"
	case errors.As(err, &ne):
		return "no responde el servidor"
	}
	return truncate(s, 40)
}

// finishSync aplica el resultado de una sincronización (en el hilo de la UI).
func (m *model) finishSync(msg syncedMsg, local bool) {
	if !local {
		m.syncing = false
		if msg.gen != m.syncGen && msg.err == nil {
			return // hubo una mutación mientras tanto: esta lectura ya es vieja
		}
	}
	manual := msg.manual || m.syncManual
	m.syncManual = false
	if local && msg.err != nil {
		m.msg = "Error: " + msg.err.Error()
		return
	}
	if msg.err != nil {
		first := m.syncErr == ""
		m.syncErr = shortErr(msg.err)
		if manual || first {
			m.msg = "⚠ sin conexión: " + m.syncErr
		}
		return
	}
	changed := true
	if f, ok := m.store.(store.Fetcher); ok && !local {
		changed = f.Apply(msg.data)
	}
	recovered := m.syncErr != ""
	m.syncErr, m.lastSync = "", time.Now()
	if changed || m.today != core.Today() {
		m.refresh()
	}
	switch {
	case local && manual:
		m.msg = "Recargado"
	case manual && changed:
		m.msg = "✓ sincronizado"
	case manual:
		m.msg = "✓ sin cambios"
	case recovered:
		m.msg = "✓ conexión recuperada"
	}
}

// syncAge es la antigüedad de la última sincronización, para la barra.
func (m *model) syncAge() string {
	d := time.Since(m.lastSync)
	switch {
	case d < 3*time.Second:
		return "ahora"
	case d < time.Minute:
		return fmt.Sprintf("hace %ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("hace %dm", int(d.Minutes()))
	}
	return fmt.Sprintf("hace %dh", int(d.Hours()))
}

// autoSyncOK: se sincroniza solo salvo mientras el usuario escribe o confirma.
func (m *model) autoSyncOK() bool { return m.mode == modeNormal || m.mode == modeDetail }

// ---------- estado ----------

func (m *model) selectedPos() (store.Pos, bool) {
	if m.sel < 0 || m.sel >= len(m.taskRows) {
		return store.Pos{}, false
	}
	r := m.rows[m.taskRows[m.sel]]
	if r.header != "" {
		return store.Pos{}, false
	}
	return r.pos, true
}

func (m *model) selected() *core.Task {
	p, ok := m.selectedPos()
	if !ok {
		return nil
	}
	return m.store.TaskAt(p)
}

func (m *model) syncSel() {
	m.selID = ""
	if t := m.selected(); t != nil && t.ID != nil {
		m.selID = *t.ID
	}
	// Al cambiar de tarea, el detalle vuelve al principio.
	if m.selID != m.dID {
		m.dID, m.dScroll, m.fScroll, m.noteSel = m.selID, 0, 0, 0
	}
}

func (m *model) countOpen(f func(*core.Task) bool) int {
	n := 0
	for _, e := range m.store.Tasks() {
		if !e.Task.Done && f(e.Task) {
			n++
		}
	}
	return n
}

func (m *model) refresh() {
	m.today = core.Today()
	today := m.today
	side := []sideItem{
		{"▣ Inbox", sideView, core.View{Kind: core.ViewInbox}, m.countOpen(func(t *core.Task) bool { return t.Project == core.Inbox })},
		{"◉ Hoy", sideView, core.View{Kind: core.ViewToday}, m.countOpen(func(t *core.Task) bool { return t.Due != nil && !t.Due.After(today) })},
		{"◷ Próximos", sideView, core.View{Kind: core.ViewUpcoming}, m.countOpen(func(t *core.Task) bool { return t.Due != nil && t.Due.After(today) })},
		{"≡ Todas", sideView, core.View{Kind: core.ViewAll}, m.countOpen(func(*core.Task) bool { return true })},
		{"✓ Registro", sideView, core.View{Kind: core.ViewLog}, 0},
		{"PROYECTOS", sideHeader, core.View{}, 0},
	}
	for _, p := range m.store.Projects() {
		if p == core.Inbox {
			continue
		}
		p := p
		side = append(side, sideItem{"▸ " + p, sideView, core.View{Kind: core.ViewProject, Name: p}, m.countOpen(func(t *core.Task) bool { return t.Project == p })})
	}
	if labels := store.Labels(m.store); len(labels) > 0 {
		side = append(side, sideItem{"ETIQUETAS", sideHeader, core.View{}, 0})
		for _, l := range labels {
			side = append(side, sideItem{"# " + l.Name, sideView, core.View{Kind: core.ViewLabel, Name: l.Name}, l.Open})
		}
	}
	m.side = side
	for i, it := range m.side {
		if it.kind == sideView && it.view == m.view {
			m.sideIdx = i
		}
	}

	m.rows, m.taskRows = nil, nil
	for _, g := range store.View(m.store, m.view, today, m.showDone, m.query) {
		if g.Title != nil {
			m.rows = append(m.rows, row{header: *g.Title})
		}
		for _, p := range g.Items {
			m.taskRows = append(m.taskRows, len(m.rows))
			m.rows = append(m.rows, row{pos: p})
		}
	}
	// Mantener la selección en la misma tarea si sigue visible.
	if m.selID != "" {
		found := false
		for i := range m.taskRows {
			m.sel = i
			if t := m.selected(); t != nil && t.ID != nil && *t.ID == m.selID {
				found = true
				break
			}
		}
		if !found {
			m.sel = min(m.sel, max(len(m.taskRows)-1, 0))
		}
	}
	m.sel = min(m.sel, max(len(m.taskRows)-1, 0))
	m.syncSel()
	m.pruneMarks()
}

func (m *model) setView(v core.View) {
	m.view = v
	m.marked = nil
	m.sel, m.selID, m.scroll, m.dScroll, m.fScroll = 0, "", 0, 0, 0
	m.refresh()
}

// countOpenAll cuenta todas las tareas del proyecto, pendientes o no.
func (m *model) countOpenAll(project string) int {
	n := 0
	for _, e := range m.store.Tasks() {
		if strings.EqualFold(e.Task.Project, project) {
			n++
		}
	}
	return n
}

func (m *model) moveSide(delta int) {
	for i := m.sideIdx + delta; i >= 0 && i < len(m.side); i += delta {
		if m.side[i].kind == sideView {
			m.sideIdx = i
			m.setView(m.side[i].view)
			return
		}
	}
}

func (m *model) moveSel(delta int) {
	if len(m.taskRows) == 0 {
		return
	}
	m.sel = min(max(m.sel+delta, 0), len(m.taskRows)-1)
	m.syncSel()
}

// mutate ejecuta un cambio guardando una copia para poder deshacer.
// f devuelve el mensaje y, opcionalmente, el id a seleccionar.
func (m *model) mutate(f func(s store.Store) (string, string, error)) {
	if err := m.store.Reload(); err != nil {
		m.msg = "Error: " + err.Error()
		return
	}
	snap, snapErr := m.store.Snapshot()
	m.syncGen++ // cualquier lectura en vuelo queda obsoleta
	msg, sel, err := f(m.store)
	if err != nil {
		m.msg = "Error: " + err.Error()
	} else {
		// Sin cambios reales (p. ej. «Ya estaba completada») no hay nada que deshacer.
		if after, aerr := m.store.Snapshot(); snapErr == nil && aerr == nil && !reflect.DeepEqual(snap, after) {
			m.pushUndo(undoEntry{snap, after})
		}
		m.msg = msg
		if sel != "" {
			m.selID = sel
		}
	}
	m.refresh()
}

func (m *model) openInput(kind inputKind, id, prefill string) {
	m.input.set(prefill)
	m.inKind, m.inID, m.mode = kind, id, modeInput
	m.sugg = 0
}

func (m *model) defaultProject() string {
	if m.view.Kind == core.ViewProject {
		return m.view.Name
	}
	return core.Inbox
}

// ---------- autocompletado de +Proyecto y #etiqueta ----------

// completions devuelve dónde empieza la palabra en el cursor y las opciones.
func (m *model) completions() (int, []string) {
	if m.mode == modeInput && m.inKind == inMove {
		return m.moveCompletions()
	}
	if m.mode != modeInput || (m.inKind != inAdd && m.inKind != inEdit) {
		return 0, nil
	}
	buf := m.input.buf[:m.input.cur]
	start := 0
	for i := len(buf) - 1; i >= 0; i-- {
		if buf[i] == ' ' {
			start = i + 1
			break
		}
	}
	word := []rune(string(buf[start:]))
	if len(word) == 0 {
		return 0, nil
	}
	prefix := word[0]
	partial := strings.ToLower(strings.ReplaceAll(string(word[1:]), "_", " "))
	var names []string
	switch prefix {
	case '+':
		names = m.store.Projects()
		partial = core.ProjectKey(partial) // «+ramirez» también sugiere «Ramírez Medellín»
	case '#', '@':
		for _, l := range store.Labels(m.store) {
			names = append(names, l.Name)
		}
	default:
		return 0, nil
	}
	var found []string
	for _, n := range names {
		low := strings.ToLower(n)
		if prefix == '+' {
			low = core.ProjectKey(n)
		}
		if strings.Contains(low, partial) && low != partial {
			found = append(found, n)
		}
	}
	sortStable(found, func(a, b string) bool {
		la, lb := strings.ToLower(a), strings.ToLower(b)
		pa, pb := strings.HasPrefix(la, partial), strings.HasPrefix(lb, partial)
		if pa != pb {
			return pa
		}
		return la < lb
	})
	if len(found) > 6 {
		found = found[:6]
	}
	if len(found) == 0 {
		return 0, nil
	}
	out := make([]string, len(found))
	for i, n := range found {
		out[i] = string(prefix) + strings.ReplaceAll(n, " ", "_")
	}
	return start, out
}

func sortStable(s []string, less func(a, b string) bool) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && less(s[j], s[j-1]); j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func (m *model) acceptCompletion() {
	start, opts := m.completions()
	if len(opts) == 0 {
		return
	}
	chosen := []rune(opts[min(m.sugg, len(opts)-1)] + " ")
	if m.inKind == inMove { // el nombre entero, sin espacio final
		chosen = chosen[:len(chosen)-1]
	}
	rest := append([]rune(nil), m.input.buf[m.input.cur:]...)
	m.input.buf = append(append(append([]rune(nil), m.input.buf[:start]...), chosen...), rest...)
	m.input.cur = start + len(chosen)
	m.sugg = 0
}

// ---------- teclado ----------

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case tickMsg:
		// Siempre (sin depender de la actividad): trae lo que cambió fuera, p. ej. por MCP.
		if m.autoSyncOK() {
			// Con la conexión en vivo solo se sincroniza de respaldo si lleva rato sin hacerlo.
			if m.liveOn() && time.Since(m.lastSync) < liveBackup {
				return m, tick()
			}
			return m, tea.Batch(tick(), m.sync(false))
		}
		return m, tick()
	case tea.FocusMsg:
		if m.autoSyncOK() {
			return m, m.sync(false)
		}
	case syncedMsg:
		m.finishSync(msg, false)
		return m, m.flushPending()
	case liveMsg:
		return m, m.onLive(msg)
	case descMsg:
		return m, m.finishDescription(msg)
	case agentMsg:
		return m, m.finishAgent(msg)
	case chatDoneMsg:
		return m, m.finishChat(msg)
	case chatTickMsg:
		if m.anyChatRunning() {
			return m, chatTick()
		}
	case tea.KeyMsg:
		cmd := m.onKey(msg)
		if m.quitting {
			return m, tea.Quit
		}
		return m, tea.Batch(cmd, m.flushPending())
	}
	return m, nil
}

func (m *model) onKey(k tea.KeyMsg) tea.Cmd {
	if k.Type == tea.KeyCtrlC {
		m.quitting = true
		return nil
	}
	switch m.mode {
	case modeHelp:
		if m.scrollHelp(k.String()) {
			return nil
		}
		m.mode, m.helpOff = modeNormal, 0
	case modeConfirm:
		id, proj, note, det, ids := m.inID, m.inProj, m.confNote, m.confDet, m.inIDs
		m.mode, m.inProj, m.confNote, m.confDet, m.inIDs = modeNormal, "", 0, false, nil
		if det {
			m.mode = modeDetail
		}
		if k.String() == "y" || k.String() == "Y" {
			if len(ids) > 0 {
				m.mutateMany(ids, func(n int) string { return plural(n, "tarea eliminada", "tareas eliminadas") + " · u deshace" },
					func(s store.Store, id string) (bool, error) {
						if taskByID(s, id) == nil {
							return false, nil
						}
						return true, s.Delete(id)
					})
				return nil
			}
			if note > 0 {
				m.mutate(func(s store.Store) (string, string, error) {
					return fmt.Sprintf("Nota %d borrada · u deshace", note), "", s.DeleteNote(id, note)
				})
				if t := m.selected(); t != nil && m.noteSel > len(t.Notes) {
					m.noteSel = len(t.Notes)
				}
				return nil
			}
			if proj != "" {
				m.mutate(func(s store.Store) (string, string, error) {
					n, err := s.DeleteProject(proj)
					return fmt.Sprintf("Proyecto «%s» eliminado (%d tareas) · u deshace", proj, n), "", err
				})
				if !strings.HasPrefix(m.msg, "Error") {
					msg := m.msg
					m.setView(core.View{Kind: core.ViewToday})
					m.msg = msg
				}
				return nil
			}
			m.mutate(func(s store.Store) (string, string, error) {
				return "Eliminada", "", s.Delete(id)
			})
		} else {
			m.msg = "Cancelado"
		}
	case modeInput:
		return m.onInputKey(k)
	case modeDetail:
		return m.onDetailKey(k)
	case modeChat:
		return m.onChatKey(k)
	default:
		return m.onNormalKey(k)
	}
	return nil
}

func (m *model) onInputKey(k tea.KeyMsg) tea.Cmd {
	switch k.Type {
	case tea.KeyEsc:
		if m.inKind == inSearch {
			m.query = ""
			m.refresh()
		}
		if m.inKind == inClose || m.inKind == inMove {
			m.msg = "Cancelado"
		}
		m.inIDs = nil
		m.closeInput()
	case tea.KeyEnter:
		m.closeInput()
		return m.submit()
	case tea.KeyTab:
		m.acceptCompletion()
	case tea.KeyDown, tea.KeyUp:
		if _, opts := m.completions(); len(opts) > 0 {
			n := len(opts)
			if k.Type == tea.KeyDown {
				m.sugg = (m.sugg + 1) % n
			} else {
				m.sugg = (m.sugg + n - 1) % n
			}
		}
	default:
		m.sugg = 0
		m.input.handle(k)
		if m.inKind == inSearch {
			m.query = m.input.text()
			m.sel = 0
			m.refresh()
		}
	}
	return nil
}

func (m *model) onNormalKey(k tea.KeyMsg) tea.Cmd {
	m.msg = ""
	key := k.String()
	if key == " " {
		key = "space"
	}
	if m.pendingG {
		m.pendingG = false
		switch key {
		case "g":
			m.sel = 0
			m.syncSel()
		case "i":
			m.setView(core.View{Kind: core.ViewInbox})
		case "t":
			m.setView(core.View{Kind: core.ViewToday})
		case "u", "p":
			m.setView(core.View{Kind: core.ViewUpcoming})
		case "a":
			m.setView(core.View{Kind: core.ViewAll})
		case "r":
			m.setView(core.View{Kind: core.ViewLog})
		}
		return nil
	}
	side := m.focus == focusSide
	switch key {
	case "q":
		m.quitting = true
	case "?":
		m.mode, m.helpOff = modeHelp, 0
	case "g":
		m.pendingG = true
	case "G":
		m.sel = max(len(m.taskRows)-1, 0)
		m.syncSel()
	case "tab", "shift+tab":
		if side {
			m.focus = focusList
		} else {
			m.focus = focusSide
		}
	case "J", "ctrl+d", "pgdown":
		m.scrollDetail(1, key != "J", 1)
	case "K", "ctrl+u", "pgup":
		m.scrollDetail(1, key != "K", -1)
	case "o":
		if m.selected() != nil {
			m.mode, m.fScroll, m.noteSel = modeDetail, 0, 0
		}
	case "h", "left":
		m.focus = focusSide
	case "l", "right", "enter":
		m.focus = focusList
	case "j", "down":
		if side {
			m.moveSide(1)
		} else {
			m.moveSel(1)
		}
	case "k", "up":
		if side {
			m.moveSide(-1)
		} else {
			m.moveSel(-1)
		}
	case "a":
		m.openInput(inAdd, "", "")
	case "/":
		m.openInput(inSearch, "", m.query)
	case "esc":
		if len(m.marked) > 0 {
			m.marked = nil
			return nil
		}
		if m.chatOn && m.query == "" {
			m.chatOn = false
			return nil
		}
		m.query = ""
		m.refresh()
	case "H":
		m.showDone = !m.showDone
		if m.showDone {
			m.msg = "Mostrando completadas"
		} else {
			m.msg = "Ocultando completadas"
		}
		m.refresh()
	case "u":
		if n := len(m.undo); n > 0 {
			e := m.undo[n-1]
			m.undo = m.undo[:n-1]
			m.syncGen++
			var skipped int
			var err error
			if u, ok := m.store.(store.Undoer); ok {
				skipped, err = u.Undo(e.before, e.after)
			} else {
				err = m.store.Restore(e.before)
			}
			switch {
			case err != nil:
				m.msg = "Error: " + err.Error()
			case skipped > 0:
				m.msg = fmt.Sprintf("Deshecho (omití %d modificadas por otro)", skipped)
			default:
				m.msg = "Deshecho"
			}
			m.refresh()
		} else {
			m.msg = "Nada que deshacer"
		}
	case "d":
		if side {
			if m.view.Kind != core.ViewProject {
				m.msg = "Sitúate en un proyecto para eliminarlo"
				return nil
			}
			m.inProj, m.mode = m.view.Name, modeConfirm
			return nil
		}
		return m.onTaskKey(key)
	case "r":
		return m.sync(true)
	default:
		return m.onTaskKey(key)
	}
	return nil
}

// closeInput cierra la captura y vuelve al modo desde el que se abrió.
func (m *model) closeInput() {
	m.mode = modeNormal
	if m.fromDet {
		m.mode, m.fromDet = modeDetail, false
	}
}

// scrollDetail desplaza el panel Detalle: lines líneas, o media página si
// half es verdadero; dir es +1 (bajar) o -1 (subir).
func (m *model) scrollDetail(lines int, half bool, dir int) {
	_, h := m.detailDims()
	total, vis := m.detailTotal(), max(h-2, 1)
	if half {
		lines = max(vis/2, 1)
	}
	m.dScroll = clampScroll(clampScroll(m.dScroll, total, vis)+dir*lines, total, vis)
}

// clampScroll acota el desplazamiento a [0, max(total-vis, 0)].
func clampScroll(s, total, vis int) int {
	return min(max(s, 0), max(total-vis, 0))
}

// onDetailKey: teclas del detalle a pantalla completa.
func (m *model) onDetailKey(k tea.KeyMsg) tea.Cmd {
	t := m.selected()
	if t == nil {
		m.mode = modeNormal
		return nil
	}
	m.msg = ""
	sel := m.noteSelFor(t)
	lines, spans := m.detailView(t, m.w-2, sel)
	total, vis := len(lines), max(m.h-1-2, 1)
	cur := clampScroll(m.fScroll, total, vis)
	key := k.String()
	switch key {
	case "]", "tab", "[", "shift+tab":
		if len(t.Notes) == 0 {
			m.msg = "Esta tarea no tiene notas · n añade una"
			return nil
		}
		if key == "]" || key == "tab" {
			sel = min(sel+1, len(t.Notes))
		} else {
			sel = max(sel-1, 0)
		}
		m.noteSel = sel
		if sel > 0 {
			// Desplaza lo justo para que la nota quede a la vista.
			_, spans = m.detailView(t, m.w-2, sel)
			if a, b := spans[sel-1][0], spans[sel-1][1]; a < cur {
				cur = a
			} else if b > cur+vis {
				cur = b - vis
			}
		}
	case "e", "x", "d":
		if sel == 0 && key == "x" && t.ID != nil {
			// Sin nota elegida, x actúa sobre la tarea: cerrar (con comentario) o reabrir.
			if t.Done {
				m.reopenTask(*t.ID)
				m.leaveDetailIfGone(*t.ID)
			} else {
				m.fromDet = true
				m.openInput(inClose, *t.ID, "")
			}
			return nil
		}
		if sel == 0 {
			m.msg = "] elegir nota"
			return nil
		}
		if t.ID == nil {
			m.msg = "Tarea completada sin id: edítala desde Obsidian"
			return nil
		}
		if key == "e" {
			m.fromDet, m.inNoteN = true, sel
			m.openInput(inEditNote, *t.ID, t.Notes[sel-1].Text)
		} else {
			m.inID, m.confNote, m.confDet, m.mode = *t.ID, sel, true, modeConfirm
		}
		return nil
	case "esc", "q", "o":
		m.mode = modeNormal
		return nil
	case "r":
		return m.sync(true)
	case "j", "down":
		cur++
	case "k", "up":
		cur--
	case "ctrl+d":
		cur += max(vis/2, 1)
	case "ctrl+u":
		cur -= max(vis/2, 1)
	case "pgdown", " ", "space":
		cur += max(vis-1, 1)
	case "pgup":
		cur -= max(vis-1, 1)
	case "g", "home":
		cur = 0
	case "G", "end":
		cur = total
	case "n", "i":
		if t.ID == nil {
			m.msg = "Tarea completada sin id: edítala desde Obsidian"
			return nil
		}
		if key == "i" {
			return m.editDescription(*t.ID, t.Description)
		}
		m.fromDet = true
		m.openInput(inNote, *t.ID, "")
		return nil
	}
	m.fScroll = clampScroll(cur, total, vis)
	return nil
}

// onTaskKey: teclas que actúan sobre la tarea seleccionada.
func (m *model) onTaskKey(key string) tea.Cmd {
	switch key {
	case "v":
		m.toggleMark()
		return nil
	case "V":
		m.markAll()
		return nil
	}
	// Con tareas marcadas, los atajos de lote actúan sobre todas ellas.
	if m.onBatchKey(key) {
		return nil
	}
	t := m.selected()
	if t == nil {
		return nil
	}
	if t.ID == nil {
		m.msg = "Tarea completada sin id: edítala desde Obsidian"
		return nil
	}
	id, today := *t.ID, m.today
	switch key {
	case "x":
		if t.Done {
			m.reopenTask(id)
		} else {
			m.openInput(inClose, id, "")
		}
	case "space":
		task := t.Clone()
		m.mutate(func(s store.Store) (string, string, error) {
			done, err := s.Toggle(id, "")
			switch {
			case err != nil:
				return "", "", err
			case done && task.Recurrence != nil:
				return "✓ Hecha · se repite " + task.Recurrence.ToES(), "", nil
			case done:
				return "✓ Completada", "", nil
			}
			return "Reabierta", "", nil
		})
	case "e":
		m.openInput(inEdit, id, core.ToQuick(t, today))
	case "s":
		var parts []string
		if t.Due != nil {
			parts = append(parts, t.Due.String())
		}
		if t.Time != nil {
			parts = append(parts, t.Time.String())
		}
		if t.Deadline != nil {
			parts = append(parts, "limit "+t.Deadline.String())
		}
		m.openInput(inSchedule, id, strings.Join(parts, " "))
	case "t":
		m.mutate(func(s store.Store) (string, string, error) {
			return "Para hoy", "", s.Update(id, func(t *core.Task) { t.Due = today.Ptr() })
		})
	case "T", "+", "-":
		m.postpone(key, []string{id})
	case "m":
		m.openInput(inMove, id, "")
	case "1", "2", "3", "4":
		p := int(key[0] - '0')
		m.mutate(func(s store.Store) (string, string, error) {
			return fmt.Sprintf("Prioridad p%d", p), "", s.Update(id, func(t *core.Task) { t.Priority = p })
		})
	case "d":
		m.inID, m.mode = id, modeConfirm
	case "i":
		return m.editDescription(id, t.Description)
	case "n":
		m.openInput(inNote, id, "")
	case "c":
		m.openChat(t)
	case "C":
		return m.openAgent(t, "")
	}
	return nil
}

func (m *model) submit() tea.Cmd {
	text := m.input.text()
	today := m.today
	q := core.ParseQuickIn(text, today, m.store.Projects())
	id, ids := m.inID, m.inIDs
	m.inIDs = nil
	// Un +Proyecto que no existe lo crearía en silencio (un error de tecleo basta):
	// la primera vez pide confirmar con otro Enter.
	if (m.inKind == inAdd || m.inKind == inEdit) && q.Project != nil {
		key := core.ProjectKey(*q.Project)
		if _, ok := core.MatchProject(m.store.Projects(), *q.Project); !ok && m.newProjOK != key {
			m.newProjOK = key
			m.openInput(m.inKind, id, text)
			m.msg = fmt.Sprintf("«%s» es un proyecto NUEVO: Enter otra vez para crearlo, o corrígelo", *q.Project)
			return nil
		}
	}
	m.newProjOK = ""
	if len(ids) > 0 && m.submitBatch(ids, text) {
		return nil
	}
	switch m.inKind {
	case inClose:
		m.closeTask(id, text)
		m.leaveDetailIfGone(id)
	case inMove:
		name, _ := m.moveName(text)
		if name == "" {
			m.msg = "Cancelado"
			return nil
		}
		m.moveTasks(ids0(id, ids), name)
	case inAdd:
		if q.Text == "" {
			m.msg = "La tarea necesita texto"
			return nil
		}
		t := core.NewTask(q.Text)
		t.Labels = q.Labels
		t.Priority = 4
		if q.Priority != nil {
			t.Priority = *q.Priority
		}
		t.Recurrence, t.Time, t.Deadline = q.Recurrence, q.Time, q.Deadline
		t.Due = q.Due
		if t.Due == nil && m.view.Kind == core.ViewToday {
			t.Due = today.Ptr()
		}
		if m.view.Kind == core.ViewLabel {
			found := false
			for _, x := range t.Labels {
				found = found || strings.EqualFold(x, m.view.Name)
			}
			if !found {
				t.Labels = append(t.Labels, m.view.Name)
			}
		}
		project := m.defaultProject()
		if q.Project != nil {
			project = *q.Project
		}
		m.mutate(func(s store.Store) (string, string, error) {
			newID, err := s.Add(t, project)
			return "Añadida en " + project, newID, err
		})
	case inEdit:
		if q.Text == "" {
			m.msg = "La tarea necesita texto"
			return nil
		}
		m.mutate(func(s store.Store) (string, string, error) {
			return "Guardada", "", s.Update(id, func(t *core.Task) { q.ApplyFull(t) })
		})
	case inNote:
		if strings.TrimSpace(text) == "" {
			return nil
		}
		m.mutate(func(s store.Store) (string, string, error) {
			return "Nota añadida", "", s.AddNote(id, text)
		})
	case inEditNote:
		if strings.TrimSpace(text) == "" {
			m.msg = "La nota está vacía (x la borra)"
			return nil
		}
		n := m.inNoteN
		m.mutate(func(s store.Store) (string, string, error) {
			return fmt.Sprintf("Nota %d guardada", n), "", s.EditNote(id, n, text)
		})
	case inSchedule:
		if strings.TrimSpace(text) != "" && q.Due == nil && q.Deadline == nil {
			m.msg = fmt.Sprintf("No entendí la fecha «%s»", text)
			return nil
		}
		m.mutate(func(s store.Store) (string, string, error) {
			err := s.Update(id, func(t *core.Task) {
				t.Due, t.Time, t.Deadline = q.Due, q.Time, q.Deadline
				if q.Recurrence != nil {
					t.Recurrence = q.Recurrence
				}
			})
			msg := "Sin fecha"
			if q.Due != nil {
				msg = "Fecha: " + core.Long(*q.Due, today)
			}
			return msg, "", err
		})
	}
	return nil
}

// ---------- descripción en $EDITOR ----------

func editorCommand() (string, []string) {
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		editor = "nano"
		for _, e := range []string{"nvim", "vim", "nano"} {
			if _, err := exec.LookPath(e); err == nil {
				editor = e
				break
			}
		}
	}
	parts := strings.Fields(editor)
	return parts[0], parts[1:]
}

func (m *model) editDescription(id, current string) tea.Cmd {
	path := fmt.Sprintf("%s/tasktui-%s.md", os.TempDir(), id)
	if err := os.WriteFile(path, []byte(current), 0o600); err != nil {
		m.msg = "Error: " + err.Error()
		return nil
	}
	name, args := editorCommand()
	c := exec.Command(name, append(args, path)...)
	return tea.ExecProcess(c, func(err error) tea.Msg { return descMsg{id: id, path: path, before: current, err: err} })
}

func (m *model) finishDescription(d descMsg) tea.Cmd {
	defer os.Remove(d.path)
	if d.err != nil {
		m.msg = "Error: El editor terminó con error"
		return nil
	}
	b, err := os.ReadFile(d.path)
	if err != nil {
		m.msg = "Error: " + err.Error()
		return nil
	}
	text := strings.TrimRight(string(b), " \t\r\n")
	if text == strings.TrimRight(d.before, " \t\r\n") {
		m.msg = "Descripción sin cambios"
		return nil
	}
	m.mutate(func(s store.Store) (string, string, error) {
		return "Descripción guardada", "", s.Update(d.id, func(t *core.Task) { t.Description = text })
	})
	return nil
}

// noteSelFor es la nota elegida en el detalle, acotada al número de notas de t
// (pueden haber cambiado tras sincronizar).
func (m *model) noteSelFor(t *core.Task) int {
	if t == nil {
		return 0
	}
	return min(max(m.noteSel, 0), len(t.Notes))
}

// ids0 es la lista de una sola tarea (o la de lote si la hay).
func ids0(id string, ids []string) []string {
	if len(ids) > 0 {
		return ids
	}
	return []string{id}
}
