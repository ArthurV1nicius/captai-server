package ui

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"

	"github.com/ArthurV1nicius/captai-server/internal/app"
	"github.com/ArthurV1nicius/captai-server/internal/config"
	"github.com/ArthurV1nicius/captai-server/internal/update"
)

func TestBarraDeAtualizacao(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := config.Default()
	cfg.Port = 19362
	cfg.CheckUpdates = false
	app.Version = "1.2.1"
	defer func() { app.Version = "dev" }()
	a := app.NewApp(cfg)
	defer a.Close()
	u := newUI(a, test.NewApp())

	u.showUpdate(app.ReleaseInfo{Version: "1.3.0", URL: "https://example.com"})
	if !u.updBox.Visible() || u.updLabel.Text != "Nova versão disponível: v1.3.0 (você está usando a v1.2.1)." {
		t.Fatalf("barra: %q", u.updLabel.Text)
	}
	want := "Ver atualização"
	if update.Supported() {
		want = "Atualizar agora"
		if !u.updNotes.Visible() {
			t.Error("faltou o Ver novidades")
		}
	}
	if u.updBtn.Text != want {
		t.Errorf("botão = %q, esperava %q", u.updBtn.Text, want)
	}

	u.updatedFrom = "1.2.0"
	u.afterUpdate()
	if !strings.Contains(u.updLabel.Text, "atualizado da v1.2.0 para a v1.2.1") || u.updBtn.Visible() {
		t.Errorf("recado depois de atualizar: %q", u.updLabel.Text)
	}
}

func TestSenhaEscondida(t *testing.T) {
	if got := maskPassword("rtmp://1.2.3.4:1935/live/x?senha=abc123"); got != "rtmp://1.2.3.4:1935/live/x?senha=••••••" {
		t.Errorf("maskPassword = %q", got)
	}
	if got := maskPassword("rtmp://1.2.3.4:1935/live/x"); got != "rtmp://1.2.3.4:1935/live/x" {
		t.Errorf("sem senha = %q", got)
	}
}
