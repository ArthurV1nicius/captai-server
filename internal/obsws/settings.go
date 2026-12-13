package obsws

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// Settings são as configurações do servidor WebSocket lidas do próprio OBS.
type Settings struct {
	Found        bool // achou algum arquivo de configuração
	Enabled      bool
	Port         int
	AuthRequired bool
	Password     string
	Source       string
}

func obsConfigDirs() []string {
	var dirs []string
	if runtime.GOOS == "windows" {
		if a := os.Getenv("APPDATA"); a != "" {
			dirs = append(dirs, filepath.Join(a, "obs-studio"))
		}
	} else {
		if c, err := os.UserConfigDir(); err == nil {
			dirs = append(dirs, filepath.Join(c, "obs-studio"))
		}
		if h, err := os.UserHomeDir(); err == nil {
			dirs = append(dirs, filepath.Join(h, ".var", "app", "com.obsproject.Studio", "config", "obs-studio"))
		}
	}
	return dirs
}

// LoadSettings procura a configuração do obs-websocket. Versões novas do OBS
// (30+) guardam em user.ini/global.ini, seção [OBSWebSocket]; as 28/29 em
// plugin_config/obs-websocket/config.json.
func LoadSettings() Settings {
	for _, dir := range obsConfigDirs() {
		for _, ini := range []string{"user.ini", "global.ini"} {
			if s, ok := readINI(filepath.Join(dir, ini)); ok {
				return s
			}
		}
		if s, ok := readJSON(filepath.Join(dir, "plugin_config", "obs-websocket", "config.json")); ok {
			return s
		}
	}
	return Settings{Port: 4455}
}

func readJSON(path string) (Settings, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Settings{}, false
	}
	var j struct {
		ServerEnabled  bool   `json:"server_enabled"`
		ServerPort     int    `json:"server_port"`
		AuthRequired   bool   `json:"auth_required"`
		ServerPassword string `json:"server_password"`
	}
	if json.Unmarshal(b, &j) != nil {
		return Settings{}, false
	}
	s := Settings{Found: true, Enabled: j.ServerEnabled, Port: j.ServerPort, AuthRequired: j.AuthRequired, Password: j.ServerPassword, Source: path}
	if s.Port == 0 {
		s.Port = 4455
	}
	return s, true
}

func readINI(path string) (Settings, bool) {
	f, err := os.Open(path)
	if err != nil {
		return Settings{}, false
	}
	defer f.Close()
	s := Settings{Port: 4455, Source: path}
	in := false
	found := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(sc.Text(), "\ufeff"))
		if strings.HasPrefix(line, "[") {
			in = strings.EqualFold(line, "[OBSWebSocket]")
			continue
		}
		if !in {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		found = true
		v = strings.TrimSpace(v)
		switch strings.TrimSpace(k) {
		case "ServerEnabled":
			s.Enabled = v == "true" || v == "1"
		case "ServerPort":
			if p, err := strconv.Atoi(v); err == nil && p > 0 {
				s.Port = p
			}
		case "AuthRequired":
			s.AuthRequired = v == "true" || v == "1"
		case "ServerPassword":
			s.Password = v
		}
	}
	s.Found = found
	return s, found
}
