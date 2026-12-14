package main

import (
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

	items := []*widget.FormItem{
		{Text: "Porta", Widget: port, HintText: "Padrão 1935. Mudar a porta muda os endereços."},
		{Text: "Ir para o ao vivo", Widget: autoLive, HintText: "Desligado por padrão: num voo, um pulo no meio da tomada descarta imagens."},
		{Text: "Limite de atraso", Widget: limit, HintText: "Pula quando o atraso fica acima disso por 3 s seguidos."},
		{Text: "Fonte no OBS", Widget: autoCreate, HintText: "Precisa do WebSocket do OBS ligado. Só pergunta se nenhuma fonte do OBS já lê o aparelho."},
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
		if err := u.app.SetConfig(nc); err != nil {
			dialog.ShowError(err, u.w)
		}
		u.refreshTutorial(true)
	}, u.w)
	d.Resize(fyne.NewSize(620, 0))
	d.Show()
}
