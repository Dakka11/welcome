package main

import (
	"os"
	"path/filepath"
	"strings"
)

func (s *system) terminalFont() string {
	var family, size string
	switch strings.ToLower(s.terminal) {
	case "ghostty":
		var paths []string
		if config := xdgConfigDir(); config != "" {
			paths = append(paths,
				filepath.Join(config, "ghostty", "config"),
				filepath.Join(config, "ghostty", "config.ghostty"),
			)
		}
		if home, err := os.UserHomeDir(); err == nil && filepath.IsAbs(home) {
			paths = append(paths,
				filepath.Join(home, "Library/Application Support/com.mitchellh.ghostty/config"),
				filepath.Join(home, "Library/Application Support/com.mitchellh.ghostty/config.ghostty"),
			)
		}
		for _, path := range paths {
			content := readText(path)
			if content == "" {
				continue
			}
			var fileFamily string
			for _, line := range strings.Split(content, "\n") {
				key, v, ok := strings.Cut(line, "=")
				if !ok {
					continue
				}
				v = strings.Trim(strings.TrimSpace(v), `"`)
				switch strings.TrimSpace(key) {
				case "font-family":
					if v == "" {
						fileFamily = ""
					} else {
						fileFamily = first(fileFamily, v)
					}
				case "font-size":
					if v != "" {
						size = v
					}
				}
			}
			if fileFamily != "" {
				family = fileFamily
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
