// Package system reúne o que depende do sistema operacional: cópia única do
// programa, iniciar com o Windows, trazer a janela para a frente e o nome
// nas notificações.
package system

import (
	"os"
	"path/filepath"
	"strings"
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
	if img := appImagePath(exe); img != "" {
		return img, nil
	}
	return exe, nil
}

// AppImage diz se o programa está rodando de dentro de um AppImage.
func AppImage() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	return appImagePath(exe) != ""
}

// appImagePath: dentro de um AppImage, o executável roda de uma pasta
// temporária (somente leitura) e o runtime informa o arquivo .AppImage de
// verdade em $APPIMAGE e a pasta em $APPDIR. Devolve o .AppImage, ou "" se
// o programa não estiver rodando de dentro de um.
func appImagePath(exe string) string {
	img, dir := os.Getenv("APPIMAGE"), os.Getenv("APPDIR")
	if img == "" || dir == "" {
		return ""
	}
	if d, err := filepath.EvalSymlinks(dir); err == nil {
		dir = d
	}
	if !strings.HasPrefix(exe, filepath.Clean(dir)+string(filepath.Separator)) {
		return "" // variáveis herdadas de outro AppImage
	}
	if p, err := filepath.EvalSymlinks(img); err == nil {
		img = p
	}
	if fi, err := os.Stat(img); err != nil || !fi.Mode().IsRegular() {
		return ""
	}
	return img
}
