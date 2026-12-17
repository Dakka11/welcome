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
	client  *http.Client
	cache   networkCache
	isp     bool
	noCache bool
}

type lookupState uint8

const (
	notRequested lookupState = iota
	lookupFailed
	lookupOK
)

type lookupResult struct {
	state lookupState
	text  string
}

// The provider behind one address family, kept in parts until the rows
// decide how a single or a pair of providers reads.
type provider struct{ name, asn string }

func validASN(text string) string {
	n, ok := number(text)
	if !ok || n == 0 {
		return ""
	}
	return text
}

func (p provider) valid() bool {
	if p.asn == "" {
		return printable(p.name)
	}
	return validASN(p.asn) != "" && (p.name == "" || printable(p.name))
}

func (q lookup) readCache(path string) string {
	if q.noCache {
		return ""
	}
	return cached(path)
}

func (q lookup) writeCache(path, text string) {
	if q.noCache {
		return
	}
	saveCache(path, text)
}

func (q lookup) request(url string) []byte {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", "welcome/"+version)
	resp, err := q.client.Do(req)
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
	utc := fmt.Sprintf("UTC%s%02d:%02d", sign, seconds/3600, seconds/60%60)
	if abbr == "" || abbr[0] == '+' || abbr[0] == '-' {
		return utc
	}
	return abbr + " · " + utc
}

func formatTimezone(id, abbr, utcOffset string, now time.Time) string {
	if id != "" {
		if _, err := time.LoadLocation(id); err == nil {
			return zoneDisplay(id, now)
		}
	}
	if utcOffset != "" {
		utc := "UTC" + strings.Replace(utcOffset, "-", "−", 1)
		if abbr != "" && abbr[0] != '+' && abbr[0] != '-' {
			return abbr + " · " + utc
		}
		return utc
	}
	return id
}

func formatPlace(city, region, country string) string {
	if strings.EqualFold(region, city) {
		region = ""
	}
	place := join(city, " · ", region)
	if strings.EqualFold(country, city) && region == "" {
		country = ""
	}
	return join(place, ", ", country)
}

type ipWhoConnection struct {
	ISP, Org string
	ASN      json.Number
}

func (c ipWhoConnection) provider() provider {
	isp := provider{name: first(c.ISP, c.Org), asn: validASN(c.ASN.String())}
	if !isp.valid() {
		return provider{}
	}
	return isp
}

type geoHint struct {
	ip  string
	isp provider
}

func (q lookup) location() lookupResult {
	res, _ := q.locationWithHint()
	return res
}

func (q lookup) locationWithHint() (lookupResult, geoHint) {
	path := first(os.Getenv("WELCOME_GEO_CACHE"), q.cache.path("geo_cache"))
	if text, ok := strings.CutPrefix(q.readCache(path), "v3:"); ok && printable(text) {
		return lookupResult{lookupOK, text}, geoHint{}
	}
	var geo struct {
		IP                    string
		Success               bool
		City, Region, Country string
		Connection            ipWhoConnection
		Timezone              struct{ ID, Abbr, UTC string }
	}
	if json.Unmarshal(q.request(ipInfoURL), &geo) != nil || !geo.Success {
		return lookupResult{state: lookupFailed}, geoHint{}
	}
	text := formatPlace(geo.City, geo.Region, geo.Country)
	if text == "" {
		return lookupResult{state: lookupFailed}, geoHint{}
	}
	if tz := formatTimezone(geo.Timezone.ID, geo.Timezone.Abbr, geo.Timezone.UTC, time.Now()); tz != "" {
		text += " · " + tz
	}
	if !printable(text) {
		return lookupResult{state: lookupFailed}, geoHint{}
	}
	q.writeCache(path, "v3:"+text)
	var hint geoHint
	if p := geo.Connection.provider(); p != (provider{}) && printable(geo.IP) {
		hint = geoHint{ip: geo.IP, isp: p}
	}
	return lookupResult{lookupOK, text}, hint
}

func validAddress(text string, v6 bool) bool {
	addr, err := netip.ParseAddr(text)
	return err == nil && addr.Zone() == "" && addr.Is6() == v6 && !addr.Is4In6() && addr.IsGlobalUnicast() && !addr.IsPrivate()
}

func (q lookup) publicIP(family, endpoint string, hint func() geoHint) (lookupResult, provider) {
	key := strings.ToLower(family)
	path := q.cache.path(key + "_cache")
	addr := q.readCache(path)
	if !validAddress(addr, family == "IPv6") {
		addr = strings.TrimSpace(string(q.request(endpoint)))
		if !validAddress(addr, family == "IPv6") {
			return lookupResult{state: lookupFailed}, provider{}
		}
		q.writeCache(path, addr)
	}
	found := lookupResult{lookupOK, addr}
	if !q.isp {
		return found, provider{}
	}
	path = q.cache.path(key + "_isp_cache")
	// Name and ASN are cached apart: the rows own the punctuation.
	if ip, data, ok := strings.Cut(q.readCache(path), "\t"); ok && ip == addr {
		name, asn, structured := strings.Cut(data, "\t")
		p := provider{name, asn}
		if structured && p.valid() {
			return found, p
		}
	}
	if hint != nil {
		if h := hint(); h.ip == addr && h.isp.valid() {
			q.writeCache(path, addr+"\t"+h.isp.name+"\t"+h.isp.asn)
			return found, h.isp
		}
	}
	var result struct {
		Success    bool
		Connection ipWhoConnection
	}
	if json.Unmarshal(q.request(ipInfoURL+addr), &result) != nil || !result.Success {
		return found, provider{}
	}
	isp := result.Connection.provider()
	if isp == (provider{}) {
		return found, provider{}
	}
	q.writeCache(path, addr+"\t"+isp.name+"\t"+isp.asn)
	return found, isp
}

type publicNetwork struct {
	pending       queryGroup
	geo, ip4, ip6 lookupResult
	isp4, isp6    provider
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
		var cache networkCache
		if !cfg.NoCache {
			cache = userNetworkCache()
		}
		return lookup{client: client, cache: cache, isp: cfg.ISP, noCache: cfg.NoCache}
	})
	var hint func() geoHint
	if cfg.Location {
		done := make(chan struct{})
		var shared geoHint
		hint = func() geoHint {
			<-done
			return shared
		}
		n.pending.run(func() {
			defer close(done)
			n.geo, shared = query().locationWithHint()
		})
	}
	if cfg.IPv4 {
		n.pending.run(func() { n.ip4, n.isp4 = query().publicIP("IPv4", ip4URL, hint) })
	}
	if cfg.IPv6 {
		n.pending.run(func() { n.ip6, n.isp6 = query().publicIP("IPv6", ip6URL, hint) })
	}
}
