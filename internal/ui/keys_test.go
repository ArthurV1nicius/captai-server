package ui

import (
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"

	"github.com/ArthurV1nicius/captai-server/internal/app"
	"github.com/ArthurV1nicius/captai-server/internal/config"
)

// Configurações: Esc (sem foco e com foco num campo) e clique fora fecham sem
// salvar; clique dentro não fecha.
func TestConfiguracoesEscECliqueFora(t *testing.T) {
	cfg := config.Default()
	cfg.CheckUpdates = false
	a := app.NewApp(cfg)
	fa := test.NewApp()
	fa.Settings().SetTheme(theme.DarkTheme())
	u := newUI(a, fa)
	u.w.Resize(fyne.NewSize(1100, 720))
	c := u.w.Canvas()

	u.showSettings()
	var autoLive *keyCheck
	// Esc sem foco
	u.onKey(&fyne.KeyEvent{Name: fyne.KeyEscape})
	if c.Overlays().Top() != nil {
		t.Fatal("Esc não fechou")
	}
	if len(u.keyStack) != 0 {
		t.Fatal("pilha", len(u.keyStack))
	}
	// clique fora
	u.showSettings()
	test.TapCanvas(c, fyne.NewPos(5, 5))
	if c.Overlays().Top() != nil {
		t.Fatal("clique fora não fechou")
	}
	// clique dentro não fecha
	u.showSettings()
	test.TapCanvas(c, fyne.NewPos(550, 300))
	if c.Overlays().Top() == nil {
		t.Fatal("clique dentro fechou")
	}
	// Esc com o foco no campo da porta
	m := c.Overlays().Top().(*modalPanel)
	var entry *keyEntryWidget
	var walk func(o fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		if e, ok := o.(*keyEntryWidget); ok && entry == nil {
			entry = e
		}
		if ch, ok := o.(*keyCheck); ok && ch.Text == "Pular sozinho para o ao vivo" {
			autoLive = ch
		}
		if w, ok := o.(fyne.Widget); ok {
			for _, x := range test.WidgetRenderer(w).Objects() {
				walk(x)
			}
		}
		if ct, ok := o.(*fyne.Container); ok {
			for _, x := range ct.Objects {
				walk(x)
			}
		}
	}
	walk(m)
	autoLive.SetChecked(true)
	c.Focus(entry)
	test.Type(entry, "x")
	entry.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEscape})
	if c.Overlays().Top() != nil {
		t.Fatal("Esc no campo não fechou")
	}
	if a.Config().Port != 1935 {
		t.Fatal("salvou")
	}
}

// ← → passam o destaque entre os botões; Enter aciona o destacado (sem
// destaque, o principal).
func TestSetasEEnterNosBotoes(t *testing.T) {
	test.NewApp()
	w := test.NewWindow(nil)
	var keys keyHandler
	fwd := func(k *fyne.KeyEvent) { keys(k) }
	got := ""
	a := newKeyButton(fwd, "A", nil, func() { got = "A" })
	b := newKeyButton(fwd, "B", nil, func() { got = "B" })
	w.SetContent(container.NewHBox(a, b))
	keys = func(k *fyne.KeyEvent) { buttonNav(w.Canvas(), k, []*keyButton{a, b}, b) }
	w.Canvas().SetOnTypedKey(fwd)
	w.Canvas().Focus(b)
	send := func(n fyne.KeyName) {
		if f := w.Canvas().Focused(); f != nil {
			f.TypedKey(&fyne.KeyEvent{Name: n})
		} else {
			w.Canvas().OnTypedKey()(&fyne.KeyEvent{Name: n})
		}
	}
	send(fyne.KeyReturn)
	if got != "B" {
		t.Fatal("enter inicial", got)
	}
	send(fyne.KeyLeft)
	send(fyne.KeyReturn)
	if got != "A" {
		t.Fatal("esquerda", got)
	}
	send(fyne.KeyLeft)
	send(fyne.KeyRight)
	send(fyne.KeyEnter)
	if got != "B" {
		t.Fatal("direita", got)
	}
	w.Canvas().Unfocus()
	got = ""
	send(fyne.KeyReturn)
	if got != "B" {
		t.Fatal("sem foco", got)
	}
	send(fyne.KeySpace)
}

// Registro: só leitura, atualiza sozinho, Esc e clique fora fecham.
func TestRegistro(t *testing.T) {
	cfg := config.Default()
	cfg.CheckUpdates = false
	a := app.NewApp(cfg)
	fa := test.NewApp()
	u := newUI(a, fa)
	u.w.Resize(fyne.NewSize(1100, 720))
	c := u.w.Canvas()
	a.Logf("primeira linha")

	u.showLog()
	m := c.Overlays().Top().(*modalPanel)
	var lv *logView
	var walk func(o fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		if e, ok := o.(*logView); ok {
			lv = e
		}
		if w, ok := o.(fyne.Widget); ok {
			for _, x := range test.WidgetRenderer(w).Objects() {
				walk(x)
			}
		}
		if ct, ok := o.(*fyne.Container); ok {
			for _, x := range ct.Objects {
				walk(x)
			}
		}
	}
	walk(m)
	before := lv.Text
	c.Focus(lv)
	test.Type(lv, "abc")
	lv.TypedKey(&fyne.KeyEvent{Name: fyne.KeyBackspace})
	lv.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	lv.TypedShortcut(&fyne.ShortcutPaste{Clipboard: fa.Clipboard()})
	if lv.Text != before {
		t.Fatalf("deu para escrever: %q", lv.Text)
	}
	if !lv.atEnd() {
		t.Fatal("não abriu no final")
	}

	a.Logf("segunda linha")
	deadline := time.Now().Add(3 * time.Second)
	for !strings.Contains(lv.Text, "segunda linha") {
		if time.Now().After(deadline) {
			t.Fatal("não atualizou sozinho")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !lv.atEnd() {
		t.Fatal("não acompanhou o final")
	}

	lv.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEscape})
	if c.Overlays().Top() != nil || len(u.keyStack) != 0 {
		t.Fatal("Esc não fechou")
	}
	u.showLog()
	test.TapCanvas(c, fyne.NewPos(5, 5))
	if c.Overlays().Top() != nil {
		t.Fatal("clique fora não fechou")
	}
}

// Menu da bandeja: no Linux muda com a janela (como o Spotify); nos outros
// sistemas é sempre Abrir.
func TestMenuDaBandeja(t *testing.T) {
	cases := []struct {
		goos            string
		hidden, focused bool
		want            string
	}{
		{"linux", false, true, "Minimizar para a bandeja"},
		{"linux", true, false, "Mostrar CaptaíServer"},
		{"linux", false, false, "Mostrar CaptaíServer"}, // minimizada ou atrás de outras
		{"windows", false, true, "Abrir"},
		{"darwin", true, false, "Abrir"},
	}
	for _, c := range cases {
		if got := trayFirstItem(c.goos, c.hidden, c.focused); got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
}
