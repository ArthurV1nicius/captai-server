//go:build !windows

package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// script é um "programa" de teste: responde a versão e grava os argumentos
// com que foi aberto em <pasta>/abriu.txt.
func script(version string, exitCode int) []byte {
	return []byte(fmt.Sprintf(`#!/bin/sh
if [ "$1" = "--versao" ]; then echo %s; exit 0; fi
echo "%s $*" >> "$(dirname "$0")/abriu.txt"
exit %d
`, version, version, exitCode))
}

func targz(t *testing.T, name string, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range []struct {
		name string
		data []byte
	}{{"README.md", []byte("leia")}, {name, data}} {
		tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o755, Size: int64(len(f.data)), Typeflag: tar.TypeReg})
		tw.Write(f.data)
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// release simula os arquivos de uma release no GitHub.
func release(t *testing.T, files map[string][]byte) map[string]string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, ok := files[strings.TrimPrefix(r.URL.Path, "/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)
	}))
	t.Cleanup(srv.Close)
	assets := map[string]string{}
	for name := range files {
		assets[name] = srv.URL + "/" + name
	}
	return assets
}

func currentExe(t *testing.T) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "captai-server")
	if err := os.WriteFile(exe, script("1.0.0", 0), 0o755); err != nil {
		t.Fatal(err)
	}
	return exe
}

func TestAtualizaEConfirma(t *testing.T) {
	exe := currentExe(t)
	tgz := targz(t, linuxBinary, script("1.3.0", 0))
	assets := release(t, map[string][]byte{
		asset:    tgz,
		SumsName: []byte(sum(tgz) + "  " + asset + "\n"),
	})
	var last int64
	newExe, err := download(context.Background(), exe, "1.3.0", asset, assets, func(done, total int64) { last = done })
	if err != nil {
		t.Fatal(err)
	}
	if last != int64(len(tgz)) {
		t.Errorf("progresso terminou em %d de %d", last, len(tgz))
	}
	if exists(sidePath(exe, "download")) {
		t.Error("o arquivo temporário do download ficou para trás")
	}
	if err := Install(exe, newExe); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); !bytes.Contains(b, []byte("1.3.0")) {
		t.Fatal("o programa não foi trocado")
	}
	if !exists(oldPath(exe)) {
		t.Fatal("a versão anterior não foi guardada")
	}
	// a versão nova "abre" e confirma (como a janela faz depois de 2 s)
	go func() {
		time.Sleep(300 * time.Millisecond)
		Confirm(exe)
	}()
	if err := finish(exe, "1.0.0", "1.3.0", 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if exists(oldPath(exe)) {
		t.Error("a versão anterior deveria ter sido apagada")
	}
	waitFile(t, filepath.Join(filepath.Dir(exe), "abriu.txt"), "1.3.0 --atualizado=1.0.0")
}

func TestVoltaSeANovaNaoAbrir(t *testing.T) {
	exe := currentExe(t)
	tgz := targz(t, linuxBinary, script("1.3.0", 1)) // responde a versão, mas "fecha" ao abrir
	assets := release(t, map[string][]byte{asset: tgz, SumsName: []byte(sum(tgz) + "  " + asset + "\n")})
	newExe, err := download(context.Background(), exe, "1.3.0", asset, assets, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := Install(exe, newExe); err != nil {
		t.Fatal(err)
	}
	if err := finish(exe, "1.0.0", "1.3.0", 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); !bytes.Contains(b, []byte("1.0.0")) {
		t.Fatal("a versão anterior não voltou")
	}
	if !exists(sidePath(exe, "falhou")) {
		t.Error("a versão que falhou deveria ficar guardada até a próxima abertura")
	}
	waitFile(t, filepath.Join(filepath.Dir(exe), "abriu.txt"), "1.0.0 --atualizacao-falhou=1.3.0")
	Cleanup(exe, false)
	if exists(sidePath(exe, "falhou")) {
		t.Error("Cleanup deveria apagar a versão que falhou")
	}
}

func TestSomaErradaNaoTroca(t *testing.T) {
	exe := currentExe(t)
	tgz := targz(t, linuxBinary, script("1.3.0", 0))
	assets := release(t, map[string][]byte{asset: tgz, SumsName: []byte(strings.Repeat("0", 64) + "  " + asset + "\n")})
	if _, err := download(context.Background(), exe, "1.3.0", asset, assets, nil); err == nil ||
		!strings.Contains(err.Error(), "SHA256") {
		t.Fatalf("erro = %v", err)
	}
	if exists(sidePath(exe, "new")) || exists(sidePath(exe, "download")) {
		t.Error("sobrou arquivo depois do erro")
	}
	if b, _ := os.ReadFile(exe); !bytes.Contains(b, []byte("1.0.0")) {
		t.Error("o programa não deveria ter mudado")
	}
}

func TestSemSomasOuVersaoErrada(t *testing.T) {
	exe := currentExe(t)
	tgz := targz(t, linuxBinary, script("1.2.9", 0))
	if _, err := download(context.Background(), exe, "1.3.0", asset, release(t, map[string][]byte{asset: tgz}), nil); err == nil ||
		!strings.Contains(err.Error(), SumsName) {
		t.Errorf("sem SHA256SUMS: erro = %v", err)
	}
	assets := release(t, map[string][]byte{asset: tgz, SumsName: []byte(sum(tgz) + "  " + asset + "\n")})
	if _, err := download(context.Background(), exe, "1.3.0", asset, assets, nil); err == nil ||
		!strings.Contains(err.Error(), "1.2.9") {
		t.Errorf("versão errada: erro = %v", err)
	}
	if exists(sidePath(exe, "new")) {
		t.Error("a versão errada não deveria ficar")
	}
}

func waitFile(t *testing.T, path, want string) {
	t.Helper()
	for i := 0; i < 50; i++ {
		if b, _ := os.ReadFile(path); strings.Contains(string(b), want) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	b, _ := os.ReadFile(path)
	t.Fatalf("%s: esperava %q, tem %q", path, want, b)
}
