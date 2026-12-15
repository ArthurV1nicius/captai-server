package ui

import (
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/ArthurV1nicius/captai-server/internal/app"
	"github.com/ArthurV1nicius/captai-server/internal/config"
	"github.com/ArthurV1nicius/captai-server/internal/system"
)

// followScenes mantém a lista de cenas do seletor em dia com o OBS enquanto
// o diálogo estiver aberto (cenas criadas, apagadas ou renomeadas).
func (u *UI) followScenes(p *scenePicker, d dialog.Dialog) {
	stop := make(chan struct{})
	d.SetOnClosed(func() { close(stop) })
	u.followScenesUntil(p, stop)
}

// followScenesUntil faz o mesmo até o canal stop fechar.
func (u *UI) followScenesUntil(p *scenePicker, stop chan struct{}) {
	go func() {
		t := time.NewTicker(300 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
			}
			cur := u.app.OBS().Scenes()
			fyne.Do(func() { p.SetOptions(cur) })
		}
	}()
}

// askCreate abre a pergunta "criar fonte?" quando um aparelho conecta.
func (u *UI) askCreate(name string) { u.openCreate(name, true) }

// openCreate abre a janela de criação, uma por aparelho de cada vez.
func (u *UI) openCreate(name string, auto bool) {
	if u.asking[name] != nil || !u.app.OBS().Connected() {
		return
	}
	u.asking[name] = func() {}
	// Programa minimizado ou atrás de outra janela: janelinha própria no
	// centro da tela. Programa em primeiro plano: dentro da janela dele,
	// com o fundo escurecido.
	if auto && !system.IsForeground(u.w) {
		u.showCreateWindow(name)
		return
	}
	d := u.showCreateDialog(name, auto)
	u.asking[name] = d.Hide
	d.SetOnClosed(func() { delete(u.asking, name) })
}

// closeAsk fecha a pergunta de criação do aparelho, se estiver aberta (ele
// desconectou). Uma confirmação "Fonte criada" já na tela não é fechada.
func (u *UI) closeAsk(name string) {
	if f := u.asking[name]; f != nil {
		u.app.Logf("%q desconectou: pergunta de criar a fonte fechada", name)
		f()
	}
}

// showCreateWindow é a pergunta "criar fonte?" quando um aparelho conecta.
// Abre numa janela própria, no centro da tela e na frente das outras, mesmo
// com a janela principal minimizada (que continua minimizada).
func (u *UI) showCreateWindow(name string) {
	w := u.fa.NewWindow("Aparelho conectado: " + name)
	opts := u.newSourceOptions(u.app.Config())
	label := widget.NewLabel(fmt.Sprintf("O aparelho \"%s\" conectou e nenhuma fonte do OBS lê o vídeo dele.\nCriar a fonte \"%s\"?", name, app.InputName(name)))
	label.Wrapping = fyne.TextWrapWord

	var keys keyHandler
	fwd := func(k *fyne.KeyEvent) { keys(k) }
	later := newKeyButton(fwd, "Agora não", theme.CancelIcon(), func() { w.Close() })
	create := newKeyButton(fwd, "Criar", theme.ConfirmIcon(), nil)
	create.Importance = widget.HighImportance
	create.OnTapped = func() {
		scene, muted, err := opts.values()
		if err != nil {
			dialog.ShowError(err, w)
			return
		}
		u.rememberChoice(scene, muted)
		create.Disable()
		later.Disable()
		go func() {
			src, created, err := u.app.OBS().CreateSource(name, scene, muted)
			fyne.Do(func() {
				if err != nil {
					create.Enable()
					later.Enable()
					dialog.ShowError(fmt.Errorf("não foi possível criar a fonte no OBS: %w", err), w)
					return
				}
				// confirmação na própria janela (não fecha mais se o aparelho cair)
				u.asking[name] = func() {}
				title, body := createdInfo(src, scene, muted, created)
				w.SetTitle(title)
				keys = func(k *fyne.KeyEvent) {
					switch k.Name {
					case fyne.KeyEscape, fyne.KeyReturn, fyne.KeyEnter:
						w.Close()
					}
				}
				ok := newKeyButton(fwd, "OK", nil, func() { w.Close() })
				ok.Importance = widget.HighImportance
				w.SetContent(container.NewPadded(container.NewBorder(nil,
					container.NewHBox(layout.NewSpacer(), ok), nil, nil, body)))
				w.Resize(fyne.NewSize(480, w.Content().MinSize().Height))
				w.Canvas().Focus(ok)
			})
		}()
	}

	buttons := container.NewHBox(layout.NewSpacer(), later, create)
	w.SetContent(container.NewPadded(container.NewBorder(nil, buttons, nil, nil,
		container.NewVBox(label, opts.box))))
	// Esc = Agora não; ← → escolhem o botão; Enter aciona o escolhido.
	keys = func(k *fyne.KeyEvent) {
		if k.Name == fyne.KeyEscape {
			w.Close()
			return
		}
		buttonNav(w.Canvas(), k, []*keyButton{later, create}, create)
	}
	w.Canvas().SetOnTypedKey(fwd)

	stop := make(chan struct{})
	u.followScenesUntil(opts.picker, stop)
	u.asking[name] = w.Close
	w.SetOnClosed(func() {
		close(stop)
		delete(u.asking, name)
	})
	w.Resize(fyne.NewSize(480, w.Content().MinSize().Height+40))
	w.CenterOnScreen()
	w.Show()
	w.Canvas().Focus(create)
	go func() {
		time.Sleep(150 * time.Millisecond)
		fyne.Do(func() { system.BringToFront(w) })
	}()
}

