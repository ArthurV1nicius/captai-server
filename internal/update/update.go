// Package update atualiza o programa sozinho (Windows e Linux): baixa o
// arquivo da release no GitHub, confere a soma SHA256, testa a versão nova,
// troca o executável e reinicia. No macOS (ou numa pasta sem permissão de
// escrita) o programa só avisa e abre a página da release.
//
// Arquivos ao lado do executável durante a atualização:
//
//	<exe>.download   o arquivo sendo baixado (apagado no fim)
//	<exe>.new        a versão nova, já conferida, antes da troca
//	<exe>.old        a versão anterior, guardada até a nova abrir
//	<exe>.falhou     a versão nova que não abriu (depois da volta)
//
// No Windows os nomes ficam CaptaiServer.new.exe etc. No AppImage, <exe> é o
// próprio arquivo .AppImage (system.ExePath).
package update

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/ArthurV1nicius/captai-server/internal/system"
)

// SumsName é o arquivo da release com as somas SHA256 dos outros arquivos.
const SumsName = "SHA256SUMS.txt"

// linuxBinary é o nome do executável dentro do .tar.gz do Linux.
const linuxBinary = "captai-server"

// maxSize limita o tamanho do download (os arquivos têm ~25 MB).
const maxSize = 300 << 20

// AssetName é o arquivo da release para este sistema ("" = este sistema não
// se atualiza sozinho).
func AssetName() string { return assetName(runtime.GOOS, runtime.GOARCH, system.AppImage()) }

// AppImageName é o AppImage do Linux na release.
const AppImageName = "captai-server-x86_64.AppImage"

func assetName(goos, goarch string, appImage bool) string {
	if goarch != "amd64" {
		return ""
	}
	switch goos {
	case "windows":
		return "CaptaiServer.exe"
	case "linux":
		if appImage {
			return AppImageName // troca o próprio .AppImage
		}
		return "captai-server-linux-amd64.tar.gz"
	}
	return ""
}

// Supported diz se o programa consegue se atualizar sozinho aqui: sistema
// com atualização automática e permissão para escrever na pasta dele.
func Supported() bool {
	if AssetName() == "" {
		return false
	}
	exe, err := system.ExePath()
	if err != nil {
		return false
	}
	return writable(filepath.Dir(exe))
}

// PackageManaged diz se o programa foi instalado por um gerenciador de
// pacotes do Linux (ex.: AUR em /usr/bin): a atualização vem por ele.
func PackageManaged() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	exe, err := system.ExePath()
	return err == nil && (strings.HasPrefix(exe, "/usr/") || strings.HasPrefix(exe, "/opt/"))
}

func writable(dir string) bool {
	f, err := os.CreateTemp(dir, ".captai-teste-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}

// sidePath é o caminho de um arquivo auxiliar ao lado do executável
// (no Windows a extensão .exe continua no fim, para o arquivo poder rodar).
func sidePath(exe, suffix string) string {
	if strings.EqualFold(filepath.Ext(exe), ".exe") {
		return exe[:len(exe)-4] + "." + suffix + ".exe"
	}
	return exe + "." + suffix
}

func oldPath(exe string) string { return sidePath(exe, "old") }

// Progress recebe o andamento do download (total = -1 se não se sabe).
type Progress func(done, total int64)

var httpClient = &http.Client{Timeout: 15 * time.Minute}

// Download baixa a versão nova para o lado do executável exe, confere a
// soma SHA256 e testa se ela roda e responde com a versão esperada.
// assets liga o nome de cada arquivo da release ao endereço de download.
// Devolve o caminho do executável novo, pronto para Install.
func Download(ctx context.Context, exe, version string, assets map[string]string, progress Progress) (string, error) {
	return download(ctx, exe, version, AssetName(), assets, progress)
}

func download(ctx context.Context, exe, version, name string, assets map[string]string, progress Progress) (string, error) {
	if name == "" {
		return "", errors.New("este sistema não se atualiza sozinho")
	}
	fileURL, ok := assets[name]
	if !ok {
		return "", fmt.Errorf("a release não tem o arquivo %s", name)
	}
	sumsURL, ok := assets[SumsName]
	if !ok {
		return "", fmt.Errorf("a release não tem o arquivo %s", SumsName)
	}
	sums, err := fetchSums(ctx, sumsURL)
	if err != nil {
		return "", fmt.Errorf("não foi possível ler %s: %w", SumsName, err)
	}
	want, ok := sums[name]
	if !ok {
		return "", fmt.Errorf("%s não traz a soma de %s", SumsName, name)
	}

	tmp := sidePath(exe, "download")
	defer os.Remove(tmp)
	got, err := fetchFile(ctx, fileURL, tmp, progress)
	if err != nil {
		return "", err
	}
	if !strings.EqualFold(got, want) {
		return "", errors.New("o arquivo baixado não confere com a soma SHA256 da release; nada foi trocado")
	}

	newExe := sidePath(exe, "new")
	os.Remove(newExe)
	if strings.HasSuffix(name, ".tar.gz") {
		err = extract(tmp, linuxBinary, newExe)
	} else {
		err = os.Rename(tmp, newExe)
	}
	if err != nil {
		os.Remove(newExe)
		return "", err
	}
	if err := os.Chmod(newExe, 0o755); err != nil {
		os.Remove(newExe)
		return "", err
	}
	if err := checkVersion(ctx, newExe, version); err != nil {
		os.Remove(newExe)
		return "", err
	}
	return newExe, nil
}

func get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "captai-server")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("o GitHub respondeu %s", resp.Status)
	}
	return resp, nil
}

