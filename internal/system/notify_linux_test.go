//go:build linux

package system

import (
	"bufio"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/godbus/dbus/v5"
)

type fakeNotifications struct{ got chan []any }

func (f *fakeNotifications) Notify(app string, replaces uint32, icon, title, body string,
	actions []string, hints map[string]dbus.Variant, timeout int32) (uint32, *dbus.Error) {
	f.got <- []any{app, icon, title, body, hints["desktop-entry"].Value(), timeout}
	return 1, nil
}

// TestNotificacaoLinux confere o que vai para o servidor de notificações
// (KDE, GNOME...): nome do programa, ícone, atalho e tempo para sumir.
func TestNotificacaoLinux(t *testing.T) {
	if _, err := exec.LookPath("dbus-daemon"); err != nil {
		t.Skip("sem dbus-daemon")
	}
	d := exec.Command("dbus-daemon", "--session", "--nofork", "--print-address")
	out, _ := d.StdoutPipe()
	if err := d.Start(); err != nil {
		t.Skip(err)
	}
	defer d.Process.Kill()
	addr, _ := bufio.NewReader(out).ReadString('\n')
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", strings.TrimSpace(addr))
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	srv, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	f := &fakeNotifications{got: make(chan []any, 1)}
	srv.Export(f, "/org/freedesktop/Notifications", "org.freedesktop.Notifications")
	if r, err := srv.RequestName("org.freedesktop.Notifications", 0); err != nil || r != dbus.RequestNameReplyPrimaryOwner {
		t.Fatal("não deu para registrar o servidor de teste", err)
	}

	RegisterNotificationName("io.github.arthurv1nicius.captai-server", "CaptaíServer", []byte("png"))
	if err := sendNotification("Título", "Texto"); err != nil {
		t.Fatal(err)
	}
	got := <-f.got
	if got[0] != "CaptaíServer" || got[2] != "Título" || got[3] != "Texto" ||
		got[4] != "io.github.arthurv1nicius.captai-server" || got[5] != int32(-1) {
		t.Errorf("notificação = %v", got)
	}
	if b, err := os.ReadFile(got[1].(string)); err != nil || string(b) != "png" {
		t.Errorf("ícone %v: %v", got[1], err)
	}
}
