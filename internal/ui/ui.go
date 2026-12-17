// Package ui é a janela do programa (Fyne): lista de aparelhos, tutorial,
// configurações, registro, avisos do firewall e menu da bandeja.
package ui

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/ArthurV1nicius/captai-server/internal/app"
	"github.com/ArthurV1nicius/captai-server/internal/firewall"
	"github.com/ArthurV1nicius/captai-server/internal/netinfo"
	"github.com/ArthurV1nicius/captai-server/internal/system"
)

var (
	colorGreen  = color.NRGBA{R: 0x2e, G: 0xb8, B: 0x4f, A: 0xff}
	colorYellow = color.NRGBA{R: 0xf0, G: 0xb4, B: 0x00, A: 0xff}
	colorRed    = color.NRGBA{R: 0xe0, G: 0x3c, B: 0x31, A: 0xff}
)

// UI é a janela principal.
type UI struct {
	app *app.App
	fa  fyne.App
	w   fyne.Window

	addrBox  *fyne.Container
	stepsBox *fyne.Container
	devList  *fyne.Container
	empty    fyne.CanvasObject
	rows     map[string]*devRow
	order    []string
	ips      []string
	ipsAt    time.Time
	port     int

	serverLabel   *widget.Label
	obsLabel      *widget.Label
	obsHint       *widget.Label
	obsWasOn      bool
	wsSteps       fyne.CanvasObject // passo a passo do WebSocket (OBS desconectado)
	wsOK          fyne.CanvasObject // linha "WebSocket ligado" (OBS conectado)
	warnLabel     *widget.Label
	warnBox       *fyne.Container
	warnUntil     time.Time
	warnIsPort    bool
	fwLabel       *widget.Label
	fwBox         *fyne.Container
	fwFixBtn      *widget.Button
	fwMsg         string          // aviso do Firewall mostrado agora ("" = nenhum)
	fwDismissed   string          // aviso que a pessoa fechou (volta se mudar)
	fwKick        chan struct{}   // pede uma verificação do Firewall já
	fwLast        firewall.Result // última verificação do firewall
	fwBlockMsg    string          // Linux/UFW: aviso do último aparelho bloqueado ("" = nenhum)
	fwBlockPort   int             // porta em que o bloqueio aconteceu
	updLabel      *widget.Label
	updBtn        *widget.Button
	updBox        *fyne.Container
	trayHintShown bool
	startHidden   bool              // abrir só na bandeja (--minimizado)
	showReq       chan struct{}     // outra cópia pediu para mostrar a janela
	asking        map[string]func() // pergunta "criar fonte?" aberta por aparelho → fecha ela
	keyStack      []keyEntry        // teclas das janelas abertas por cima (ver ui_keys.go)
	desk          desktop.App       // bandeja (nil se o sistema não tiver)
	trayLabel     string            // 1º item do menu da bandeja agora
	hidden        bool              // janela escondida na bandeja
	focused       bool              // janela em foco (Linux: muda o menu da bandeja)
	keySeq        int
	showPass      bool // senha visível no endereço (começa escondida)
	updatedFrom   string
	updateFailed  string
	updProgress   *widget.ProgressBar
	updNotes      *widget.Button
	updClose      *widget.Button
	updShown      string // versão mostrada na barra
	updDismissed  string // versão que a pessoa fechou no X
	updating      bool
	restart       Restart
}

func (u *UI) copy(text string) {
	u.fa.Clipboard().SetContent(text)
}

// Options são as escolhas da linha de comando para a janela.
type Options struct {
	ShowReq      chan struct{} // outra cópia pediu para mostrar a janela
	StartHidden  bool          // abrir só na bandeja (--minimizado)
	UpdatedFrom  string        // aberto pela atualização automática: versão anterior
	UpdateFailed string        // a atualização para esta versão não abriu
}

// Restart é o que fazer depois que a janela fecha: com Exe preenchido, a
// atualização foi instalada e a versão nova (Version) precisa ser aberta.
type Restart struct {
	Exe     string
	Version string
}

