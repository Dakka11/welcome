package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOptionOverrides(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "custom settings.json")
	if err := os.WriteFile(path, []byte(`{"banner":"File","network":{"enabled":true,"isp":false}}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WELCOME_CONFIG", filepath.Join(root, "missing.json"))
	t.Setenv("WELCOME_OFFLINE", "0")
	for _, args := range [][]string{
		{"--config", path, "--banner=-a=b", "--offline", "--width=60"},
		{"-o", "-c=" + path, "-w", "60", "-b=-a=b"},
		{"--online", "--offline", "-c", path, "-w", "60", "-b=-a=b"},
	} {
		opts, err := parseOptions(args)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := loadConfig(opts)
		if err != nil || cfg.Banner != "-a=b" || cfg.Network.active() || cfg.Network.ISP || opts.width != 60 {
			t.Fatalf("%q: %+v, width %d, error %v", args, cfg, opts.width, err)
		}
	}

	// --online overrides disabled config and WELCOME_OFFLINE; --no-cache sets NoCache.
	disabled := filepath.Join(root, "disabled.json")
	if err := os.WriteFile(disabled, []byte(`{"network":{"enabled":false}}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WELCOME_OFFLINE", "1")
	opts, err := parseOptions([]string{"--config", disabled, "--offline", "--online", "--no-cache"})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfig(opts)
	if err != nil || !cfg.Network.active() || !cfg.Network.NoCache {
		t.Fatalf("--online/--no-cache: %+v, err=%v", cfg, err)
	}
}

func TestInvalidOptions(t *testing.T) {
	for _, args := range [][]string{
		{"--unknown"}, {"text"}, {"--", "text"}, {"--offline=false"}, {"--online=true"}, {"--no-cache=true"},
		{"--config="}, {"-c"}, {"--banner", "--offline"}, {"-b", " "},
		{"--banner=\x1b[2J"}, {"--banner", "two\nlines"}, {"--banner=\xff"},
		{"--width=0"}, {"-w", "-1"}, {"--width=wide"},
	} {
		if _, err := parseOptions(args); err == nil {
			t.Errorf("accepted %q", args)
		}
	}
}
