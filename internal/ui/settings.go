package ui

import (
	"fmt"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/ArthurV1nicius/captai-server/internal/system"
)

// showSettings abre as Configurações por cima da janela principal.
// Esc ou um clique fora fecham sem salvar (igual ao Cancelar).
func (u *UI) showSettings() {
	cfg := u.app.Config()
	var m *modalPanel
	pop := func() {}
	closeIt := func() {
		pop()
		u.w.Canvas().Overlays().Remove(m)
	}
	esc := func(k *fyne.KeyEvent) {
		if k.Name == fyne.KeyEscape {
			closeIt()
		}
	}

	// ---------- Aparelhos ----------
	port := newKeyEntry(esc)
	port.SetText(strconv.Itoa(cfg.Port))
	port.Validator = func(s string) error {
		p, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil || p < 1 || p > 65535 {
			return fmt.Errorf("porta inválida")
		}
		return nil
	}
	password := newKeyEntry(esc)
	password.Password = true // o olho do campo mostra a senha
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
	genPassword := newKeyButton(esc, "Gerar", nil, func() { password.SetText(randomPassword()) })
	devices := widget.NewForm(
		&widget.FormItem{Text: "Porta", Widget: port, HintText: "Mudar a porta muda os endereços."},
		&widget.FormItem{Text: "Senha", Widget: container.NewBorder(nil, nil, nil, genPassword, password),
			HintText: "Opcional. O endereço do aparelho passa a terminar com ?senha=..."},
	)

	// ---------- Ao vivo automático ----------
	limit := newKeySelect(esc, thresholds)
	limit.SetSelected(strings.Replace(strconv.FormatFloat(cfg.AutoLiveThreshold, 'f', -1, 64), ".", ",", 1) + " s")
	if limit.Selected == "" {
		limit.SetSelected("3 s")
	}
	limitForm := widget.NewForm(&widget.FormItem{Text: "Pular quando o atraso passar de", Widget: limit,
		HintText: "Não muda o atraso do vídeo, só decide quando pular."})
	autoLive := newKeyCheck(esc, "Pular sozinho para o ao vivo", cfg.AutoLive)
	// o limite só aparece com o pulo automático ligado
	limitForm.Hidden = !cfg.AutoLive

	// ---------- OBS ----------
	autoCreate := newKeyCheck(esc, "Perguntar se quer criar a fonte quando um aparelho conectar", cfg.AutoCreate)

	// ---------- Programa ----------
	closeToTray := newKeyCheck(esc, "Fechar a janela deixa o programa rodando na bandeja", cfg.CloseToTray)
	checkUpdates := newKeyCheck(esc, "Avisar quando houver versão nova", cfg.CheckUpdates)
	program := container.NewVBox(closeToTray, checkUpdates)
	autostart := newKeyCheck(esc, "Iniciar com o Windows", system.AutostartEnabled())
	if system.AutostartSupported() {
		program.Add(autostart)
	}

	body := container.NewVBox(
		settingsHeading("Aparelhos"), devices,
		widget.NewSeparator(),
		settingsHeading("Ao vivo automático"), autoLive, limitForm,
		widget.NewSeparator(),
		settingsHeading("OBS"), autoCreate,
		widget.NewSeparator(),
		settingsHeading("Programa"), program,
	)

	// os validadores direto: Validate() avisaria a mudança e chamaria updateSave de novo
	valid := func() bool {
		return port.Validator(port.Text) == nil && password.Validator(password.Text) == nil
	}
	cancel := newKeyButton(esc, "Cancelar", theme.CancelIcon(), closeIt)
	save := newKeyButton(esc, "Salvar", theme.ConfirmIcon(), nil)
	save.Importance = widget.HighImportance
	save.OnTapped = func() {
		if !valid() {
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
		closeIt()
		if system.AutostartSupported() && autostart.Checked != system.AutostartEnabled() {
			if err := system.SetAutostart(autostart.Checked); err != nil {
				u.showError(fmt.Errorf("não foi possível mudar o Iniciar com o Windows: %w", err))
			}
		}
		if err := u.app.SetConfig(nc); err != nil {
			u.showError(err)
		}
		u.refreshTutorial(true)
	}
	// Salvar fica desativado enquanto a porta ou a senha forem inválidas
	updateSave := func(error) {
		if !valid() {
			save.Disable()
		} else {
			save.Enable()
		}
	}
	port.SetOnValidationChanged(updateSave)
	password.SetOnValidationChanged(updateSave)
	updateSave(nil)

	title := widget.NewLabelWithStyle("Configurações", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	buttons := container.NewHBox(layout.NewSpacer(), cancel, save)
	scroll := container.NewVScroll(body)
	m = newModalPanel(container.NewBorder(title, buttons, nil, nil, scroll), scroll, body, 640, closeIt)
	autoLive.OnChanged = func(on bool) {
		if on {
			limitForm.Show()
		} else {
			limitForm.Hide()
		}
		m.Refresh()
	}

	pop = u.pushKeys(esc)
	u.w.Canvas().Overlays().Add(m)
}

func settingsHeading(text string) fyne.CanvasObject {
	return widget.NewLabelWithStyle(text, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
}

// modalPanel é um painel no centro da janela, com o resto escurecido por trás.
// Um clique fora do painel chama onOutside.
type modalPanel struct {
	widget.BaseWidget
	content   fyne.CanvasObject // título, corpo rolável e botões
	scroll    fyne.CanvasObject // a rolagem do corpo
	body      fyne.CanvasObject // corpo, para calcular a altura que ele quer
	width     float32
	inset     inset // margem por dentro (panelInset por padrão)
	onOutside func()
}

func newModalPanel(content, scroll, body fyne.CanvasObject, width float32, onOutside func()) *modalPanel {
	m := &modalPanel{content: content, scroll: scroll, body: body, width: width, inset: panelInset(), onOutside: onOutside}
	m.ExtendBaseWidget(m)
	return m
}

// panelRect devolve a posição e o tamanho do painel para a janela de tamanho s.
func (m *modalPanel) panelRect(s fyne.Size) (fyne.Position, fyne.Size) {
	pad := theme.Padding() * 4
	in := m.inset
	min := m.content.MinSize()
	want := min.Height
	if m.scroll != nil {
		// altura que o corpo quer sem rolagem: o que sobra do conteúdo + o corpo
		want = min.Height - m.scroll.MinSize().Height + m.body.MinSize().Height
	}
	w := fyne.Min(m.width, s.Width-2*pad)
	h := fyne.Min(want+in.top+in.bottom, s.Height-2*pad)
	w = fyne.Max(w, min.Width+in.left+in.right)
	h = fyne.Max(h, min.Height+in.top+in.bottom)
	return fyne.NewPos((s.Width-w)/2, (s.Height-h)/2), fyne.NewSize(w, h)
}

func (m *modalPanel) Tapped(e *fyne.PointEvent) {
	pos, size := m.panelRect(m.Size())
	if e.Position.X < pos.X || e.Position.Y < pos.Y || e.Position.X > pos.X+size.Width || e.Position.Y > pos.Y+size.Height {
		m.onOutside()
	}
}

func (m *modalPanel) CreateRenderer() fyne.WidgetRenderer {
	dim := canvas.NewRectangle(theme.Color(theme.ColorNameShadow))
	bg := canvas.NewRectangle(theme.Color(theme.ColorNameOverlayBackground))
	bg.CornerRadius = theme.InputRadiusSize()
	return &modalPanelRenderer{m: m, dim: dim, bg: bg}
}

type modalPanelRenderer struct {
	m       *modalPanel
	dim, bg *canvas.Rectangle
}

func (r *modalPanelRenderer) Layout(s fyne.Size) {
	r.dim.Resize(s)
	pos, size := r.m.panelRect(s)
	r.bg.Move(pos)
	r.bg.Resize(size)
	in := r.m.inset
	r.m.content.Move(pos.Add(fyne.NewPos(in.left, in.top)))
	r.m.content.Resize(size.Subtract(fyne.NewSize(in.left+in.right, in.top+in.bottom)))
}

func (r *modalPanelRenderer) MinSize() fyne.Size { return r.m.content.MinSize() }

type inset struct{ left, top, right, bottom float32 }

// panelInset é a margem por dentro do painel. Em cima e à esquerda os textos
// (título, rótulos) já têm um espaço próprio; à direita e embaixo ficam campos
// e botões, que não têm. Por isso a margem é maior nesses dois lados: assim a
// borda parece igual nos quatro.
func panelInset() inset {
	p := theme.Padding()
	return inset{left: p, top: p, right: p + theme.InnerPadding(), bottom: p + theme.InnerPadding()}
}

func (r *modalPanelRenderer) Refresh() {
	r.dim.FillColor = theme.Color(theme.ColorNameShadow)
	r.bg.FillColor = theme.Color(theme.ColorNameOverlayBackground)
	r.Layout(r.m.Size())
	r.dim.Refresh()
	r.bg.Refresh()
	r.m.content.Refresh()
}

func (r *modalPanelRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.dim, r.bg, r.m.content}
}

func (r *modalPanelRenderer) Destroy() {}
