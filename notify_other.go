//go:build !windows

package main

// registerNotificationName só é necessário no Windows.
func registerNotificationName() {}
