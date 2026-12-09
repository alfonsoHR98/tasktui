package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/alfonsoHR98/tasktui/internal/core"
	"github.com/alfonsoHR98/tasktui/internal/store"
)

// --- Normalización de la URL ---

// hostLocal indica si el host es la propia máquina o una red privada de confianza
// (Tailscale: 100.64.0.0/10 y *.ts.net), donde http:// es aceptable.
func hostLocal(host string) bool {
	h := strings.ToLower(strings.Trim(host, "[]"))
	if h == "localhost" || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".ts.net") {
		return true
	}
	ip := net.ParseIP(h)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		return v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127
	}
	return false
}

// normalizeURL deja la URL sin barra final y con esquema. Sin esquema asume https://
// (http:// si el host es local). Rechaza http:// fuera de hosts locales salvo insecure.
func normalizeURL(raw string, insecure bool) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("La URL está vacía")
	}
	if !strings.Contains(raw, "://") {
		host := raw
		if h, _, err := net.SplitHostPort(strings.SplitN(raw, "/", 2)[0]); err == nil {
			host = h
		} else {
			host = strings.SplitN(raw, "/", 2)[0]
		}
		if hostLocal(host) {
			raw = "http://" + raw
		} else {
			raw = "https://" + raw
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("URL no válida: %s", raw)
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !insecure && !hostLocal(u.Hostname()) {
			return "", fmt.Errorf("Rechazo http:// hacia %s: el token viajaría sin cifrar. Usa https:// (Cloudflare Tunnel, Caddy, Tailscale) o añade --insecure si sabes lo que haces", u.Host)
		}
	default:
		return "", fmt.Errorf("Esquema no admitido «%s»: usa https://", u.Scheme)
	}
	u.RawQuery, u.Fragment = "", ""
	return strings.TrimRight(u.String(), "/"), nil
}

// minorDiffiere compara «major.minor» de dos versiones.
func minorDiffiere(a, b string) bool {
	mm := func(v string) string {
		v = strings.TrimPrefix(v, "v")
		p := strings.SplitN(v, ".", 3)
		if len(p) < 2 {
			return v
		}
		return p[0] + "." + p[1]
	}
	return mm(a) != mm(b)
}

// --- Comprobaciones contra el servidor ---

// probeHealth consulta /api/health (sin token). Devuelve la versión y la latencia.
func probeHealth(base string) (string, time.Duration, error) {
	cl := &http.Client{Timeout: 8 * time.Second}
	t0 := time.Now()
	resp, err := cl.Get(base + "/api/health")
	lat := time.Since(t0)
	if err != nil {
		return "", lat, fmt.Errorf("No parece un servidor de tasktui (no se pudo conectar con %s: %v)", base, err)
	}
	defer resp.Body.Close()
	var h struct {
		OK      bool   `json:"ok"`
		Version string `json:"version"`
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if store.EsErrorPasarela(resp.StatusCode) {
		return "", lat, fmt.Errorf("el proxy/túnel no llega al servidor (HTTP %d): el servidor está apagado o sin red", resp.StatusCode)
	}
	if resp.StatusCode != 200 || json.Unmarshal(raw, &h) != nil || !h.OK || h.Version == "" {
		return "", lat, fmt.Errorf("No parece un servidor de tasktui (%s/api/health respondió %d sin el formato esperado)", base, resp.StatusCode)
	}
	return h.Version, lat, nil
}

// probeToken valida el token con una llamada autenticada y cuenta proyectos y tareas.
func probeToken(srv store.Server) (projects, tasks int, err error) {
	ex, err := store.NewClient(srv).Export()
	if err != nil {
		return 0, 0, err
	}
	return len(ex.Projects), len(ex.Tasks), nil
}

// probeEvents abre /api/events y espera `event: hello` (plazo corto). false = servidor
// antiguo (404) o sin respuesta a tiempo.
func probeEvents(srv store.Server) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(srv.URL, "/")+"/api/events", nil)
	if err != nil {
		return false
	}
	req.Header.Set("Authorization", "Bearer "+srv.Token)
	req.Header.Set("Accept", "text/event-stream")
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return false
	}
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) == "event: hello" {
			return true
		}
	}
	return false
}

