package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// Route every request to loopback, with certificate verification still on.
// Preserve the original host, request path, and redirect policy.
func localTLS(t *testing.T, serve http.HandlerFunc) *http.Client {
	t.Helper()
	srv := httptest.NewTLSServer(serve)
	t.Cleanup(srv.Close)
	tr := srv.Client().Transport.(*http.Transport).Clone()
	tr.TLSClientConfig.ServerName = "127.0.0.1"
	tr.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", srv.Listener.Addr().String())
	}
	t.Cleanup(tr.CloseIdleConnections)
	return &http.Client{Transport: tr, Timeout: client.Timeout, CheckRedirect: client.CheckRedirect}
}

func TestNetworkPreferences(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "config.json")
	t.Setenv("WELCOME_CONFIG", path)
	t.Setenv("WELCOME_GEO_CACHE", "")
	t.Setenv("XDG_CACHE_HOME", root)
	var requests atomic.Int32
	c := localTLS(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Host != "api.ipify.org" || r.TLS == nil {
			t.Errorf("unexpected disclosure to %s", r.Host)
		}
		io.WriteString(w, "192.0.2.7")
	})
	local := []row{{key: "Local IP", text: "192.168.1.2/24"}}
	for _, tc := range []struct {
		settings, offline string
		wantIP            bool
	}{
		{`{"enabled":false}`, "0", false},
		{`{"enabled":true}`, "1", false},
		{`{"ipv4":false,"ipv6":false,"location":false}`, "", false},
		{`{"ipv6":false,"location":false,"isp":false}`, "", true},
		{`{}`, "true", false}, // offline must not reveal cached results either
	} {
		t.Setenv("WELCOME_OFFLINE", tc.offline)
		if err := os.WriteFile(path, []byte(`{"network":`+tc.settings+`}`), 0600); err != nil {
			t.Fatal(err)
		}
		cfg, err := loadConfig(options{})
		if err != nil {
			t.Fatal(err)
		}
		var n publicNetwork
		n.start(cfg.Network, c)
		got := n.rows(local)
		if len(got) == 0 || got[0] != local[0] {
			t.Fatalf("local address lost: %+v", got)
		}
		count := requests.Swap(0)
		if tc.wantIP {
			if count != 1 || len(got) != 2 || got[1].key != "IPv4" || got[1].text != "192.0.2.7" {
				t.Fatalf("IPv4 only: %+v, requests=%d", got, count)
			}
		} else if count != 0 || len(got) != 1 {
			t.Fatalf("disabled: %+v, requests=%d", got, count)
		}
	}
}

func TestPublicLookupsAndCache(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", root)
	t.Setenv("WELCOME_GEO_CACHE", "")
	var requests atomic.Int32
	c := localTLS(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.TLS == nil {
			t.Error("unencrypted request")
		}
		switch r.Host + r.URL.Path {
		case "api.ipify.org/":
			io.WriteString(w, "192.0.2.4\n")
		case "api6.ipify.org/":
			io.WriteString(w, "2001:db8::6")
		case "ipwho.is/":
			io.WriteString(w, `{"success":true,"city":"City","region":"unavailable","country":"Country","timezone":{"id":"UTC"}}`)
		case "ipwho.is/192.0.2.4":
			io.WriteString(w, `{"success":true,"connection":{"isp":"A · B","asn":64501}}`)
		case "ipwho.is/2001:db8::6":
			io.WriteString(w, `{"success":true,"connection":{"org":"C","asn":64502}}`)
		default:
			t.Errorf("unexpected request %s%s", r.Host, r.URL.Path)
		}
	})
	cfg := networkConfig{Enabled: true, Location: true, IPv4: true, IPv6: true, ISP: true}
	local := row{key: "Local IP", text: "192.168.1.2/24"}
	for _, wantCalls := range []int32{5, 0} {
		var n publicNetwork
		n.start(cfg, c)
		rows := n.rows([]row{local})
		if got := requests.Swap(0); got != wantCalls {
			t.Fatalf("requests: got %d want %d", got, wantCalls)
		}
		// A place name that reads like a failure is still a successful
		// lookup, and a provider name keeps its own separator.
		if len(rows) != 5 || rows[0].text != "City · unavailable, Country · UTC · UTC+00:00" || rows[0].textColor != success || !rows[0].wrap ||
			rows[1] != local || rows[2].text != "192.0.2.4" || rows[2].textColor != success || rows[2].wrap ||
			rows[3].text != "2001:db8::6" || rows[3].textColor != success || rows[3].wrap ||
			rows[4].text != "v4 A · B AS64501 · v6 C AS64502" {
			t.Fatalf("public rows: %+v", rows)
		}
	}
	dir := filepath.Join(root, "welcome")
	if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0700 {
		t.Fatalf("cache directory not private: %v, %v", info, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("cache file not private: %v, %v", info, err)
		}
	}
	cfg.ISP = false
	var n publicNetwork
	n.start(cfg, c)
	if got := n.rows(nil); len(got) != 3 || requests.Load() != 0 {
		t.Fatalf("disabled ISP served cached data or sent a request: %+v", got)
	}
}

