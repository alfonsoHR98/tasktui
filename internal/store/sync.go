package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"

	"github.com/alfonsoHR98/tasktui/internal/core"
)

// Fetcher es un almacén que puede traer los datos sin tocar su estado, de modo que
// Fetch se ejecute fuera del hilo de la interfaz (es seguro llamarlo desde otra
// goroutine) y Apply los aplique después en el hilo principal.
type Fetcher interface {
	// Fetch hace la E/S (red). No modifica el almacén.
	Fetch() (Fetched, error)
	// Apply sustituye los datos por los traídos y guarda la caché. Devuelve true
	// si algo cambió respecto a lo que había.
	Apply(Fetched) bool
}

// Fetched son los datos traídos por Fetch (su contenido depende del almacén).
type Fetched any

// Undoer deshace una acción revirtiendo solo lo que ella cambió, sin pisar lo que
// otros (p. ej. el MCP) hicieron después. before y after son las copias tomadas
// justo antes y justo después de la acción. Devuelve cuántos elementos se omitieron
// porque otro los había modificado.
type Undoer interface {
	Undo(before, after Snapshot) (skipped int, err error)
}

// ---------- remoto ----------

// Fetch descarga todo del servidor sin tocar el estado.
func (r *RemoteStore) Fetch() (Fetched, error) { return r.client.Export() }

// Apply aplica lo descargado y lo guarda en la caché.
func (r *RemoteStore) Apply(f Fetched) bool {
	ex, ok := f.(Export)
	if !ok {
		return false
	}
	old, _ := json.Marshal(r.export())
	if b, err := json.Marshal(ex); err == nil {
		_ = os.MkdirAll(filepath.Dir(r.cache), 0o755)
		_ = os.WriteFile(r.cache, b, 0o644)
	}
	r.set(ex)
	was := r.Offline
	r.Offline = false
	cur, _ := json.Marshal(r.export())
	return was || !bytes.Equal(old, cur)
}

// export es el estado actual con la forma de la API (para comparar).
func (r *RemoteStore) export() Export {
	ex := Export{Projects: append([]string{}, r.projects...), Tasks: make([]core.TaskDTO, len(r.tasks))}
	for i, t := range r.tasks {
		ex.Tasks[i] = core.ToDTO(t)
	}
	return ex
}

func dtoJSON(d *core.TaskDTO) []byte {
	if d == nil {
		return nil
	}
	b, _ := json.Marshal(d)
	return b
}

// Undo revierte solo lo que hizo la acción (diferencia entre before y after).
func (r *RemoteStore) Undo(bs, as Snapshot) (int, error) {
	before, ok1 := bs.([]core.TaskDTO)
	after, ok2 := as.([]core.TaskDTO)
	if !ok1 || !ok2 {
		return 0, errors.New("La copia para deshacer es de otro almacén")
	}
	if err := r.Reload(); err != nil {
		return 0, err
	}
	index := func(s []core.TaskDTO) map[string]*core.TaskDTO {
		m := map[string]*core.TaskDTO{}
		for i := range s {
			if s[i].ID != nil {
				m[*s[i].ID] = &s[i]
			}
		}
		return m
	}
	bm, am := index(before), index(after)
	cur := map[string]*core.TaskDTO{}
	for _, t := range r.tasks {
		if t.ID != nil {
			d := core.ToDTO(t)
			cur[*t.ID] = &d
		}
	}
	skipped := 0
	// Creadas por la acción: se borran si siguen igual.
	for id, a := range am {
		b, inBefore := bm[id]
		c, exists := cur[id]
		switch {
		case !inBefore:
			if !exists {
				continue
			}
			if !bytes.Equal(dtoJSON(c), dtoJSON(a)) {
				skipped++
				continue
			}
			if err := r.client.Delete("tasks/" + url.PathEscape(id)); err != nil {
				return skipped, err
			}
		case !bytes.Equal(dtoJSON(a), dtoJSON(b)):
			// Cambiada por la acción: se vuelve a la versión anterior si nadie más la tocó.
			if !exists || !bytes.Equal(dtoJSON(c), dtoJSON(a)) {
				skipped++
				continue
			}
			if err := r.put(core.FromDTO(b)); err != nil {
				return skipped, err
			}
		}
	}
	// Borradas por la acción: se recrean (salvo que alguien ya la haya repuesto).
	for id, b := range bm {
		if _, inAfter := am[id]; inAfter {
			continue
		}
		if _, exists := cur[id]; exists {
			skipped++
			continue
		}
		if err := r.put(core.FromDTO(b)); err != nil {
			return skipped, err
		}
	}
	return skipped, r.Reload()
}

// ---------- archivos ----------

// Undo revierte solo los archivos que cambió la acción, si nadie los tocó después.
func (s *FileStore) Undo(bs, as Snapshot) (int, error) {
	before, ok1 := bs.(fileSnapshot)
	after, ok2 := as.(fileSnapshot)
	if !ok1 || !ok2 {
		return 0, errors.New("La copia para deshacer es de otro almacén")
	}
	bm, am := map[string]string{}, map[string]string{}
	for _, f := range before {
		bm[f.path] = f.content
	}
	for _, f := range after {
		am[f.path] = f.content
	}
	read := func(p string) (string, bool) {
		b, err := os.ReadFile(p)
		return string(b), err == nil
	}
	skipped := 0
	for p, a := range am {
		b, inBefore := bm[p]
		cur, exists := read(p)
		switch {
		case !inBefore: // creado por la acción
			if !exists {
				continue
			}
			if cur != a {
				skipped++
				continue
			}
			if err := os.Remove(p); err != nil {
				return skipped, err
			}
		case a != b:
			if !exists || cur != a {
				skipped++
				continue
			}
			if err := writeAtomic(p, b); err != nil {
				return skipped, err
			}
		}
	}
	for p, b := range bm {
		if _, inAfter := am[p]; inAfter {
			continue
		}
		if _, exists := read(p); exists {
			skipped++
			continue
		}
		if err := writeAtomic(p, b); err != nil {
			return skipped, err
		}
	}
	return skipped, s.Reload()
}
