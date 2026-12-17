package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const appleLarge = `                     ..'
                 ,xNMM.
               .OMMMMo
               lMM"
     .;loddo:.  .olloddol;.
   cKMMMMMMMMMMNWMMMMMMMMMM0:
 .KMMMMMMMMMMMMMMMMMMMMMMMWd.
 XMMMMMMMMMMMMMMMMMMMMMMMX.
;MMMMMMMMMMMMMMMMMMMMMMMM:
:MMMMMMMMMMMMMMMMMMMMMMMM:
.MMMMMMMMMMMMMMMMMMMMMMMMX.
 kMMMMMMMMMMMMMMMMMMMMMMMMWd.
 'XMMMMMMMMMMMMMMMMMMMMMMMMMMk
  'XMMMMMMMMMMMMMMMMMMMMMMMMK.
    kMMMMMMMMMMMMMMMMMMMMMMd
     ;KMMMMMMMWXXWMMMMMMMk.
       "cooc*"    "*coo'`

const appleSmall = "        .:'\n    __ :'__\n .'`__`-'__``.\n:__________.-'\n:_________:\n :_________`-;\n  `.__.-.__.'"

func (s *system) macVersion(version, build string) {
	s.logo = artwork{
		compact:  appleSmall,
		wide:     appleLarge,
		gradient: []color{accent, blue, indigo, cobalt, periwinkle, violet, purple, magenta, pink},
	}
	major, _, _ := strings.Cut(version, ".")
	name := ""
	s.osColor = value
	switch major {
	case "26":
		name, s.osColor = "Tahoe", blue
	case "15":
		name, s.osColor = "Sequoia", green
	case "14":
		name, s.osColor = "Sonoma", magenta
	case "13":
		name, s.osColor = "Ventura", purple
	case "12":
		name, s.osColor = "Monterey", accent
	case "11":
		name, s.osColor = "Big Sur", blue
	}
	s.osName = fmt.Sprintf("%s %s (%s) %s", join("macOS", " ", name), version, first(build, "unknown"), s.arch)
}

func brewPackages() string {
	for _, prefix := range []string{os.Getenv("HOMEBREW_PREFIX"), "/opt/homebrew", "/usr/local"} {
		if prefix == "" {
			continue
		}
		entries, err := os.ReadDir(filepath.Join(prefix, "Cellar"))
		if err != nil {
			continue
		}
		count := func(dir string, items []os.DirEntry) int {
			n := 0
			for _, entry := range items {
				if strings.HasPrefix(entry.Name(), ".") {
					continue
				}
				if entry.IsDir() {
					n++
				} else if entry.Type()&os.ModeSymlink != 0 {
					if info, err := os.Stat(filepath.Join(prefix, dir, entry.Name())); err == nil && info.IsDir() {
						n++
					}
				}
			}
			return n
		}
		casks, _ := os.ReadDir(filepath.Join(prefix, "Caskroom"))
		return fmt.Sprintf("%d brew · %d casks", count("Cellar", entries), count("Caskroom", casks))
	}
	return ""
}