// Run abre a janela do programa e só volta quando ele fecha.
func Run(a *app.App, fa fyne.App, opt Options) Restart {
	u := newUI(a, fa)
	u.showReq = opt.ShowReq
	u.startHidden = opt.StartHidden
	u.updatedFrom = opt.UpdatedFrom
	u.updateFailed = opt.UpdateFailed
	u.run()
	return u.restart
}

func newUI(a *app.App, fa fyne.App) *UI {
	u := &UI{app: a, fa: fa, rows: map[string]*devRow{}, asking: map[string]func(){}}
	u.w = fa.NewWindow("CaptaíServer")
	u.w.Resize(fyne.NewSize(1100, 720))
	u.w.Canvas().SetOnTypedKey(u.onKey)

	// ---------- tutorial ----------
	u.addrBox = container.NewVBox()
	u.stepsBox = container.NewVBox()
	title := widget.NewLabelWithStyle("Endereço para o aparelho (drone, celular...)", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	ws := widget.NewRichTextFromMarkdown(
		"Serve para o programa **criar a fonte sozinho**, mostrar **qual fonte lê cada aparelho** e, no " +
			"**Ir para o ao vivo**, esvaziar também o buffer do OBS. Sem ele, todo o resto funciona.\n\n" +
			"1. No OBS: **Ferramentas > Configurações do servidor WebSocket**.\n" +
			"2. Marque **Ativar servidor WebSocket**.\n" +
			"3. Deixe a **porta** e a **senha** como estão: o programa lê as duas sozinho (o OBS precisa estar neste PC).\n" +
			"4. Clique em **OK**. Em poucos segundos a barra de baixo mostra **OBS: conectado**.")
	ws.Wrapping = fyne.TextWrapWord
	u.wsSteps = ws
	wsLabel := widget.NewLabel("WebSocket ligado: o programa está conectado ao OBS.")
	wsLabel.Importance = widget.SuccessImportance
	wsLabel.Wrapping = fyne.TextWrapWord
	wsOK := container.NewBorder(nil, nil, widget.NewIcon(theme.ConfirmIcon()), nil, wsLabel)
	u.wsOK = wsOK
	wsOK.Hide()

	tutorial := container.NewVBox(
		title, u.addrBox,
		widget.NewSeparator(),
		widget.NewLabelWithStyle("Como criar a fonte no OBS (uma vez por aparelho)", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		u.stepsBox,
		widget.NewSeparator(),
		widget.NewLabelWithStyle("Como ligar o WebSocket do OBS (opcional)", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		u.wsSteps,
		u.wsOK,
	)
	left := container.NewVScroll(container.NewPadded(tutorial))

	// ---------- aparelhos ----------
	u.devList = container.NewVBox()
	u.empty = container.NewVBox(
		widget.NewLabelWithStyle("Nenhum aparelho conectado", fyne.TextAlignLeading, fyne.TextStyle{Italic: true}),
	)
	devHeader := widget.NewLabelWithStyle("Aparelhos conectados", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	right := container.NewBorder(devHeader, nil, nil, nil, container.NewVScroll(u.devList))

	split := container.NewHSplit(left, container.NewPadded(right))
	split.Offset = 0.45

	// ---------- barra de status ----------
	u.serverLabel = widget.NewLabel("")
	u.obsLabel = widget.NewLabelWithStyle("OBS: desligado", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	u.obsHint = widget.NewLabel("")
	u.obsHint.Wrapping = fyne.TextWrapWord
	// cor normal: o LowImportance deixava o texto apagado demais no tema escuro
	u.obsHint.TextStyle = fyne.TextStyle{Italic: true}
	settingsBtn := widget.NewButtonWithIcon("Configurações", theme.SettingsIcon(), u.showSettings)
	logBtn := widget.NewButtonWithIcon("Registro", theme.DocumentIcon(), u.showLog)
	// cinza claro (o LowImportance quase some no tema escuro)
	versionText := canvas.NewText("v"+app.Version, theme.Color(theme.ColorNamePlaceHolder))
	versionText.TextSize = theme.TextSize() * 0.9
	versionLabel := container.NewCenter(container.NewPadded(versionText))
	status := container.NewBorder(nil, nil,
		container.NewHBox(u.serverLabel, widget.NewSeparator(), u.obsLabel),
		container.NewHBox(versionLabel, logBtn, settingsBtn),
		u.obsHint)

	// ---------- aviso de versão nova ----------
	u.buildUpdateBar()
	go a.CheckUpdates(func(r app.ReleaseInfo) {
		fyne.Do(func() {
			if r.Version != u.updDismissed {
				u.showUpdate(r)
			}
		})
	})

	// ---------- aviso ----------
	u.warnLabel = widget.NewLabel("")
	u.warnLabel.Wrapping = fyne.TextWrapWord
	u.warnLabel.Importance = widget.DangerImportance
	closeWarn := widget.NewButtonWithIcon("", theme.CancelIcon(), func() { u.warnUntil = time.Time{}; u.warnBox.Hide() })
	closeWarn.Importance = widget.LowImportance
	u.warnBox = container.NewBorder(nil, nil, widget.NewIcon(theme.WarningIcon()), closeWarn, u.warnLabel)
	u.warnBox.Hide()

	// ---------- aviso do Firewall ----------
	u.fwLabel = widget.NewLabel("")
	u.fwLabel.Wrapping = fyne.TextWrapWord
	u.fwLabel.Importance = widget.DangerImportance
	u.fwFixBtn = widget.NewButtonWithIcon("Liberar", theme.ConfirmIcon(), u.fixFirewall)
	u.fwFixBtn.Importance = widget.HighImportance
	fwHelp := widget.NewButtonWithIcon("Como liberar à mão", theme.HelpIcon(), u.showFirewallHelp)
	closeFw := widget.NewButtonWithIcon("", theme.CancelIcon(), func() { u.fwDismissed = u.fwMsg; u.fwBox.Hide() })
	closeFw.Importance = widget.LowImportance
	u.fwBox = container.NewBorder(nil, nil, widget.NewIcon(theme.WarningIcon()),
		container.NewHBox(u.fwFixBtn, fwHelp, closeFw), u.fwLabel)
	u.fwBox.Hide()
	u.fwKick = make(chan struct{}, 1)
	go u.watchFirewall()

	u.w.SetContent(container.NewBorder(container.NewVBox(u.updBox, u.warnBox, u.fwBox),
		container.NewVBox(widget.NewSeparator(), status), nil, nil, split))

	a.OnWarning = func(msg string) {
		fyne.Do(func() { u.showWarning(msg) })
	}
	a.OnAskCreate = func(name string) {
		fyne.Do(func() { u.askCreate(name) })
	}
	a.OnDisconnect = func(name string) {
		fyne.Do(func() { u.closeAsk(name) })
	}
	u.refreshTutorial(true)
	u.refresh(a.Streams())
	return u
}

// shownAddress é o endereço como aparece na tela: a senha fica escondida
// até a pessoa clicar no olho (o botão Copiar copia o endereço completo).
func (u *UI) shownAddress(addr string) string {
	if u.showPass {
		return addr
	}
	return maskPassword(addr)
}

// maskPassword troca a senha do endereço por bolinhas.
func maskPassword(addr string) string {
	if i := strings.Index(addr, "?senha="); i >= 0 {
		return addr[:i] + "?senha=••••••"
	}
	return addr
}

// hgap é um espaço horizontal fixo.
func hgap(w float32) fyne.CanvasObject {
	r := canvas.NewRectangle(color.Transparent)
	r.SetMinSize(fyne.NewSize(w, 0))
	return r
}

func (u *UI) showWarning(msg string) {
	u.warnIsPort = false
	u.warnLabel.SetText(msg)
	u.warnUntil = time.Now().Add(20 * time.Second)
	u.warnBox.Show()
}

func (u *UI) refreshTutorial(force bool) {
	port := u.app.Config().Port
	if !force && port == u.port && time.Since(u.ipsAt) < 10*time.Second {
		return
	}
	ips := netinfo.LocalIPs()
	u.ipsAt = time.Now()
	if !force && port == u.port && strings.Join(ips, ",") == strings.Join(u.ips, ",") {
		return
	}
	u.ips, u.port = ips, port

	u.addrBox.RemoveAll()
	if len(ips) == 0 {
		u.addrBox.Add(widget.NewLabel("Nenhuma rede encontrada. Conecte o PC ao Wi-Fi ou ao cabo de rede."))
	}
	hasPass := u.app.Config().DevicePassword != ""
	for _, ip := range ips {
		addr := u.app.DeviceURL(ip, "nome-do-dispositivo")
		l := widget.NewLabelWithStyle(u.shownAddress(addr), fyne.TextAlignLeading, fyne.TextStyle{Monospace: true})
		l.Selectable = true
		btn := widget.NewButtonWithIcon("Copiar", theme.ContentCopyIcon(), func() { u.copy(addr) })
		buttons := container.NewHBox(hgap(theme.Padding()*2), btn)
		if hasPass {
			icon := theme.VisibilityIcon()
			if u.showPass {
				icon = theme.VisibilityOffIcon()
			}
			eye := widget.NewButtonWithIcon("", icon, func() {
				u.showPass = !u.showPass
				u.refreshTutorial(true)
			})
			eye.Importance = widget.LowImportance
			buttons = container.NewHBox(hgap(theme.Padding()*2), eye, btn)
		}
		u.addrBox.Add(container.NewBorder(nil, nil, nil, buttons, l))
	}
	if len(ips) > 1 {
		hint := widget.NewLabel("Há mais de uma rede: use o endereço da rede em que o aparelho está.")
		hint.Wrapping = fyne.TextWrapWord
		hint.Importance = widget.LowImportance
		u.addrBox.Add(hint)
	}

	steps := widget.NewRichTextFromMarkdown(fmt.Sprintf(
		"1. No OBS: **Fontes > + > Fonte de mídia** e dê um nome.\n"+
			"2. **Desmarque \"Arquivo local\".**\n"+
			"3. **Entrada:** `rtmp://127.0.0.1:%d/live/<nome>` (o mesmo nome usado no aparelho)\n"+
			"4. **Tamanho do buffer de rede (MB):** `0`\n"+
			"5. **Atraso de reconexão:** `1` s\n"+
			"6. **Usar decodificação por hardware quando disponível:** marcado\n"+
			"7. **Opções do FFmpeg:** `fflags=nobuffer flags=low_delay`\n"+
			"8. **Fechar arquivo quando inativo** e **Reiniciar reprodução quando a fonte ficar ativa:** desmarcados\n\n"+
			"Dica: o botão **Copiar URL do OBS** de cada aparelho copia o endereço da Entrada já pronto. "+
			"A fonte pode ser criada antes de o aparelho conectar: ela começa a mostrar a imagem sozinha quando ele entrar.",
		port))
	steps.Wrapping = fyne.TextWrapWord
	ffopts := "fflags=nobuffer flags=low_delay"
	copyOpts := widget.NewButtonWithIcon("Copiar opções do FFmpeg", theme.ContentCopyIcon(), func() { u.copy(ffopts) })
	u.stepsBox.RemoveAll()
	u.stepsBox.Add(steps)
	u.stepsBox.Add(container.NewHBox(copyOpts))
}

var thresholds = []string{"2 s", "3 s", "5 s", "10 s"}

const (
	optCurrentScene = "Na cena atual"
	optChooseScene  = "Escolher a cena"
)

// run abre a janela e atualiza a lista ~4 vezes por segundo.
func (u *UI) run() {
	stop := make(chan struct{})
	go func() {
		t := time.NewTicker(250 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-u.showReq:
				fyne.Do(u.showWindow)
			case <-t.C:
				list := u.app.Streams()
				fyne.Do(func() { u.refresh(list) })
			}
		}
	}()
	u.w.SetOnClosed(func() {
		close(stop)
		u.app.Close()
	})
	u.fa.Lifecycle().SetOnStopped(u.app.Close)
	u.w.SetMaster()
	u.w.CenterOnScreen()
	tray := u.setupTray()
	if u.startHidden && tray {
		// Iniciou com o Windows: fica só na bandeja até alguém abrir.
		u.fa.Run()
		return
	}
	u.fa.Lifecycle().SetOnStarted(func() {
		// Depois que a janela aparece, trazê-la para a frente das outras.
		go func() {
			time.Sleep(150 * time.Millisecond)
			fyne.Do(func() { system.BringToFront(u.w) })
		}()
		u.afterUpdate()
	})
	u.w.ShowAndRun()
}

var _ = layout.NewSpacer
