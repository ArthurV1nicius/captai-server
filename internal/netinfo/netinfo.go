// Package netinfo descobre os IPs de rede local do PC.
package netinfo

import (
	"net"
	"sort"
	"strings"
)

// Palavras no nome do adaptador que indicam adaptador virtual ou VPN.
var skipNames = []string{
	"virtual", "vmware", "vbox", "virtualbox", "vethernet", "hyper-v", "docker",
	"wsl", "tailscale", "zerotier", "vpn", "tap", "tun", "hamachi", "radmin",
	"wireguard", "wg", "bluetooth", "loopback", "pseudo", "teredo", "isatap",
	"npcap", "br-", "veth", "virbr", "lxc", "lxd", "utun", "nordlynx", "proton",
}

// Prefixos de MAC de máquinas virtuais.
var skipMACs = []string{"00:05:69", "00:0c:29", "00:1c:14", "00:50:56", "08:00:27", "00:15:5d", "00:16:3e", "02:42"}

var privateNets = func() []*net.IPNet {
	var out []*net.IPNet
	for _, c := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"} {
		_, n, _ := net.ParseCIDR(c)
		out = append(out, n)
	}
	return out
}()

func isPrivate(ip net.IP) bool {
	for _, n := range privateNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func skipIface(ifc net.Interface) bool {
	name := strings.ToLower(ifc.Name)
	for _, s := range skipNames {
		if strings.Contains(name, s) {
			return true
		}
	}
	mac := strings.ToLower(ifc.HardwareAddr.String())
	for _, p := range skipMACs {
		if strings.HasPrefix(mac, p) {
			return true
		}
	}
	return false
}

// LocalIPs devolve os IPv4 de rede local, ignorando loopback, adaptadores
// virtuais e VPN. Se não sobrar nenhum, devolve qualquer IPv4 não-loopback.
func LocalIPs() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var good, fallback []string
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipn.IP.To4()
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			fallback = append(fallback, ip.String())
			if isPrivate(ip) && !skipIface(ifc) && ifc.Flags&net.FlagPointToPoint == 0 {
				good = append(good, ip.String())
			}
		}
	}
	if len(good) == 0 {
		good = fallback
	}
	sort.Strings(good)
	return good
}
