//go:build !windows

package main

import "fyne.io/fyne/v2"

// bringToFront: no Linux o gerenciador de janelas já abre o programa na frente.
func bringToFront(fyne.Window) {}
