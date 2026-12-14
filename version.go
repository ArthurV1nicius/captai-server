package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// appName é o nome mostrado ao usuário; appID identifica o programa no Fyne
// e nas notificações do Windows.
const (
	appName = "CaptaíServer"
	appID   = "io.github.arthurv1nicius.captai-server"
)

// version é a versão do programa. A compilação automática do GitHub troca
// pelo nome da tag: go build -ldflags "-X main.version=1.2.3".
var version = "1.1.0"

const releasesAPI = "https://api.github.com/repos/ArthurV1nicius/captai-server/releases/latest"

// releaseInfo é a última versão publicada no GitHub.
type releaseInfo struct {
	Version string
	URL     string
}

// latestRelease consulta a última versão publicada no GitHub.
func latestRelease(ctx context.Context) (releaseInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releasesAPI, nil)
	if err != nil {
		return releaseInfo{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "captai-server/"+version)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return releaseInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return releaseInfo{}, fmt.Errorf("GitHub respondeu %s", resp.Status)
	}
	var r struct {
		TagName    string `json:"tag_name"`
		HTMLURL    string `json:"html_url"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return releaseInfo{}, err
	}
	return releaseInfo{Version: strings.TrimPrefix(r.TagName, "v"), URL: r.HTMLURL}, nil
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

// checkUpdates consulta o GitHub 10 s depois de abrir e depois a cada 12 h,
// enquanto a opção estiver ligada. found é chamado quando há versão nova.
func (a *App) checkUpdates(found func(releaseInfo)) {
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
			a.logf("Não foi possível procurar versão nova: %v", err)
			continue
		}
		if newerVersion(r.Version, version) {
			a.logf("Versão nova disponível: %s (esta é a %s)", r.Version, version)
			found(r)
		}
	}
}