// fetchSums lê um arquivo no formato do sha256sum: "<soma>  <nome>".
func fetchSums(ctx context.Context, url string) (map[string]string, error) {
	resp, err := get(ctx, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return parseSums(io.LimitReader(resp.Body, 1<<20))
}

func parseSums(r io.Reader) (map[string]string, error) {
	out := map[string]string{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) != 2 || len(f[0]) != 64 {
			continue
		}
		if _, err := hex.DecodeString(f[0]); err != nil {
			continue
		}
		out[strings.TrimPrefix(f[1], "*")] = strings.ToLower(f[0])
	}
	return out, sc.Err()
}

// fetchFile baixa url para path e devolve a soma SHA256 do que baixou.
func fetchFile(ctx context.Context, url, path string, progress Progress) (string, error) {
	resp, err := get(ctx, url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.ContentLength > maxSize {
		return "", errors.New("o arquivo da release é grande demais")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	pw := &progressWriter{total: resp.ContentLength, fn: progress}
	n, err := io.Copy(io.MultiWriter(f, h, pw), io.LimitReader(resp.Body, maxSize+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", fmt.Errorf("o download parou: %w", err)
	}
	if n > maxSize {
		return "", errors.New("o arquivo da release é grande demais")
	}
	if resp.ContentLength >= 0 && n != resp.ContentLength {
		return "", errors.New("o download veio incompleto")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type progressWriter struct {
	done, total int64
	last        time.Time
	fn          Progress
}

func (p *progressWriter) Write(b []byte) (int, error) {
	p.done += int64(len(b))
	if p.fn != nil && (time.Since(p.last) > 100*time.Millisecond || p.done == p.total) {
		p.last = time.Now()
		p.fn(p.done, p.total)
	}
	return len(b), nil
}

// extract tira o arquivo name de dentro do .tar.gz src e grava em dst.
func extract(src, name, dst string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("o arquivo baixado não é um .tar.gz válido: %w", err)
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return fmt.Errorf("o .tar.gz não tem o arquivo %s", name)
		}
		if err != nil {
			return fmt.Errorf("o arquivo baixado não é um .tar.gz válido: %w", err)
		}
		if h.Typeflag != tar.TypeReg || filepath.Base(h.Name) != name {
			continue
		}
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, io.LimitReader(tr, maxSize))
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		return err
	}
}

// childEnv é o ambiente das cópias do programa abertas pela atualização. Um
// AppImage aberto com --appimage-extract-and-run (sistema sem FUSE) roda de
// uma pasta extraída em vez de montada: a versão nova precisa abrir do mesmo
// jeito, senão não abre. nil = o mesmo ambiente deste processo.
func childEnv() []string {
	dir := os.Getenv("APPDIR")
	if !system.AppImage() || strings.Contains(filepath.Base(dir), ".mount_") {
		return nil
	}
	return append(os.Environ(), "APPIMAGE_EXTRACT_AND_RUN=1")
}

// checkVersion roda "<exe> --versao" e confere a resposta.
func checkVersion(ctx context.Context, exe, version string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "--versao")
	cmd.Env = childEnv()
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("a versão nova não rodou neste computador: %w", err)
	}
	if got := strings.TrimSpace(string(out)); got != version {
		return fmt.Errorf("a versão nova respondeu %q em vez de %q", got, version)
	}
	return nil
}

// Install troca o executável exe pelo novo; o anterior fica guardado como
// <exe>.old até a versão nova abrir (Confirm).
func Install(exe, newExe string) error {
	old := oldPath(exe)
	os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		return fmt.Errorf("não foi possível trocar o programa: %w", err)
	}
	if err := os.Rename(newExe, exe); err != nil {
		os.Rename(old, exe)
		return fmt.Errorf("não foi possível trocar o programa: %w", err)
	}
	return nil
}

// Finish abre a versão nova (com --atualizado) e espera ela abrir a janela
// (Confirm apaga o <exe>.old). Se ela fechar antes disso, volta a versão
// anterior e abre ela com --atualizacao-falhou. Chamado pela cópia antiga,
// depois de fechar a janela e soltar a porta e a cópia única.
func Finish(exe, oldVersion, newVersion string) error {
	return finish(exe, oldVersion, newVersion, 90*time.Second)
}

func finish(exe, oldVersion, newVersion string, wait time.Duration) error {
	old := oldPath(exe)
	cmd := exec.Command(exe, "--atualizado="+oldVersion)
	cmd.Env = childEnv()
	if err := cmd.Start(); err != nil {
		return rollback(exe, newVersion)
	}
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	deadline := time.After(wait)
	for {
		select {
		case <-tick.C:
			if !exists(old) {
				return nil // a versão nova abriu
			}
		case <-done:
			if !exists(old) {
				return nil
			}
			return rollback(exe, newVersion)
		case <-deadline:
			return nil // ainda abrindo: deixa como está
		}
	}
}

// rollback volta a versão anterior e abre ela avisando da falha.
func rollback(exe, newVersion string) error {
	failed := sidePath(exe, "falhou")
	os.Remove(failed)
	if err := os.Rename(exe, failed); err != nil {
		return err
	}
	if err := os.Rename(oldPath(exe), exe); err != nil {
		os.Rename(failed, exe)
		return err
	}
	cmd := exec.Command(exe, "--atualizacao-falhou="+newVersion)
	cmd.Env = childEnv()
	return cmd.Start()
}

// Confirm avisa que a versão nova abriu: apaga a versão anterior.
func Confirm(exe string) { os.Remove(oldPath(exe)) }

// Cleanup apaga sobras de atualizações anteriores. Não mexe no <exe>.old
// quando keepOld (a versão nova ainda está abrindo).
func Cleanup(exe string, keepOld bool) {
	for _, s := range []string{"download", "new", "falhou"} {
		os.Remove(sidePath(exe, s))
	}
	if !keepOld {
		os.Remove(oldPath(exe))
	}
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
