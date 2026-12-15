//go:build windows

package system

import (
	"syscall"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
)

var (
	user32                       = syscall.NewLazyDLL("user32.dll")
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procAttachThreadInput        = user32.NewProc("AttachThreadInput")
	procSetWindowPos             = user32.NewProc("SetWindowPos")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procBringWindowToTop         = user32.NewProc("BringWindowToTop")
	procShowWindow               = user32.NewProc("ShowWindow")
	procIsIconic                 = user32.NewProc("IsIconic")
	procGetCurrentThreadId       = kernel32.NewProc("GetCurrentThreadId")
)

const (
	swShow        = 5
	swRestore     = 9
	swpNoSize     = 0x0001
	swpNoMove     = 0x0002
	swpShowWindow = 0x0040
)

var (
	hwndTopmost   = ^uintptr(0)     // HWND_TOPMOST (-1)
	hwndNoTopmost = ^uintptr(0) - 1 // HWND_NOTOPMOST (-2)
)

// BringToFront traz a janela para a frente de todas as outras (o Windows às
// vezes deixa um programa recém-aberto atrás do Explorer). Deve rodar na
// thread da janela (dentro de fyne.Do).
func BringToFront(w fyne.Window) {
	nw, ok := w.(driver.NativeWindow)
	if !ok {
		return
	}
	nw.RunNative(func(ctx any) {
		c, ok := ctx.(driver.WindowsWindowContext)
		if !ok || c.HWND == 0 {
			return
		}
		hwnd := c.HWND

		// Liga a fila de entrada desta thread à da janela que está na frente,
		// para o Windows aceitar o SetForegroundWindow.
		fg, _, _ := procGetForegroundWindow.Call()
		cur, _, _ := procGetCurrentThreadId.Call()
		var fgThread uintptr
		if fg != 0 && fg != hwnd {
			fgThread, _, _ = procGetWindowThreadProcessId.Call(fg, 0)
			if fgThread != 0 && fgThread != cur {
				procAttachThreadInput.Call(cur, fgThread, 1)
				defer procAttachThreadInput.Call(cur, fgThread, 0)
			}
		}

		if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
			procShowWindow.Call(hwnd, swRestore)
		} else {
			procShowWindow.Call(hwnd, swShow)
		}
		// "Sempre visível" por um instante e depois normal: sobe a janela
		// acima das outras sem deixá-la presa no topo.
		procSetWindowPos.Call(hwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpShowWindow)
		procSetWindowPos.Call(hwnd, hwndNoTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpShowWindow)
		procBringWindowToTop.Call(hwnd)
		procSetForegroundWindow.Call(hwnd)
	})
}

// IsForeground diz se a janela é a que está em primeiro plano (a janela
// ativa, não minimizada). Deve rodar na thread da janela (dentro de fyne.Do).
func IsForeground(w fyne.Window) bool {
	nw, ok := w.(driver.NativeWindow)
	if !ok {
		return false
	}
	front := false
	nw.RunNative(func(ctx any) {
		c, ok := ctx.(driver.WindowsWindowContext)
		if !ok || c.HWND == 0 {
			return
		}
		fg, _, _ := procGetForegroundWindow.Call()
		iconic, _, _ := procIsIconic.Call(c.HWND)
		front = fg == c.HWND && iconic == 0
	})
	return front
}
