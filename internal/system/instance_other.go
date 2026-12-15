//go:build !windows

package system

import "errors"

func AutostartSupported() bool { return false }
func AutostartEnabled() bool   { return false }
func SetAutostart(bool) error  { return errors.New("só no Windows") }
func FixAutostartPath()        {}
