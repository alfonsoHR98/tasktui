package core

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Reporte de lo hecho en un rango de fechas, con los comentarios de cierre. Sin E/S
// ni reloj: quien llama pasa las tareas y las fechas.

// ReportTask es una tarea hecha dentro del reporte (JSON con etiquetas en inglés).
type ReportTask struct {
	ID       *string  `json:"id"`
	Text     string   `json:"text"`
	DoneDate *Date    `json:"done_date"`
	Comment  string   `json:"comment"`
	Labels   []string `json:"labels"`
}

// ReportProject agrupa las tareas hechas de un proyecto.
type ReportProject struct {
	Name  string       `json:"name"`
	Tasks []ReportTask `json:"tasks"`
}

// Report es lo hecho entre From y To (ambos incluidos).
type Report struct {
	From     Date            `json:"from"`
	To       Date            `json:"to"`
	Total    int             `json:"total"`
	Projects []ReportProject `json:"projects"`
}

// BuildReport reúne las tareas hechas con DoneDate en [from, to], agrupadas por
// proyecto (en el orden de projects; los que no estén en la lista van al final) y,
// dentro de cada uno, por fecha de cierre ascendente. project, si no está vacío,
// deja solo ese proyecto (SameProject). Los proyectos sin tareas no aparecen.
func BuildReport(tasks []*Task, projects []string, from, to Date, project string) Report {
	r := Report{From: from, To: to, Projects: []ReportProject{}}
	byProject := map[string][]*Task{}
	order := append([]string(nil), projects...)
	for _, t := range tasks {
		if !t.Done || t.DoneDate == nil || t.DoneDate.Before(from) || t.DoneDate.After(to) {
			continue
		}
		if project != "" && !SameProject(t.Project, project) {
			continue
		}
		k := ProjectKey(t.Project)
		if _, seen := byProject[k]; !seen && !hasProject(projects, t.Project) {
			order = append(order, t.Project)
		}
		byProject[k] = append(byProject[k], t)
	}
	used := map[string]bool{}
	for _, name := range order {
		k := ProjectKey(name)
		ts := byProject[k]
		if len(ts) == 0 || used[k] {
			continue
		}
		used[k] = true
		sort.SliceStable(ts, func(i, j int) bool { return ts[i].DoneDate.Before(*ts[j].DoneDate) })
		p := ReportProject{Name: name, Tasks: make([]ReportTask, len(ts))}
		for i, t := range ts {
			labels := append([]string{}, t.Labels...)
			p.Tasks[i] = ReportTask{ID: t.ID, Text: t.Text, DoneDate: t.DoneDate, Comment: t.ClosingComment(), Labels: labels}
		}
		r.Total += len(ts)
		r.Projects = append(r.Projects, p)
	}
	return r
}

func hasProject(projects []string, name string) bool {
	for _, p := range projects {
		if SameProject(p, name) {
			return true
		}
	}
	return false
}

// Markdown escribe el reporte para pegarlo donde haga falta (un informe, un chat).
func (r Report) Markdown() string {
	var sb strings.Builder
	rango := r.From.String()
	if !r.From.Equal(r.To) {
		rango += " → " + r.To.String()
	}
	sb.WriteString("# Hecho · " + rango + "\n")
	if r.Total == 0 {
		sb.WriteString("\nNo hay tareas hechas en este periodo.\n")
		return sb.String()
	}
	for _, p := range r.Projects {
		sb.WriteString("\n## " + p.Name + "\n\n")
		for _, t := range p.Tasks {
			sb.WriteString("- " + t.Text)
			if t.Comment != "" {
				sb.WriteString(" — " + t.Comment)
			}
			if t.DoneDate != nil {
				sb.WriteString(fmt.Sprintf(" (%s %d %s)", wd(*t.DoneDate), t.DoneDate.Day(), monAbbr[t.DoneDate.Month()-1]))
			}
			sb.WriteString("\n")
		}
	}
	if r.Total == 1 {
		sb.WriteString("\nTotal: 1 tarea\n")
	} else {
		sb.WriteString(fmt.Sprintf("\nTotal: %d tareas\n", r.Total))
	}
	return sb.String()
}

// WeekRange es la semana en curso: del lunes a hoy.
func WeekRange(today Date) (from, to Date) {
	from, _ = today.AddDays(-int64(wdIndex(today.Weekday())))
	return from, today
}

// MonthRange es el mes en curso: del día 1 a hoy.
func MonthRange(today Date) (from, to Date) {
	from, _ = NewDate(today.Year(), today.Month(), 1)
	return from, today
}

// LogRange resuelve el rango del reporte. Sin nada pide hoy; week y month son del
// lunes (o el día 1) a hoy y no se combinan entre sí ni con from/to; si solo viene
// from, to es hoy; si solo viene to, es un solo día.
func LogRange(week, month bool, fromS, toS string, today Date) (Date, Date, error) {
	fromS, toS = strings.TrimSpace(fromS), strings.TrimSpace(toS)
	switch {
	case week && month:
		return Date{}, Date{}, errors.New("Usa --week o --month, no los dos")
	case (week || month) && (fromS != "" || toS != ""):
		return Date{}, Date{}, errors.New("--week y --month no se combinan con --from ni --to")
	case week:
		f, t := WeekRange(today)
		return f, t, nil
	case month:
		f, t := MonthRange(today)
		return f, t, nil
	}
	parse := func(name, s string) (Date, error) {
		d, ok := ParseDate(s)
		if !ok {
			return Date{}, fmt.Errorf("Fecha inválida en «%s»: «%s». Usa AAAA-MM-DD", name, s)
		}
		return d, nil
	}
	from, to := today, today
	var err error
	if fromS != "" {
		if from, err = parse("from", fromS); err != nil {
			return Date{}, Date{}, err
		}
	}
	if toS != "" {
		if to, err = parse("to", toS); err != nil {
			return Date{}, Date{}, err
		}
		if fromS == "" {
			from = to
		}
	}
	if from.After(to) {
		return Date{}, Date{}, fmt.Errorf("La fecha de inicio (%s) es posterior a la de fin (%s)", from, to)
	}
	return from, to, nil
}
