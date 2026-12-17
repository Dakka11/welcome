package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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
	NoCache  bool `json:"-"`
}

func (n networkConfig) active() bool {
	return n.Enabled && (n.Location || n.IPv4 || n.IPv6)
}

func validBanner(text string) bool {
	return printable(text) && strings.TrimSpace(text) != ""
}

func xdgConfigDir() string {
	if root := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(root) {
		return root
	}
	if home, err := os.UserHomeDir(); err == nil && filepath.IsAbs(home) {
		return filepath.Join(home, ".config")
	}
	return ""
}

func decodeConfig(data []byte, cfg *config) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return fmt.Errorf("expected a JSON object")
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(cfg); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return fmt.Errorf("unexpected trailing data")
	}
	return nil
}

func loadConfig(opts options) (config, error) {
	// Partial settings and pre-network banner files retain the original display.
	cfg := config{Banner: "welcome", Network: networkConfig{
		Enabled: true, Location: true, IPv4: true, IPv6: true, ISP: true,
	}}
	explicit := first(opts.configPath, os.Getenv("WELCOME_CONFIG"))
	var paths []string
	if explicit != "" {
		paths = []string{explicit}
	} else {
		if root := xdgConfigDir(); root != "" {
			paths = append(paths, filepath.Join(root, "welcome", "config.json"))
		}
		paths = append(paths, "welcome.json")
	}
	for _, path := range paths {
		info, err := os.Stat(path)
		if os.IsNotExist(err) && explicit == "" {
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
		data, err := io.ReadAll(io.LimitReader(file, 65537))
		_ = file.Close()
		if err != nil {
			return config{}, err
		}
		if len(data) > 65536 {
			return config{}, fmt.Errorf("%s: expected a regular configuration file of at most 64 KiB", path)
		}
		if err := decodeConfig(data, &cfg); err != nil {
			return config{}, fmt.Errorf("%s: %w", path, err)
		}
		if !validBanner(cfg.Banner) {
			return config{}, fmt.Errorf("%s: banner must be a nonempty single line", path)
		}
		break
	}
	// WELCOME_OFFLINE=0 does not override disabled config, while explicit --online does.
	offline := opts.offline
	if value := os.Getenv("WELCOME_OFFLINE"); value != "" {
		envOffline, err := strconv.ParseBool(value)
		if err != nil {
			return config{}, fmt.Errorf("WELCOME_OFFLINE: expected a boolean")
		}
		offline = offline || envOffline
	}
	if opts.online {
		cfg.Network.Enabled = true
	} else if offline {
		cfg.Network.Enabled = false
	}
	cfg.Network.NoCache = opts.noCache
	cfg.Banner = first(opts.banner, cfg.Banner)
	return cfg, nil
}
