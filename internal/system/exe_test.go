package system

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAppImagePath(t *testing.T) {
	tmp := t.TempDir()
	img := filepath.Join(tmp, "captai-server-x86_64.AppImage")
	if err := os.WriteFile(img, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	// no macOS a pasta temporária fica atrás de um link (/var → /private/var)
	want, err := filepath.EvalSymlinks(img)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(tmp, ".mount_abc")
	inside := filepath.Join(dir, "usr", "bin", "captai-server")

	t.Setenv("APPIMAGE", "")
	t.Setenv("APPDIR", "")
	if got := appImagePath(inside); got != "" {
		t.Errorf("sem AppImage = %q", got)
	}
	t.Setenv("APPIMAGE", img)
	t.Setenv("APPDIR", dir)
	if got := appImagePath(inside); got != want {
		t.Errorf("dentro do AppImage = %q, esperava %q", got, want)
	}
	// variáveis herdadas (programa aberto por outro AppImage)
	if got := appImagePath("/home/x/.local/bin/captai-server"); got != "" {
		t.Errorf("fora do AppImage = %q", got)
	}
	// pasta com o mesmo começo de nome não conta
	if got := appImagePath(dir + "x/usr/bin/captai-server"); got != "" {
		t.Errorf("pasta parecida = %q", got)
	}
	t.Setenv("APPIMAGE", filepath.Join(tmp, "sumiu.AppImage"))
	if got := appImagePath(inside); got != "" {
		t.Errorf("AppImage apagado = %q", got)
	}
}