// rpc hace una llamada JSON-RPC al MCP.
func rpc(cl *http.Client, endpoint string, id int, method string) (map[string]any, error) {
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": map[string]any{
		"protocolVersion": "2025-03-26", "capabilities": map[string]any{},
		"clientInfo": map[string]string{"name": "tasktui-doctor", "version": core.Version},
	}})
	req, _ := http.NewRequest("POST", endpoint, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := cl.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d (¿secreto incorrecto o MCP_SECRET sin definir?)", resp.StatusCode)
	}
	var v map[string]any
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&v); err != nil {
		return nil, err
	}
	if e, ok := v["error"]; ok {
		return nil, fmt.Errorf("error JSON-RPC: %v", e)
	}
	res, _ := v["result"].(map[string]any)
	return res, nil
}

// probeMCP hace initialize y tools/list en /mcp/<secreto>. Devuelve el número de herramientas.
func probeMCP(base, secret string) (int, error) {
	cl := &http.Client{Timeout: 8 * time.Second}
	ep := base + "/mcp/" + url.PathEscape(secret)
	if _, err := rpc(cl, ep, 1, "initialize"); err != nil {
		return 0, err
	}
	res, err := rpc(cl, ep, 2, "tools/list")
	if err != nil {
		return 0, err
	}
	tools, _ := res["tools"].([]any)
	return len(tools), nil
}

// readToken pide el token: sin eco si la entrada es un terminal; si no, lee una línea.
func readToken() (string, error) {
	fmt.Fprint(os.Stderr, "Token del servidor (no se muestra): ")
	st, err := os.Stdin.Stat()
	interactivo := err == nil && st.Mode()&os.ModeCharDevice != 0
	if interactivo {
		off := exec.Command("stty", "-echo")
		off.Stdin = os.Stdin
		if off.Run() == nil {
			defer func() {
				on := exec.Command("stty", "echo")
				on.Stdin = os.Stdin
				_ = on.Run()
				fmt.Fprintln(os.Stderr)
			}()
		}
	}
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	return strings.TrimSpace(line), nil
}

// --- tasktui server connect ---

func cmdConnect(a *app) *cobra.Command {
	var token string
	var insecure bool
	c := &cobra.Command{
		Use:     "connect <url>",
		Aliases: []string{"conectar"},
		Short:   "Conecta con tu servidor: comprueba URL, versión, token y sincronización en vivo, y activa el modo remoto",
		Long: `Conecta tasktui con tu servidor (tasktui-server).

Comprueba /api/health, valida el token y guarda la configuración en
~/.config/tasktui/servidor.toml (permisos 600). El token se toma de --token, de
TASKTUI_TOKEN o se pide sin mostrarlo en pantalla.

Sin esquema se asume https://. http:// solo se admite hacia localhost, Tailscale
(100.64.0.0/10, *.ts.net) o con --insecure.`,
		Example: `  tasktui server connect https://tareas.ejemplo.com
  tasktui server connect localhost:8787 --token $API_TOKEN`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			base, err := normalizeURL(args[0], insecure)
			if err != nil {
				return err
			}
			ver, _, err := probeHealth(base)
			if err != nil {
				return err
			}
			if token == "" {
				token = os.Getenv("TASKTUI_TOKEN")
			}
			if token == "" {
				if token, err = readToken(); err != nil {
					return err
				}
			}
			token = strings.TrimSpace(token)
			if token == "" {
				return errors.New("El token está vacío")
			}
			srv := store.Server{URL: base, Token: token}
			np, nt, err := probeToken(srv)
			if err != nil {
				return err
			}
			vivo := probeEvents(srv)
			if err := store.SaveServer(srv); err != nil {
				return err
			}
			if err := store.SetRemote(true); err != nil {
				return err
			}
			if a.json {
				printJSONCompact(map[string]any{"url": base, "server_version": ver, "client_version": core.Version,
					"live": vivo, "projects": np, "tasks": nt, "config": store.ServerPath()})
				return nil
			}
			fmt.Printf("✓ Conectado a %s (modo remoto)\n", base)
			fmt.Printf("  Servidor:  tasktui-server %s (cliente %s)\n", ver, core.Version)
			if minorDiffiere(ver, core.Version) {
				fmt.Printf("  ! Las versiones difieren (servidor %s, cliente %s): conviene actualizar ambos.\n", ver, core.Version)
			}
			if vivo {
				fmt.Println("  Sincronización en vivo: sí")
			} else {
				fmt.Println("  Sincronización en vivo: no (servidor antiguo)")
			}
			fmt.Printf("  Datos:     %d proyectos, %d tareas\n", np, nt)
			fmt.Printf("  Token en:  %s\n", store.ServerPath())
			fmt.Println("Abre la TUI con: tasktui")
			return nil
		},
	}
	c.Flags().StringVar(&token, "token", "", "Token de la API (si no, TASKTUI_TOKEN o se pide sin eco)")
	c.Flags().BoolVar(&insecure, "insecure", false, "Permite http:// hacia hosts que no son locales")
	return c
}