// rememberChoice guarda a cena e o áudio escolhidos para a próxima pergunta.
func (u *UI) rememberChoice(scene string, muted bool) {
	if cfg := u.app.Config(); cfg.Scene != scene || cfg.MuteAudio != muted {
		cfg.Scene, cfg.MuteAudio = scene, muted
		_ = u.app.SetConfig(cfg)
	}
}

// forgetScene apaga a cena lembrada (se ainda for ela) da configuração.
func (u *UI) forgetScene(scene string) {
	if cfg := u.app.Config(); cfg.Scene == scene {
		cfg.Scene = ""
		_ = u.app.SetConfig(cfg)
	}
}

// hasScene diz se a cena está na lista do OBS.
func hasScene(scenes []string, scene string) bool {
	for _, s := range scenes {
		if s == scene {
			return true
		}
	}
	return false
}

// showCreateDialog pergunta a cena e o áudio antes de criar a fonte no OBS.
// auto = aberta sozinha porque o aparelho acabou de conectar.
func (u *UI) showCreateDialog(name string, auto bool) dialog.Dialog {
	opts := u.newSourceOptions(u.app.Config())
	title := "Criar fonte no OBS"
	text := fmt.Sprintf("A fonte \"%s\" vai ler o aparelho \"%s\".", app.InputName(name), name)
	cancel := "Cancelar"
	if auto {
		title = "Aparelho conectado: " + name
		text = fmt.Sprintf("O aparelho \"%s\" conectou e nenhuma fonte do OBS lê o vídeo dele.\nCriar a fonte \"%s\"?", name, app.InputName(name))
		cancel = "Agora não"
	}
	label := widget.NewLabel(text)
	label.Wrapping = fyne.TextWrapWord
	content := container.NewVBox(label, opts.box)
	// Botões próprios: o diálogo só fecha quando a fonte foi criada (ou em
	// Cancelar). Com erro (ex.: nenhuma cena escolhida) ele continua aberto.
	d := dialog.NewCustomWithoutButtons(title, content, u.w)
	cancelBtn := newKeyButton(u.onKey, cancel, theme.CancelIcon(), func() { d.Hide() })
	createBtn := newKeyButton(u.onKey, "Criar", theme.ConfirmIcon(), nil)
	createBtn.Importance = widget.HighImportance
	createBtn.OnTapped = func() {
		scene, muted, err := opts.values()
		if err != nil {
			u.showError(err)
			return
		}
		u.rememberChoice(scene, muted)
		createBtn.Disable()
		cancelBtn.Disable()
		go func() {
			src, created, err := u.app.OBS().CreateSource(name, scene, muted)
			fyne.Do(func() {
				createBtn.Enable()
				cancelBtn.Enable()
				if err != nil {
					u.showError(fmt.Errorf("não foi possível criar a fonte no OBS: %w", err))
					return
				}
				d.Hide()
				u.showCreated(src, scene, muted, created)
			})
		}()
	}
	d.SetButtons([]fyne.CanvasObject{cancelBtn, createBtn})
	d.Resize(fyne.NewSize(480, 0))
	u.followScenes(opts.picker, d)
	// Esc = Cancelar/Agora não; ← → escolhem o botão; Enter aciona o escolhido.
	pop := u.pushKeys(func(k *fyne.KeyEvent) {
		if k.Name == fyne.KeyEscape {
			if !cancelBtn.Disabled() {
				d.Hide()
			}
			return
		}
		buttonNav(u.w.Canvas(), k, []*keyButton{cancelBtn, createBtn}, createBtn)
	})
	d.SetOnClosed(pop)
	d.Show()
	u.w.Canvas().Focus(createBtn)
	return d
}

