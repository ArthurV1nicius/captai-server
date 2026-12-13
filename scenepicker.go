package main

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// scenePicker é um campo de texto com lista de cenas do OBS. Diferente do
// widget.SelectEntry, a lista aberta é refeita na hora quando as cenas mudam
// (cena criada, apagada ou renomeada no OBS com a lista aberta).
type scenePicker struct {
	widget.Entry
	source  func() []string // lê as cenas atuais
	current bool            // mostra "(cena atual)" como primeira opção
	options []string
	pop     *widget.PopUpMenu
}

func newScenePicker(source func() []string, withCurrent bool) *scenePicker {
	p := &scenePicker{source: source, current: withCurrent}
	p.ExtendBaseWidget(p)
	p.options = source()
	btn := widget.NewButtonWithIcon("", theme.MenuDropDownIcon(), p.open)
	btn.Importance = widget.LowImportance
	p.ActionItem = btn
	return p
}

func (p *scenePicker) menu() *fyne.Menu {
	var items []*fyne.MenuItem
	if p.current {
		items = append(items, fyne.NewMenuItem("(cena atual)", func() { p.SetText("") }))
	}
	for _, s := range p.options {
		s := s
		items = append(items, fyne.NewMenuItem(s, func() { p.SetText(s) }))
	}
	if len(p.options) == 0 {
		none := fyne.NewMenuItem("Nenhuma cena (OBS desconectado)", nil)
		none.Disabled = true
		items = append(items, none)
	}
	return fyne.NewMenu("", items...)
}

func (p *scenePicker) open() {
	c := fyne.CurrentApp().Driver().CanvasForObject(p)
	if c == nil {
		return
	}
	p.options = p.source()
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(p).Add(fyne.NewPos(0, p.Size().Height))
	p.pop = widget.NewPopUpMenu(p.menu(), c)
	p.pop.ShowAtPosition(pos)
	p.pop.Resize(fyne.NewSize(p.Size().Width, p.pop.MinSize().Height))
}

// SetOptions troca a lista de cenas; se a lista estiver aberta, ela é refeita.
func (p *scenePicker) SetOptions(opts []string) {
	if strings.Join(opts, "\x00") == strings.Join(p.options, "\x00") {
		return
	}
	p.options = opts
	if p.pop != nil && p.pop.Visible() {
		p.pop.Hide()
		p.open()
	}
}
