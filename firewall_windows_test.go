//go:build windows

package main

import (
	"os"
	"testing"
)

func TestParseFirewallRule(t *testing.T) {
	exe := `C:\Users\Fulano Silva\Desktop\dist\ServidorRTMP-OBS.exe`
	cases := []struct {
		rule    string
		profile string
		want    bool
		action  string
	}{
		{`v2.10|Action=Allow|Active=TRUE|Dir=In|Protocol=6|Profile=Public|App=c:\users\fulano silva\desktop\dist\servidorrtmp-obs.exe|Name=x|`, "Public", true, "allow"},
		{`v2.10|Action=Allow|Active=TRUE|Dir=In|Protocol=6|Profile=Public|App=c:\users\fulano silva\desktop\dist\servidorrtmp-obs.exe|Name=x|`, "Private", false, "allow"},
		{`v2.10|Action=Block|Active=TRUE|Dir=In|Protocol=6|Profile=Private|App=c:\users\fulano silva\desktop\dist\servidorrtmp-obs.exe|`, "Private", true, "block"},
		{`v2.10|Action=Allow|Active=TRUE|Dir=In|Protocol=17|Profile=Private|App=c:\users\fulano silva\desktop\dist\servidorrtmp-obs.exe|`, "Private", false, "allow"},
		{`v2.10|Action=Allow|Active=TRUE|Dir=In|App=c:\outro\programa.exe|`, "Private", false, "allow"},
		{`v2.30|Action=Allow|Active=TRUE|Dir=In|Protocol=6|LPort=1935|Name=porta rtmp|`, "Private", true, "allow"},
		{`v2.30|Action=Allow|Active=TRUE|Dir=In|Protocol=6|LPort=1000-2000|Profile=Private|Profile=Public|`, "Public", true, "allow"},
		{`v2.30|Action=Allow|Active=TRUE|Dir=In|Protocol=6|LPort=80|`, "Private", false, "allow"},
	}
	for i, c := range cases {
		r, ok := parseFirewallRule(c.rule)
		if !ok {
			t.Fatalf("caso %d: regra não lida", i)
		}
		if r.action != c.action {
			t.Errorf("caso %d: ação %q", i, r.action)
		}
		if got := r.appliesTo(exe, 1935, c.profile); got != c.want {
			t.Errorf("caso %d: appliesTo = %v, queria %v", i, got, c.want)
		}
	}
	if _, ok := parseFirewallRule(`v2.10|Action=Allow|Active=FALSE|Dir=In|App=x|`); ok {
		t.Error("regra desativada não deveria contar")
	}
	if _, ok := parseFirewallRule(`v2.10|Action=Allow|Active=TRUE|Dir=Out|App=x|`); ok {
		t.Error("regra de saída não deveria contar")
	}
}

// TestFirewallNestePC mostra o resultado real para o .exe da pasta dist.
// Só roda com FW_CHECK=1 (depende do PC).
func TestFirewallNestePC(t *testing.T) {
	if os.Getenv("FW_CHECK") == "" {
		t.Skip("defina FW_CHECK=1")
	}
	exe, _ := os.Getwd()
	exe += `\dist\ServidorRTMP-OBS.exe`
	cats, err := activeNetworkCategories()
	t.Logf("redes: %v (erro: %v)", cats, err)
	r := checkFirewallFor(exe, 1935, cats)
	t.Logf("dist: estado=%d pública=%v regra=%v msg=%q", r.State, r.PublicNetwork, r.HasRule, r.message())
	r = checkFirewallFor(`C:\nao\existe.exe`, 1935, cats)
	t.Logf("exe sem regra: estado=%d regra=%v msg=%q", r.State, r.HasRule, r.message())
}
