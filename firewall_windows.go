//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const fwPolicyKey = `SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters\FirewallPolicy`

// fwProfiles liga a categoria de rede do Windows ao perfil do Firewall.
var fwProfiles = map[string]struct{ key, rule, netsh string }{
	"Public":              {"PublicProfile", "Public", "public"},
	"Private":             {"StandardProfile", "Private", "private"},
	"DomainAuthenticated": {"DomainProfile", "Domain", "domain"},
}

// firewallPollInterval: as regras são lidas direto do Registro, é rápido.
const firewallPollInterval = 2 * time.Second

// watchFirewallBlocks: no Windows o aviso vem das regras (checkFirewall).
func watchFirewallBlocks(func() int, func(string), func(string, ...any)) {}

// firewallHelp: no Windows o tutorial é o de showFirewallHelpWindows.
func firewallHelp(int) (string, string, []string) { return "", "", nil }

// checkFirewall lê (sem precisar de administrador) as regras do Firewall do
// Windows e diz se os aparelhos conseguem chegar ao programa na porta dada,
// nas redes em que o PC está conectado agora.
// checkFirewall confere as regras para o .exe em execução. cats são as
// categorias das redes conectadas (networkCategories, que é mais lenta e por
// isso é lida bem menos vezes).
func checkFirewall(port int, cats []string) fwResult {
	exe, err := exePath()
	if err != nil {
		return fwResult{State: fwUnknown}
	}
	return checkFirewallFor(exe, port, cats)
}

// networkCategories devolve o tipo (Public, Private, DomainAuthenticated) de
// cada rede conectada. Demora alguns segundos (usa o PowerShell).
func networkCategories() ([]string, error) { return activeNetworkCategories() }

func checkFirewallFor(exe string, port int, cats []string) fwResult {
	if len(cats) == 0 {
		return fwResult{State: fwUnknown}
	}
	rules, err := readFirewallRules()
	if err != nil {
		return fwResult{State: fwUnknown}
	}

	res := fwResult{State: fwOK}
	for _, r := range rules {
		if r.app != "" && strings.EqualFold(filepath.Clean(r.app), filepath.Clean(exe)) {
			res.HasRule = true
			break
		}
	}
	for _, cat := range cats {
		p, ok := fwProfiles[cat]
		if !ok {
			continue
		}
		if cat == "Public" {
			res.PublicNetwork = true
		}
		if !firewallOn(p.key) {
			continue
		}
		allowed, blocked := false, false
		for _, r := range rules {
			if !r.appliesTo(exe, port, p.rule) {
				continue
			}
			switch r.action {
			case "block":
				blocked = true
			case "allow":
				allowed = true
			}
		}
		// No Firewall do Windows o bloqueio vence a liberação.
		switch {
		case blocked:
			res.State = fwBlocked
		case !allowed && !defaultAllowsInbound(p.key) && res.State != fwBlocked:
			res.State = fwNotAllowed
		}
	}
	return res
}

// fixFirewall pede permissão de administrador (a tela do "Deseja permitir…")
// e troca as regras do programa por uma liberação nas redes atuais e na
// privada. Volta logo; a mudança vale quando a pessoa aceita.
func fixFirewall(int) error {
	exe, err := exePath()
	if err != nil {
		return err
	}
	profiles := map[string]bool{"private": true}
	if cats, err := activeNetworkCategories(); err == nil {
		for _, c := range cats {
			if p, ok := fwProfiles[c]; ok {
				profiles[p.netsh] = true
			}
		}
	}
	var list []string
	for _, n := range []string{"private", "public", "domain"} {
		if profiles[n] {
			list = append(list, n)
		}
	}
	args := fmt.Sprintf(`/c netsh advfirewall firewall delete rule name=all dir=in program="%s" & `+
		`netsh advfirewall firewall add rule name="CaptaíServer" dir=in action=allow protocol=TCP `+
		`program="%s" enable=yes profile=%s`, exe, exe, strings.Join(list, ","))
	return windows.ShellExecute(0, windows.StringToUTF16Ptr("runas"), windows.StringToUTF16Ptr("cmd.exe"),
		windows.StringToUTF16Ptr(args), nil, windows.SW_HIDE)
}

// activeNetworkCategories devolve a categoria (Public, Private,
// DomainAuthenticated) de cada rede conectada agora.
func activeNetworkCategories() ([]string, error) {
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		"Get-NetConnectionProfile | ForEach-Object { $_.NetworkCategory.ToString() } | ConvertTo-Json -Compress")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	s := strings.TrimSpace(string(out))
	if s == "" {
		return nil, nil
	}
	var many []string
	if json.Unmarshal([]byte(s), &many) == nil {
		return many, nil
	}
	var one string
	if err := json.Unmarshal([]byte(s), &one); err != nil {
		return nil, err
	}
	return []string{one}, nil
}

