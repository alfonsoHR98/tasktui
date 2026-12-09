package store

import (
	"bufio"
	"context"
	"math/rand"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

// Watcher es un almacén que avisa en vivo cuando algo cambia en el servidor
// (Server-Sent Events en /api/events). Solo señaliza: nunca toca el estado del
// almacén desde su goroutine; quien escucha decide cuándo sincronizar.
type Watcher interface {
	// Watch arranca la escucha en segundo plano hasta que ctx se cancele.
	Watch(ctx context.Context) *Live
}

// Live es el canal de avisos de un Watcher. C recibe una señal (coalescida: buffer
// de 1, nunca bloquea al emisor) cada vez que algo cambió o cambió el estado de la
// conexión; tras recibirla se consultan Changes y Connected. C se cierra cuando la
// escucha termina (ctx cancelado o servidor sin eventos).
type Live struct {
	C chan struct{}

	changes   atomic.Uint64
	connected atomic.Bool
	stopped   atomic.Bool
}

// NewLive crea un Live vacío (lo usan los Watcher y las pruebas).
func NewLive() *Live { return &Live{C: make(chan struct{}, 1)} }

func (l *Live) signal() {
	select {
	case l.C <- struct{}{}:
	default: // ya hay una señal pendiente: se coalescen
	}
}

// Notify registra un cambio en el servidor y señaliza.
func (l *Live) Notify() { l.changes.Add(1); l.signal() }

// SetConnected cambia el estado de la conexión y señaliza si cambió.
func (l *Live) SetConnected(v bool) {
	if l.connected.Swap(v) != v {
		l.signal()
	}
}

// Finish marca la escucha como terminada y cierra C. Solo lo llama la goroutine
// emisora, una vez.
func (l *Live) Finish() {
	l.connected.Store(false)
	l.stopped.Store(true)
	close(l.C)
}

// Changes es el número de cambios (hello o change) recibidos hasta ahora. Quien
// escucha compara con el último valor que vio para saber si debe sincronizar.
func (l *Live) Changes() uint64 { return l.changes.Load() }

// Connected indica que la conexión en vivo está activa.
func (l *Live) Connected() bool { return l.connected.Load() }

// Stopped indica que la escucha terminó.
func (l *Live) Stopped() bool { return l.stopped.Load() }

// Tiempos de la conexión en vivo (variables para poder acortarlas en pruebas).
var (
	liveBackoffMin = time.Second
	liveBackoffMax = 30 * time.Second
	// liveIdle: sin recibir nada (ni el latido de 20 s) durante este tiempo, la
	// conexión se da por muerta y se reconecta.
	liveIdle = 70 * time.Second
)

// Watch implementa Watcher: mantiene una conexión SSE con reconexión exponencial
// (1 s → 30 s con jitter). Si el servidor no tiene /api/events (404/405) o rechaza
// el token (401/403), deja de intentar.
func (r *RemoteStore) Watch(ctx context.Context) *Live {
	l := NewLive()
	// Sin tiempo máximo global (la conexión dura horas); se cancela con ctx.
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.ResponseHeaderTimeout = 15 * time.Second
	hc := &http.Client{Transport: tr}
	go func() {
		defer tr.CloseIdleConnections()
		defer l.Finish()
		backoff := liveBackoffMin
		for ctx.Err() == nil {
			gotHello, fatal := r.client.stream(ctx, hc, l)
			l.SetConnected(false)
			if fatal || ctx.Err() != nil {
				return
			}
			if gotHello {
				backoff = liveBackoffMin // se conectó bien: el siguiente fallo parte de cero
			}
			wait := backoff/2 + time.Duration(rand.Int63n(int64(backoff)))
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			backoff = min(backoff*2, liveBackoffMax)
		}
	}()
	return l
}

// stream abre una conexión y la lee hasta que se corte. Devuelve si llegó a
// conectar (hello) y si el fallo es definitivo (no reintentar).
func (c *Client) stream(ctx context.Context, hc *http.Client, l *Live) (gotHello, fatal bool) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", c.base+"/api/events", nil)
	if err != nil {
		return false, true
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "text/event-stream")
	resp, err := hc.Do(req)
	if err != nil {
		return false, false
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 200:
	case 404, 405, 401, 403:
		return false, true
	default:
		return false, false
	}
	// Perro guardián: si no llega nada (ni latidos) la conexión está colgada.
	idle := time.AfterFunc(liveIdle, cancel)
	defer idle.Stop()
	rd := bufio.NewReader(resp.Body)
	event := ""
	for {
		line, err := rd.ReadString('\n')
		if err != nil {
			return gotHello, false
		}
		idle.Reset(liveIdle)
		line = strings.TrimRight(line, "\r\n")
		switch {
		case line == "": // fin del evento
			switch event {
			case "hello":
				gotHello = true
				l.SetConnected(true)
				l.Notify()
			case "change":
				l.Notify()
			}
			event = ""
		case strings.HasPrefix(line, ":"): // comentario / latido
		case strings.HasPrefix(line, "event:"):
			event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		}
		// «data:» y demás campos se ignoran: basta con saber que algo cambió.
	}
}
