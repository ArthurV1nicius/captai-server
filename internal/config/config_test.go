package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func useTempConfigDir(t *testing.T) string {
	dir := t.TempDir()
	if runtime.GOOS == "windows" {
		t.Setenv("AppData", dir)
	} else {
		t.Setenv("XDG_CONFIG_HOME", dir)
		t.Setenv("HOME", dir)
	}
	// a pasta de configurações muda por sistema (no macOS fica em
	// ~/Library/Application Support): pergunta ao Go qual é
	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	return base
}

func TestTrazConfiguracoesDoNomeAntigo(t *testing.T) {
	dir := useTempConfigDir(t)
	old := filepath.Join(dir, "servidor-rtmp-obs", "config.json")
	os.MkdirAll(filepath.Dir(old), 0o755)
	os.WriteFile(old, []byte(`{"port": 1940, "auto_create_obs_source": true, "obs_mute_audio": true}`), 0o644)

	c := Load()
	if c.Port != 1940 || !c.AutoCreate || !c.MuteAudio {
		t.Fatalf("não trouxe as configurações antigas: %+v", c)
	}
	if !c.CloseToTray || !c.CheckUpdates {
		t.Errorf("opções novas deveriam vir no padrão: %+v", c)
	}
	if _, err := os.Stat(filepath.Join(dir, "captai-server", "config.json")); err != nil {
		t.Errorf("não copiou para a pasta nova: %v", err)
	}
	if _, err := os.Stat(old); err != nil {
		t.Error("a pasta antiga não deveria ser apagada")
	}

	// depois da cópia, a pasta nova é a que vale
	c.Port = 1950
	if err := Save(c); err != nil {
		t.Fatal(err)
	}
	if Load().Port != 1950 {
		t.Error("não leu da pasta nova")
	}
}

func TestSemConfiguracaoNenhuma(t *testing.T) {
	useTempConfigDir(t)
	if c := Load(); c != Default() {
		t.Errorf("sem arquivo deveria usar o padrão: %+v", c)
	}
}