// showCreated confirma a criação da fonte, sem o ícone de fundo do
// dialog.ShowInformation (que parecia um aviso de erro).
func (u *UI) showCreated(src, scene string, muted, created bool) {
	title, body := createdInfo(src, scene, muted, created)
	u.showDialog(dialog.NewCustom(title, "OK", body, u.w))
}

// createdInfo monta o título e o texto da confirmação de criação da fonte.
func createdInfo(src, scene string, muted, created bool) (string, fyne.CanvasObject) {
	title := "Fonte criada"
	head := fmt.Sprintf("Fonte \"%s\" criada.", src)
	var detail string
	if created {
		where := "a que está no ar"
		if scene != "" {
			where = "\"" + scene + "\""
		}
		audio := "ligado"
		if muted {
			audio = "mudo"
		}
		detail = fmt.Sprintf("Cena: %s  ·  Áudio: %s", where, audio)
	} else {
		title = "Fonte já existia"
		head = fmt.Sprintf("A fonte \"%s\" já lê este aparelho.", src)
		detail = "Nada foi duplicado; só as configurações dela foram conferidas."
	}
	h := widget.NewLabelWithStyle(head, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	dl := widget.NewLabel(detail)
	dl.Importance = widget.LowImportance
	return title, container.NewVBox(h, dl)
}

// sourceOptions são as escolhas para criar uma fonte no OBS (cena e áudio),
// iguais no botão "Criar no OBS" e na criação automática das Configurações.
type sourceOptions struct {
	where  *widget.RadioGroup
	picker *scenePicker
	mute   *widget.Check
	box    *fyne.Container
}

func (u *UI) newSourceOptions(cfg config.Config) *sourceOptions {
	o := &sourceOptions{}
	o.picker = newScenePicker(u.app.OBS().Scenes, false)
	o.picker.SetPlaceHolder("Escolha uma cena")
	o.where = widget.NewRadioGroup([]string{optCurrentScene, optChooseScene}, func(v string) {
		if v == optChooseScene {
			o.picker.Show()
		} else {
			o.picker.Hide()
		}
	})
	o.where.Horizontal = true
	o.where.Required = true
	// A cena lembrada da última vez pode ter sido apagada ou renomeada no
	// OBS: nesse caso ela é esquecida e a fonte vai para a cena atual. Lista
	// vazia = cenas ainda não lidas; aí a lembrança fica.
	if cfg.Scene != "" && len(o.picker.options) > 0 && !hasScene(o.picker.options, cfg.Scene) {
		u.forgetScene(cfg.Scene)
		cfg.Scene = ""
	}
	if cfg.Scene != "" {
		o.picker.SetText(cfg.Scene)
		o.where.SetSelected(optChooseScene)
	} else {
		o.where.SetSelected(optCurrentScene)
	}
	o.mute = widget.NewCheck("Silenciar o áudio do aparelho", nil)
	o.mute.SetChecked(cfg.MuteAudio)
	o.box = container.NewVBox(
		widget.NewLabelWithStyle("Cena", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		o.where,
		o.picker,
		widget.NewLabelWithStyle("Áudio", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		o.mute,
	)
	return o
}

// values devolve a cena ("" = cena atual) e se o áudio começa mudo.
func (o *sourceOptions) values() (scene string, mute bool, err error) {
	if o.where.Selected == optChooseScene {
		scene = strings.TrimSpace(o.picker.Text)
		if scene == "" {
			return "", false, fmt.Errorf("escolha uma cena na lista (ou marque \"%s\")", optCurrentScene)
		}
	}
	return scene, o.mute.Checked, nil
}
