//go:build !windows

package system

import "fyne.io/fyne/v2"

// BringToFront pede o foco para a janela (no Linux com X11 e no macOS; no
// Wayland o próprio sistema decide, e o Fyne não faz nada).
func BringToFront(w fyne.Window) { w.RequestFocus() }

// IsForeground: fora do Windows a pergunta sempre abre na janelinha própria.
func IsForeground(fyne.Window) bool { return false }
