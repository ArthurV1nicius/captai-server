package main

import (
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
)

// setupTray põe o ícone na bandeja (perto do relógio), com Abrir e Sair.
// Devolve false se o sistema não tiver bandeja.
func (u *UI) setupTray() bool {
	desk, ok := u.fa.(desktop.App)
	if !ok {
		return false
	}
	desk.SetSystemTrayIcon(u.fa.Icon())
	quit := fyne.NewMenuItem("Sair", u.quit)
	quit.IsQuit = true
	desk.SetSystemTrayMenu(fyne.NewMenu("Servidor RTMP → OBS",
		fyne.NewMenuItem("Abrir", u.showWindow),
		fyne.NewMenuItemSeparator(),
		quit,
	))
	desk.SetSystemTrayWindow(u.w) // clique no ícone abre a janela
	u.w.SetCloseIntercept(u.closeWindow)
	return true
}

// closeWindow é o X da janela: vai para a bandeja ou fecha o programa,
// conforme a configuração.
func (u *UI) closeWindow() {
	if !u.app.Config().CloseToTray {
		u.quit()
		return
	}
	u.w.Hide()
	if !u.trayHintShown {
		u.trayHintShown = true
		u.fa.SendNotification(fyne.NewNotification("Servidor RTMP → OBS continua rodando",
			"Os aparelhos continuam conectando. Para abrir, clique no ícone perto do relógio; para fechar, clique com o botão direito nele e escolha Sair."))
	}
}

// showWindow mostra a janela (vinda da bandeja ou de outra cópia aberta).
func (u *UI) showWindow() {
	u.w.Show()
	go func() {
		time.Sleep(100 * time.Millisecond)
		fyne.Do(func() { bringToFront(u.w) })
	}()
}

// quit fecha o programa de verdade (libera a porta).
func (u *UI) quit() {
	u.app.Close()
	u.fa.Quit()
}
