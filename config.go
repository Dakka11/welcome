package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

type config struct {
	Banner  string        `json:"banner"`
	Network networkConfig `json:"network"`
}

type networkConfig struct {
	Enabled  bool `json:"enabled"`
	Location bool `json:"location"`
	IPv4     bool `json:"ipv4"`
	IPv6     bool `json:"ipv6"`
	ISP      bool `json:"isp"`
}

func (n networkConfig) active() bool {
	return n.Enabled && (n.Location || n.IPv4 || n.IPv6)
}

func validBanner(text string) bool {
	return utf8.ValidString(text) && printable(text) && strings.TrimSpace(text) != ""
}

func loadConfig(opts options) (config, error) {
	// Partial settings and pre-network banner files retain the original display.
	cfg := config{Banner: "Code.ai", Network: networkConfig{
		Enabled: true, Location: true, IPv4: true, IPv6: true, ISP: true,
	}}
	paths := []string{first(opts.configPath, os.Getenv("WELCOME_CONFIG"))}
	if paths[0] == "" {
		home, _ := os.UserHomeDir()
		root := first(os.Getenv("XDG_CONFIG_HOME"), filepath.Join(home, ".config"))
		paths = []string{filepath.Join(root, "welcome", "config.json"), "welcome.json"}
	}
	for _, path := range paths {
		info, err := os.Stat(path)
		if os.IsNotExist(err) && len(paths) > 1 {
			continue
		}
		if err != nil {
			return config{}, err
		}
		if !info.Mode().IsRegular() || info.Size() > 65536 {
			return config{}, fmt.Errorf("%s: expected a regular configuration file of at most 64 KiB", path)
		}
		file, err := os.Open(path)
		if err != nil {
			return config{}, err
		}
		defer file.Close()
		data, err := io.ReadAll(io.LimitReader(file, 65537))
		if err != nil {
			return config{}, err
		}
		if err := json.Unmarshal(data, &cfg); err != nil {
			return config{}, fmt.Errorf("%s: %w", path, err)
		}
		if !validBanner(cfg.Banner) {
			return config{}, fmt.Errorf("%s: banner must be a nonempty single line", path)
		}
		break
	}
	// An invocation can opt out, but can't re-enable a disabled configuration.
	offline := opts.offline
	if value := os.Getenv("WELCOME_OFFLINE"); value != "" {
		envOffline, err := strconv.ParseBool(value)
		if err != nil {
			return config{}, fmt.Errorf("WELCOME_OFFLINE: expected a boolean")
		}
		offline = offline || envOffline
	}
	if offline {
		cfg.Network.Enabled = false
	}
	cfg.Banner = first(opts.banner, cfg.Banner)
	return cfg, nil
}
