//go:build !windows && !linux

package system

import "fyne.io/fyne/v2"

// RegisterNotificationName só é necessário no Windows e no Linux.
func RegisterNotificationName(string, string, []byte) {}

// Notify mostra uma notificação do sistema.
func Notify(fa fyne.App, title, body string) {
	fa.SendNotification(fyne.NewNotification(title, body))
}
