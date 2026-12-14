//go:build !windows

package main

import "errors"

// singleInstance: fora do Windows não há controle de cópia única (a segunda
// cópia avisa que a porta está ocupada).
func singleInstance(func()) bool { return true }

func autostartSupported() bool { return false }
func autostartEnabled() bool   { return false }
func setAutostart(bool) error  { return errors.New("só no Windows") }
func fixAutostartPath()        {}
