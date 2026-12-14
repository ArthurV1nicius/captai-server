//go:build linux

package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Firewall no Linux. Cada distribuição usa um:
//   - UFW (CachyOS, Ubuntu, Mint, Pop!_OS, Manjaro): sem senha não dá para ler
//     as regras, mas ele anota cada conexão bloqueada no registro do sistema
//     ("[UFW BLOCK] ... DPT=1935"). O aviso aparece quando um aparelho é
//     bloqueado (watchFirewallBlocks).
//   - firewalld (Fedora, openSUSE, CentOS): não anota bloqueios por padrão,
//     mas responde sem senha quais portas libera. O aviso aparece só se a
//     porta estiver de fato bloqueada (checkFirewall).
//   - nftables/iptables direto, ou nenhum (Arch, Debian): nada aparece.

// firewallPollInterval: o firewall-cmd é lento (Python); não precisa de pressa.
const firewallPollInterval = 10 * time.Second

type linuxFirewall int

const (
	lfwNone linuxFirewall = iota
	lfwUFW
	lfwFirewalld
	lfwNft
)

func (f linuxFirewall) String() string {
	return [...]string{"nenhum", "UFW", "firewalld", "nftables/iptables"}[f]
}

// run roda um comando e devolve a saída (sem erro se ele não existir: "").
func runCmd(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).Output()
	return string(out), err
}

func detectLinuxFirewall() linuxFirewall {
	if out, err := runCmd("firewall-cmd", "--state"); err == nil && strings.TrimSpace(out) == "running" {
		return lfwFirewalld
	}
	if ufwEnabled() {
		return lfwUFW
	}
	for _, s := range []string{"nftables", "iptables"} {
		if out, _ := runCmd("systemctl", "is-active", s); strings.TrimSpace(out) == "active" {
			return lfwNft
		}
	}
	return lfwNone
}

// ufwEnabled: ENABLED=yes em /etc/ufw/ufw.conf (o arquivo pode ser lido sem
// senha) e o serviço ativo, quando dá para perguntar ao systemd.
func ufwEnabled() bool {
	b, err := os.ReadFile("/etc/ufw/ufw.conf")
	if err != nil || !ufwConfEnabled(string(b)) {
		return false
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return true
	}
	out, _ := runCmd("systemctl", "is-active", "ufw")
	return strings.TrimSpace(out) == "active"
}

func ufwConfEnabled(conf string) bool {
	for _, l := range strings.Split(conf, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "ENABLED=") {
			v := strings.Trim(strings.TrimPrefix(l, "ENABLED="), `"' `)
			return strings.EqualFold(v, "yes")
		}
	}
	return false
}

// checkFirewall: só o firewalld dá para conferir sem senha.
func checkFirewall(port int, _ []string) fwResult {
	if detectLinuxFirewall() != lfwFirewalld {
		return fwResult{State: fwUnknown}
	}
	zones := firewalldActiveZones()
	if len(zones) == 0 {
		return fwResult{State: fwUnknown}
	}
	for _, z := range zones {
		info, err := runCmd("firewall-cmd", "--zone="+z, "--list-all")
		if err != nil {
			return fwResult{State: fwUnknown}
		}
		if firewalldZoneAllows(info, port, firewalldServicePorts) {
			return fwResult{State: fwOK} // pelo menos uma rede deixa passar: não avisa à toa
		}
	}
	return fwResult{State: fwBlocked, Msg: fmt.Sprintf(
		"O firewall do sistema (firewalld) está bloqueando a porta %d: os aparelhos não vão conseguir conectar.", port)}
}

// firewalldActiveZones: as zonas em uso (ou a padrão, se nenhuma estiver ativa).
func firewalldActiveZones() []string {
	out, _ := runCmd("firewall-cmd", "--get-active-zones")
	zones := parseActiveZones(out)
	if len(zones) == 0 {
		if z, err := runCmd("firewall-cmd", "--get-default-zone"); err == nil && strings.TrimSpace(z) != "" {
			zones = []string{strings.TrimSpace(z)}
		}
	}
	return zones
}

