package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/rivo/uniseg"
)

func TestAdaptiveBanner(t *testing.T) {
	for _, tc := range []struct {
		columns, height, width int
		text, firstLine        string
	}{
		{74, 7, 70, "Code.ai", "    ▄▄▄▄                   ▄▄                                   ██"},
		{73, 5, 49, "Code.ai", "   ▄▄▄             █                         ▀"},
		{53, 5, 49, "Code.ai", "   ▄▄▄             █                         ▀"},
		{52, 3, 17, "Code.ai", "┏━╸┏━┓╺┳┓┏━╸ ┏━┓╻"},
		{90, 7, 50, "Ai !Z", "    ▄▄        ██                  ▄▄     ▄▄▄▄▄▄▄▄"},
		{50, 3, 11, "Ai !Z", "┏━┓╻   ╻╺━┓"},
		{90, 5, 63, "AAAAAAAAA", strings.TrimRight(strings.Repeat("   ▄▄  ", 9), " ")},
	} {
		lines := bannerLines(tc.text, tc.columns, tc.columns-2)
		if len(lines) != tc.height || strings.TrimRight(lines[0], " ") != tc.firstLine {
			t.Errorf("%d columns, %q: %q", tc.columns, tc.text, lines)
		}
		for _, line := range lines {
			if cells := uniseg.StringWidth(line); cells != tc.width {
				t.Errorf("%q: advance %d, want %d", line, cells, tc.width)
			}
		}
	}
	long := strings.Repeat("example ", 20) + "終"
	lines := bannerLines(long, 42, 40)
	if strings.Join(lines, "") != long {
		t.Fatal("plain fallback lost characters")
	}
	for _, line := range lines {
		if uniseg.StringWidth(line) > 40 {
			t.Fatal("line exceeds available width")
		}
	}
}

