package main

import (
	"crypto/rand"
	"fmt"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

func (u *UI) showLog() {
	e := widget.NewMultiLineEntry()
	e.SetText(u.app.Logs())
	e.Wrapping = fyne.TextWrapWord
	e.TextStyle = fyne.TextStyle{Monospace: true}
	e.CursorRow = len(strings.Split(e.Text, "\n"))
	d := dialog.NewCustom("Registro", "Fechar", container.NewGridWrap(fyne.NewSize(820, 460), e), u.w)
	d.Show()
}

func (u *UI) showSettings() {
	cfg := u.app.Config()

	port := widget.NewEntry()
	port.SetText(strconv.Itoa(cfg.Port))
	port.Validator = func(s string) error {
		p, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil || p < 1 || p > 65535 {
			return fmt.Errorf("porta inválida")
		}
		return nil
	}

	autoLive := widget.NewCheck("Pular sozinho para o ao vivo", nil)
	autoLive.SetChecked(cfg.AutoLive)
	limit := widget.NewSelect(thresholds, nil)
	limit.SetSelected(strings.Replace(strconv.FormatFloat(cfg.AutoLiveThreshold, 'f', -1, 64), ".", ",", 1) + " s")
	if limit.Selected == "" {
		limit.SetSelected("3 s")
	}

	autoCreate := widget.NewCheck("Perguntar se quer criar a fonte no OBS quando um aparelho conectar", nil)
	autoCreate.SetChecked(cfg.AutoCreate)

	password := widget.NewEntry()
	password.SetPlaceHolder("sem senha")
	password.SetText(cfg.DevicePassword)
	password.Validator = func(s string) error {
		for _, r := range s {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
				return fmt.Errorf("use só letras sem acento, números, - ou _")
			}
		}
		return nil
	}
	genPassword := widget.NewButton("Gerar", func() { password.SetText(randomPassword()) })

	closeToTray := widget.NewCheck("Fechar a janela deixa o programa rodando na bandeja", nil)
	closeToTray.SetChecked(cfg.CloseToTray)
	autostart := widget.NewCheck("Iniciar com o Windows (abre na bandeja)", nil)
	autostart.SetChecked(autostartEnabled())
	checkUpdates := widget.NewCheck("Avisar quando houver versão nova (consulta o GitHub ao abrir)", nil)
	checkUpdates.SetChecked(cfg.CheckUpdates)
	program := container.NewVBox(closeToTray, checkUpdates)
	if autostartSupported() {
		program.Add(autostart)
	}
	passwordBox := container.NewBorder(nil, nil, nil, genPassword, password)

	items := []*widget.FormItem{
		{Text: "Porta", Widget: port, HintText: "Padrão 1935. Mudar a porta muda os endereços."},
		{Text: "Ir para o ao vivo", Widget: autoLive, HintText: "Desligado por padrão: num voo, um pulo no meio da tomada descarta imagens."},
		{Text: "Pular quando o atraso passar de", Widget: limit, HintText: "Não aumenta nem diminui o atraso do vídeo. Só decide quando pular. O atraso que você vê no OBS inclui o do aparelho e o do Wi-Fi, que o programa não mede."},
		{Text: "Fonte no OBS", Widget: autoCreate, HintText: "Precisa do WebSocket do OBS ligado. Só pergunta se nenhuma fonte do OBS já lê o aparelho."},
		{Text: "Programa", Widget: program, HintText: "Na bandeja (perto do relógio): clique para abrir, botão direito → Sair para fechar."},
		{Text: "Senha dos aparelhos", Widget: passwordBox, HintText: "Opcional. Com senha, o endereço do aparelho termina com ?senha=... e quem não souber não conecta."},
	}
	d := dialog.NewForm("Configurações", "Salvar", "Cancelar", items, func(ok bool) {
		if !ok {
			return
		}
		nc := cfg
		nc.Port, _ = strconv.Atoi(strings.TrimSpace(port.Text))
		nc.AutoLive = autoLive.Checked
		if v, err := strconv.ParseFloat(strings.Replace(strings.TrimSuffix(limit.Selected, " s"), ",", ".", 1), 64); err == nil {
			nc.AutoLiveThreshold = v
		}
		nc.AutoCreate = autoCreate.Checked
		nc.DevicePassword = strings.TrimSpace(password.Text)
		nc.CloseToTray = closeToTray.Checked
		nc.CheckUpdates = checkUpdates.Checked
		if autostartSupported() && autostart.Checked != autostartEnabled() {
			if err := setAutostart(autostart.Checked); err != nil {
				dialog.ShowError(fmt.Errorf("não foi possível mudar o Iniciar com o Windows: %w", err), u.w)
			}
		}
		if err := u.app.SetConfig(nc); err != nil {
			dialog.ShowError(err, u.w)
		}
		u.refreshTutorial(true)
	}, u.w)
	d.Resize(fyne.NewSize(620, 0))
	d.Show()
}

// randomPassword gera uma senha curta e fácil de digitar no aparelho.
func randomPassword() string {
	const chars = "abcdefghjkmnpqrstuvwxyz23456789" // sem letras que confundem (l, 1, o, 0, i)
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	for i := range b {
		b[i] = chars[int(b[i])%len(chars)]
	}
	return string(b)
}
