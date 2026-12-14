//go:build !windows

package main

import "errors"

// checkFirewall: fora do Windows o programa não confere o firewall.
func checkFirewall(int) fwResult { return fwResult{State: fwUnknown} }

func fixFirewall() error { return errors.New("só no Windows") }

func isCancelled(error) bool { return false }
