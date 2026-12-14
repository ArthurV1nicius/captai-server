package main

import (
	"crypto/rand"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
)

func (u *UI) showLog() {
	var d dialog.Dialog
	e := newKeyEntry(func(k *fyne.KeyEvent) { d.Hide() }) // Esc fecha
	e.MultiLine = true
	e.SetText(u.app.Logs())
	e.Wrapping = fyne.TextWrapWord
	e.TextStyle = fyne.TextStyle{Monospace: true}
	e.CursorRow = len(strings.Split(e.Text, "\n"))
	d = dialog.NewCustom("Registro", "Fechar", container.NewGridWrap(fyne.NewSize(820, 460), e), u.w)
	pop := u.pushKeys(func(k *fyne.KeyEvent) {
		if k.Name == fyne.KeyEscape {
			d.Hide()
		}
	})
	d.SetOnClosed(pop)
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
