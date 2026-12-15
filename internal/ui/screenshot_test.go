package ui

import (
	"context"
	"fmt"
	"image/png"
	"net"
	"os"
	"os/exec"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"

	"github.com/ArthurV1nicius/captai-server/internal/app"
	"github.com/ArthurV1nicius/captai-server/internal/config"
)

// TestCapturaDeTela gera docs/tela-principal.png (na raiz do projeto) para o README, com um
// aparelho de teste (FFmpeg) conectado. Só roda com SCREENSHOT=1.
func TestCapturaDeTela(t *testing.T) {
	if os.Getenv("SCREENSHOT") == "" {
		t.Skip("defina SCREENSHOT=1")
	}
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	cfg := config.Default()
	cfg.Port = port
	cfg.CheckUpdates = false
	a := app.NewApp(cfg)
	// escuta na porta livre, mas mostra a porta padrão no endereço
	if err := a.PrepareScreenshot(port); err != nil {
		t.Fatal(err)
	}
	defer a.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pub := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-loglevel", "error", "-re",
		"-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=30", "-f", "lavfi", "-i", "sine", "-t", "12",
		"-c:v", "libx264", "-preset", "ultrafast", "-g", "30", "-b:v", "4M",
		"-c:a", "aac", "-f", "flv", fmt.Sprintf("rtmp://127.0.0.1:%d/live/drone", port))
	if err := pub.Start(); err != nil {
		t.Fatal(err)
	}
	defer pub.Wait()
	time.Sleep(5 * time.Second)

	fa := test.NewApp()
	fa.Settings().SetTheme(theme.DarkTheme())
	u := newUI(a, fa)
	u.refreshTutorial(true)
	u.refresh(a.Streams())
	for _, sz := range []fyne.Size{{Width: 1000, Height: 700}, {Width: 1100, Height: 720}} {
		u.w.Resize(sz)
		u.w.Content().Refresh()
	}
	time.Sleep(300 * time.Millisecond)
	u.refresh(a.Streams())
	u.w.Content().Refresh()
	img := u.w.Canvas().Capture()

	f, err := os.Create("../../docs/tela-principal.png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	t.Logf("imagem %v", img.Bounds())
}
