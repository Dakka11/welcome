package main

import (
	"bytes"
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
		{74, 7, 70, "welcome", strings.Repeat(" ", 21) + "▄▄▄▄"},
		{73, 5, 49, "welcome", strings.Repeat(" ", 15) + "▀▀█"},
		{53, 5, 49, "welcome", strings.Repeat(" ", 15) + "▀▀█"},
		{52, 3, 21, "welcome", "╻ ╻┏━╸╻  ┏━╸┏━┓┏┳┓┏━╸"},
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
	for _, input := range []string{
		`{"banner":"\u001b[2J"}`, `{"banner":"   "}`, `{`,
		`{"network":{"enable":false}}`, `{"unknown":true}`, `null`, `[]`, `{} {}`,
	} {
		if err := os.WriteFile(custom, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadConfig(options{}); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
	// Reject config files larger than 64 KiB.
	oversize := `{"banner":"` + strings.Repeat("a", 65536) + `"}`
	if err := os.WriteFile(custom, []byte(oversize), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig(options{}); err == nil {
		t.Errorf("accepted >64 KiB config")
	}
	// Relative XDG_CONFIG_HOME must be ignored per XDG spec.
	t.Setenv("WELCOME_CONFIG", "")
	t.Setenv("XDG_CONFIG_HOME", "relative/path")
	if dir := xdgConfigDir(); dir != "" && !filepath.IsAbs(dir) {
		t.Errorf("xdgConfigDir returned relative path %q", dir)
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
	// Memory uses GiB for >=1 GiB and MiB for <1 GiB.
	var small system
	small.memory = 512 << 20
	small.availableMemory(256 << 20)
	var smallCard card
	smallCard.hardware(&small)
	foundMem := ""
	for _, r := range smallCard.rows {
		if r.key == "Memory" {
			foundMem = r.text
		}
	}
	if foundMem != "256/512 MiB · 50%" {
		t.Errorf("sub-GiB memory = %q", foundMem)
	}
	var big system
	big.memory = 16 * gib
	big.availableMemory(8 * gib)
	var bigCard card
	bigCard.hardware(&big)
	for _, r := range bigCard.rows {
		if r.key == "Memory" && r.text != "8.0/16 GiB · 50%" {
			t.Errorf("GiB memory = %q", r.text)
		}
	}
	if got := loadAvg("{ 1.25 1.10 0.95 }"); got != "1m: 1.25 · 5m: 1.10 · 15m: 0.95" {
		t.Errorf("loadAvg = %q", got)
	}
	if got := loadAvg("invalid"); got != "" {
		t.Errorf("invalid loadAvg = %q", got)
	}
	if got := field("a: 1\nmodel name : Test CPU\n", "Hardware", "model name"); got != "Test CPU" {
		t.Errorf("field = %q", got)
	}
	for in, want := range map[string]string{
		"arm64": "ARM64", "aarch64": "ARM64", "x86_64": "x86-64", "amd64": "x86-64",
		"i686": "x86", "armv6l": "ARMv6", "armv7l": "ARMv7", "ppc64le": "PowerPC 64 LE",
		"ppc64": "PowerPC 64", "riscv64": "RISC-V 64", "s390x": "IBM Z", "": "unknown",
	} {
		if got := architecture(in); got != want {
			t.Errorf("architecture(%q) = %q, want %q", in, got, want)
		}
	}
	var disp system
	disp.addDisplay("Main", "3840x2160", 60, true)
	disp.addDisplay("", "invalid", 60, false)
	if len(disp.displays) != 1 || disp.displays[0].key != "Display (Main)" || disp.displays[0].text != "3840×2160 @ 60Hz *" {
		t.Errorf("addDisplay: %+v", disp.displays)
	}
	// CPU sampling helper.
	ticks := [][2]int64{{100, 50}, {200, 100}}
	idx := 0
	read := func() (int64, int64) {
		v := ticks[idx]
		idx++
		return v[0], v[1]
	}
	st := sample(read)
	if u := st.usage(read); u == nil || *u != 50.0 {
		t.Errorf("cpu usage = %v", u)
	}
}

func TestBannerInteriorBlankAndColors(t *testing.T) {
	// Interior blank lines in punctuation glyphs (e.g., ':' and '!') must be preserved.
	lines := glyphs("mono12", ":", 80)
	hasBlank := false
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			hasBlank = true
			break
		}
	}
	if !hasBlank {
		t.Fatalf("colon glyph lost its interior blank row: %q", lines)
	}

	// 256-color fallback omits 24-bit RGB escapes and does not wrap plain spaces.
	s256 := screen{width: 40, color: true, trueColor: false}
	s256.banner("Hi", 42)
	out256 := s256.String()
	if strings.Contains(out256, "\x1b[38;2;") {
		t.Fatalf("256-color banner emitted truecolor ANSI: %q", out256)
	}
	if !strings.Contains(out256, "\x1b[38;5;") {
		t.Fatalf("256-color banner missing 256-color ANSI: %q", out256)
	}
	if strings.Contains(out256, "m \x1b[39m") {
		t.Fatalf("banner wrapped plain spaces in ANSI escapes: %q", out256)
	}

	// Truecolor emits 24-bit RGB escapes when enabled.
	sRGB := screen{width: 40, color: true, trueColor: true}
	sRGB.banner("Hi", 42)
	if !strings.Contains(sRGB.String(), "\x1b[38;2;") {
		t.Fatalf("truecolor banner missing RGB ANSI: %q", sRGB.String())
	}
}

func TestPrintableAndSanitize(t *testing.T) {
	if printable("d\xe9cembre") || printable("\xff") || printable("a\nb") || printable("") {
		t.Error("printable accepted invalid UTF-8, control chars, or empty string")
	}
	if !printable("décembre · 東京") {
		t.Error("printable rejected valid UTF-8")
	}
	got := sanitize("\x1b[31mred\x1b[0m\t\x1b]0;title\aok\r\n\xffé")
	if got != "red ok  é" {
		t.Errorf("sanitize = %q, want %q", got, "red ok  é")
	}
}

func TestMacVersionAndBrewPackages(t *testing.T) {
	var s system
	s.arch = "ARM64"
	s.macVersion("27.0", "26A100")
	if s.osName != "macOS 27.0 (26A100) ARM64" {
		t.Errorf("unmapped macOS version = %q", s.osName)
	}
	s.macVersion("26.1", "25B10")
	if s.osName != "macOS Tahoe 26.1 (25B10) ARM64" {
		t.Errorf("mapped macOS version = %q", s.osName)
	}

	prefix := t.TempDir()
	t.Setenv("HOMEBREW_PREFIX", prefix)
	for _, dir := range []string{"Cellar/git", "Cellar/go", "Cellar/.hidden", "Caskroom/ghostty", "Caskroom/.metadata"} {
		if err := os.MkdirAll(filepath.Join(prefix, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	target := filepath.Join(prefix, "realpkg")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(prefix, "Cellar/linked")); err != nil {
		t.Fatal(err)
	}
	if got := brewPackages(); got != "3 brew · 1 casks" {
		t.Errorf("brewPackages = %q, want %q", got, "3 brew · 1 casks")
	}
}

func TestTerminalFont(t *testing.T) {
	xdg := t.TempDir()
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("HOME", home)

	gdir := filepath.Join(xdg, "ghostty")
	if err := os.MkdirAll(gdir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gdir, "config"), []byte("# comment\nfont-family = \"JetBrains Mono\"\nfont-family = Fallback\nfont-size = 13\n"), 0600); err != nil {
		t.Fatal(err)
	}
	s := system{terminal: "ghostty"}
	if got := s.terminalFont(); got != "JetBrains Mono (13pt)" {
		t.Errorf("ghostty single file = %q", got)
	}
	// Later config file overrides both family and size.
	if err := os.WriteFile(filepath.Join(gdir, "config.ghostty"), []byte("font-family = Iosevka\nfont-size = 15\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := s.terminalFont(); got != "Iosevka (15pt)" {
		t.Errorf("ghostty override file = %q", got)
	}

	term := system{terminal: "Apple_Terminal", terminalFamily: "SF Mono", terminalSize: "12"}
	if got := term.terminalFont(); got != "SF Mono (12pt)" {
		t.Errorf("apple terminal font = %q", got)
	}
}

func TestCLIRun(t *testing.T) {
	var out, errBuf bytes.Buffer
	if code := run([]string{"--help"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "--no-cache") {
		t.Fatalf("--help: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"--version"}, &out, &errBuf); code != 0 || !strings.HasPrefix(out.String(), "welcome ") {
		t.Fatalf("--version: code=%d out=%q", code, out.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"--bogus"}, &out, &errBuf); code != 2 || !strings.Contains(errBuf.String(), "unexpected argument") {
		t.Fatalf("invalid option: code=%d err=%q", code, errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"--config", filepath.Join(t.TempDir(), "missing.json")}, &out, &errBuf); code != 1 {
		t.Fatalf("missing config: code=%d err=%q", code, errBuf.String())
	}

	// End-to-end offline greeting with tainted env vars and fixed uptime.
	t.Setenv("WELCOME_CONFIG", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("WELCOME_UPTIME_SECONDS", "3660")
	t.Setenv("USER", "alice\x1b[31m")
	t.Setenv("HOST", "box\nline.local")
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"--offline", "--no-color", "--no-clear", "--width", "60"}, &out, &errBuf); code != 0 {
		t.Fatalf("offline run: code=%d err=%q", code, errBuf.String())
	}
	text := out.String()
	if strings.Contains(text, "\x1b") {
		t.Fatalf("ANSI leaked into --no-color output: %q", text)
	}
	if !strings.Contains(text, "Welcome back, alice") || !strings.Contains(text, "alice@box line") || !strings.Contains(text, "1 hour · 1 minute") {
		t.Fatalf("unexpected greeting output:\n%s", text)
	}
	checkScreenWidth(t, text, 58)
}