func TestBannerConfig(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("WELCOME_CONFIG", "")
	t.Setenv("WELCOME_OFFLINE", "")
	if err := os.Mkdir(filepath.Join(root, "welcome"), 0700); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(root, "welcome/config.json")
	if err := os.WriteFile(config, []byte(`{"banner":"Go!"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if cfg, err := loadConfig(options{}); err != nil || cfg.Banner != "Go!" || !cfg.Network.active() {
		t.Fatalf("%+v: %v", cfg, err)
	}
	custom := filepath.Join(root, "custom.json")
	t.Setenv("WELCOME_CONFIG", custom)
	for _, input := range []string{`{"banner":"\u001b[2J"}`, `{"banner":"   "}`, `{`} {
		if err := os.WriteFile(custom, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadConfig(options{}); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
}

func TestScreenLayout(t *testing.T) {
	usage, used := 50.0, int64(9.5*gib)
	machine := system{usage: &usage, used: &used, memory: 16 * gib, disk: diskStats{2 * gib, gib, gib}}
	machine.macVersion("15.0", "24A335")
	c := machine.renderCard(nil, "")
	for _, tc := range []struct {
		width   int
		compact bool
	}{
		{34, true}, {68, true}, {81, true}, {82, false}, {88, false},
	} {
		s := screen{width: tc.width}
		s.render("dev@host", "Welcome back, dev", "Saturday", c, quotes[len(quotes)-1])
		out := s.String()
		if strings.Contains(out, "\x1b") || strings.Contains(out, "├─") != tc.compact ||
			strings.Contains(out, ":_________:") != tc.compact || strings.Contains(out, "xNMM") == tc.compact ||
			strings.Count(out, "❝") != 2 {
			t.Errorf("unexpected logo or layout at %d: %s", tc.width, out)
		}
		checkScreenWidth(t, out, tc.width)
	}
}

func checkScreenWidth(t *testing.T, out string, width int) {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		cells := uniseg.StringWidth(line)
		if cells > width || (strings.HasSuffix(line, "│") && cells != width) {
			t.Errorf("width %d: %q occupies %d cells", width, line, cells)
		}
	}
}

func TestUnicodeLayout(t *testing.T) {
	var machine system
	machine.macVersion("15.0", "24A335")
	c := card{logo: machine.logo}
	c.add("ISP", "東京e\u0301 · AS1", indigo, value)
	c.add("Display (東京)", strings.Repeat("東", 50), blue, value)
	c.add(strings.Repeat("長", 40), "test", accent, value)
	focus := quote{strings.Repeat("東京e\u0301", 20), "測試"}
	ansi := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	for _, width := range []int{34, 81, 82, 88} {
		s := screen{width: width, color: true}
		s.render("开发者@東京", "Welcome back, 開発者", "月曜日 · 一月 02 · 15:04", c, focus)
		out := ansi.ReplaceAllString(s.String(), "")
		if !strings.Contains(out, "東京e\u0301 · AS1") || !strings.Contains(out, "开发者@東京") || !strings.Contains(out, "東…") {
			t.Fatalf("width %d: lost text or clipping marker: %s", width, out)
		}
		checkScreenWidth(t, out, width)
	}

	// Color changes must not split an accent from its base or a ZWJ sequence.
	const cluster = "e\u0301\U0001f469\u200d\U0001f4bb"
	banner := strings.Repeat("東", 16) + cluster
	s := screen{width: 34, color: true}
	s.banner(banner, 36)
	if !strings.Contains(s.String(), "e\u0301") || !strings.Contains(s.String(), "\U0001f469\u200d\U0001f4bb") {
		t.Fatal("ANSI escape inside grapheme cluster")
	}
	plain := ansi.ReplaceAllString(s.String(), "")
	if plain != strings.Repeat("東", 16)+"e\u0301\n"+strings.Repeat(" ", 16)+"\U0001f469\u200d\U0001f4bb\n" {
		t.Fatalf("misaligned fallback banner: %q", plain)
	}
}

func TestLocationLayout(t *testing.T) {
	var machine system
	machine.macVersion("15.0", "24A335")
	for _, width := range []int{34, 48, 78, 81, 82, 88} {
		for _, location := range []string{
			"Location unavailable",
			"Québec City · Québec, Canada · EST · UTC−05:00",
			"San Francisco · California, United States · PDT · UTC−07:00",
			strings.Repeat("東京e\u0301", 20) + " · JST · UTC+09:00",
		} {
			n := publicNetwork{geo: lookupResult{lookupOK, location}, ip4: lookupResult{lookupOK, "192.0.2.4"}}
			c := card{logo: machine.logo, rows: n.rows(nil)}
			s := screen{width: width}
			s.render("user@host", "Welcome", "Monday", c, quotes[0])

			// Start high enough in the card that continuation lines have to
			// share space with the artwork, not just an empty left column.
			out := s.String()
			if strings.Count(out, "Location:") != 1 || strings.Count(out, "IPv4:") != 1 {
				t.Fatalf("width %d: lost or repeated label:\n%s", width, out)
			}
			var values []string
			column := 0
			for _, line := range strings.Split(out, "\n") {
				if before, _, ok := strings.Cut(line, "Location:"); ok {
					column = uniseg.StringWidth(before) + len("Location:  ")
				}
				if column == 0 {
					continue
				}
				if strings.Contains(line, "IPv4:") {
					break
				}
				if !strings.HasSuffix(line, "│") || uniseg.StringWidth(line) != width {
					t.Fatalf("width %d: misaligned location: %q", width, line)
				}
				// All characters before the value occupy one cell each.
				value := strings.TrimRight(string([]rune(line)[column:]), " │")
				if value == "" || strings.HasPrefix(value, " ") {
					t.Fatalf("width %d: misaligned value %q", width, value)
				}
				values = append(values, value)
			}
			if strings.ReplaceAll(strings.Join(values, ""), " ", "") != strings.ReplaceAll(location, " ", "") {
				t.Fatalf("width %d: lost location text: %q, want %q", width, values, location)
			}
			if width == 78 && uniseg.StringWidth(location) <= 61 && (len(values) != 1 || values[0] != location) {
				t.Fatalf("short location should stay on one line: %q", values)
			}
		}
	}
}

func TestSystemFormatting(t *testing.T) {
	for _, tc := range []struct {
		processes, threads int
		want               string
	}{
		{926, 6392, "926 · 6392 threads"},
		{1, 1, "1 · 1 thread"},
		{2, 0, "2"},
		{0, 0, ""},
	} {
		if got := formatProcesses(tc.processes, tc.threads); got != tc.want {
			t.Errorf("processes %d, threads %d: got %q, want %q", tc.processes, tc.threads, got, tc.want)
		}
	}
	for seconds, want := range map[int64]string{59: "less than a minute", 60: "1 minute", 86400: "1 day", 93720: "1 day · 2 hours · 2 minutes"} {
		if got := formatUptime(seconds); got != want {
			t.Errorf("%d: %q", seconds, got)
		}
	}
	for start, want := range map[int64]string{0: "", 100001: "", 6280: "1 day · 2 hours · 2 minutes"} {
		if got := uptimeSince(start, 100000); got != want {
			t.Errorf("uptime since %d = %q, want %q", start, got, want)
		}
	}
	if disk := (diskStats{100 * gib, 85 * gib, 10 * gib}).row(); disk.percent != 90 || disk.textColor != warning {
		t.Errorf("reserved blocks must not count as available: %+v", disk)
	}
	if got := (diskStats{10 * gib, 9 * gib, gib}).row(); got.text != "9.00/10.00 GiB" || got.textColor != warning {
		t.Errorf("disk: %+v", got)
	}
}
