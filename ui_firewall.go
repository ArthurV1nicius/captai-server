package main

import (
	"fmt"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// watchFirewall confere o Firewall do Windows a cada 2 s (as regras são
// lidas direto do registro, é rápido). O tipo da rede (Privada/Pública) é
// lento de ler e muda pouco: é lido ao abrir e depois a cada minuto.
// Enquanto não existe nenhuma regra para o programa, a pergunta do Windows
// provavelmente ainda está aberta: só avisa se ninguém responder em 1 minuto.
func (u *UI) watchFirewall() {
	start := time.Now()
	var cats []string
	var catsAt time.Time
	lastRules := ""
	for {
		if sum := firewallRulesSummary(); sum != lastRules {
			u.app.logf("Firewall: regras do programa: %s", sum)
			lastRules = sum
		}
		if time.Since(catsAt) > time.Minute {
			if c, err := networkCategories(); err == nil {
				cats = c
			}
			catsAt = time.Now()
		}
		res := checkFirewall(u.app.Config().Port, cats)
		if res.State == fwNotAllowed && !res.HasRule && time.Since(start) < time.Minute {
			res.State = fwUnknown // esperando a resposta à pergunta do Windows
		}
		fyne.Do(func() { u.showFirewall(res) })
		select {
		case <-time.After(2 * time.Second):
		case <-u.fwKick:
			catsAt = time.Time{} // ex.: depois do Liberar, lê a rede de novo
		}
	}
}

func (u *UI) kickFirewall() {
	select {
	case u.fwKick <- struct{}{}:
	default:
	}
}

func (u *UI) showFirewall(res fwResult) {
	msg := res.message()
	if msg == u.fwMsg {
		return // nada mudou
	}
	u.app.logf("Firewall: %s", map[bool]string{true: "liberado", false: msg}[msg == ""])
	u.fwMsg = msg
	if msg == "" || msg == u.fwDismissed {
		u.fwBox.Hide()
		if msg == "" {
			u.fwDismissed = ""
		}
		return
	}
	u.fwLabel.SetText(msg)
	u.fwBox.Show()
}

// fixFirewall abre a permissão de administrador do Windows para liberar o
// programa e confere de novo logo depois.
func (u *UI) fixFirewall() {
	u.fwFixBtn.Disable()
	go func() {
		err := fixFirewall()
		fyne.Do(func() {
			u.fwFixBtn.Enable()
			if err != nil {
				if isCancelled(err) {
					return
				}
				dialog.ShowError(fmt.Errorf("não foi possível liberar no Firewall: %w", err), u.w)
				return
			}
		})
		u.kickFirewall()
	}()
}

// showFirewallHelp explica como liberar o programa sem o botão Liberar.
func (u *UI) showFirewallHelp() {
	exe, _ := exePath()
	text := widget.NewRichTextFromMarkdown(
		"**Liberar o programa no Firewall**\n\n" +
			"1. Abra o **Iniciar**, digite **Firewall** e abra **Permitir um aplicativo pelo Firewall do Windows**.\n" +
			"2. Clique em **Alterar configurações**.\n" +
			"3. Procure **Servidor RTMP para OBS** (ou **ServidorRTMP-OBS**) e marque **Privada** (e **Pública**, " +
			"se a rede estiver como Pública). Se houver mais de um, marque todos.\n" +
			"4. Se ele não estiver na lista: **Permitir outro aplicativo… → Procurar…** e escolha o arquivo abaixo.\n" +
			"5. Clique em **OK**.\n\n" +
			"**Rede marcada como Pública?** Em casa ou no estúdio, prefira marcar a rede como Privada: " +
			"**Configurações → Rede e Internet → Wi-Fi** (ou **Ethernet**) → clique na rede → " +
			"**Tipo de perfil de rede: Privada**.\n\n" +
			"O aviso some sozinho poucos segundos depois de liberar.")
	text.Wrapping = fyne.TextWrapWord
	path := widget.NewLabel(exe)
	path.Wrapping = fyne.TextWrapBreak
	path.TextStyle = fyne.TextStyle{Monospace: true}
	copyBtn := widget.NewButtonWithIcon("Copiar caminho", theme.ContentCopyIcon(), func() {
		u.fa.Clipboard().SetContent(exe)
	})
	content := container.NewVBox(text, path, container.NewHBox(copyBtn))
	d := dialog.NewCustom("Firewall do Windows", "Fechar", content, u.w)
	d.SetOnClosed(u.kickFirewall)
	d.Resize(fyne.NewSize(620, 0))
	d.Show()
}
