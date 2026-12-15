package ui

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/ArthurV1nicius/captai-server/internal/firewall"
	"github.com/ArthurV1nicius/captai-server/internal/system"
)

// watchFirewall confere o firewall de tempos em tempos (Windows: a cada 2 s,
// as regras são lidas direto do registro, é rápido; Linux: firewalld a cada
// 10 s) e, no Linux com UFW, acompanha os bloqueios no registro do sistema.
// Windows: o tipo da rede (Privada/Pública) é lento de ler e muda pouco: é
// lido ao abrir e depois a cada minuto.
// Enquanto não existe nenhuma regra para o programa, a pergunta do Windows
// provavelmente ainda está aberta: só avisa se ninguém responder em 1 minuto.
func (u *UI) watchFirewall() {
	start := time.Now()
	var cats []string
	var catsAt time.Time
	lastRules := ""
	go firewall.WatchBlocks(func() int { return u.app.Config().Port }, func(msg string) {
		port := u.app.Config().Port
		fyne.Do(func() {
			u.app.Logf("Firewall: %s", msg)
			u.fwBlockMsg, u.fwBlockPort = msg, port
			u.fwDismissed = "" // um bloqueio novo mostra o aviso de novo
			u.fwMsg = ""       // força mostrar mesmo se o texto for igual
			u.showFirewall(u.fwLast)
		})
	}, u.app.Logf)
	for {
		if sum := firewall.RulesSummary(); sum != lastRules {
			u.app.Logf("Firewall: regras do programa: %s", sum)
			lastRules = sum
		}
		if time.Since(catsAt) > time.Minute {
			if c, err := firewall.NetworkCategories(); err == nil {
				cats = c
			}
			catsAt = time.Now()
		}
		res := firewall.Check(u.app.Config().Port, cats)
		if res.State == firewall.NotAllowed && !res.HasRule && time.Since(start) < time.Minute {
			res.State = firewall.Unknown // esperando a resposta à pergunta do Windows
		}
		fyne.Do(func() { u.showFirewall(res) })
		select {
		case <-time.After(firewall.PollInterval):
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

func (u *UI) showFirewall(res firewall.Result) {
	u.fwLast = res
	msg := res.Message()
	if u.fwBlockMsg != "" && u.fwBlockPort != u.app.Config().Port {
		u.fwBlockMsg = "" // a porta mudou: o bloqueio era de outra porta
	}
	if msg == "" {
		msg = u.fwBlockMsg // Linux/UFW: um aparelho foi bloqueado
	}
	if msg == u.fwMsg {
		return // nada mudou
	}
	u.app.Logf("Firewall: %s", map[bool]string{true: "liberado", false: msg}[msg == ""])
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

// fixFirewall pede a permissão de administrador (Windows) ou a senha
// (Linux) para liberar o programa e confere de novo logo depois.
func (u *UI) fixFirewall() {
	u.fwFixBtn.Disable()
	port := u.app.Config().Port
	go func() {
		err := firewall.Fix(port)
		fyne.Do(func() {
			u.fwFixBtn.Enable()
			if err != nil {
				if firewall.IsCancelled(err) {
					return
				}
				u.showError(fmt.Errorf("não foi possível liberar no firewall: %w", err))
				return
			}
			if runtime.GOOS == "linux" {
				// liberou (o pkexec espera a resposta): o aviso de bloqueio sai
				u.app.Logf("Firewall: porta %d liberada", port)
				u.fwBlockMsg = ""
				u.showFirewall(firewall.Result{State: firewall.OK})
			}
		})
		u.kickFirewall()
	}()
}

// showFirewallHelp explica como liberar sem o botão Liberar.
func (u *UI) showFirewallHelp() {
	if runtime.GOOS != "windows" {
		u.showFirewallHelpOther()
		return
	}
	exe, _ := system.ExePath()
	text := widget.NewRichTextFromMarkdown(
		"**Liberar o programa no Firewall**\n\n" +
			"1. Abra o **Iniciar**, digite **Firewall** e abra **Permitir um aplicativo pelo Firewall do Windows**.\n" +
			"2. Clique em **Alterar configurações**.\n" +
			"3. Procure **CaptaíServer** (ou **CaptaiServer**) e marque **Privada** (e **Pública**, " +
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

// showFirewallHelpOther é o tutorial do firewall do Linux: o que fazer e os
// comandos para o terminal, com o botão Copiar.
func (u *UI) showFirewallHelpOther() {
	title, text, cmds := firewall.Help(u.app.Config().Port)
	md := widget.NewRichTextFromMarkdown(text)
	md.Wrapping = fyne.TextWrapWord
	content := container.NewVBox(md)
	if len(cmds) > 0 {
		all := strings.Join(cmds, "\n")
		cmdLabel := widget.NewLabel(all)
		cmdLabel.TextStyle = fyne.TextStyle{Monospace: true}
		cmdLabel.Wrapping = fyne.TextWrapBreak
		copyBtn := widget.NewButtonWithIcon("Copiar", theme.ContentCopyIcon(), func() {
			u.fa.Clipboard().SetContent(all)
		})
		content.Add(cmdLabel)
		content.Add(container.NewHBox(copyBtn))
	}
	d := dialog.NewCustom(title, "Fechar", content, u.w)
	d.SetOnClosed(u.kickFirewall)
	d.Resize(fyne.NewSize(620, 0))
	u.showDialog(d)
}