// firewallOn diz se o Firewall está ligado no perfil (a política de grupo,
// se houver, vale mais que a configuração local).
func firewallOn(profileKey string) bool {
	if v, ok := policyDWORD(profileKey, "EnableFirewall"); ok {
		return v != 0
	}
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, fwPolicyKey+`\`+profileKey, registry.QUERY_VALUE)
	if err != nil {
		return true
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("EnableFirewall")
	return err != nil || v != 0
}

// defaultAllowsInbound: o padrão do Windows é bloquear conexões de entrada
// sem regra; alguns PCs mudam isso.
func defaultAllowsInbound(profileKey string) bool {
	if v, ok := policyDWORD(profileKey, "DefaultInboundAction"); ok {
		return v == 0
	}
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, fwPolicyKey+`\`+profileKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("DefaultInboundAction")
	return err == nil && v == 0
}

func policyDWORD(profileKey, name string) (uint64, bool) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE,
		`SOFTWARE\Policies\Microsoft\WindowsFirewall\`+profileKey, registry.QUERY_VALUE)
	if err != nil {
		return 0, false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue(name)
	return v, err == nil
}

// fwRule é uma regra de entrada do Firewall, como o Windows guarda no
// registro: "v2.30|Action=Allow|Active=TRUE|Dir=In|Protocol=6|Profile=Private|App=C:\...|".
type fwRule struct {
	name     string
	active   bool
	in       bool
	action   string // allow / block
	protocol string // "" = qualquer
	profiles []string
	app      string
	ports    string
}

func readFirewallRules() ([]fwRule, error) { return readRules(false) }

// readRules lê as regras; all=true inclui as desativadas e as de saída.
func readRules(all bool) ([]fwRule, error) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, fwPolicyKey+`\FirewallRules`, registry.QUERY_VALUE)
	if err != nil {
		return nil, err
	}
	defer k.Close()
	names, err := k.ReadValueNames(-1)
	if err != nil {
		return nil, err
	}
	var rules []fwRule
	for _, n := range names {
		v, _, err := k.GetStringValue(n)
		if err != nil {
			continue
		}
		if r, ok := parseFirewallRule(v); ok || all {
			rules = append(rules, r)
		}
	}
	return rules, nil
}

// parseFirewallRule lê uma regra ativa de entrada; ok=false para as outras.
func parseFirewallRule(v string) (fwRule, bool) {
	var r fwRule
	for _, f := range strings.Split(v, "|") {
		key, val, ok := strings.Cut(f, "=")
		if !ok {
			continue
		}
		switch strings.ToLower(key) {
		case "action":
			r.action = strings.ToLower(val)
		case "active":
			r.active = strings.EqualFold(val, "TRUE")
		case "dir":
			r.in = strings.EqualFold(val, "In")
		case "name":
			r.name = val
		case "protocol":
			r.protocol = val
		case "profile":
			r.profiles = append(r.profiles, val)
		case "app":
			r.app = expandEnv(val)
		case "lport":
			if r.ports != "" {
				r.ports += ","
			}
			r.ports += val
		}
	}
	return r, r.active && r.in && (r.action == "allow" || r.action == "block")
}

// appliesTo diz se a regra vale para o programa (ou para a porta dele) no
// perfil dado.
func (r fwRule) appliesTo(exe string, port int, profile string) bool {
	if r.protocol != "" && r.protocol != "6" {
		return false
	}
	if len(r.profiles) > 0 {
		found := false
		for _, p := range r.profiles {
			if strings.EqualFold(p, profile) {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	switch {
	case r.app != "":
		if !strings.EqualFold(filepath.Clean(r.app), filepath.Clean(exe)) {
			return false
		}
		return r.ports == "" || portIn(r.ports, port)
	default:
		// regra sem programa: só conta se citar a porta (ex.: alguém liberou a 1935)
		return r.ports != "" && portIn(r.ports, port)
	}
}

func portIn(list string, port int) bool {
	for _, p := range strings.Split(list, ",") {
		p = strings.TrimSpace(p)
		if lo, hi, ok := strings.Cut(p, "-"); ok {
			a, e1 := strconv.Atoi(lo)
			b, e2 := strconv.Atoi(hi)
			if e1 == nil && e2 == nil && port >= a && port <= b {
				return true
			}
			continue
		}
		if n, err := strconv.Atoi(p); err == nil && n == port {
			return true
		}
	}
	return false
}

// expandEnv troca %VARIAVEL% pelo valor (as regras às vezes usam %ProgramFiles%).
func expandEnv(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	if v, err := registry.ExpandString(s); err == nil {
		return v
	}
	return s
}

// isCancelled: a pessoa clicou em "Não" na permissão de administrador.
func isCancelled(err error) bool { return errors.Is(err, windows.ERROR_CANCELLED) }

// firewallRulesSummary descreve as regras de entrada do .exe em execução
// (para o Registro), ex.: "block Public TCP (nome)".
func firewallRulesSummary() string {
	exe, err := exePath()
	if err != nil {
		return ""
	}
	rules, err := readRules(true)
	if err != nil {
		return "erro ao ler: " + err.Error()
	}
	var parts []string
	for _, r := range rules {
		if r.app == "" || !strings.EqualFold(filepath.Clean(r.app), filepath.Clean(exe)) {
			continue
		}
		proto := map[string]string{"": "qualquer", "6": "TCP", "17": "UDP"}[r.protocol]
		if proto == "" {
			proto = r.protocol
		}
		prof := strings.Join(r.profiles, "+")
		if prof == "" {
			prof = "todas"
		}
		state := ""
		if !r.active {
			state = " desativada"
		}
		dir := "entrada"
		if !r.in {
			dir = "saída"
		}
		parts = append(parts, fmt.Sprintf("%s %s %s %s%s (%s)", r.action, dir, prof, proto, state, r.name))
	}
	if len(parts) == 0 {
		return "nenhuma"
	}
	sort.Strings(parts)
	return strings.Join(parts, "; ")
}
