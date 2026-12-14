//go:build !windows

package main

import "errors"

func autostartSupported() bool { return false }
func autostartEnabled() bool   { return false }
func setAutostart(bool) error  { return errors.New("só no Windows") }
func fixAutostartPath()        {}