// --- tasktui server status ---

type statusCheck struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Warn   bool   `json:"warn,omitempty"`
	Detail string `json:"detail"`
}

type statusReport struct {
	Mode   string        `json:"mode"`
	Checks []statusCheck `json:"checks"`
	OK     bool          `json:"ok"`
}

func (r *statusReport) add(name string, ok bool, detail string) {
	r.Checks = append(r.Checks, statusCheck{Name: name, OK: ok, Detail: detail})
	if !ok {
		r.OK = false
	}
}

// info añade una línea informativa (no cuenta como fallo).
func (r *statusReport) info(name, detail string) {
	r.Checks = append(r.Checks, statusCheck{Name: name, OK: true, Detail: detail})
}

func (r *statusReport) warn(name, detail string) {
	r.Checks = append(r.Checks, statusCheck{Name: name, OK: true, Warn: true, Detail: detail})
}

// buildStatus recopila el diagnóstico sin modificar nada.
func buildStatus(mcpSecret string) (*statusReport, error) {
	m, err := store.CurrentMode()
	if err != nil {
		return nil, err
	}
	r := &statusReport{OK: true}
	r.info("config", store.ConfigPath())
	if m.Server == nil {
		r.Mode = "local"
		r.info("modo", "local")
		r.info("carpeta de datos", m.Dir)
		if fs, err := store.OpenFiles(m.Dir); err != nil {
			r.add("tareas", false, err.Error())
		} else {
			r.info("tareas", strconv.Itoa(len(fs.Tasks())))
		}
		if store.LoadServer() == nil {
			r.info("servidor", "no configurado (tasktui server connect <url>)")
		}
		return r, nil
	}
	r.Mode = "remoto"
	srv := *m.Server
	r.info("modo", "remoto")
	if st, err := os.Stat(store.ServerPath()); err == nil {
		if perm := st.Mode().Perm(); perm != 0o600 {
			r.warn("servidor.toml", fmt.Sprintf("%s con permisos %04o: debería ser 0600 (chmod 600)", store.ServerPath(), perm))
		} else {
			r.info("servidor.toml", store.ServerPath()+" (permisos 0600)")
		}
	}
	r.info("url", srv.URL)
	ver, lat, err := probeHealth(srv.URL)
	if err != nil {
		r.add("health", false, err.Error())
	} else {
		d := fmt.Sprintf("tasktui-server %s (cliente %s)", ver, core.Version)
		if minorDiffiere(ver, core.Version) {
			r.warn("health", d+": las versiones difieren")
		} else {
			r.add("health", true, d)
		}
		r.info("latencia", lat.Round(time.Millisecond).String())
		t0 := time.Now()
		if np, nt, err := probeToken(srv); err != nil {
			r.add("token", false, err.Error())
		} else {
			r.add("token", true, fmt.Sprintf("válido (%d proyectos, %d tareas; %s)", np, nt, time.Since(t0).Round(time.Millisecond)))
			if probeEvents(srv) {
				r.add("en vivo", true, "sí")
			} else {
				r.warn("en vivo", "no (servidor antiguo o /api/events bloqueado por el proxy)")
			}
		}
	}
	cp := store.CachePath(srv.URL)
	if st, err := os.Stat(cp); err == nil {
		r.info("caché offline", fmt.Sprintf("%s (%s)", cp, st.ModTime().Format("2006-01-02 15:04")))
	} else {
		r.info("caché offline", "aún no hay copia ("+cp+")")
	}
	if mcpSecret != "" {
		if n, err := probeMCP(srv.URL, mcpSecret); err != nil {
			r.add("mcp", false, err.Error())
		} else {
			r.add("mcp", true, fmt.Sprintf("initialize OK, %d herramientas", n))
		}
	}
	return r, nil
}

