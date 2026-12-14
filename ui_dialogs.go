package main

import (
	"crypto/rand"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// showLog abre o Registro por cima da janela principal: só leitura, abre no
// final e mostra as linhas novas enquanto está aberto. Esc, Fechar ou um
// clique fora fecham.
func (u *UI) showLog() {
	var m *modalPanel
	stop := make(chan struct{})
	pop := func() {}
	closeIt := func() {
		select {
		case <-stop:
			return // já fechado
		default:
		}
		close(stop)
		pop()
		u.w.Canvas().Overlays().Remove(m)
	}
	esc := func(k *fyne.KeyEvent) {
		if k.Name == fyne.KeyEscape {
			closeIt()
		}
	}

	text := u.app.Logs()
	e := newLogView(esc)
	e.setLog(text, true)

	title := widget.NewLabelWithStyle("Registro", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	copyAll := newKeyButton(esc, "Copiar tudo", theme.ContentCopyIcon(), func() {
		u.fa.Clipboard().SetContent(u.app.Logs())
	})
	closeBtn := newKeyButton(esc, "Fechar", theme.CancelIcon(), closeIt)
	buttons := container.NewHBox(layout.NewSpacer(), copyAll, closeBtn, layout.NewSpacer())
	body := container.NewGridWrap(fyne.NewSize(820, 460), e)
	m = newModalPanel(container.NewBorder(title, buttons, nil, nil, body), nil, nil, 0, closeIt)
	// a caixa de texto encosta dos dois lados: margem igual à esquerda e à direita
	side := theme.Padding() + theme.InnerPadding()
	m.inset = inset{left: side, top: theme.Padding(), right: side, bottom: side}

	// atualização ao vivo: confere a cada segundo se há linha nova
	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
			}
			if now := u.app.Logs(); now != text {
				text = now
				fyne.Do(func() {
					select {
					case <-stop:
						return
					default:
					}
					e.setLog(now, e.atEnd())
				})
			}
		}
	}()

	pop = u.pushKeys(esc)
	u.w.Canvas().Overlays().Add(m)
}

// logView mostra o registro: dá para selecionar e copiar (Ctrl+C), mas não
// para escrever, apagar ou colar.
type logView struct {
	widget.Entry
	fwd  keyHandler
	text string // o texto que deve estar na caixa
}

func newLogView(fwd keyHandler) *logView {
	e := &logView{fwd: fwd}
	e.MultiLine = true
	e.Wrapping = fyne.TextWrapWord
	e.TextStyle = fyne.TextStyle{Monospace: true}
	e.ExtendBaseWidget(e)
	// rede de segurança: se algo mudar o texto, volta ao registro
	e.OnChanged = func(s string) {
		if s != e.text {
			e.SetText(e.text)
		}
	}
	return e
}

// setLog troca o texto; toEnd leva o cursor (e a rolagem) para a última linha.
func (e *logView) setLog(text string, toEnd bool) {
	row, col := e.CursorRow, e.CursorColumn
	e.text = text
	e.SetText(text)
	lines := strings.Count(text, "\n")
	if toEnd {
		row, col = lines, len([]rune(text[strings.LastIndex(text, "\n")+1:]))
	} else if row > lines {
		row = lines
	}
	e.CursorRow, e.CursorColumn = row, col
	e.Refresh()
}

// atEnd diz se o cursor está na última linha (quem não clicou para ler uma
// linha antiga continua acompanhando o fim).
func (e *logView) atEnd() bool {
	return e.CursorRow >= strings.Count(e.text, "\n")
}

func (e *logView) TypedRune(rune) {}

func (e *logView) TypedKey(k *fyne.KeyEvent) {
	switch k.Name {
	case fyne.KeyEscape:
		e.fwd(k)
	case fyne.KeyUp, fyne.KeyDown, fyne.KeyLeft, fyne.KeyRight,
		fyne.KeyHome, fyne.KeyEnd, fyne.KeyPageUp, fyne.KeyPageDown:
		e.Entry.TypedKey(k)
	}
}

func (e *logView) TypedShortcut(s fyne.Shortcut) {
	switch s.(type) {
	case *fyne.ShortcutCopy, *fyne.ShortcutSelectAll:
		e.Entry.TypedShortcut(s)
	}
}

// TappedSecondary: sem o menu do botão direito (ele tem Colar e Recortar).
func (e *logView) TappedSecondary(*fyne.PointEvent) {}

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
