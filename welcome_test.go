package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
			if length(line) != tc.width {
				t.Errorf("%q: advance %d, want %d", line, length(line), tc.width)
			}
		}
	}
	long := strings.Repeat("example ", 20) + "終"
	lines := bannerLines(long, 42, 40)
	if strings.Join(lines, "") != long {
		t.Fatal("plain fallback lost characters")
	}
	for _, line := range lines {
		if length(line) > 40 {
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
	if cfg, err := loadConfig(); err != nil || cfg.Banner != "Go!" || !cfg.Network.active() {
		t.Fatalf("%+v: %v", cfg, err)
	}
	custom := filepath.Join(root, "custom.json")
	t.Setenv("WELCOME_CONFIG", custom)
	for _, input := range []string{`{"banner":"\u001b[2J"}`, `{"banner":"   "}`, `{`} {
		if err := os.WriteFile(custom, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadConfig(); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
}

func TestScreenLayout(t *testing.T) {
	for _, width := range []int{68, 81, 82, 88} {
		s := screen{width: width}
		c := card{art: appleLarge, gradient: []color{blue, violet}}
		if width < 82 {
			c.art = appleSmall
		}
		c.add("OS", "macOS", accent, green)
		c.rows = append(c.rows, resource("CPU Use", "50.0%", 50, 85, "┌"), resource("Memory", "9.5/16 GB · 59%", 59, 90, "├"), (diskStats{2 * gib, gib, gib}).row())
		s.render("dev@host", "Welcome back, dev", "Saturday", c, quotes[len(quotes)-1])
		out := s.String()
		if strings.Contains(out, "\x1b") || strings.Contains(out, "├─") != (width < 82) || strings.Count(out, "❝") != 2 {
			t.Errorf("unexpected layout at %d: %s", width, out)
		}
		for _, line := range strings.Split(out, "\n") {
			if strings.HasSuffix(line, "│") && length(line) != width {
				t.Errorf("%d: %q occupies %d", width, line, length(line))
			}
		}
	}
}

func TestLocationLayout(t *testing.T) {
	for _, width := range []int{34, 48, 78, 81, 82, 88} {
		art := appleLarge
		if width < 82 {
			art = appleSmall
		}
		for _, location := range []string{
			"Location unavailable",
			"Québec City · Québec, Canada · EST · UTC−05:00",
			"San Francisco · California, United States · PDT · UTC−07:00",
			strings.Repeat("東京e\u0301", 20) + " · JST · UTC+09:00",
		} {
			n := publicNetwork{geo: location, ip4: "192.0.2.4"}
			c := card{art: art, gradient: []color{blue, violet}, rows: n.rows(nil)}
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
	if got := carriers("A · AS1", "B · AS2"); got != "v4 A AS1 · v6 B AS2" {
		t.Error(got)
	}
	if got := zoneDisplay("America/New_York", time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)); got != "EST · UTC−05:00" {
		t.Error(got)
	}
}
