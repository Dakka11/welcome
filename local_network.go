package main

import "net"

const (
	ethernet = "Ethernet"
	wifi     = "Wi-Fi"
)

type networkPorts struct {
	primary string
	media   map[string]string
}

func defaultRouteSource() net.IP {
	// UDP connect makes a route selection without sending a packet.
	for _, target := range [][2]string{
		{"udp4", "1.1.1.1:53"},
		{"udp6", "[2606:4700:4700::1111]:53"},
	} {
		if conn, err := net.Dial(target[0], target[1]); err == nil {
			ip := conn.LocalAddr().(*net.UDPAddr).IP
			_ = conn.Close()
			if ip != nil {
				return ip
			}
		}
	}
	return nil
}

func usableLocalIP(ip net.IP) bool {
	return ip != nil && !ip.IsUnspecified() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && !ip.IsLinkLocalMulticast() && !ip.IsMulticast()
}

// Local link discovery only: which interfaces are up and which address
// each one carries. Public lookup results are composed separately.
func localAddresses(ports networkPorts) []row {
	var src net.IP
	if ports.primary == "" {
		src = defaultRouteSource()
	}
	ifaces, _ := net.Interfaces()
	return selectLocalAddresses(ifaces, func(dev net.Interface) ([]net.Addr, error) {
		return dev.Addrs()
	}, ports.primary, ports.medium, src)
}

func selectLocalAddresses(ifaces []net.Interface, addrsOf func(net.Interface) ([]net.Addr, error), primaryName string, mediumOf func(string) string, src net.IP) []row {
	var c card
	type link struct{ name, cidr, medium string }
	var primary, wired, wireless link
	for _, dev := range ifaces {
		if dev.Flags&net.FlagLoopback != 0 || dev.Flags&net.FlagUp == 0 || !printable(dev.Name) {
			continue
		}
		addrs, _ := addrsOf(dev)
		var v4, v6 *net.IPNet
		for _, a := range addrs {
			ip, ok := a.(*net.IPNet)
			if !ok || !usableLocalIP(ip.IP) {
				continue
			}
			if ip.IP.To4() != nil {
				if v4 == nil || ip.IP.Equal(src) {
					v4 = ip
				}
			} else if v6 == nil || ip.IP.Equal(src) {
				v6 = ip
			}
		}
		selected := v4
		if selected == nil || (src != nil && v6 != nil && v6.IP.Equal(src)) {
			selected = v6
		}
		if selected == nil {
			continue
		}
		var med string
		if mediumOf != nil {
			med = mediumOf(dev.Name)
		}
		current := link{dev.Name, selected.String(), med}
		preferred := dev.Name == primaryName || (src != nil && selected.IP.Equal(src))
		if primary.name == "" || preferred {
			primary = current
		}
		switch current.medium {
		case ethernet:
			if wired.name == "" || preferred {
				wired = current
			}
		case wifi:
			if wireless.name == "" || preferred {
				wireless = current
			}
		}
	}
	add := func(dev link) {
		name := join(dev.medium, "/", dev.name)
		c.add("Local IP ("+name+")", dev.cidr, indigo, success)
	}
	if primary.name == "" {
		c.add("Local IP", unavailable, indigo, muted)
	} else {
		add(primary)
		for _, dev := range [...]link{wired, wireless} {
			if dev.name != "" && dev.name != primary.name {
				add(dev)
			}
		}
	}
	return c.rows
}
