//go:build !windows

package system

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"
)

// instanceSocket é o canal privado entre as cópias do programa (um "socket"
// local, que só o próprio usuário enxerga).
func instanceSocket() string {
	dir := os.Getenv("XDG_RUNTIME_DIR") // Linux: pasta temporária privada do usuário
	if dir == "" {
		// macOS ($TMPDIR já é por usuário) ou Linux sem XDG_RUNTIME_DIR
		dir = filepath.Join(os.TempDir(), fmt.Sprintf("captai-server-%d", os.Getuid()))
		_ = os.MkdirAll(dir, 0o700)
	}
	return filepath.Join(dir, "captai-server.sock")
}

// SingleInstance garante uma cópia só do programa com janela. Se já houver
// outra aberta, pede para ela aparecer e devolve false (esta deve sair).
// show é chamado (em outra goroutine) quando outra cópia pede para aparecer.
func SingleInstance(show func()) bool {
	path := instanceSocket()
	if c, err := net.DialTimeout("unix", path, time.Second); err == nil {
		_, _ = c.Write([]byte("mostrar\n"))
		c.Close()
		return false
	}
	// ninguém respondeu: sobrou o arquivo de uma cópia que fechou sem limpar
	_ = os.Remove(path)
	ln, err := net.Listen("unix", path)
	if err != nil {
		return true // sem o canal, segue sem cópia única
	}
	_ = os.Chmod(path, 0o600)
	instanceLn = ln
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
			show()
		}
	}()
	return true
}

var instanceLn net.Listener

// ReleaseInstance solta a cópia única (para a versão nova, depois de uma
// atualização, poder abrir enquanto esta termina de fechar).
func ReleaseInstance() {
	if instanceLn != nil {
		instanceLn.Close()
		os.Remove(instanceSocket())
		instanceLn = nil
	}
}
