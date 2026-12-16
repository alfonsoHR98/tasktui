package store

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Configuración: ~/.config/tasktui/config.toml
//
//	data_dir = "~/Library/Mobile Documents/iCloud~md~obsidian/Documents/MiVault/Tareas"
//	remoto = true          # usar el servidor de servidor.toml (por defecto, si existe)
//	theme = "aurora"       # o "ansi": los 16 colores de tu terminal
//	agente = "claude"      # agente de la tecla c (chat con el contexto de la tarea)
//
//	destino = "herdr"      # "herdr", "ghostty" o "aqui" (suspende la TUI); sin esto se elige solo
//
//	[agentes]              # corren en tu shell interactiva: valen alias (clp, cln…)
//	clp = "clp {prompt}"
//	aider = "aider --message-file {file}"
//
//	chat_agente = "clp"    # el que usa el chat (tecla c) al abrir
//
//	[chat]                 # entradas del selector Ctrl+G: agente y modelo
//	clp = "clp -p {prompt} {session_flag} --allowedTools 'Bash(tasktui:*)'"
//	clp-haiku = "clp --model haiku -p {prompt} {session_flag}"
//	cln = "cln -p {prompt} {session_flag}"
//
//	[agente_dirs]          # opcional: carpeta de trabajo por proyecto
//	"Ramírez Medellín" = "~/work/ramirez"
//
// El servidor va aparte, en ~/.config/tasktui/servidor.toml (permisos 600, porque
// guarda el token):
//
//	url = "https://tasks.ejemplo.com"
//	token = "…"
//
// Variables de entorno (tienen prioridad sobre los archivos):
//   - TASKTUI_DIR: modo local con esa carpeta.
//   - TASKTUI_SERVER + TASKTUI_TOKEN: modo remoto con ese servidor.
//   - TASKTUI_THEME: tema de color de la TUI.

type config struct {
	DataDir *string `toml:"data_dir,omitempty"`
	Remoto  *bool   `toml:"remoto,omitempty"`
	Theme   *string `toml:"theme,omitempty"`
	// Agente es el agente por defecto (tecla c en la TUI); Agentes, sus comandos
	// ({prompt} = contexto de la tarea, {file} = archivo .md con ese contexto);
	// AgenteDirs, la carpeta de trabajo por proyecto.
	Agente *string `toml:"agente,omitempty"`
	// Destino: "herdr" (pestaña nueva) o "aqui" (suspende la TUI). Por defecto,
	// herdr si la TUI corre dentro de herdr.
	Destino *string `toml:"destino,omitempty"`
	// Popup: en herdr, abrir el agente (tecla C) en un popup flotante (plugin
	// local.tasktui-chat) en vez de un split. Por defecto sí.
	Popup      *bool             `toml:"popup,omitempty"`
	Agentes    map[string]string `toml:"agentes,omitempty"`
	AgenteDirs map[string]string `toml:"agente_dirs,omitempty"`
	// Chat: agentes/modelos del panel de chat (tecla c). Cada uno es un comando
	// no interactivo con {prompt} y {session_flag} (o {session}).
	Chat      map[string]string `toml:"chat,omitempty"`
	ChatAgent *string           `toml:"chat_agente,omitempty"`
}

// Server es el servidor de tasktui al que conectarse.
type Server struct {
	URL   string `toml:"url"`
	Token string `toml:"token"`
}

// Mode es dónde viven las tareas: Dir (local) o Server (remoto).
type Mode struct {
	Dir    string
	Server *Server
}

func home() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return h
}

// ConfigPath es la ruta de config.toml.
func ConfigPath() string { return filepath.Join(home(), ".config/tasktui/config.toml") }

func expand(p string) string {
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		return filepath.Join(home(), rest)
	}
	return p
}

func loadConfig() (config, error) {
	var c config
	b, err := os.ReadFile(ConfigPath())
	if os.IsNotExist(err) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := toml.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("Configuración inválida en %s: %w", ConfigPath(), err)
	}
	return c, nil
}

