//go:build !windows

package system

import (
	"os"
	"testing"
	"time"
)

// A segunda cópia pede para a primeira aparecer e sai; um arquivo velho de
// uma cópia que fechou sem limpar não atrapalha.
func TestCopiaUnica(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	shown := make(chan struct{}, 1)
	if !SingleInstance(func() { shown <- struct{}{} }) {
		t.Fatal("a primeira cópia deveria seguir")
	}
	if SingleInstance(func() {}) {
		t.Fatal("a segunda cópia deveria sair")
	}
	select {
	case <-shown:
	case <-time.After(2 * time.Second):
		t.Fatal("a primeira cópia não recebeu o pedido para aparecer")
	}
}

func TestCopiaUnicaArquivoVelho(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	// arquivo comum no lugar do canal, como se uma cópia tivesse travado
	if err := writeFile(instanceSocket()); err != nil {
		t.Fatal(err)
	}
	if !SingleInstance(func() {}) {
		t.Fatal("deveria virar a cópia principal")
	}
}

func writeFile(p string) error { return os.WriteFile(p, []byte("velho"), 0o600) }
