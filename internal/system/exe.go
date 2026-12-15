// Package system reúne o que depende do sistema operacional: cópia única do
// programa, iniciar com o Windows, trazer a janela para a frente e o nome
// nas notificações.
package system

import (
	"os"
	"path/filepath"
)

// ExePath é o caminho do executável em execução (o Firewall do Windows
// libera por caminho).
func ExePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	return exe, nil
}
