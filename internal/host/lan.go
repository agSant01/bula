package host

import (
	"errors"
	"net"
	"slices"

	"github.com/gsantiago/bulla/internal/config"
)

// ProbeLAN reports whether this Wi-Fi can carry a P2P or LAN share, without
// starting one.
func ProbeLAN(netcfg config.Network) error {
	if netcfg.Interface != "" {
		if interfaceIP(netcfg.Interface) == "" {
			return errors.New("that interface is not up")
		}
		return nil
	}
	if len(NetworkInterfaces()) == 0 {
		return errors.New("no local network was found")
	}
	return nil
}

const loopbackIP = "127.0.0.1"

// NIC is one private IPv4 address on a live broadcast interface.
type NIC struct {
	Name string `json:"name"`
	IP   string `json:"ip"`
}

// NetworkInterfaces lists addresses the person can bind, oldest-name first.
func NetworkInterfaces() []NIC {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []NIC
	for _, iface := range ifaces {
		if ip := interfaceIPv4(iface); ip != "" {
			out = append(out, NIC{Name: iface.Name, IP: ip})
		}
	}
	return out
}

func interfaceIPv4(iface net.Interface) string {
	if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagBroadcast == 0 {
		return ""
	}
	addrs, err := iface.Addrs()
	if err != nil {
		return ""
	}
	for _, addr := range addrs {
		ipnet, ok := addr.(*net.IPNet)
		if !ok || ipnet.IP.To4() == nil || !ipnet.IP.IsPrivate() {
			continue
		}
		return ipnet.IP.String()
	}
	return ""
}

func interfaceIP(name string) string {
	if name == "" {
		return ""
	}
	iface, err := net.InterfaceByName(name)
	if err != nil {
		return ""
	}
	return interfaceIPv4(*iface)
}

// originIP picks the address the browser origin binds. A tunnel dials the
// origin from this machine, so only a tunnel-less share is opened to the LAN.
func originIP(localOnly bool, netcfg config.Network) string {
	if !localOnly {
		return loopbackIP
	}
	if ip := interfaceIP(netcfg.Interface); ip != "" {
		return ip
	}
	return pickLAN(lanCandidates(), outboundIP())
}

// pickLAN prefers the default-route address, then the first candidate.
// A VPN can own the default route, so outbound counts only if it is a candidate.
func pickLAN(candidates []string, outbound string) string {
	if slices.Contains(candidates, outbound) {
		return outbound
	}
	if len(candidates) > 0 {
		return candidates[0]
	}
	return loopbackIP
}

// lanCandidates lists private IPv4 addresses on live broadcast interfaces,
// which leaves out loopback and point-to-point VPN links.
func lanCandidates() []string {
	nics := NetworkInterfaces()
	out := make([]string, len(nics))
	for i, n := range nics {
		out[i] = n.IP
	}
	return out
}

// outboundIP returns the source address of the default route.
// Connecting a UDP socket sends no packets.
func outboundIP() string {
	conn, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return ""
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).IP.String()
}