func TestPublicLookupFailures(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("WELCOME_GEO_CACHE", "")
	var requests atomic.Int32
	c := localTLS(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		switch r.Host + r.URL.Path {
		case "api.ipify.org/":
			http.Redirect(w, r, "https://api.ipify.org/redirected", http.StatusFound)
		case "api6.ipify.org/":
			io.WriteString(w, "::ffff:192.0.2.4")
		case "ipwho.is/":
			io.WriteString(w, `{"success":true,"city":"\u001b[31m"}`)
		default:
			t.Errorf("followed redirect or leaked invalid address: %s", r.URL)
		}
	})
	var n publicNetwork
	n.start(networkConfig{Enabled: true, Location: true, IPv4: true, IPv6: true, ISP: true}, c)
	got := n.rows(nil)
	if count := requests.Load(); count != 3 {
		t.Fatalf("requests: got %d, want 3", count)
	}
	if len(got) != 3 || got[0].text != "Location unavailable" || got[1].text != "IPv4 unavailable" || got[2].text != "IPv6 unavailable" {
		t.Fatalf("invalid response: %+v", got)
	}
	for _, r := range got {
		if r.textColor != warning || r.wrap != (r.key == "Location") {
			t.Fatalf("failed lookup must warn, only Location wraps: %+v", r)
		}
	}
}

func TestPublicLookupReuseAndNoCache(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", root)
	t.Setenv("WELCOME_GEO_CACHE", "")
	var requests atomic.Int32
	c := localTLS(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if got := r.Header.Get("User-Agent"); got != "welcome/"+version {
			t.Errorf("unexpected User-Agent: %q", got)
		}
		switch r.Host + r.URL.Path {
		case "api.ipify.org/":
			io.WriteString(w, "192.0.2.4")
		case "api6.ipify.org/":
			io.WriteString(w, "2001:db8::6")
		case "ipwho.is/":
			// Includes IPv4 + connection info: should eliminate ipwho.is/192.0.2.4 call.
			io.WriteString(w, `{"ip":"192.0.2.4","success":true,"city":"Tokyo","region":"Tokyo","country":"Japan","connection":{"isp":"FastNet","asn":64510},"timezone":{"id":"Bad/Zone","abbr":"JST","utc":"+09:00"}}`)
		case "ipwho.is/2001:db8::6":
			// ASN 0 must be ignored while preserving valid ISP name.
			io.WriteString(w, `{"success":true,"connection":{"isp":"SixNet","asn":0}}`)
		default:
			t.Errorf("unexpected redundant request %s%s", r.Host, r.URL.Path)
		}
	})
	cfg := networkConfig{Enabled: true, Location: true, IPv4: true, IPv6: true, ISP: true, NoCache: true}
	var n publicNetwork
	n.start(cfg, c)
	rows := n.rows(nil)
	if count := requests.Swap(0); count != 4 {
		t.Fatalf("expected 4 requests (reusing ipwho.is/ connection), got %d", count)
	}
	if len(rows) != 4 ||
		rows[0].text != "Tokyo, Japan · JST · UTC+09:00" ||
		rows[1].text != "192.0.2.4" ||
		rows[2].text != "2001:db8::6" ||
		rows[3].text != "v4 FastNet AS64510 · v6 SixNet" {
		t.Fatalf("unexpected rows: %+v", rows)
	}
	// --no-cache must not create the cache directory or write cache files.
	if _, err := os.Stat(filepath.Join(root, "welcome")); !os.IsNotExist(err) {
		t.Fatalf("NoCache should not create cache directory: %v", err)
	}
}

