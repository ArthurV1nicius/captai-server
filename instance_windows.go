//go:build windows

package main

import (
	"strings"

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

// singleInstance garante uma cópia só do programa com janela. Se já houver
// outra aberta, pede para ela aparecer e devolve false (esta deve sair).
// show é chamado (em outra goroutine) quando outra cópia pede para aparecer.
func singleInstance(show func()) bool {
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
	// m fica aberto até o programa fechar.
	evName, _ := windows.UTF16PtrFromString(instanceEvent)
	ev, err := windows.CreateEvent(nil, 0, 0, evName) // reinício automático
	if err != nil {
		return true
	}
	go func() {
		for {
			if r, _ := windows.WaitForSingleObject(ev, windows.INFINITE); r == windows.WAIT_OBJECT_0 {
				show()
			} else {
				return
			}
		}
	}()
	return true
}

// autostartSupported diz se a opção "Iniciar com o Windows" existe aqui.
func autostartSupported() bool { return true }

// autostartEnabled diz se o programa está para iniciar com o Windows.
func autostartEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(runValue)
	return err == nil
}

// setAutostart liga ou desliga o "Iniciar com o Windows" (só para este
// usuário; não precisa de administrador). O programa abre na bandeja.
func setAutostart(on bool) error {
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
	exe, err := exePath()
	if err != nil {
		return err
	}
	return k.SetStringValue(runValue, `"`+exe+`" --minimizado`)
}

// fixAutostartPath: se o .exe mudou de pasta (ou o "Iniciar com o Windows"
// foi ligado com o nome antigo do programa), atualiza para o caminho atual.
func fixAutostartPath() {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return
	}
	if _, _, err := k.GetStringValue(oldRunValue); err == nil {
		k.DeleteValue(oldRunValue)
		k.Close()
		setAutostart(true)
		return
	}
	v, _, err := k.GetStringValue(runValue)
	k.Close()
	if err != nil {
		return
	}
	if exe, err := exePath(); err == nil && !strings.Contains(strings.ToLower(v), strings.ToLower(exe)) {
		setAutostart(true)
	}
}
