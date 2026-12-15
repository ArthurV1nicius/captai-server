package update

import (
	"strings"
	"testing"
)

const asset = "captai-server-linux-amd64.tar.gz"

func TestNomes(t *testing.T) {
	if assetName("windows", "amd64") != "CaptaiServer.exe" || assetName("linux", "amd64") != asset ||
		assetName("darwin", "arm64") != "" || assetName("linux", "arm64") != "" {
		t.Error("nomes dos arquivos da release errados")
	}
	if got := sidePath(`C:\x\CaptaiServer.exe`, "old"); got != `C:\x\CaptaiServer.old.exe` {
		t.Errorf("sidePath Windows = %s", got)
	}
	if got := sidePath("/x/captai-server", "new"); got != "/x/captai-server.new" {
		t.Errorf("sidePath Linux = %s", got)
	}
	sums, _ := parseSums(strings.NewReader(strings.Repeat("a", 64) + "  CaptaiServer.exe\n" +
		strings.Repeat("B", 64) + " *" + asset + "\nlixo\n"))
	if sums["CaptaiServer.exe"] != strings.Repeat("a", 64) || sums[asset] != strings.Repeat("b", 64) || len(sums) != 2 {
		t.Errorf("parseSums = %v", sums)
	}
}
