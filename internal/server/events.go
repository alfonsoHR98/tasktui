package server

import (
	"fmt"
	"net/http"
	"sync"
	"time"
)

// Intervalo del latido (variable para poder acortarla en pruebas). Cloudflare corta
// las conexiones inactivas a los ~100 s.
var heartbeatInterval = 20 * time.Second

// maxSubscribers limita las conexiones SSE simultáneas.
const maxSubscribers = 32

// broker reparte el contador de revisión a los suscriptores de /api/events.
type broker struct {
	mu   sync.Mutex
	rev  uint64
	subs map[chan uint64]struct{}
}

func newBroker() *broker { return &broker{subs: map[chan uint64]struct{}{}} }

// subscribe registra un suscriptor y devuelve la revisión actual. ok es false si se
// superó el límite.
func (b *broker) subscribe() (ch chan uint64, rev uint64, ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.subs) >= maxSubscribers {
		return nil, 0, false
	}
	ch = make(chan uint64, 1)
	b.subs[ch] = struct{}{}
	return ch, b.rev, true
}

func (b *broker) unsubscribe(ch chan uint64) {
	b.mu.Lock()
	delete(b.subs, ch)
	b.mu.Unlock()
}

// publish incrementa la revisión y la envía a todos sin bloquear: si el buzón de un
// suscriptor está lleno se reemplaza por la revisión más reciente (se coalescen).
func (b *broker) publish() uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.rev++
	for ch := range b.subs {
		select {
		case ch <- b.rev:
		default:
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- b.rev:
			default:
			}
		}
	}
	return b.rev
}

// serveEvents atiende GET /api/events (Server-Sent Events).
func (s *Server) serveEvents(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	ch, rev, ok := s.events.subscribe()
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, "Demasiadas conexiones de eventos")
		return
	}
	defer s.events.unsubscribe(ch)
	// La conexión puede durar horas: se quita el plazo de escritura solo aquí.
	_ = rc.SetWriteDeadline(time.Time{})
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	send := func(format string, a ...any) bool {
		if _, err := fmt.Fprintf(w, format, a...); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	if !send("event: hello\ndata: {\"rev\":%d}\n\n", rev) {
		return
	}
	tick := time.NewTicker(heartbeatInterval)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case n := <-ch:
			if !send("event: change\ndata: {\"rev\":%d}\n\n", n) {
				return
			}
		case <-tick.C:
			if !send(": ping\n\n") {
				return
			}
		}
	}
}
