// CaptaíServer (servidor RTMP para OBS): recebe vídeo de drones DJI, celulares e outros
// aparelhos RTMP e entrega ao OBS Studio com o menor atraso possível.
package main

import (
	_ "embed"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	fyneapp "fyne.io/fyne/v2/app"

	"github.com/ArthurV1nicius/captai-server/internal/config"
	"github.com/ArthurV1nicius/captai-server/internal/netinfo"
)

//go:embed Icon.png
var iconPNG []byte

func main() {
	console := flag.Bool("sem-janela", false, "roda sem janela, mostrando o estado no terminal")
	port := flag.Int("porta", 0, "porta RTMP (padrão: a das configurações, 1935)")
	minimized := flag.Bool("minimizado", false, "abre só na bandeja (usado ao iniciar com o Windows)")
	flag.Parse()

	// Uma cópia só com janela: abrir de novo mostra a que já está aberta.
	showReq := make(chan struct{}, 1)
	if !*console && !singleInstance(func() {
		select {
		case showReq <- struct{}{}:
		default:
		}
	}) {
		return
	}
	if !*console {
		fixAutostartPath()
	}

	cfg := config.Load()
	if *port > 0 {
		cfg.Port = *port
	}
	a := NewApp(cfg)
	a.Start()

	if *console {
		runConsole(a)
		return
	}

	fa := fyneapp.NewWithID("io.github.arthurv1nicius.captai-server")
	fa.SetIcon(fyne.NewStaticResource("Icon.png", iconPNG))
	u := newUI(a, fa)
	u.showReq = showReq
	u.startHidden = *minimized
	u.run()
}

func runConsole(a *App) {
	defer a.Close()
	if e := a.ListenError(); e != "" {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	for _, ip := range netinfo.LocalIPs() {
		fmt.Printf("Aparelho: %s\n", a.DeviceURL(ip, "nome-do-dispositivo"))
	}
	fmt.Printf("OBS:      %s\n\n", a.OBSURL("<nome>"))
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-sig:
			return
		case <-t.C:
		}
		var parts []string
		for _, s := range a.hub.Snapshot() {
			obs := ""
			if src, known := a.obs.SourcesFor(s.Name); known {
				obs = fmt.Sprintf(" fontes-obs=%q", src)
			}
			parts = append(parts, fmt.Sprintf("%s[%s %dx%d atraso=%s (in %s/out %s) leitores=%d %.0fkb/s%s]",
				s.Name, s.VideoCodec, s.Width, s.Height, formatSeconds(s.Delay()),
				formatSeconds(s.InDelay), formatSeconds(s.OutDelay), s.Readers, s.BitrateKbps, obs))
		}
		if len(parts) == 0 {
			parts = []string{"nenhum aparelho"}
		}
		fmt.Printf("%s  %s  |  %s\n", time.Now().Format("15:04:05"), a.obs.Status().Text, strings.Join(parts, "  "))
	}
}
