package tui

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/alfonsoHR98/tasktui/internal/core"
	"github.com/alfonsoHR98/tasktui/internal/store"
)

// Cerrar con comentario, posponer, mover y selección múltiple.

// taskByID busca una tarea en el almacén (nil si no existe).
func taskByID(s store.Store, id string) *core.Task {
	p, ok := s.Find(id)
	if !ok {
		return nil
	}
	return s.TaskAt(p)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// shortDate es la fecha para mensajes: «mié 16 dic».
func shortDate(d, today core.Date) string { return strings.SplitN(core.Long(d, today), " · ", 2)[0] }

// ---------- marcas ----------

// visibleIDs son los ids de las tareas visibles, en el orden de la lista.
func (m *model) visibleIDs() []string {
	var out []string
	for _, ri := range m.taskRows {
		if t := m.store.TaskAt(m.rows[ri].pos); t != nil && t.ID != nil {
			out = append(out, *t.ID)
		}
	}
	return out
}

// markedIDs son las tareas marcadas, en el orden de la lista.
func (m *model) markedIDs() []string {
	if len(m.marked) == 0 {
		return nil
	}
	var out []string
	for _, id := range m.visibleIDs() {
		if m.marked[id] {
			out = append(out, id)
		}
	}
	return out
}

// pruneMarks descarta las marcas de tareas que ya no existen o no están a la vista:
// nunca se actúa sobre algo que no se ve.
func (m *model) pruneMarks() {
	if len(m.marked) == 0 {
		return
	}
	vis := map[string]bool{}
	for _, id := range m.visibleIDs() {
		vis[id] = true
	}
	for id := range m.marked {
		if !vis[id] {
			delete(m.marked, id)
		}
	}
	if len(m.marked) == 0 {
		m.marked = nil
	}
}

// toggleMark marca o desmarca la tarea seleccionada y baja una.
func (m *model) toggleMark() {
	t := m.selected()
	if t == nil {
		return
	}
	if t.ID == nil {
		m.msg = "Tarea sin id: no se puede marcar (edítala desde Obsidian)"
		return
	}
	if m.marked == nil {
		m.marked = map[string]bool{}
	}
	if m.marked[*t.ID] {
		delete(m.marked, *t.ID)
	} else {
		m.marked[*t.ID] = true
	}
	if len(m.marked) == 0 {
		m.marked = nil
	}
	m.moveSel(1)
}

// markAll marca todas las visibles, o desmarca todas si ya lo estaban.
func (m *model) markAll() {
	ids := m.visibleIDs()
	all := len(ids) > 0
	for _, id := range ids {
		all = all && m.marked[id]
	}
	if all || len(ids) == 0 {
		m.marked = nil
		return
	}
	m.marked = map[string]bool{}
	for _, id := range ids {
		m.marked[id] = true
	}
}

// ---------- lotes ----------

// mutateMany aplica f a cada id dentro de un Store.Batch y de UNA sola entrada de
// deshacer. f devuelve si cambió algo (false = se saltó). Si falla a medias, lo ya
// aplicado queda en la entrada de deshacer, el mensaje dice «Error tras N de M» y las
// tareas no procesadas siguen marcadas.
func (m *model) mutateMany(ids []string, okMsg func(applied int) string, f func(s store.Store, id string) (bool, error)) {
	if err := m.store.Reload(); err != nil {
		m.msg = "Error: " + err.Error() // no se tocó nada: las marcas se conservan
		return
	}
	snap, snapErr := m.store.Snapshot()
	m.syncGen++
	applied, processed := 0, 0
	var ferr error
	berr := m.store.Batch(func() error {
		for _, id := range ids {
			ok, err := f(m.store, id)
			if err != nil {
				ferr = err
				return err
			}
			processed++
			if ok {
				applied++
			}
		}
		return nil
	})
	if after, aerr := m.store.Snapshot(); snapErr == nil && aerr == nil && !reflect.DeepEqual(snap, after) {
		m.pushUndo(undoEntry{snap, after})
	}
	switch {
	case ferr != nil:
		m.msg = fmt.Sprintf("Error tras %d de %d: %v", processed, len(ids), ferr)
		m.marked = map[string]bool{}
		for _, id := range ids[processed:] {
			m.marked[id] = true
		}
	case berr != nil && processed == 0:
		// Falló antes de procesar nada (p. ej. la descarga inicial): se conservan las marcas.
		m.msg = "Error: " + berr.Error()
	case berr != nil:
		// Se aplicó todo; lo que falló fue sincronizar al final. No hay que repetir.
		m.msg = fmt.Sprintf("%s · cambios aplicados; falló la sincronización: %v", okMsg(applied), berr)
		m.marked = nil
	default:
		m.msg = okMsg(applied)
		m.marked = nil
	}
	m.refresh()
}

func (m *model) pushUndo(e undoEntry) {
	m.undo = append(m.undo, e)
	if len(m.undo) > 50 {
		m.undo = m.undo[1:]
	}
}

// targetIDs son las tareas sobre las que actúa un atajo: las marcadas o, si no hay,
// la seleccionada.
func (m *model) targetIDs() []string {
	if ids := m.markedIDs(); len(ids) > 0 {
		return ids
	}
	if t := m.selected(); t != nil && t.ID != nil {
		return []string{*t.ID}
	}
	return nil
}

// ---------- cerrar y reabrir ----------

// closeTask completa una tarea con comentario opcional. Si mientras se escribía otro
// dispositivo ya la cerró, un comentario vacío no la reabre.
func (m *model) closeTask(id, comment string) {
	m.mutate(func(s store.Store) (string, string, error) {
		t := taskByID(s, id)
		if t == nil {
			return "", "", fmt.Errorf("No encontré la tarea «%s»", id)
		}
		if t.Done && strings.TrimSpace(comment) == "" {
			return "Ya estaba completada", "", nil
		}
		rec := t.Recurrence
		done, err := s.Toggle(id, comment)
		switch {
		case err != nil:
			return "", "", err
		case !done:
			return "Reabierta", "", nil
		case rec != nil && strings.TrimSpace(comment) == "":
			return "✓ Hecha · se repite " + rec.ToES(), "", nil
		case rec != nil:
			return "✓ Hecha con comentario · se repite " + rec.ToES(), "", nil
		case strings.TrimSpace(comment) != "":
			return "✓ Completada con comentario", "", nil
		}
		return "✓ Completada", "", nil
	})
}

// reopenTask reabre una tarea hecha (si entre tanto ya la reabrieron, no la vuelve a cerrar).
func (m *model) reopenTask(id string) {
	m.mutate(func(s store.Store) (string, string, error) {
		t := taskByID(s, id)
		switch {
		case t == nil:
			return "", "", fmt.Errorf("No encontré la tarea «%s»", id)
		case !t.Done:
			return "Ya estaba pendiente", "", nil
		}
		_, err := s.Toggle(id, "")
		return "Reabierta", "", err
	})
}

// leaveDetailIfGone vuelve al modo normal si la tarea del detalle ya no es la
// seleccionada (desapareció de la vista al cerrarla).
func (m *model) leaveDetailIfGone(id string) {
	if m.mode == modeDetail && m.selID != id {
		m.mode = modeNormal
	}
}

func (m *model) closeMany(ids []string, comment string) {
	skipped := 0
	m.mutateMany(ids, func(n int) string {
		msg := plural(n, "tarea completada", "tareas completadas")
		if n == 0 {
			msg = "Nada que completar"
		}
		if strings.TrimSpace(comment) != "" && n > 0 {
			msg += " con comentario"
		}
		if skipped > 0 {
			msg += " (" + plural(skipped, "ya hecha", "ya hechas") + ")"
		}
		return msg
	}, func(s store.Store, id string) (bool, error) {
		t := taskByID(s, id)
		if t == nil || t.Done { // las hechas se saltan: en lote nunca se reabre
			skipped++
			return false, nil
		}
		_, err := s.Toggle(id, comment)
		return err == nil, err
	})
}

func (m *model) reopenMany(ids []string) {
	m.mutateMany(ids, func(n int) string { return plural(n, "tarea reabierta", "tareas reabiertas") },
		func(s store.Store, id string) (bool, error) {
			t := taskByID(s, id)
			if t == nil || !t.Done {
				return false, nil
			}
			_, err := s.Toggle(id, "")
			return err == nil, err
		})
}

// ---------- posponer ----------

// postponeTo calcula la nueva fecha de un atajo («t», «T», «+», «-»).
func postponeTo(key string, due *core.Date, today core.Date) core.Date {
	switch key {
	case "+":
		return core.PostponeForward(due, today)
	case "-":
		return core.PostponeBack(due, today)
	case "T":
		return core.Tomorrow(today)
	}
	return today // «t»
}

// postpone cambia la fecha (Due) de las tareas pendientes; conserva hora y límite.
// Las hechas no se tocan.
func (m *model) postpone(key string, ids []string) {
	today := m.today
	if len(ids) == 1 {
		id := ids[0]
		m.mutate(func(s store.Store) (string, string, error) {
			t := taskByID(s, id)
			switch {
			case t == nil:
				return "", "", fmt.Errorf("No encontré la tarea «%s»", id)
			case t.Done:
				return "La tarea ya está hecha", "", nil
			}
			d := postponeTo(key, t.Due, today)
			err := s.Update(id, func(t *core.Task) { t.Due = d.Ptr() })
			return "→ " + shortDate(d, today), "", err
		})
		return
	}
	skipped := 0
	m.mutateMany(ids, func(n int) string {
		var msg string
		switch {
		case n == 0:
			return "Nada que cambiar: ya están hechas"
		case key == "+":
			msg = plural(n, "tarea pospuesta", "tareas pospuestas") + " un día"
		case key == "-":
			msg = plural(n, "tarea adelantada", "tareas adelantadas") + " un día"
		case key == "T":
			msg = plural(n, "tarea", "tareas") + " → mañana"
		default:
			msg = plural(n, "tarea", "tareas") + " → hoy"
		}
		if skipped > 0 {
			msg += " (" + plural(skipped, "ya hecha", "ya hechas") + ")"
		}
		return msg
	}, func(s store.Store, id string) (bool, error) {
		t := taskByID(s, id)
		if t == nil || t.Done {
			skipped++
			return false, nil
		}
		d := postponeTo(key, t.Due, today)
		return true, s.Update(id, func(t *core.Task) { t.Due = d.Ptr() })
	})
}

// ---------- mover ----------

// moveTasks pasa las tareas a un proyecto (nuevo si no existe).
func (m *model) moveTasks(ids []string, project string) {
	m.mutateMany(ids, func(n int) string {
		if n == 0 {
			return "Ya estaban en " + project
		}
		if len(ids) == 1 {
			return "Movida a " + project
		}
		return plural(n, "tarea movida", "tareas movidas") + " a " + project
	}, func(s store.Store, id string) (bool, error) {
		t := taskByID(s, id)
		if t == nil || core.SameProject(t.Project, project) {
			return false, nil
		}
		return true, s.Update(id, func(t *core.Task) { t.Project = project })
	})
}

// moveName interpreta lo escrito en «Mover a proyecto»: con o sin «+», con espacios o «_».
func (m *model) moveName(text string) (name string, exists bool) {
	name = core.CleanProjectName(strings.TrimPrefix(strings.TrimSpace(text), "+"))
	if name == "" {
		return "", false
	}
	return core.ResolveProject(m.store.Projects(), name)
}

// moveCompletions sugiere proyectos para «Mover a proyecto» (el nombre entero).
func (m *model) moveCompletions() (int, []string) {
	partial := core.ProjectKey(strings.TrimPrefix(strings.TrimSpace(string(m.input.buf[:m.input.cur])), "+"))
	var found []string
	for _, n := range m.store.Projects() {
		k := core.ProjectKey(n)
		if strings.Contains(k, partial) && k != partial {
			found = append(found, n)
		}
	}
	sortStable(found, func(a, b string) bool {
		pa, pb := strings.HasPrefix(core.ProjectKey(a), partial), strings.HasPrefix(core.ProjectKey(b), partial)
		if pa != pb {
			return pa
		}
		return strings.ToLower(a) < strings.ToLower(b)
	})
	return 0, found[:min(len(found), 6)]
}

// ---------- teclas de lote ----------

// onBatchKey atiende los atajos que, con tareas marcadas, actúan sobre todas.
// Devuelve false si la tecla no es de lote (e, i, n… siguen sobre la seleccionada).
func (m *model) onBatchKey(key string) bool {
	ids := m.markedIDs()
	if len(ids) == 0 {
		return false
	}
	allDone := true
	for _, id := range ids {
		if t := taskByID(m.store, id); t != nil && !t.Done {
			allDone = false
		}
	}
	switch key {
	case "x":
		if allDone {
			m.reopenMany(ids)
			return true
		}
		m.inIDs = ids
		m.openInput(inClose, "", "")
	case "space":
		if allDone {
			m.reopenMany(ids)
		} else {
			m.closeMany(ids, "")
		}
	case "t", "T", "+", "-":
		m.postpone(key, ids)
	case "1", "2", "3", "4":
		p := int(key[0] - '0')
		m.mutateMany(ids, func(n int) string { return fmt.Sprintf("%s con prioridad p%d", plural(n, "tarea", "tareas"), p) },
			func(s store.Store, id string) (bool, error) {
				if taskByID(s, id) == nil {
					return false, nil
				}
				return true, s.Update(id, func(t *core.Task) { t.Priority = p })
			})
	case "s":
		m.inIDs = ids
		m.openInput(inSchedule, "", "")
	case "d":
		m.inIDs, m.mode = ids, modeConfirm
	case "m":
		m.inIDs = ids
		m.openInput(inMove, "", "")
	default:
		return false
	}
	return true
}

// submitBatch aplica lo escrito en una captura que se abrió para varias tareas.
// Devuelve false si la captura no es de lote.
func (m *model) submitBatch(ids []string, text string) bool {
	switch m.inKind {
	case inClose:
		m.closeMany(ids, text)
	case inSchedule:
		q := core.ParseQuick(text, m.today)
		if q.Due == nil && q.Deadline == nil {
			m.msg = "Cancelado: el lote necesita una fecha"
			return true
		}
		// En lote solo se cambia lo que se escribió (no se borra lo demás).
		skipped := 0
		m.mutateMany(ids, func(n int) string {
			msg := plural(n, "tarea con fecha nueva", "tareas con fecha nueva")
			if skipped > 0 {
				msg += " (" + plural(skipped, "ya hecha", "ya hechas") + ")"
			}
			return msg
		}, func(s store.Store, id string) (bool, error) {
			t := taskByID(s, id)
			if t == nil || t.Done {
				skipped++
				return false, nil
			}
			return true, s.Update(id, func(t *core.Task) {
				if q.Due != nil {
					t.Due = q.Due
					if q.Time != nil { // sin hora escrita, se conserva la que tenía
						t.Time = q.Time
					}
				}
				if q.Deadline != nil {
					t.Deadline = q.Deadline
				}
				if q.Recurrence != nil {
					t.Recurrence = q.Recurrence
				}
			})
		})
	default:
		return false
	}
	return true
}

// firstID es el id de la captura: el de la tarea o el primero del lote.
func firstID(id string, ids []string) string {
	if id == "" && len(ids) > 0 {
		return ids[0]
	}
	return id
}
