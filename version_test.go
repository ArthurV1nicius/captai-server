package main

import (
	"context"
	"os"
	"testing"
)

func TestNewerVersion(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"1.1.0", "1.0.0", true},
		{"v1.0.1", "1.0.0", true},
		{"1.10.0", "1.9.9", true},
		{"2.0.0", "1.99.99", true},
		{"1.0.0", "1.0.0", false},
		{"1.0.0", "1.1.0", false},
		{"1.1.0-beta", "1.0.0", true},
		{"", "1.0.0", false},
	}
	for _, c := range cases {
		if got := newerVersion(c.a, c.b); got != c.want {
			t.Errorf("newerVersion(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

// TestLatestReleaseGitHub consulta o GitHub de verdade (só com NET_CHECK=1).
func TestLatestReleaseGitHub(t *testing.T) {
	if os.Getenv("NET_CHECK") == "" {
		t.Skip("defina NET_CHECK=1")
	}
	r, err := latestRelease(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("última versão: %s (%s); nova em relação a 1.0.0? %v", r.Version, r.URL, newerVersion(r.Version, "1.0.0"))
}
