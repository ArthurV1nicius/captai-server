//go:build linux

package firewall

import (
	"strings"
	"testing"
)

func TestUFWBloqueio(t *testing.T) {
	line := "[UFW BLOCK] IN=wlan0 OUT= MAC=aa:bb SRC=192.168.1.20 DST=192.168.1.11 LEN=60 TOS=0x00 " +
		"PREC=0x00 TTL=64 ID=1 DF PROTO=TCP SPT=50432 DPT=1935 WINDOW=65535 RES=0x00 SYN URGP=0"
	if src, ok := parseUFWBlock(line, 1935); !ok || src != "192.168.1.20" {
		t.Fatalf("não reconheceu: %q %v", src, ok)
	}
	if _, ok := parseUFWBlock(line, 1940); ok {
		t.Error("porta diferente não deveria contar")
	}
	if _, ok := parseUFWBlock(strings.Replace(line, "PROTO=TCP", "PROTO=UDP", 1), 1935); ok {
		t.Error("UDP não deveria contar")
	}
	if _, ok := parseUFWBlock("[UFW ALLOW] SRC=1.2.3.4 PROTO=TCP DPT=1935", 1935); ok {
		t.Error("ALLOW não é bloqueio")
	}
	if !strings.Contains(ufwBlockMessage("192.168.1.20", 1935), "192.168.1.20") {
		t.Error("o aviso deveria trazer o IP do aparelho")
	}
}

func TestUFWLigado(t *testing.T) {
	for conf, want := range map[string]bool{
		"# comentário\nENABLED=yes\nLOGLEVEL=low\n": true,
		"ENABLED=no\n":    false,
		"ENABLED=\"yes\"": true,
		"LOGLEVEL=low\n":  false,
	} {
		if got := ufwConfEnabled(conf); got != want {
			t.Errorf("%q: %v, esperado %v", conf, got, want)
		}
	}
}

func TestFirewalldZonas(t *testing.T) {
	out := "FedoraWorkstation (default)\n  interfaces: wlp2s0\npublic\n  sources: 10.0.0.0/8\n"
	z := parseActiveZones(out)
	if len(z) != 2 || z[0] != "FedoraWorkstation" || z[1] != "public" {
		t.Fatalf("zonas: %v", z)
	}
}

func TestFirewalldPorta(t *testing.T) {
	noServices := func(string) []string { return nil }
	fedora := `FedoraWorkstation (default, active)
  target: default
  interfaces: wlp2s0
  services: dhcpv6-client mdns samba-client ssh
  ports: 1025-65535/udp 1025-65535/tcp
`
	if !firewalldZoneAllows(fedora, 1935, noServices) {
		t.Error("o Fedora libera 1025-65535/tcp")
	}
	public := `public (active)
  target: default
  services: dhcpv6-client ssh
  ports:
`
	if firewalldZoneAllows(public, 1935, noServices) {
		t.Error("a zona public do openSUSE bloqueia a 1935")
	}
	if !firewalldZoneAllows(strings.Replace(public, "ports:", "ports: 1935/tcp", 1), 1935, noServices) {
		t.Error("porta liberada")
	}
	if !firewalldZoneAllows(strings.Replace(public, "target: default", "target: ACCEPT", 1), 1935, noServices) {
		t.Error("zona que aceita tudo")
	}
	withService := strings.Replace(public, "ssh", "ssh rtmp", 1)
	if !firewalldZoneAllows(withService, 1935, func(s string) []string {
		if s == "rtmp" {
			return []string{"1935/tcp"}
		}
		return nil
	}) {
		t.Error("serviço que usa a porta")
	}
	for spec, want := range map[string]bool{
		"1935/tcp": true, "1935/udp": false, "1000-2000/tcp": true, "2000-3000/tcp": false, "lixo": false,
	} {
		if portSpecCovers(spec, 1935) != want {
			t.Errorf("%s: esperado %v", spec, want)
		}
	}
}

func TestComandosDoFirewall(t *testing.T) {
	if c := firewallCommands(lfwUFW, 1940); len(c) != 1 || c[0] != "sudo ufw allow 1940/tcp" {
		t.Errorf("UFW: %v", c)
	}
	if c := firewallCommands(lfwFirewalld, 1935); len(c) != 2 || !strings.Contains(c[0], "--add-port=1935/tcp") {
		t.Errorf("firewalld: %v", c)
	}
	if c := firewallCommands(lfwNone, 1935); c != nil {
		t.Errorf("sem firewall: %v", c)
	}
}
