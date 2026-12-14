package main

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/ArthurV1nicius/servidor-rtmp-obs/internal/config"
	"github.com/ArthurV1nicius/servidor-rtmp-obs/internal/netinfo"
	"github.com/ArthurV1nicius/servidor-rtmp-obs/internal/rtmp"
)

var (
	colorGreen  = color.NRGBA{R: 0x2e, G: 0xb8, B: 0x4f, A: 0xff}
	colorYellow = color.NRGBA{R: 0xf0, G: 0xb4, B: 0x00, A: 0xff}
	colorRed    = color.NRGBA{R: 0xe0, G: 0x3c, B: 0x31, A: 0xff}
)

// UI é a janela principal.
type UI struct {
	app *App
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

	serverLabel *widget.Label
	obsLabel    *widget.Label
	obsHint     *widget.Label
	obsWasOn    bool
	wsSteps     fyne.CanvasObject // passo a passo do WebSocket (OBS desconectado)
	wsOK        fyne.CanvasObject // linha "WebSocket ligado" (OBS conectado)
	warnLabel   *widget.Label
	warnBox     *fyne.Container
	warnUntil   time.Time
	warnIsPort  bool
	fwLabel     *widget.Label
	fwBox       *fyne.Container
	fwFixBtn    *widget.Button
	fwMsg       string          // aviso do Firewall mostrado agora ("" = nenhum)
	fwDismissed string          // aviso que a pessoa fechou (volta se mudar)
	fwKick      chan struct{}   // pede uma verificação do Firewall já
	asking      map[string]bool // aparelhos com a pergunta "criar fonte?" aberta
}

type devRow struct {
	name      string
	box       fyne.CanvasObject
	dot       *canvas.Circle
	delay     *widget.Label
	info      *widget.Label
	createBtn *widget.Button
}

func formatSeconds(d time.Duration) string {
	return strings.Replace(fmt.Sprintf("%.1f s", d.Seconds()), ".", ",", 1)
}

func formatElapsed(d time.Duration) string {
	s := int(d.Seconds())
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}

func delayColor(d time.Duration) color.Color {
	switch {
	case d <= time.Second:
		return colorGreen
	case d <= 2*time.Second:
		return colorYellow
	}
	return colorRed
}

func (u *UI) copy(text string) {
	u.fa.Clipboard().SetContent(text)
}