func TestPlaceTimezoneAndASN(t *testing.T) {
	for _, tc := range []struct{ city, region, country, want string }{
		{"Tokyo", "Tokyo", "Japan", "Tokyo, Japan"},
		{"Singapore", "Singapore", "Singapore", "Singapore"},
		{"", "California", "United States", "California, United States"},
		{"", "", "Antarctica", "Antarctica"},
		{"", "", "", ""},
		{"San Francisco", "California", "United States", "San Francisco · California, United States"},
	} {
		if got := formatPlace(tc.city, tc.region, tc.country); got != tc.want {
			t.Errorf("formatPlace(%q,%q,%q) = %q, want %q", tc.city, tc.region, tc.country, got, tc.want)
		}
	}
	now := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	if got := formatTimezone("No/Zone", "EST", "-05:00", now); got != "EST · UTC−05:00" {
		t.Errorf("fallback timezone = %q", got)
	}
	if got := formatTimezone("No/Zone", "+08", "+08:00", now); got != "UTC+08:00" {
		t.Errorf("numeric abbr timezone = %q", got)
	}
	if validASN("0") != "" || validASN("-1") != "" || validASN("64501") != "64501" {
		t.Errorf("unexpected validASN behavior")
	}
	if (provider{name: "Net", asn: "0"}).valid() {
		t.Errorf("ASN 0 should be invalid")
	}
}

func TestSelectLocalAddresses(t *testing.T) {
	ifaces := []net.Interface{
		{Name: "lo0", Flags: net.FlagUp | net.FlagLoopback},
		{Name: "en0", Flags: net.FlagUp},
		{Name: "en5", Flags: net.FlagUp},
		{Name: "en1", Flags: net.FlagUp},
		{Name: "awdl0", Flags: net.FlagUp},
	}
	addrs := map[string][]net.Addr{
		"lo0":   {&net.IPNet{IP: net.ParseIP("127.0.0.1"), Mask: net.CIDRMask(8, 32)}},
		"en0":   {&net.IPNet{IP: net.ParseIP("169.254.1.2"), Mask: net.CIDRMask(16, 32)}}, // link-local ignored
		"en5":   {&net.IPNet{IP: net.ParseIP("192.0.2.10"), Mask: net.CIDRMask(24, 32)}},
		"en1":   {&net.IPNet{IP: net.ParseIP("198.51.100.20"), Mask: net.CIDRMask(24, 32)}},
		"awdl0": {&net.IPNet{IP: net.ParseIP("fe80::1"), Mask: net.CIDRMask(64, 128)}}, // link-local ignored
	}
	ports := networkPorts{
		primary: "en5",
		media:   map[string]string{"en0": ethernet, "en5": ethernet, "en1": wifi},
	}
	rows := selectLocalAddresses(ifaces, func(dev net.Interface) ([]net.Addr, error) {
		return addrs[dev.Name], nil
	}, ports, nil)
	if len(rows) != 2 || rows[0].key != "Local IP (Ethernet/en5)" || rows[0].text != "192.0.2.10/24" ||
		rows[1].key != "Local IP (Wi-Fi/en1)" || rows[1].text != "198.51.100.20/24" {
		t.Fatalf("unexpected local rows: %+v", rows)
	}

	// IPv6-only host must still display a global local IPv6 address.
	v6Ifaces := []net.Interface{{Name: "eth0", Flags: net.FlagUp}}
	v6Addrs := []net.Addr{
		&net.IPNet{IP: net.ParseIP("fe80::1"), Mask: net.CIDRMask(64, 128)},
		&net.IPNet{IP: net.ParseIP("2001:db8::42"), Mask: net.CIDRMask(64, 128)},
	}
	rows = selectLocalAddresses(v6Ifaces, func(net.Interface) ([]net.Addr, error) {
		return v6Addrs, nil
	}, networkPorts{}, net.ParseIP("2001:db8::42"))
	if len(rows) != 1 || rows[0].text != "2001:db8::42/64" {
		t.Fatalf("IPv6-only host failed: %+v", rows)
	}

	// No usable interfaces -> Unavailable row.
	rows = selectLocalAddresses(nil, nil, networkPorts{}, nil)
	if len(rows) != 1 || rows[0].key != "Local IP" || rows[0].text != unavailable {
		t.Fatalf("empty local interfaces: %+v", rows)
	}
}

