//go:build !windows

package main

import "errors"

// checkFirewall: fora do Windows o programa não confere o firewall.
func checkFirewall(int, []string) fwResult { return fwResult{State: fwUnknown} }

func networkCategories() ([]string, error) { return nil, nil }

func fixFirewall() error { return errors.New("só no Windows") }

func isCancelled(error) bool { return false }

func firewallRulesSummary() string { return "" }
