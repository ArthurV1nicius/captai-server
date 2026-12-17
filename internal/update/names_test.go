package update

import (
	"strings"
	"testing"
)

const asset = "captai-server-linux-amd64.tar.gz"

func TestNomes(t *testing.T) {
	if assetName("windows", "amd64", false) != "CaptaiServer.exe" || assetName("linux", "amd64", false) != asset ||
		assetName("linux", "amd64", true) != AppImageName ||
		assetName("darwin", "arm64", false) != "" || assetName("linux", "arm64", true) != "" {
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

func TestNomeDasSomas(t *testing.T) {
	// internal/app procura este mesmo nome para saber se a release está pronta
	if SumsName != "SHA256SUMS.txt" {
		t.Error("mudou o nome do SHA256SUMS.txt: mude também em internal/app/version.go")
	}
}
