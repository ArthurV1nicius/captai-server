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
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/ArthurV1nicius/servidor-rtmp-obs/internal/rtmp"
)

type devRow struct {
	name      string
	box       fyne.CanvasObject
	dot       *canvas.Circle
	delay     *widget.Label
	info      *widget.Label
	signal    *widget.Label
	signalBox *fyne.Container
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

func (u *UI) newRow(name string) *devRow {
	r := &devRow{name: name}
	r.dot = canvas.NewCircle(colorGreen)
	dot := container.NewGridWrap(fyne.NewSize(14, 14), r.dot)
	r.delay = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	title := widget.NewLabelWithStyle(name, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	r.info = widget.NewLabel("")
	r.info.Wrapping = fyne.TextWrapWord
	r.signal = widget.NewLabel("")
	r.signal.Wrapping = fyne.TextWrapWord
	r.signal.Importance = widget.WarningImportance
	r.signalBox = container.NewBorder(nil, nil, widget.NewIcon(theme.WarningIcon()), nil, r.signal)
	r.signalBox.Hide()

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
	r.box = container.NewStack(bg, container.NewPadded(container.NewVBox(head, r.signalBox, r.info, buttons)))
	return r
}

// showCreate diz se o botão "Criar no OBS" aparece: só com o OBS conectado e
// nenhuma fonte do OBS lendo o aparelho (inclusive se ela foi apagada).
func (u *UI) showCreate(name string) bool {
	src, known := u.app.obs.SourcesFor(name)
	return u.app.obs.Connected() && known && len(src) == 0
}

func (r *devRow) update(s rtmp.StreamInfo, sig SignalInfo, obsOn bool, sources []string, known bool) {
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
	switch {
	case sig.Failures == 1:
		detail += " · 1 falha de conexão nos últimos 5 min"
	case sig.Failures > 1:
		detail += fmt.Sprintf(" · %d falhas de conexão nos últimos 5 min", sig.Failures)
	}
	if t := sig.text(); t != "" {
		r.signal.SetText(t)
		r.signalBox.Show()
	} else {
		r.signalBox.Hide()
	}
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
		u.rows[s.Name].update(s, u.app.Signal(s.Name), obs.Connected, src, known)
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
