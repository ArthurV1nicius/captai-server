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

var releasesAPI = "https://api.github.com/repos/ArthurV1nicius/captai-server/releases/latest"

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

// Intervalos da procura por versão nova.
var (
	firstCheck    = 10 * time.Second // depois de abrir
	checkInterval = time.Hour        // com o programa aberto (na bandeja, por exemplo)
	sumsRetry     = 10 * time.Minute // release publicada, arquivos ainda compilando
	minRecheck    = 10 * time.Minute // CheckUpdatesSoon não procura de novo antes disso
)

// CheckUpdatesSoon pede uma procura de versão nova agora, por exemplo quando
// a janela volta da bandeja: fechar a janela não fecha o programa, então
// "fechar e abrir" não passava pela procura feita ao iniciar. Se a última
// procura foi há menos de minRecheck, não faz nada.
func (a *App) CheckUpdatesSoon() {
	select {
	case a.checkNow <- struct{}{}:
	default:
	}
}

// CheckUpdates consulta o GitHub 10 s depois de abrir, depois a cada hora e
// quando a janela é reaberta (CheckUpdatesSoon), enquanto a opção estiver
// ligada. found é chamado quando há versão nova.
func (a *App) CheckUpdates(found func(ReleaseInfo)) {
	if Version == "dev" {
		a.Logf("Versão de desenvolvimento: não procura versão nova.")
		return
	}
	timer := time.NewTimer(firstCheck)
	defer timer.Stop()
	var last time.Time
	for {
		select {
		case <-a.stop:
			return
		case <-a.checkNow:
			if last.IsZero() || time.Since(last) < minRecheck {
				continue // a primeira procura ainda vai acontecer, ou foi agora há pouco
			}
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
		case <-timer.C:
		}
		timer.Reset(a.checkOnce(found))
		last = time.Now()
	}
}

// checkOnce procura uma vez e devolve quanto esperar até a próxima.
func (a *App) checkOnce(found func(ReleaseInfo)) time.Duration {
	if !a.Config().CheckUpdates {
		return checkInterval
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	r, err := latestRelease(ctx)
	cancel()
	if err != nil {
		a.Logf("Não foi possível procurar versão nova: %v", err)
		return checkInterval
	}
	if !newerVersion(r.Version, Version) {
		return checkInterval
	}
	if r.Assets[sumsName] == "" {
		// A release acabou de ser publicada e o GitHub ainda está
		// compilando os arquivos (o SHA256SUMS.txt é o último).
		a.Logf("Versão %s publicada; os arquivos ainda estão sendo preparados", r.Version)
		return sumsRetry
	}
	a.Logf("Versão nova disponível: %s (esta é a %s)", r.Version, Version)
	found(r)
	return checkInterval
}