func TestProviderWithoutASN(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", root)
	t.Setenv("WELCOME_GEO_CACHE", "")
	var requests atomic.Int32
	c := localTLS(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		switch r.Host + r.URL.Path {
		case "api.ipify.org/":
			io.WriteString(w, "192.0.2.4")
		case "ipwho.is/192.0.2.4":
			io.WriteString(w, `{"success":true,"connection":{"isp":"A"}}`)
		default:
			t.Errorf("unexpected request %s%s", r.Host, r.URL.Path)
		}
	})
	cfg := networkConfig{Enabled: true, IPv4: true, ISP: true}
	for _, wantCalls := range []int32{2, 0} {
		var n publicNetwork
		n.start(cfg, c)
		got := n.rows(nil)
		if count := requests.Swap(0); count != wantCalls {
			t.Fatalf("requests: got %d want %d", count, wantCalls)
		}
		if len(got) != 2 || got[0].text != "192.0.2.4" || got[1].text != "IPv4 A" {
			t.Fatalf("provider without an ASN: %+v", got)
		}
	}
}

func TestProviderRows(t *testing.T) {
	for _, tc := range []struct {
		v4, v6 provider
		want   string
	}{
		{provider{"A", "1"}, provider{"A", "1"}, "A · AS1"},
		{provider{"A · B", "1"}, provider{}, "IPv4 A · B · AS1"},
		{provider{}, provider{"A", "1"}, "IPv6 A · AS1"},
		{provider{"A", "1"}, provider{"B", "2"}, "v4 A AS1 · v6 B AS2"},
		{provider{}, provider{}, ""},
	} {
		n := publicNetwork{
			ip4: lookupResult{lookupOK, "192.0.2.4"}, ip6: lookupResult{lookupOK, "2001:db8::6"},
			isp4: tc.v4, isp6: tc.v6,
		}
		rows := n.rows(nil)
		if tc.want == "" {
			if len(rows) != 2 {
				t.Errorf("unexpected ISP row: %+v", rows)
			}
		} else if len(rows) != 3 || rows[2].key != "ISP" || rows[2].text != tc.want {
			t.Errorf("got %+v, want ISP %q", rows, tc.want)
		}
	}
}

func TestZoneDisplay(t *testing.T) {
	now := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	if got := zoneDisplay("America/New_York", now); got != "EST · UTC−05:00" {
		t.Error(got)
	}
	if got := zoneDisplay("Nowhere/Nothing", now); got != "Nowhere/Nothing" {
		t.Error(got)
	}
}

func TestCacheIsolation(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "custom")
	t.Setenv("WELCOME_GEO_CACHE", path)
	saveCache(path, "v3:A")
	if got := (lookup{}).location(); got != (lookupResult{lookupOK, "A"}) {
		t.Fatal(got)
	}
	stale := time.Now().Add(-31 * time.Minute)
	if err := os.Chtimes(path, stale, stale); err != nil {
		t.Fatal(err)
	}
	if cached(path) != "" {
		t.Fatal("accepted expired cache")
	}
	// Group- or world-accessible cache files outside private cache dirs must be rejected.
	unsafeFile := filepath.Join(root, "world-readable")
	if err := os.WriteFile(unsafeFile, []byte("v3:A\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if cached(unsafeFile) != "" {
		t.Fatal("accepted group/world-readable cache file")
	}
	link := filepath.Join(root, "welcome")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	saveCache(link, "replaced")
	if data, err := os.ReadFile(path); err != nil || string(data) != "v3:A\n" {
		t.Fatalf("modified symlink target: %q, %v", data, err)
	}
	t.Setenv("XDG_CACHE_HOME", root)
	if userNetworkCache() != "" {
		t.Fatal("unsafe cache root accepted")
	}
	for i := range 2 {
		t.Setenv("XDG_CACHE_HOME", filepath.Join(root, fmt.Sprint(i)))
		file := userNetworkCache().path("ipv4_cache")
		if cached(file) != "" {
			t.Fatal("read another user's cache")
		}
		saveCache(file, "192.0.2.1")
		if cached(file) != "192.0.2.1" {
			t.Fatal("cache write failed")
		}
	}
}
