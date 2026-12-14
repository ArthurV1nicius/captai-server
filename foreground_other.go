//go:build !windows

package main

import "fyne.io/fyne/v2"

// bringToFront pede o foco para a janela (no Linux com X11 e no macOS; no
// Wayland o próprio sistema decide, e o Fyne não faz nada).
func bringToFront(w fyne.Window) { w.RequestFocus() }

// isForeground: fora do Windows a pergunta sempre abre na janelinha própria.
func isForeground(fyne.Window) bool { return false }
