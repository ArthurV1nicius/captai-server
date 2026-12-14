//go:build !windows && !linux

package main

import (
	"errors"
	"time"
)

// macOS: o programa não confere o firewall.
const firewallPollInterval = time.Minute

func checkFirewall(int, []string) fwResult { return fwResult{State: fwUnknown} }

func watchFirewallBlocks(func() int, func(string), func(string, ...any)) {}

func networkCategories() ([]string, error) { return nil, nil }

func fixFirewall(int) error { return errors.New("não disponível neste sistema") }

func isCancelled(error) bool { return false }

func firewallRulesSummary() string { return "" }

func firewallHelp(int) (string, string, []string) { return "", "", nil }
