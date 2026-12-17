package ui

import (
	"runtime"
	"testing"
)

// useTempConfig faz as configurações salvas pelos testes irem para uma pasta
// temporária em todos os sistemas (no macOS o Go ignora o XDG_CONFIG_HOME e
// usa ~/Library/Application Support; no Windows, %AppData%). Sem isso, um
// teste que salva gravaria as configurações reais do computador.
func useTempConfig(t *testing.T) {
	dir := t.TempDir()
	if runtime.GOOS == "windows" {
		t.Setenv("AppData", dir)
	} else {
		t.Setenv("XDG_CONFIG_HOME", dir)
		t.Setenv("HOME", dir)
	}
}
