//go:build windows

package system

import (
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	instanceMutex = `Local\CaptaiServer`
	instanceEvent = `Local\CaptaiServer-mostrar`
	runKey        = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValue      = "CaptaiServer"
	oldRunValue   = "ServidorRTMP-OBS" // nome antigo do programa
)

// SingleInstance garante uma cópia só do programa com janela. Se já houver
// outra aberta, pede para ela aparecer e devolve false (esta deve sair).
// show é chamado (em outra goroutine) quando outra cópia pede para aparecer.
func SingleInstance(show func()) bool {
	name, _ := windows.UTF16PtrFromString(instanceMutex)
	m, err := windows.CreateMutex(nil, false, name)
	if err == windows.ERROR_ALREADY_EXISTS {
		evName, _ := windows.UTF16PtrFromString(instanceEvent)
		if ev, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, evName); err == nil {
			windows.SetEvent(ev)
			windows.CloseHandle(ev)
		}
		if m != 0 {
			windows.CloseHandle(m)
		}
		return false
	}
	instanceMu = m
	evName, _ := windows.UTF16PtrFromString(instanceEvent)
	ev, err := windows.CreateEvent(nil, 0, 0, evName) // reinício automático
	if err != nil {
		return true
	}
	instanceEv = ev
	go func() {
		for {
			r, _ := windows.WaitForSingleObject(ev, windows.INFINITE)
			if r != windows.WAIT_OBJECT_0 || instanceReleased.Load() {
				windows.CloseHandle(ev)
				return
			}
			show()
		}
	}()
	return true
}

var (
	instanceMu       windows.Handle
	instanceEv       windows.Handle
	instanceReleased atomic.Bool
)

// ReleaseInstance solta a cópia única (para a versão nova, depois de uma
// atualização, poder abrir enquanto esta termina de fechar).
func ReleaseInstance() {
	if instanceEv != 0 {
		instanceReleased.Store(true)
		windows.SetEvent(instanceEv) // acorda a espera, que fecha o evento
		instanceEv = 0
		time.Sleep(100 * time.Millisecond)
	}
	if instanceMu != 0 {
		windows.CloseHandle(instanceMu)
		instanceMu = 0
	}
}

func AutostartSupported() bool { return true }

// AutostartEnabled diz se o programa está para iniciar com o Windows.
func AutostartEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(runValue)
	return err == nil
}

// SetAutostart liga ou desliga o "Iniciar com o Windows" (só para este
// usuário; não precisa de administrador). O programa abre na bandeja.
func SetAutostart(on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		err := k.DeleteValue(runValue)
		if err == registry.ErrNotExist {
			return nil
		}
		return err
	}
	exe, err := ExePath()
	if err != nil {
		return err
	}
	return k.SetStringValue(runValue, `"`+exe+`" --minimizado`)
}

// FixAutostartPath: se o .exe mudou de pasta (ou o "Iniciar com o Windows"
// foi ligado com o nome antigo do programa), atualiza para o caminho atual.
func FixAutostartPath() {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return
	}
	if _, _, err := k.GetStringValue(oldRunValue); err == nil {
		k.DeleteValue(oldRunValue)
		k.Close()
		SetAutostart(true)
		return
	}
	v, _, err := k.GetStringValue(runValue)
	k.Close()
	if err != nil {
		return
	}
	if exe, err := ExePath(); err == nil && !strings.Contains(strings.ToLower(v), strings.ToLower(exe)) {
		SetAutostart(true)
	}
}
