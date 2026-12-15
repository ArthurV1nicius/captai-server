//go:build linux

package system

import (
	"bytes"
	"os"
	"path/filepath"

	"fyne.io/fyne/v2"
	"github.com/godbus/dbus/v5"
)

// No Linux o Fyne manda as notificações com o identificador do programa
// (io.github...) no lugar do nome e sem prazo para sumir: no KDE elas
// ficavam na tela até alguém fechar. Aqui a notificação vai direto pelo
// D-Bus, com o nome, o ícone, a ligação com o atalho instalado
// (io.github.arthurv1nicius.captai-server.desktop) e o tempo padrão do
// sistema para sumir.

var notifyID, notifyName, notifyIcon string

// RegisterNotificationName guarda o nome e o identificador das
// notificações e grava o ícone na pasta de cache do usuário.
func RegisterNotificationName(appID, appName string, iconPNG []byte) {
	notifyID, notifyName = appID, appName
	dir, err := os.UserCacheDir()
	if err != nil {
		return
	}
	icon := filepath.Join(dir, "captai-server", "icone.png")
	if old, err := os.ReadFile(icon); err != nil || !bytes.Equal(old, iconPNG) {
		if os.MkdirAll(filepath.Dir(icon), 0o755) != nil || os.WriteFile(icon, iconPNG, 0o644) != nil {
			return
		}
	}
	notifyIcon = icon
}

// Notify mostra uma notificação do sistema.
func Notify(fa fyne.App, title, body string) {
	if notifyName == "" || sendNotification(title, body) != nil {
		fa.SendNotification(fyne.NewNotification(title, body))
	}
}

// sendNotification chama org.freedesktop.Notifications.Notify.
func sendNotification(title, body string) error {
	conn, err := dbus.SessionBus() // conexão compartilhada: não fechar
	if err != nil {
		return err
	}
	hints := map[string]dbus.Variant{}
	if notifyID != "" {
		hints["desktop-entry"] = dbus.MakeVariant(notifyID)
	}
	return conn.Object("org.freedesktop.Notifications", "/org/freedesktop/Notifications").
		Call("org.freedesktop.Notifications.Notify", 0,
			notifyName, uint32(0), notifyIcon, title, body, []string{}, hints,
			int32(-1), // -1: o sistema decide quando some (0 = nunca some)
		).Err
}
