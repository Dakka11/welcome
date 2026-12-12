package main

import (
	"net"
	"strings"
	"unicode"
)

func printable(text string) bool {
	return text != "" && strings.IndexFunc(text, unicode.IsControl) == -1
}

func carriers(v4, v6 string) string {
	switch {
	case v4 == v6:
		return v4
	case v6 == "":
		return "IPv4 " + v4
	case v4 == "":
		return "IPv6 " + v6
	default:
		return "v4 " + strings.Replace(v4, " · ", " ", 1) + " · v6 " + strings.Replace(v6, " · ", " ", 1)
	}
}

func (n *publicNetwork) rows(local []row) []row {
	n.pending.Wait()
	if n.geo == "" && n.ip4 == "" && n.ip6 == "" {
		return local
	}
	var c card
	add := func(key, text string) {
		if text == "" {
			return
		}
		col := success
		if strings.Contains(text, "unavailable") {
			col = warning
		}
		c.add(key, text, indigo, col)
	}
	add("Location", n.geo)
	c.rows = append(c.rows, local...)
	add("IPv4", n.ip4)
	add("IPv6", n.ip6)
	if isp := carriers(n.isp4, n.isp6); isp != "" {
		c.add("ISP", isp, indigo, indigo)
	}
	return c.rows
}

const (
	ethernet = "Ethernet"
	wifi     = "Wi-Fi"
)

type networkPorts struct{ primary, ethernet, wifi string }

func localAddresses(ports networkPorts) []row {
	var c card
	var src net.IP
	if ports.primary == "" {
		// UDP connect makes a route selection without sending a packet.
		if conn, err := net.Dial("udp4", "1.1.1.1:53"); err == nil {
			src = conn.LocalAddr().(*net.UDPAddr).IP
			conn.Close()
		}
	}
	type link struct{ name, cidr, medium string }
	var primary, wired, wireless link
	ifaces, _ := net.Interfaces()
	for _, dev := range ifaces {
		if dev.Flags&net.FlagLoopback != 0 || dev.Flags&net.FlagUp == 0 || !printable(dev.Name) {
			continue
		}
		addrs, _ := dev.Addrs()
		var selected *net.IPNet
		for _, a := range addrs {
			ip, ok := a.(*net.IPNet)
			if !ok || ip.IP.To4() == nil {
				continue
			}
			if selected == nil || ip.IP.Equal(src) {
				selected = ip
			}
		}
		if selected == nil {
			continue
		}
		current := link{dev.Name, selected.String(), ports.medium(dev.Name)}
		preferred := dev.Name == ports.primary || selected.IP.Equal(src)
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
