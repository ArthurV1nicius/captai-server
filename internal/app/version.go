package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Name é o nome mostrado ao usuário; ID identifica o programa no Fyne
// e nas notificações do Windows.
const (
	Name = "CaptaíServer"
	ID   = "io.github.arthurv1nicius.captai-server"
)

// Version é a versão do programa. O main.go preenche com a versão da
// compilação (go build -ldflags "-X main.version=1.2.3").
var Version = "dev"

// sumsName é o arquivo da release com as somas SHA256, anexado por último
// (o mesmo nome de update.SumsName).
const sumsName = "SHA256SUMS.txt"

const releasesAPI = "https://api.github.com/repos/ArthurV1nicius/captai-server/releases/latest"

// ReleaseInfo é a última versão publicada no GitHub.
type ReleaseInfo struct {
	Version string
	URL     string            // página da release
	Assets  map[string]string // arquivo anexado → endereço de download
}

// latestRelease consulta a última versão publicada no GitHub.
func latestRelease(ctx context.Context) (ReleaseInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releasesAPI, nil)
	if err != nil {
		return ReleaseInfo{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "captai-server/"+Version)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return ReleaseInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ReleaseInfo{}, fmt.Errorf("GitHub respondeu %s", resp.Status)
	}
	var r struct {
		TagName    string `json:"tag_name"`
		HTMLURL    string `json:"html_url"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
		Assets     []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return ReleaseInfo{}, err
	}
	info := ReleaseInfo{Version: strings.TrimPrefix(r.TagName, "v"), URL: r.HTMLURL, Assets: map[string]string{}}
	for _, a := range r.Assets {
		info.Assets[a.Name] = a.URL
	}
	return info, nil
}

// newerVersion diz se a versão a é mais nova que b ("1.10.0" > "1.9.2").
// Sufixos como "-beta" são ignorados na comparação.
func newerVersion(a, b string) bool {
	pa, pb := versionParts(a), versionParts(b)
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}

func versionParts(v string) [3]int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+ "); i >= 0 {
		v = v[:i]
	}
	var out [3]int
	for i, p := range strings.SplitN(v, ".", 3) {
		out[i], _ = strconv.Atoi(p)
	}
	return out
}

// CheckUpdates consulta o GitHub 10 s depois de abrir e depois a cada 12 h,
// enquanto a opção estiver ligada. found é chamado quando há versão nova.
func (a *App) CheckUpdates(found func(ReleaseInfo)) {
	if Version == "dev" {
		a.Logf("Versão de desenvolvimento: não procura versão nova.")
		return
	}
	wait := 10 * time.Second
	for {
		select {
		case <-a.stop:
			return
		case <-time.After(wait):
		}
		wait = 12 * time.Hour
		if !a.Config().CheckUpdates {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		r, err := latestRelease(ctx)
		cancel()
		if err != nil {
			a.Logf("Não foi possível procurar versão nova: %v", err)
			continue
		}
		if newerVersion(r.Version, Version) && r.Assets[sumsName] == "" {
			// A release acabou de ser publicada e o GitHub ainda está
			// compilando os arquivos (o SHA256SUMS.txt é o último).
			a.Logf("Versão %s publicada; os arquivos ainda estão sendo preparados", r.Version)
			wait = 10 * time.Minute
			continue
		}
		if newerVersion(r.Version, Version) {
			a.Logf("Versão nova disponível: %s (esta é a %s)", r.Version, Version)
			found(r)
		}
	}
}
