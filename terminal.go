package main

import (
	"os"
	"path/filepath"
	"strings"
)

func (s *system) terminalFont() string {
	home, _ := os.UserHomeDir()
	config := first(os.Getenv("XDG_CONFIG_HOME"), filepath.Join(home, ".config"))
	var family, size string
	switch strings.ToLower(s.terminal) {
	case "ghostty":
		for _, path := range []string{
			filepath.Join(config, "ghostty", "config"),
			filepath.Join(config, "ghostty", "config.ghostty"),
			filepath.Join(home, "Library/Application Support/com.mitchellh.ghostty/config"),
			filepath.Join(home, "Library/Application Support/com.mitchellh.ghostty/config.ghostty"),
		} {
			for _, line := range strings.Split(readText(path), "\n") {
				key, v, ok := strings.Cut(line, "=")
				if !ok {
					continue
				}
				v = strings.Trim(strings.TrimSpace(v), `"`)
				switch strings.TrimSpace(key) {
				case "font-family":
					family = first(family, v)
				case "font-size":
					size = v
				}
			}
		}
	case "apple_terminal", "terminal":
		family, size = s.terminalFamily, s.terminalSize
	}
	if !printable(family) {
		return ""
	}
	if printable(size) {
		family += " (" + size + "pt)"
	}
	return family
}
