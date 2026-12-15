//go:build windows

package system

import (
	"bytes"
	"os"
	"path/filepath"

	"fyne.io/fyne/v2"
	"golang.org/x/sys/windows/registry"
)

// RegisterNotificationName registra o identificador das notificações no
// Registro do usuário (HKCU\Software\Classes\AppUserModelId\<id>), com o nome
// e o ícone do programa. Sem isso, programas que não são instalados aparecem
// nas notificações do Windows com o identificador em vez do nome.
// Não precisa de administrador. Erros são ignorados: no pior caso a
// notificação continua mostrando o identificador.
func RegisterNotificationName(appID, appName string, iconPNG []byte) {
	k, _, err := registry.CreateKey(registry.CURRENT_USER,
		`Software\Classes\AppUserModelId\`+appID, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	_ = k.SetStringValue("DisplayName", appName)

	dir, err := os.UserConfigDir()
	if err != nil {
		return
	}
	icon := filepath.Join(dir, "captai-server", "icone-notificacao.png")
	if old, err := os.ReadFile(icon); err != nil || !bytes.Equal(old, iconPNG) {
		if os.MkdirAll(filepath.Dir(icon), 0o755) != nil || os.WriteFile(icon, iconPNG, 0o644) != nil {
			return
		}
	}
	_ = k.SetStringValue("IconUri", icon)
}

// Notify mostra uma notificação do sistema.
func Notify(fa fyne.App, title, body string) {
	fa.SendNotification(fyne.NewNotification(title, body))
}