func saveConfig(c config) error {
	path := ConfigPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := toml.Marshal(c)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// DataDir es la carpeta del modo local.
func DataDir() (string, error) {
	if d := os.Getenv("TASKTUI_DIR"); d != "" {
		return expand(d), nil
	}
	c, err := loadConfig()
	if err != nil {
		return "", err
	}
	if c.DataDir != nil {
		return expand(*c.DataDir), nil
	}
	return filepath.Join(home(), ".local/share/tasktui"), nil
}

// Theme es el tema de color de la TUI: "aurora" (por defecto) o "ansi".
func Theme() string {
	if t := os.Getenv("TASKTUI_THEME"); t != "" {
		return t
	}
	if c, err := loadConfig(); err == nil && c.Theme != nil {
		return *c.Theme
	}
	return "aurora"
}

// SetDataDir guarda la carpeta del modo local.
func SetDataDir(dir string) (string, error) {
	c, err := loadConfig()
	if err != nil {
		return "", err
	}
	c.DataDir = &dir
	return expand(dir), saveConfig(c)
}

// ServerPath es la ruta de servidor.toml.
func ServerPath() string { return filepath.Join(filepath.Dir(ConfigPath()), "servidor.toml") }

// LoadServer devuelve el servidor configurado, o nil.
func LoadServer() *Server {
	if u, t := os.Getenv("TASKTUI_SERVER"), os.Getenv("TASKTUI_TOKEN"); u != "" && t != "" {
		return &Server{URL: u, Token: t}
	}
	b, err := os.ReadFile(ServerPath())
	if err != nil {
		return nil
	}
	var s Server
	if toml.Unmarshal(b, &s) != nil || s.URL == "" {
		return nil
	}
	return &s
}

// SaveServer guarda el servidor (permisos 600: incluye el token).
func SaveServer(s Server) error {
	path := ServerPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := toml.Marshal(s)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

// SetRemote fuerza (o no) el modo remoto.
func SetRemote(on bool) error {
	c, err := loadConfig()
	if err != nil {
		return err
	}
	c.Remoto = &on
	return saveConfig(c)
}

// CurrentMode es el modo activo: TASKTUI_DIR → local; remoto = false → local;
// si hay servidor.toml → remoto; si no → local.
func CurrentMode() (Mode, error) {
	if os.Getenv("TASKTUI_DIR") != "" {
		d, err := DataDir()
		return Mode{Dir: d}, err
	}
	if os.Getenv("TASKTUI_SERVER") != "" {
		if s := LoadServer(); s != nil {
			return Mode{Server: s}, nil
		}
	}
	c, err := loadConfig()
	if err != nil {
		return Mode{}, err
	}
	if c.Remoto == nil || *c.Remoto {
		if s := LoadServer(); s != nil {
			return Mode{Server: s}, nil
		}
	}
	d, err := DataDir()
	return Mode{Dir: d}, err
}

// Open abre el almacén del modo configurado.
func Open() (Store, error) {
	m, err := CurrentMode()
	if err != nil {
		return nil, err
	}
	if m.Server != nil {
		return OpenRemote(*m.Server)
	}
	return OpenFiles(m.Dir)
}

// AgentConfig devuelve el agente por defecto, los comandos (los integrados más
// los de config.toml) y la carpeta de trabajo de cada proyecto (ya expandida).
func AgentConfig() (def string, cmds map[string]string, dirs map[string]string) {
	cmds = map[string]string{
		"claude":   "claude {prompt}",
		"codex":    "codex {prompt}",
		"gemini":   "gemini -i {prompt}",
		"opencode": "opencode --prompt {prompt}",
	}
	def, dirs = "claude", map[string]string{}
	c, err := loadConfig()
	if err != nil {
		return
	}
	if c.Agente != nil && *c.Agente != "" {
		def = *c.Agente
	}
	if len(c.Agentes) > 0 {
		// Si defines tus agentes, la lista es solo la tuya.
		cmds = map[string]string{}
	}
	for k, v := range c.Agentes {
		cmds[k] = v
	}
	for k, v := range c.AgenteDirs {
		dirs[k] = expand(v)
	}
	return
}

// AgentDestino dice dónde abrir el agente: "herdr" (panel a la derecha), "ghostty"
// (split de Ghostty por AppleScript) o "aqui" (suspende la TUI). Si config.toml
// pide uno que no está disponible, se elige solo: herdr si la TUI corre dentro
// de herdr, Ghostty si corre en Ghostty, y si no, "aqui".
func AgentDestino() string {
	inHerdr, inGhostty := false, os.Getenv("TERM_PROGRAM") == "ghostty"
	if os.Getenv("HERDR_ENV") != "" {
		if _, err := exec.LookPath("herdr"); err == nil {
			inHerdr = true
		}
	}
	if _, err := exec.LookPath("osascript"); err != nil {
		inGhostty = false
	}
	c, _ := loadConfig()
	if c.Destino != nil {
		switch *c.Destino {
		case "aqui":
			return "aqui"
		case "herdr":
			if inHerdr {
				return "herdr"
			}
		case "ghostty":
			if inGhostty {
				return "ghostty"
			}
		}
	}
	switch {
	case inHerdr:
		return "herdr"
	case inGhostty:
		return "ghostty"
	}
	return "aqui"
}

// ChatConfig devuelve el agente por defecto del chat y las plantillas del
// selector. {prompt} es el mensaje, {session_flag} pasa "--session-id X" la
// primera vez y "--resume X" después (si la plantilla no lo usa, se reenvía el
// historial en cada mensaje). Si defines [chat], la lista es solo la tuya.
func ChatConfig() (def string, cmds map[string]string) {
	cmds = map[string]string{
		"claude":   "claude -p {prompt} {session_flag}",
		"codex":    "codex exec {prompt}",
		"gemini":   "gemini -p {prompt}",
		"opencode": "opencode run {prompt}",
	}
	agent, _, _ := AgentConfig()
	c, _ := loadConfig()
	if len(c.Chat) > 0 {
		cmds = map[string]string{}
		for k, v := range c.Chat {
			cmds[k] = v
		}
	}
	if c.ChatAgent != nil {
		def = *c.ChatAgent
	}
	if _, ok := cmds[def]; !ok {
		def = agent
	}
	if _, ok := cmds[def]; !ok {
		names := make([]string, 0, len(cmds))
		for k := range cmds {
			names = append(names, k)
		}
		sort.Strings(names)
		def = names[0]
	}
	return
}

// AgentPopup dice si, dentro de herdr, el agente interactivo va en un popup.
func AgentPopup() bool {
	c, _ := loadConfig()
	return c.Popup == nil || *c.Popup
}
