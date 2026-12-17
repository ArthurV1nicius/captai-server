package ui

import (
	"runtime"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/systray"
	"github.com/ArthurV1nicius/captai-server/internal/app"
	"github.com/ArthurV1nicius/captai-server/internal/system"
)

// setupTray põe o ícone na bandeja (perto do relógio).
// Windows e macOS: menu Abrir / Sair. Linux: menu que muda com a janela,
// como o do Spotify: "Minimizar para a bandeja" com ela aberta e na frente,
// "Mostrar CaptaíServer" com ela escondida, minimizada ou atrás de outras.
// Devolve false se o sistema não tiver bandeja.
func (u *UI) setupTray() bool {
	desk, ok := u.fa.(desktop.App)
	if !ok {
		return false
	}
	u.desk = desk
	desk.SetSystemTrayIcon(u.fa.Icon())
	u.updateTrayMenu()
	desk.SetSystemTrayWindow(u.w)
	// clique no ícone: o mesmo "Mostrar" do menu (o do Fyne não desfaz o minimizar)
	systray.SetOnTapped(func() { fyne.Do(u.showWindow) })
	u.w.SetCloseIntercept(u.closeWindow)
	if runtime.GOOS == "linux" {
		// o 1º item do menu depende de a janela estar em foco
		u.fa.Lifecycle().SetOnEnteredForeground(func() { u.focused = true; u.updateTrayMenu() })
		u.fa.Lifecycle().SetOnExitedForeground(func() { u.focused = false; u.updateTrayMenu() })
	}
	return true
}

// trayFirstItem é o 1º item do menu da bandeja: no Linux depende do estado
// da janela; nos outros sistemas é sempre Abrir.
func trayFirstItem(goos string, hidden, focused bool) string {
	if goos != "linux" {
		return "Abrir"
	}
	if !hidden && focused {
		return "Minimizar para a bandeja"
	}
	return "Mostrar " + app.Name
}

func (u *UI) updateTrayMenu() {
	if u.desk == nil {
		return
	}
	label := trayFirstItem(runtime.GOOS, u.hidden, u.focused)
	if label == u.trayLabel {
		return
	}
	u.trayLabel = label
	action := u.showWindow
	if label == "Minimizar para a bandeja" {
		action = u.hideToTray
	}
	quit := fyne.NewMenuItem("Sair", u.quit)
	quit.IsQuit = true
	u.desk.SetSystemTrayMenu(fyne.NewMenu(app.Name,
		fyne.NewMenuItem(label, action),
		fyne.NewMenuItemSeparator(),
		quit,
	))
}

// closeWindow é o X da janela: vai para a bandeja ou fecha o programa,
// conforme a configuração.
func (u *UI) closeWindow() {
	if !u.app.Config().CloseToTray {
		u.quit()
		return
	}
	u.hideToTray()
	if !u.trayHintShown {
		u.trayHintShown = true
		system.Notify(u.fa, "CaptaíServer continua rodando",
			"Os aparelhos continuam conectando. Para abrir, clique no ícone perto do relógio; para fechar, clique com o botão direito nele e escolha Sair.")
	}
}

// hideToTray esconde a janela; o programa segue rodando na bandeja.
func (u *UI) hideToTray() {
	u.w.Hide()
	u.hidden = true
	u.focused = false
	u.updateTrayMenu()
}

// showWindow mostra a janela e a traz para a frente, mesmo minimizada
// (vinda da bandeja ou de outra cópia aberta).
func (u *UI) showWindow() {
	if runtime.GOOS != "windows" && !u.hidden && !u.focused {
		// minimizada ou atrás de outras: esconder e mostrar de novo faz a
		// janela reaparecer na frente, sem o minimizado (no Windows o
		// bringToFront já desfaz o minimizar)
		u.w.Hide()
	}
	u.w.Show()
	u.hidden = false
	u.updateTrayMenu()
	// O programa pode ter ficado horas na bandeja: procura versão nova.
	u.app.CheckUpdatesSoon()
	go func() {
		time.Sleep(100 * time.Millisecond)
		fyne.Do(func() { system.BringToFront(u.w) })
	}()
}

// quit fecha o programa de verdade (libera a porta).
func (u *UI) quit() {
	u.app.Close()
	u.fa.Quit()
}
