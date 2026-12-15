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

	"github.com/ArthurV1nicius/captai-server/internal/app"
	"github.com/ArthurV1nicius/captai-server/internal/config"
	"github.com/ArthurV1nicius/captai-server/internal/netinfo"
	"github.com/ArthurV1nicius/captai-server/internal/system"
	"github.com/ArthurV1nicius/captai-server/internal/ui"
	"github.com/ArthurV1nicius/captai-server/internal/update"
)

//go:embed assets/Icon.png
var iconPNG []byte

// version é a versão do programa. A compilação automática do GitHub troca
// pelo nome da tag: go build -ldflags "-X main.version=1.2.3". Compilado à
// mão fica "dev" (e não procura versão nova).
var version = "dev"

func main() {
	console := flag.Bool("sem-janela", false, "roda sem janela, mostrando o estado no terminal")
	port := flag.Int("porta", 0, "porta RTMP (padrão: a das configurações, 1935)")
	minimized := flag.Bool("minimizado", false, "abre só na bandeja (usado ao iniciar com o Windows)")
	showVersion := flag.Bool("versao", false, "mostra a versão e sai")
	updatedFrom := flag.String("atualizado", "", "uso interno: aberto pela atualização automática (versão anterior)")
	updateFailed := flag.String("atualizacao-falhou", "", "uso interno: a versão nova não abriu")
	flag.Parse()
	app.Version = version
	if *showVersion {
		fmt.Println(version)
		return
	}

	// Uma cópia só com janela: abrir de novo mostra a que já está aberta.
	showReq := make(chan struct{}, 1)
	show := func() {
		select {
		case showReq <- struct{}{}:
		default:
		}
	}
	if !*console {
		first := system.SingleInstance(show)
		// Depois de atualizar, a cópia anterior pode ainda estar fechando.
		for i := 0; !first && *updatedFrom != "" && i < 25; i++ {
			time.Sleep(200 * time.Millisecond)
			first = system.SingleInstance(show)
		}
		if !first {
			return
		}
		system.FixAutostartPath()
		if exe, err := system.ExePath(); err == nil {
			update.Cleanup(exe, *updatedFrom != "")
		}
	}

	cfg := config.Load()
	if *port > 0 {
		cfg.Port = *port
	}
	a := app.NewApp(cfg)
	a.Start()

	if *console {
		runConsole(a)
		return
	}

	system.RegisterNotificationName(app.ID, app.Name, iconPNG)
	fa := fyneapp.NewWithID(app.ID)
	fa.SetIcon(fyne.NewStaticResource("Icon.png", iconPNG))
	restart := ui.Run(a, fa, ui.Options{
		ShowReq:      showReq,
		StartHidden:  *minimized && *updatedFrom == "",
		UpdatedFrom:  *updatedFrom,
		UpdateFailed: *updateFailed,
	})
	if restart.Exe != "" {
		// Atualização instalada: solta a cópia única, abre a versão nova e
		// volta a anterior se a nova não abrir.
		a.Close()
		system.ReleaseInstance()
		if err := update.Finish(restart.Exe, version, restart.Version); err != nil {
			fmt.Fprintln(os.Stderr, "atualização:", err)
		}
	}
}

func runConsole(a *app.App) {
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
		for _, s := range a.Streams() {
			obs := ""
			if src, known := a.OBS().SourcesFor(s.Name); known {
				obs = fmt.Sprintf(" fontes-obs=%q", src)
			}
			parts = append(parts, fmt.Sprintf("%s[%s %dx%d atraso=%s (in %s/out %s) leitores=%d %.0fkb/s%s]",
				s.Name, s.VideoCodec, s.Width, s.Height, app.FormatSeconds(s.Delay()),
				app.FormatSeconds(s.InDelay), app.FormatSeconds(s.OutDelay), s.Readers, s.BitrateKbps, obs))
		}
		if len(parts) == 0 {
			parts = []string{"nenhum aparelho"}
		}
		fmt.Printf("%s  %s  |  %s\n", time.Now().Format("15:04:05"), a.OBS().Status().Text, strings.Join(parts, "  "))
	}
}