// parseActiveZones lê a saída de "firewall-cmd --get-active-zones": o nome da
// zona no começo da linha e os detalhes (interfaces, sources) recuados.
func parseActiveZones(out string) []string {
	var zones []string
	for _, l := range strings.Split(out, "\n") {
		if l == "" || l[0] == ' ' || l[0] == '\t' {
			continue
		}
		if f := strings.Fields(l); len(f) > 0 {
			zones = append(zones, f[0])
		}
	}
	return zones
}

func firewalldServicePorts(service string) []string {
	out, err := runCmd("firewall-cmd", "--info-service="+service)
	if err != nil {
		return nil
	}
	return listField(out, "ports")
}

// listField devolve os itens de uma linha "  nome: a b c" de firewall-cmd.
func listField(out, name string) []string {
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, name+":") {
			return strings.Fields(strings.TrimPrefix(l, name+":"))
		}
	}
	return nil
}

// firewalldZoneAllows diz se a zona (saída de --list-all) deixa entrar
// conexões TCP na porta: zona que aceita tudo, porta liberada (inclusive em
// faixa, ex.: 1025-65535/tcp do Fedora) ou um serviço que usa a porta.
func firewalldZoneAllows(listAll string, port int, servicePorts func(string) []string) bool {
	if t := listField(listAll, "target"); len(t) > 0 && strings.EqualFold(t[0], "ACCEPT") {
		return true
	}
	for _, p := range listField(listAll, "ports") {
		if portSpecCovers(p, port) {
			return true
		}
	}
	for _, s := range listField(listAll, "services") {
		for _, p := range servicePorts(s) {
			if portSpecCovers(p, port) {
				return true
			}
		}
	}
	return false
}

// portSpecCovers: "1935/tcp" ou "1025-65535/tcp" cobre a porta TCP?
func portSpecCovers(spec string, port int) bool {
	ports, proto, ok := strings.Cut(spec, "/")
	if !ok || !strings.EqualFold(proto, "tcp") {
		return false
	}
	lo, hi, isRange := strings.Cut(ports, "-")
	a, err := strconv.Atoi(lo)
	if err != nil {
		return false
	}
	b := a
	if isRange {
		if b, err = strconv.Atoi(hi); err != nil {
			return false
		}
	}
	return port >= a && port <= b
}

// watchFirewallBlocks acompanha o registro do sistema e chama onBlock com o
// aviso (que traz o IP do aparelho) quando o UFW bloquear uma conexão na
// porta do programa.
// log anota no Registro do programa o que acontecer.
func watchFirewallBlocks(port func() int, onBlock func(src string), log func(string, ...any)) {
	warned := false
	for {
		if detectLinuxFirewall() != lfwUFW {
			time.Sleep(30 * time.Second)
			continue
		}
		err := followUFWBlocks(port, onBlock)
		if !warned {
			warned = true
			log("Firewall: UFW ligado, mas o registro do sistema não pôde ser acompanhado (%v); "+
				"o aviso de aparelho bloqueado não vai aparecer. Quem está no grupo wheel ou adm consegue ler o registro.", err)
		}
		time.Sleep(time.Minute)
	}
}

// followUFWBlocks lê as mensagens novas do kernel (journalctl -k -f) até o
// journalctl parar; devolve o motivo.
func followUFWBlocks(port func() int, onBlock func(string)) error {
	cmd := exec.Command("journalctl", "-k", "-f", "-n", "0", "-o", "cat")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		p := port()
		if src, ok := parseUFWBlock(sc.Text(), p); ok {
			onBlock(ufwBlockMessage(src, p))
		}
	}
	err = cmd.Wait()
	if msg := strings.TrimSpace(stderr.String()); msg != "" {
		return errors.New(firstLine(msg))
	}
	if err == nil {
		err = errors.New("o journalctl parou")
	}
	return err
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(s, "\n")
	return l
}

// parseUFWBlock reconhece a linha que o UFW escreve ao bloquear, ex.:
// "[UFW BLOCK] IN=wlan0 OUT= ... SRC=192.168.1.20 DST=192.168.1.11 ... PROTO=TCP SPT=50432 DPT=1935 ..."
func parseUFWBlock(line string, port int) (src string, ok bool) {
	if !strings.Contains(line, "UFW BLOCK") {
		return "", false
	}
	fields := map[string]string{}
	for _, f := range strings.Fields(line) {
		if k, v, ok := strings.Cut(f, "="); ok {
			fields[k] = v
		}
	}
	if fields["PROTO"] != "TCP" || fields["DPT"] != strconv.Itoa(port) || fields["SRC"] == "" {
		return "", false
	}
	return fields["SRC"], true
}

