//go:build !windows

package main

import "fyne.io/fyne/v2"

// bringToFront: no Linux o gerenciador de janelas já abre o programa na frente.
func bringToFront(fyne.Window) {}

// isForeground: fora do Windows a pergunta sempre abre na janelinha própria.
func isForeground(fyne.Window) bool { return false }
