package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

// Teclas nas janelas que abrem por cima da principal (Configurações,
// Registro, pergunta de criar a fonte, avisos e erros).
//
// Cada janela aberta empilha um tratador de teclas; a de cima recebe Esc,
// Enter e as setas. O Fyne só entrega a tecla à janela quando nenhum campo
// tem o foco; por isso os campos e botões dessas janelas são as versões
// "key*" abaixo, que repassam essas teclas ao tratador.

type keyHandler func(*fyne.KeyEvent)

type keyEntry struct {
	id int
	h  keyHandler
}

// pushKeys empilha um tratador e devolve a função que o retira.
func (u *UI) pushKeys(h keyHandler) (pop func()) {
	u.keySeq++
	id := u.keySeq
	u.keyStack = append(u.keyStack, keyEntry{id, h})
	return func() {
		for i, e := range u.keyStack {
			if e.id == id {
				u.keyStack = append(u.keyStack[:i], u.keyStack[i+1:]...)
				return
			}
		}
	}
}

// onKey entrega a tecla ao tratador da janela de cima.
func (u *UI) onKey(k *fyne.KeyEvent) {
	if n := len(u.keyStack); n > 0 {
		u.keyStack[n-1].h(k)
	}
}

// showDialog mostra um diálogo do Fyne em que Esc e Enter fecham.
func (u *UI) showDialog(d dialog.Dialog) {
	pop := u.pushKeys(func(k *fyne.KeyEvent) {
		switch k.Name {
		case fyne.KeyEscape, fyne.KeyReturn, fyne.KeyEnter:
			d.Hide()
		}
	})
	d.SetOnClosed(pop)
	d.Show()
}

// showError mostra um erro; Esc e Enter fecham.
func (u *UI) showError(err error) {
	u.showDialog(dialog.NewError(err, u.w))
}

// ---------- campos e botões que repassam as teclas ----------

type keyEntryWidget struct {
	widget.Entry
	fwd keyHandler // recebe as teclas repassadas
}

func newKeyEntry(fwd keyHandler) *keyEntryWidget {
	e := &keyEntryWidget{fwd: fwd}
	e.ExtendBaseWidget(e)
	return e
}

func (e *keyEntryWidget) TypedKey(k *fyne.KeyEvent) {
	if k.Name == fyne.KeyEscape {
		e.fwd(k)
		return
	}
	e.Entry.TypedKey(k)
}

type keyCheck struct {
	widget.Check
	fwd keyHandler // recebe as teclas repassadas
}

func newKeyCheck(fwd keyHandler, text string, checked bool) *keyCheck {
	c := &keyCheck{fwd: fwd}
	c.Text = text
	c.Checked = checked
	c.ExtendBaseWidget(c)
	return c
}

func (c *keyCheck) TypedKey(k *fyne.KeyEvent) {
	if k.Name == fyne.KeyEscape {
		c.fwd(k)
		return
	}
	c.Check.TypedKey(k)
}

type keySelect struct {
	widget.Select
	fwd keyHandler // recebe as teclas repassadas
}

func newKeySelect(fwd keyHandler, options []string) *keySelect {
	s := &keySelect{fwd: fwd}
	s.Options = options
	s.ExtendBaseWidget(s)
	return s
}

func (s *keySelect) TypedKey(k *fyne.KeyEvent) {
	if k.Name == fyne.KeyEscape {
		s.fwd(k)
		return
	}
	s.Select.TypedKey(k)
}

// keyButton repassa Esc, Enter e as setas; Espaço continua acionando o botão.
type keyButton struct {
	widget.Button
	fwd keyHandler // recebe as teclas repassadas
}

func newKeyButton(fwd keyHandler, text string, icon fyne.Resource, tapped func()) *keyButton {
	b := &keyButton{fwd: fwd}
	b.Text = text
	b.Icon = icon
	b.OnTapped = tapped
	b.ExtendBaseWidget(b)
	return b
}

func (b *keyButton) TypedKey(k *fyne.KeyEvent) {
	switch k.Name {
	case fyne.KeyEscape, fyne.KeyReturn, fyne.KeyEnter, fyne.KeyLeft, fyne.KeyRight:
		b.fwd(k)
		return
	}
	b.Button.TypedKey(k)
}

// buttonNav trata ← → (passa o destaque de um botão ao outro) e Enter (aciona
// o botão destacado; sem destaque, o principal) numa fileira de botões.
func buttonNav(c fyne.Canvas, k *fyne.KeyEvent, buttons []*keyButton, main *keyButton) {
	cur := -1
	for i, b := range buttons {
		if c.Focused() == b {
			cur = i
		}
	}
	switch k.Name {
	case fyne.KeyLeft, fyne.KeyRight:
		step := 1
		if k.Name == fyne.KeyLeft {
			step = -1
		}
		if cur < 0 {
			c.Focus(main)
			return
		}
		next := cur + step
		if next >= 0 && next < len(buttons) {
			c.Focus(buttons[next])
		}
	case fyne.KeyReturn, fyne.KeyEnter:
		b := main
		if cur >= 0 {
			b = buttons[cur]
		}
		if !b.Disabled() && b.OnTapped != nil {
			b.OnTapped()
		}
	}
}
