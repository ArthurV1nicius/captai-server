//go:build !windows && !linux

package firewall

import (
	"errors"
	"time"
)

// macOS: o programa não confere o firewall.
const PollInterval = time.Minute

func Check(int, []string) Result { return Result{State: Unknown} }

func WatchBlocks(func() int, func(string), func(string, ...any)) {}

func NetworkCategories() ([]string, error) { return nil, nil }

func Fix(int) error { return errors.New("não disponível neste sistema") }

func IsCancelled(error) bool { return false }

func RulesSummary() string { return "" }

func Help(int) (string, string, []string) { return "", "", nil }
