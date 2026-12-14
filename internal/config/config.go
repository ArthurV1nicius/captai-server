// Package config guarda as configurações do usuário.
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Config são as opções lembradas entre execuções.
type Config struct {
	Port int `json:"port"`

	AutoLive          bool    `json:"auto_live"`
	AutoLiveThreshold float64 `json:"auto_live_threshold_s"`

	AutoCreate bool   `json:"auto_create_obs_source"`
	Scene      string `json:"obs_scene"`      // vazio = cena atual
	MuteAudio  bool   `json:"obs_mute_audio"` // fonte nova começa com o áudio mudo

	// DevicePassword, se não for vazia, é exigida dos aparelhos no endereço:
	// rtmp://IP:1935/live/nome?senha=...
	DevicePassword string `json:"device_password"`

	CloseToTray  bool `json:"close_to_tray"` // fechar a janela deixa o programa na bandeja
	CheckUpdates bool `json:"check_updates"` // procurar versão nova no GitHub ao abrir
}

// Default devolve as configurações padrão.
func Default() Config {
	return Config{Port: 1935, AutoLiveThreshold: 3, CloseToTray: true, CheckUpdates: true}
}

// Path devolve o caminho do arquivo de configuração.
func Path() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "servidor-rtmp-obs", "config.json")
}

// Load lê o arquivo; se não existir ou estiver inválido, usa o padrão.
func Load() Config {
	c := Default()
	b, err := os.ReadFile(Path())
	if err == nil {
		_ = json.Unmarshal(b, &c)
	}
	if c.Port <= 0 || c.Port > 65535 {
		c.Port = 1935
	}
	if c.AutoLiveThreshold <= 0 {
		c.AutoLiveThreshold = 3
	}
	return c
}

// Save grava o arquivo.
func Save(c Config) error {
	p := Path()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