// ufwBlockMessage é o aviso quando o UFW bloqueia um aparelho.
func ufwBlockMessage(src string, port int) string {
	return fmt.Sprintf("O aparelho %s tentou conectar e foi bloqueado pelo firewall do sistema (UFW). Libere a porta %d.", src, port)
}

// firewallCommands são os comandos que liberam a porta no firewall em uso
// (para o tutorial; vazio se não houver o que fazer).
func firewallCommands(fw linuxFirewall, port int) []string {
	switch fw {
	case lfwUFW:
		return []string{fmt.Sprintf("sudo ufw allow %d/tcp", port)}
	case lfwFirewalld:
		return []string{
			fmt.Sprintf("sudo firewall-cmd --permanent --add-port=%d/tcp", port),
			"sudo firewall-cmd --reload",
		}
	}
	return nil
}

// fixFirewall libera a porta no firewall em uso, pedindo a senha numa janela
// do próprio sistema (pkexec). Espera a pessoa responder.
func fixFirewall(port int) error {
	var args []string
	switch detectLinuxFirewall() {
	case lfwUFW:
		args = []string{"ufw", "allow", fmt.Sprintf("%d/tcp", port)}
	case lfwFirewalld:
		args = []string{"sh", "-c", fmt.Sprintf(
			"firewall-cmd --permanent --add-port=%d/tcp && firewall-cmd --reload", port)}
	default:
		return errors.New("não foi encontrado um firewall que o programa saiba liberar")
	}
	if _, err := exec.LookPath("pkexec"); err != nil {
		return errors.New("o pkexec não está instalado: use o comando do botão \"Como liberar à mão\" no terminal")
	}
	out, err := exec.Command("pkexec", args...).CombinedOutput()
	if err != nil && !isCancelled(err) {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return fmt.Errorf("%w: %s", err, firstLine(msg))
		}
	}
	return err
}

// isCancelled: o pkexec sai com 126 quando a pessoa fecha a janela da senha
// e 127 quando a senha não é aceita.
func isCancelled(err error) bool {
	var ee *exec.ExitError
	return errors.As(err, &ee) && (ee.ExitCode() == 126 || ee.ExitCode() == 127)
}

func networkCategories() ([]string, error) { return nil, nil }

// firewallRulesSummary diz qual firewall está em uso (para o Registro).
func firewallRulesSummary() string { return "em uso: " + detectLinuxFirewall().String() }

// firewallHelp é o tutorial do botão "Como liberar à mão".
func firewallHelp(port int) (title, text string, commands []string) {
	fw := detectLinuxFirewall()
	cmds := firewallCommands(fw, port)
	switch fw {
	case lfwUFW, lfwFirewalld:
		after := "Depois de liberar, o aviso some sozinho."
		if fw == lfwUFW {
			// sem senha não dá para ler as regras do UFW
			after = "O programa não consegue ver as regras do UFW: depois de liberar no terminal, feche o aviso no **X**."
		}
		return "Firewall do sistema (" + fw.String() + ")",
			fmt.Sprintf("O firewall **%s** está ligado. Para os aparelhos conseguirem conectar, "+
				"libere a porta **%d** (TCP). O botão **Liberar** faz isso pedindo a sua senha; "+
				"para fazer à mão, rode no terminal:\n\n%s", fw, port, after), cmds
	case lfwNft:
		return "Firewall do sistema (nftables/iptables)",
			fmt.Sprintf("O firewall está configurado direto no nftables/iptables. Libere a porta **%d** "+
				"(TCP) na regra de entrada (input), por exemplo com `tcp dport %d accept` no "+
				"/etc/nftables.conf, e recarregue o firewall.", port, port), nil
	}
	return "Firewall do sistema", "Não foi encontrado nenhum firewall ligado neste computador.", nil
}
