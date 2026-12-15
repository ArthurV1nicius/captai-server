package ui

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/ArthurV1nicius/captai-server/internal/app"
	"github.com/ArthurV1nicius/captai-server/internal/config"
)

func TestMatchScore(t *testing.T) {
	cases := []struct {
		name, query string
		want        int
	}{
		{"Cena 2", "cena 2", 0},
		{"Câmera Drone", "camera", 1},
		{"Abertura do Show", "show", 2},
		{"Palco", "alc", 3},
		{"Palco", "xyz", -1},
		{"Qualquer", "", 3},
		{"TRANSMISSÃO", "transmissao", 0},
	}
	for _, c := range cases {
		if got := matchScore(c.name, c.query); got != c.want {
			t.Errorf("matchScore(%q, %q) = %d, esperado %d", c.name, c.query, got, c.want)
		}
	}
}

// Clicar na cena que já está destacada tem que escolhê-la (antes o clique
// era ignorado, porque o Fyne não avisa clique numa linha já selecionada).
func TestCliqueNaCenaDestacada(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	scenes := []string{"Cena", "Palco"}
	p := newScenePicker(func() []string { return scenes }, false)
	p.SetText("Cena 2") // cena que não existe mais: o destaque cai em "Cena"
	w := a.NewWindow("")
	w.SetContent(container.NewVBox(p))
	w.Resize(fyne.NewSize(400, 300))

	p.open("")
	if p.sel != 0 || p.shown[0].value != "Cena" {
		t.Fatalf("destaque = %d", p.sel)
	}
	// clique de verdade na primeira linha da lista, pela janela
	pos := p.pop.Content.Position()
	y := pos.Y + p.search.Size().Height + theme.Padding() + widget.NewLabel("X").MinSize().Height/2
	test.TapCanvas(w.Canvas(), fyne.NewPos(pos.X+20, y))
	if p.Text != "Cena" {
		t.Errorf("campo = %q, esperava \"Cena\"", p.Text)
	}
	if p.pop.Visible() {
		t.Error("a lista devia fechar depois do clique")
	}
}

// Uma cena escolhida que some do OBS limpa o campo.
func TestCenaApagadaNoOBS(t *testing.T) {
	test.NewApp()
	p := newScenePicker(func() []string { return []string{"Cena", "Cena 2"} }, false)
	p.SetText("Cena 2")
	p.SetOptions([]string{"Cena"})
	if p.Text != "" {
		t.Errorf("campo = %q, esperava vazio", p.Text)
	}
	p.SetText("Cena")
	p.SetOptions(nil) // OBS desconectado: não mexe na escolha
	if p.Text != "Cena" {
		t.Errorf("campo = %q, esperava \"Cena\"", p.Text)
	}
}

// A cena lembrada que não existe mais no OBS é esquecida.
func TestCenaLembradaQueNaoExisteMais(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := config.Default()
	cfg.Port = 19363
	cfg.CheckUpdates = false
	cfg.Scene = "Cena 2"
	a := app.NewApp(cfg)
	defer a.Close()
	u := newUI(a, test.NewApp())
	a.OBS().SetScenesForTest([]string{"Cena"})

	o := u.newSourceOptions(a.Config())
	if o.where.Selected != optCurrentScene || o.picker.Text != "" {
		t.Errorf("opção = %q, campo = %q", o.where.Selected, o.picker.Text)
	}
	if a.Config().Scene != "" {
		t.Errorf("a cena %q continuou lembrada", a.Config().Scene)
	}

	cfg = a.Config()
	cfg.Scene = "Cena"
	_ = a.SetConfig(cfg)
	o = u.newSourceOptions(a.Config())
	if o.where.Selected != optChooseScene || o.picker.Text != "Cena" {
		t.Errorf("cena existente: opção = %q, campo = %q", o.where.Selected, o.picker.Text)
	}
}