func (r *statusReport) print() {
	for _, c := range r.Checks {
		mark := "✓"
		switch {
		case !c.OK:
			mark = "✗"
		case c.Warn:
			mark = "!"
		}
		fmt.Printf("%s %-17s %s\n", mark, c.Name, c.Detail)
	}
}

func cmdStatus(a *app) *cobra.Command {
	var mcpSecret string
	c := &cobra.Command{
		Use:     "status",
		Aliases: []string{"doctor", "estado"},
		Short:   "Diagnóstico: modo, servidor, versión, token, sincronización en vivo, caché y MCP (no modifica nada)",
		Args:    cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			if mcpSecret == "" {
				mcpSecret = os.Getenv("TASKTUI_MCP_SECRET")
			}
			r, err := buildStatus(mcpSecret)
			if err != nil {
				return err
			}
			if a.json {
				printJSON(r)
			} else {
				r.print()
			}
			if !r.OK {
				return errors.New("Hay comprobaciones críticas fallidas")
			}
			return nil
		},
	}
	c.Flags().StringVar(&mcpSecret, "mcp-secret", "", "Secreto del MCP para probar /mcp/<secreto> (o TASKTUI_MCP_SECRET)")
	return c
}

func cmdServer(a *app) *cobra.Command {
	c := &cobra.Command{
		Use:     "server",
		Aliases: []string{"servidor"},
		Short:   "Servidor: tasktui server [connect <url> | status | local | remote | push]",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			r, err := buildStatus("")
			if err != nil {
				return err
			}
			if a.json {
				printJSON(r)
				return nil
			}
			r.print()
			fmt.Println()
			return cmd.Help()
		},
	}
	c.AddCommand(
		cmdConnect(a),
		cmdStatus(a),
		&cobra.Command{
			Use:   "local",
			Short: "Usar los .md locales (el servidor queda configurado)",
			Args:  cobra.NoArgs,
			RunE: func(_ *cobra.Command, _ []string) error {
				if err := store.SetRemote(false); err != nil {
					return err
				}
				d, err := store.DataDir()
				fmt.Println("Modo local:", d)
				return err
			},
		},
		&cobra.Command{
			Use:     "remote",
			Aliases: []string{"remoto"},
			Short:   "Usar el servidor",
			Args:    cobra.NoArgs,
			RunE: func(_ *cobra.Command, _ []string) error {
				s := store.LoadServer()
				if s == nil {
					return errors.New("No hay servidor configurado: tasktui server connect <url>")
				}
				if err := store.SetRemote(true); err != nil {
					return err
				}
				fmt.Println("Modo remoto:", s.URL)
				return nil
			},
		},
		&cobra.Command{
			Use:     "push",
			Aliases: []string{"subir"},
			Short:   "Sube las tareas de los .md locales al servidor (conserva ids; no borra nada)",
			Args:    cobra.NoArgs,
			RunE: func(_ *cobra.Command, _ []string) error {
				s := store.LoadServer()
				if s == nil {
					return errors.New("No hay servidor configurado: tasktui server connect <url>")
				}
				dir, err := store.DataDir()
				if err != nil {
					return err
				}
				local, err := store.OpenFiles(dir)
				if err != nil {
					return err
				}
				var tasks []core.TaskDTO
				for _, e := range local.Tasks() {
					tasks = append(tasks, core.ToDTO(e.Task))
				}
				n, err := store.NewClient(*s).Import(local.Projects(), tasks)
				if err != nil {
					return err
				}
				fmt.Printf("Subidas %d tareas de %s a %s\n", n, local.Dir(), s.URL)
				return nil
			},
		},
	)
	return c
}
