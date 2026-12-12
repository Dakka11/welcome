package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"sync"
	"time"
)

// Config files may come from the current directory. They select lookups,
// never the destination to which we disclose the user's address.
const (
	ip4URL    = "https://api.ipify.org"
	ip6URL    = "https://api6.ipify.org"
	ipInfoURL = "https://ipwho.is/"
)

var client = http.Client{
	Timeout:       2 * time.Second,
	Transport:     &http.Transport{Proxy: http.ProxyFromEnvironment, DialContext: (&net.Dialer{Timeout: time.Second}).DialContext},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

type lookup struct {
	client *http.Client
	cache  networkCache
	isp    bool
}

func (q lookup) request(url string) []byte {
	resp, err := q.client.Get(url)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 65537))
	if err != nil || len(data) > 65536 {
		return nil
	}
	return data
}

func zoneDisplay(zone string, now time.Time) string {
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return zone
	}
	abbr, seconds := now.In(loc).Zone()
	sign := "+"
	if seconds < 0 {
		sign, seconds = "−", -seconds
	}
	return fmt.Sprintf("%s · UTC%s%02d:%02d", abbr, sign, seconds/3600, seconds/60%60)
}

func (q lookup) location() string {
	path := first(os.Getenv("WELCOME_GEO_CACHE"), q.cache.path("geo_cache"))
	if text, ok := strings.CutPrefix(cached(path), "v3:"); ok && printable(text) {
		return text
	}
	var geo struct {
		Success               bool
		City, Region, Country string
		Timezone              struct{ ID string }
	}
	if json.Unmarshal(q.request(ipInfoURL), &geo) != nil || !geo.Success || geo.City == "" {
		return "Location unavailable"
	}
	text := join(join(geo.City, " · ", geo.Region), ", ", geo.Country)
	if geo.Timezone.ID != "" {
		text += " · " + zoneDisplay(geo.Timezone.ID, time.Now())
	}
	if !printable(text) {
		return "Location unavailable"
	}
	saveCache(path, "v3:"+text)
	return text
}

func validAddress(text string, v6 bool) bool {
	addr, err := netip.ParseAddr(text)
	return err == nil && addr.Zone() == "" && addr.Is6() == v6 && !addr.Is4In6() && addr.IsGlobalUnicast() && !addr.IsPrivate()
}

func (q lookup) publicIP(family, endpoint string) (string, string) {
	key := strings.ToLower(family)
	path := q.cache.path(key + "_cache")
	addr := cached(path)
	if !validAddress(addr, family == "IPv6") {
		addr = strings.TrimSpace(string(q.request(endpoint)))
		if !validAddress(addr, family == "IPv6") {
			return family + " unavailable", ""
		}
		saveCache(path, addr)
	}
	if !q.isp {
		return addr, ""
	}
	path = q.cache.path(key + "_isp_cache")
	if ip, isp, ok := strings.Cut(cached(path), "\t"); ok && ip == addr && printable(isp) {
		return addr, isp
	}
	var result struct {
		Success    bool
		Connection struct {
			ISP, Org string
			ASN      json.Number
		}
	}
	if json.Unmarshal(q.request(ipInfoURL+addr), &result) != nil || !result.Success {
		return addr, ""
	}
	c := result.Connection
	isp := first(c.ISP, c.Org)
	if c.ASN != "" {
		isp = join(isp, " · ", "AS"+c.ASN.String())
	}
	if !printable(isp) {
		return addr, ""
	}
	saveCache(path, addr+"\t"+isp)
	return addr, isp
}

type publicNetwork struct {
	pending                   queryGroup
	geo, ip4, ip6, isp4, isp6 string
}

// Each concurrent branch owns distinct fields. rows waits for enabled
// branches after the local hardware and interface probes have finished.
func (n *publicNetwork) start(cfg networkConfig, client *http.Client) {
	if !cfg.active() {
		return
	}
	// Only the public lookups need the cache directory. Don't block local
	// probes on its creation or permission checks (e.g. a network home).
	query := sync.OnceValue(func() lookup {
		return lookup{client: client, cache: userNetworkCache(), isp: cfg.ISP}
	})
	if cfg.Location {
		n.pending.run(func() { n.geo = query().location() })
	}
	if cfg.IPv4 {
		n.pending.run(func() { n.ip4, n.isp4 = query().publicIP("IPv4", ip4URL) })
	}
	if cfg.IPv6 {
		n.pending.run(func() { n.ip6, n.isp6 = query().publicIP("IPv6", ip6URL) })
	}
}