func newUI(a *App, fa fyne.App) *UI {
	u := &UI{app: a, fa: fa, rows: map[string]*devRow{}, asking: map[string]bool{}}
	u.w = fa.NewWindow("Servidor RTMP → OBS")
	u.w.Resize(fyne.NewSize(1100, 720))

	// ---------- tutorial ----------
	u.addrBox = container.NewVBox()
	u.stepsBox = container.NewVBox()
	title := widget.NewLabelWithStyle("Endereço para o aparelho (drone, celular...)", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	ws := widget.NewRichTextFromMarkdown(
		"Serve para o programa **criar a fonte sozinho**, mostrar **qual fonte lê cada aparelho** e, no " +
			"**Ir para o ao vivo**, esvaziar também o buffer do OBS. Sem ele, todo o resto funciona.\n\n" +
			"1. No OBS: **Ferramentas → Configurações do servidor WebSocket**.\n" +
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
	u.obsHint.Importance = widget.LowImportance
	settingsBtn := widget.NewButtonWithIcon("Configurações", theme.SettingsIcon(), u.showSettings)
	logBtn := widget.NewButtonWithIcon("Registro", theme.DocumentIcon(), u.showLog)
	status := container.NewBorder(nil, nil,
		container.NewHBox(u.serverLabel, widget.NewSeparator(), u.obsLabel),
		container.NewHBox(logBtn, settingsBtn),
		u.obsHint)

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

	u.w.SetContent(container.NewBorder(container.NewVBox(u.warnBox, u.fwBox),
		container.NewVBox(widget.NewSeparator(), status), nil, nil, split))

	a.OnWarning = func(msg string) {
		fyne.Do(func() { u.showWarning(msg) })
	}
	a.OnAskCreate = func(name string) {
		fyne.Do(func() { u.askCreate(name) })
	}
	u.refreshTutorial(true)
	u.refresh(a.hub.Snapshot())
	return u
}

// watchFirewall confere o Firewall do Windows a cada 2 s (as regras são
// lidas direto do registro, é rápido). O tipo da rede (Privada/Pública) é
// lento de ler e muda pouco: é lido ao abrir e depois a cada minuto.
// Enquanto não existe nenhuma regra para o programa, a pergunta do Windows
// provavelmente ainda está aberta: só avisa se ninguém responder em 1 minuto.
func (u *UI) watchFirewall() {
	start := time.Now()
	var cats []string
	var catsAt time.Time
	lastRules := ""
	for {
		if sum := firewallRulesSummary(); sum != lastRules {
			u.app.logf("Firewall: regras do programa: %s", sum)
			lastRules = sum
		}
		if time.Since(catsAt) > time.Minute {
			if c, err := networkCategories(); err == nil {
				cats = c
			}
			catsAt = time.Now()
		}
		res := checkFirewall(u.app.Config().Port, cats)
		if res.State == fwNotAllowed && !res.HasRule && time.Since(start) < time.Minute {
			res.State = fwUnknown // esperando a resposta à pergunta do Windows
		}
		fyne.Do(func() { u.showFirewall(res) })
		select {
		case <-time.After(2 * time.Second):
		case <-u.fwKick:
			catsAt = time.Time{} // ex.: depois do Liberar, lê a rede de novo
		}
	}
}

func (u *UI) kickFirewall() {
	select {
	case u.fwKick <- struct{}{}:
	default:
	}
}

func (u *UI) showFirewall(res fwResult) {
	msg := res.message()
	if msg == u.fwMsg {
		return // nada mudou
	}
	u.app.logf("Firewall: %s", map[bool]string{true: "liberado", false: msg}[msg == ""])
	u.fwMsg = msg
	if msg == "" || msg == u.fwDismissed {
		u.fwBox.Hide()
		if msg == "" {
			u.fwDismissed = ""
		}
		return
	}
	u.fwLabel.SetText(msg)
	u.fwBox.Show()
}

// fixFirewall abre a permissão de administrador do Windows para liberar o
// programa e confere de novo logo depois.
func (u *UI) fixFirewall() {
	u.fwFixBtn.Disable()
	go func() {
		err := fixFirewall()
		fyne.Do(func() {
			u.fwFixBtn.Enable()
			if err != nil {
				if isCancelled(err) {
					return
				}
				dialog.ShowError(fmt.Errorf("não foi possível liberar no Firewall: %w", err), u.w)
				return
			}
		})
		u.kickFirewall()
	}()
}

// showFirewallHelp explica como liberar o programa sem o botão Liberar.
func (u *UI) showFirewallHelp() {
	exe, _ := exePath()
	text := widget.NewRichTextFromMarkdown(
		"**Liberar o programa no Firewall**\n\n" +
			"1. Abra o **Iniciar**, digite **Firewall** e abra **Permitir um aplicativo pelo Firewall do Windows**.\n" +
			"2. Clique em **Alterar configurações**.\n" +
			"3. Procure **Servidor RTMP para OBS** (ou **ServidorRTMP-OBS**) e marque **Privada** (e **Pública**, " +
			"se a rede estiver como Pública). Se houver mais de um, marque todos.\n" +
			"4. Se ele não estiver na lista: **Permitir outro aplicativo… → Procurar…** e escolha o arquivo abaixo.\n" +
			"5. Clique em **OK**.\n\n" +
			"**Rede marcada como Pública?** Em casa ou no estúdio, prefira marcar a rede como Privada: " +
			"**Configurações → Rede e Internet → Wi-Fi** (ou **Ethernet**) → clique na rede → " +
			"**Tipo de perfil de rede: Privada**.\n\n" +
			"O aviso some sozinho poucos segundos depois de liberar.")
	text.Wrapping = fyne.TextWrapWord
	path := widget.NewLabel(exe)
	path.Wrapping = fyne.TextWrapBreak
	path.TextStyle = fyne.TextStyle{Monospace: true}
	copyBtn := widget.NewButtonWithIcon("Copiar caminho", theme.ContentCopyIcon(), func() {
		u.fa.Clipboard().SetContent(exe)
	})
	content := container.NewVBox(text, path, container.NewHBox(copyBtn))
	d := dialog.NewCustom("Firewall do Windows", "Fechar", content, u.w)
	d.SetOnClosed(u.kickFirewall)
	d.Resize(fyne.NewSize(620, 0))
	d.Show()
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
	for _, ip := range ips {
		addr := fmt.Sprintf("rtmp://%s:%d/live/nome-do-dispositivo", ip, port)
		l := widget.NewLabelWithStyle(addr, fyne.TextAlignLeading, fyne.TextStyle{Monospace: true})
		l.Selectable = true
		btn := widget.NewButtonWithIcon("Copiar", theme.ContentCopyIcon(), func() { u.copy(addr) })
		u.addrBox.Add(container.NewBorder(nil, nil, nil, btn, l))
	}
	if len(ips) > 1 {
		hint := widget.NewLabel("Há mais de uma rede: use o endereço da rede em que o aparelho está.")
		hint.Wrapping = fyne.TextWrapWord
		hint.Importance = widget.LowImportance
		u.addrBox.Add(hint)
	}

	steps := widget.NewRichTextFromMarkdown(fmt.Sprintf(
		"1. No OBS: **Fontes → + → Fonte de mídia** e dê um nome.\n"+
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

func (u *UI) newRow(name string) *devRow {
	r := &devRow{name: name}
	r.dot = canvas.NewCircle(colorGreen)
	dot := container.NewGridWrap(fyne.NewSize(14, 14), r.dot)
	r.delay = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	title := widget.NewLabelWithStyle(name, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	r.info = widget.NewLabel("")
	r.info.Wrapping = fyne.TextWrapWord

	copyBtn := widget.NewButtonWithIcon("Copiar URL do OBS", theme.ContentCopyIcon(), func() {
		u.copy(u.app.OBSURL(name))
	})
	liveBtn := widget.NewButtonWithIcon("Ir para o ao vivo", theme.MediaFastForwardIcon(), func() {
		go u.app.GoLive(name)
	})
	liveBtn.Importance = widget.HighImportance
	r.createBtn = widget.NewButtonWithIcon("Criar no OBS", theme.ContentAddIcon(), func() {
		u.openCreate(name, false)
	})
	if !u.showCreate(name) {
		r.createBtn.Hide()
	}

	head := container.NewHBox(container.NewCenter(dot), r.delay, title)
	buttons := container.NewHBox(copyBtn, liveBtn, r.createBtn)
	bg := canvas.NewRectangle(theme.Color(theme.ColorNameInputBackground))
	bg.CornerRadius = 8
	r.box = container.NewStack(bg, container.NewPadded(container.NewVBox(head, r.info, buttons)))
	return r
}

// showCreate diz se o botão "Criar no OBS" aparece: só com o OBS conectado e
// nenhuma fonte do OBS lendo o aparelho (inclusive se ela foi apagada).
func (u *UI) showCreate(name string) bool {
	src, known := u.app.obs.SourcesFor(name)
	return u.app.obs.Connected() && known && len(src) == 0
}

func (r *devRow) update(s rtmp.StreamInfo, obsOn bool, sources []string, known bool) {
	showCreate := obsOn && known && len(sources) == 0
	d := s.Delay()
	if c := delayColor(d); r.dot.FillColor != c {
		r.dot.FillColor = c
		r.dot.Refresh()
	}
	r.delay.SetText("atraso " + formatSeconds(d))

	var parts []string
	v := s.VideoCodec
	if v == "" {
		v = "vídeo ?"
	}
	parts = append(parts, v)
	if s.Width > 0 && s.Height > 0 {
		parts = append(parts, fmt.Sprintf("%d×%d", s.Width, s.Height))
	}
	if s.FPS > 0 {
		parts = append(parts, strings.Replace(strconv.FormatFloat(s.FPS, 'f', -1, 64), ".", ",", 1)+" fps")
	}
	if s.AudioCodec != "" {
		parts = append(parts, s.AudioCodec)
	}
	if s.BitrateKbps > 0 {
		parts = append(parts, strings.Replace(fmt.Sprintf("%.1f Mb/s", s.BitrateKbps/1000), ".", ",", 1))
	}
	line1 := strings.Join(parts, " · ")
	readers := "nenhum leitor (OBS ainda não está lendo)"
	switch {
	case s.Readers == 1:
		readers = "1 leitor"
	case s.Readers > 1:
		readers = fmt.Sprintf("%d leitores", s.Readers)
	}
	line2 := fmt.Sprintf("conectado há %s · %s · %s", formatElapsed(time.Since(s.Since)), hostPart(s.Addr), readers)
	detail := fmt.Sprintf("entrada %s · fila de saída %s", formatSeconds(s.InDelay), formatSeconds(s.OutDelay))
	text := line1 + "\n" + line2 + "\n" + detail
	if obsOn && known {
		if len(sources) == 0 {
			text += "\nNo OBS: nenhuma fonte lendo este aparelho"
		} else {
			text += "\nNo OBS: fonte \"" + strings.Join(sources, "\", \"") + "\""
		}
	}
	r.info.SetText(text)

	if showCreate {
		r.createBtn.Show()
	} else {
		r.createBtn.Hide()
	}
}

func hostPart(addr string) string {
	if i := strings.LastIndex(addr, ":"); i > 0 {
		return addr[:i]
	}
	return addr
}

func (u *UI) refresh(list []rtmp.StreamInfo) {
	obs := u.app.obs.Status()

	// lista de aparelhos
	names := make([]string, len(list))
	for i, s := range list {
		names[i] = s.Name
	}
	if strings.Join(names, "\x00") != strings.Join(u.order, "\x00") || len(list) == 0 && len(u.devList.Objects) == 0 {
		u.devList.RemoveAll()
		keep := map[string]*devRow{}
		for _, n := range names {
			r := u.rows[n]
			if r == nil {
				r = u.newRow(n)
			}
			keep[n] = r
			u.devList.Add(r.box)
		}
		u.rows = keep
		u.order = names
		if len(list) == 0 {
			u.devList.Add(u.empty)
		}
	}
	for _, s := range list {
		src, known := u.app.obs.SourcesFor(s.Name)
		u.rows[s.Name].update(s, obs.Connected, src, known)
	}

	// status
	if e := u.app.ListenError(); e != "" {
		u.serverLabel.SetText("Servidor: erro na porta")
		u.serverLabel.Importance = widget.DangerImportance
		if time.Now().After(u.warnUntil) || u.warnIsPort {
			u.showWarning(e)
			u.warnIsPort = true
		}
	} else {
		if u.warnIsPort {
			u.warnIsPort = false
			u.warnUntil = time.Time{}
			u.warnBox.Hide()
		}
		u.serverLabel.SetText(fmt.Sprintf("Servidor: porta %d · %d aparelho(s)", u.app.Config().Port, len(list)))
		u.serverLabel.Importance = widget.MediumImportance
	}
	u.serverLabel.Refresh()
	u.obsLabel.SetText(obs.Text)
	if obs.Connected {
		u.obsLabel.Importance = widget.SuccessImportance
	} else {
		u.obsLabel.Importance = widget.MediumImportance
	}
	u.obsLabel.Refresh()
	u.obsHint.SetText(obs.Hint)
	if obs.Connected != u.obsWasOn || (!obs.Connected && !u.wsSteps.Visible()) {
		u.obsWasOn = obs.Connected
		if obs.Connected {
			u.wsSteps.Hide()
			u.wsOK.Show()
		} else {
			u.wsOK.Hide()
			u.wsSteps.Show()
		}
	}

	if !u.warnUntil.IsZero() && time.Now().After(u.warnUntil) && u.app.ListenError() == "" {
		u.warnUntil = time.Time{}
		u.warnBox.Hide()
	}
	u.refreshTutorial(false)
}

func (u *UI) showLog() {
	e := widget.NewMultiLineEntry()
	e.SetText(u.app.Logs())
	e.Wrapping = fyne.TextWrapWord
	e.TextStyle = fyne.TextStyle{Monospace: true}
	e.CursorRow = len(strings.Split(e.Text, "\n"))
	d := dialog.NewCustom("Registro", "Fechar", container.NewGridWrap(fyne.NewSize(820, 460), e), u.w)
	d.Show()
}

var thresholds = []string{"2 s", "3 s", "5 s", "10 s"}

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
			cur := u.app.obs.Scenes()
			fyne.Do(func() { p.SetOptions(cur) })
		}
	}()
}

// askCreate abre a pergunta "criar fonte?" quando um aparelho conecta.
func (u *UI) askCreate(name string) { u.openCreate(name, true) }

// openCreate abre a janela de criação, uma por aparelho de cada vez.
func (u *UI) openCreate(name string, auto bool) {
	if u.asking[name] || !u.app.obs.Connected() {
		return
	}
	u.asking[name] = true
	// Programa minimizado ou atrás de outra janela: janelinha própria no
	// centro da tela. Programa em primeiro plano: dentro da janela dele,
	// com o fundo escurecido.
	if auto && !isForeground(u.w) {
		u.showCreateWindow(name)
		return
	}
	d := u.showCreateDialog(name, auto)
	d.SetOnClosed(func() { delete(u.asking, name) })
}

// showCreateWindow é a pergunta "criar fonte?" quando um aparelho conecta.
// Abre numa janela própria, no centro da tela e na frente das outras, mesmo
// com a janela principal minimizada (que continua minimizada).
func (u *UI) showCreateWindow(name string) {
	w := u.fa.NewWindow("Aparelho conectado: " + name)
	opts := u.newSourceOptions(u.app.Config())
	label := widget.NewLabel(fmt.Sprintf("O aparelho \"%s\" conectou e nenhuma fonte do OBS lê o vídeo dele.\nCriar a fonte \"%s\"?", name, InputName(name)))
	label.Wrapping = fyne.TextWrapWord

	later := widget.NewButtonWithIcon("Agora não", theme.CancelIcon(), func() { w.Close() })
	create := widget.NewButtonWithIcon("Criar", theme.ConfirmIcon(), nil)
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
			src, created, err := u.app.obs.CreateSource(name, scene, muted)
			fyne.Do(func() {
				if err != nil {
					create.Enable()
					later.Enable()
					dialog.ShowError(fmt.Errorf("não foi possível criar a fonte no OBS: %w", err), w)
					return
				}
				// confirmação na própria janela
				title, body := createdInfo(src, scene, muted, created)
				w.SetTitle(title)
				ok := widget.NewButton("OK", func() { w.Close() })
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
	w.Canvas().SetOnTypedKey(func(k *fyne.KeyEvent) {
		if k.Name == fyne.KeyEscape {
			w.Close()
		}
	})

	stop := make(chan struct{})
	u.followScenesUntil(opts.picker, stop)
	w.SetOnClosed(func() {
		close(stop)
		delete(u.asking, name)
	})
	w.Resize(fyne.NewSize(480, w.Content().MinSize().Height+40))
	w.CenterOnScreen()
	w.Show()
	go func() {
		time.Sleep(150 * time.Millisecond)
		fyne.Do(func() { bringToFront(w) })
	}()
}

// rememberChoice guarda a cena e o áudio escolhidos para a próxima pergunta.
func (u *UI) rememberChoice(scene string, muted bool) {
	if cfg := u.app.Config(); cfg.Scene != scene || cfg.MuteAudio != muted {
		cfg.Scene, cfg.MuteAudio = scene, muted
		_ = u.app.SetConfig(cfg)
	}
}

// showCreateDialog pergunta a cena e o áudio antes de criar a fonte no OBS.
// auto = aberta sozinha porque o aparelho acabou de conectar.
func (u *UI) showCreateDialog(name string, auto bool) dialog.Dialog {
	opts := u.newSourceOptions(u.app.Config())
	title := "Criar fonte no OBS"
	text := fmt.Sprintf("A fonte \"%s\" vai ler o aparelho \"%s\".", InputName(name), name)
	cancel := "Cancelar"
	if auto {
		title = "Aparelho conectado: " + name
		text = fmt.Sprintf("O aparelho \"%s\" conectou e nenhuma fonte do OBS lê o vídeo dele.\nCriar a fonte \"%s\"?", name, InputName(name))
		cancel = "Agora não"
	}
	label := widget.NewLabel(text)
	label.Wrapping = fyne.TextWrapWord
	content := container.NewVBox(label, opts.box)
	// Botões próprios: o diálogo só fecha quando a fonte foi criada (ou em
	// Cancelar). Com erro (ex.: nenhuma cena escolhida) ele continua aberto.
	d := dialog.NewCustomWithoutButtons(title, content, u.w)
	cancelBtn := widget.NewButtonWithIcon(cancel, theme.CancelIcon(), func() { d.Hide() })
	createBtn := widget.NewButtonWithIcon("Criar", theme.ConfirmIcon(), nil)
	createBtn.Importance = widget.HighImportance
	createBtn.OnTapped = func() {
		scene, muted, err := opts.values()
		if err != nil {
			dialog.ShowError(err, u.w)
			return
		}
		u.rememberChoice(scene, muted)
		createBtn.Disable()
		cancelBtn.Disable()
		go func() {
			src, created, err := u.app.obs.CreateSource(name, scene, muted)
			fyne.Do(func() {
				createBtn.Enable()
				cancelBtn.Enable()
				if err != nil {
					dialog.ShowError(fmt.Errorf("não foi possível criar a fonte no OBS: %w", err), u.w)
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
	d.Show()
	return d
}

// showCreated confirma a criação da fonte, sem o ícone de fundo do
// dialog.ShowInformation (que parecia um aviso de erro).
func (u *UI) showCreated(src, scene string, muted, created bool) {
	title, body := createdInfo(src, scene, muted, created)
	dialog.NewCustom(title, "OK", body, u.w).Show()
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

const (
	optCurrentScene = "Na cena atual"
	optChooseScene  = "Escolher a cena"
)

func (u *UI) newSourceOptions(cfg config.Config) *sourceOptions {
	o := &sourceOptions{}
	o.picker = newScenePicker(u.app.obs.Scenes, false)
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
			case <-t.C:
				list := u.app.hub.Snapshot()
				fyne.Do(func() { u.refresh(list) })
			}
		}
	}()
	u.w.SetOnClosed(func() {
		close(stop)
		u.app.Close()
	})
	u.w.SetMaster()
	u.w.CenterOnScreen()
	u.fa.Lifecycle().SetOnStarted(func() {
		// Depois que a janela aparece, trazê-la para a frente das outras.
		go func() {
			time.Sleep(150 * time.Millisecond)
			fyne.Do(func() { bringToFront(u.w) })
		}()
	})
	u.w.ShowAndRun()
}

var _ = layout.NewSpacer
