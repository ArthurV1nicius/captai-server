//go:build !windows

package system

// RegisterNotificationName só é necessário no Windows.
func RegisterNotificationName(string, string, []byte) {}
