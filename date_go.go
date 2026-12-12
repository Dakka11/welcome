package main

import (
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/goodsign/monday"
)

func localizedDate(now time.Time, locale string) string {
	// Prefer installed names: the OS controls capitalization and grammatical
	// form. Keep the built-in translations for systems without locale data.
	if locale != "." && locale != ".." && !strings.ContainsRune(locale, '/') {
		var day, month string
		switch runtime.GOOS {
		case "darwin", "freebsd":
			// BSD lc_time_T: 12 short months, 12 months, 7 short days, 7 days.
			data := readText(filepath.Join("/usr/share/locale", locale, "LC_TIME"))
			if names := strings.SplitN(data, "\n", 39); len(names) >= 38 {
				day, month = names[31+int(now.Weekday())], names[12+int(now.Month())-1]
			}
		case "linux":
			day, month = linuxDateNames(locale, now)
		}
		if printable(day) && printable(month) {
			return day + " · " + month + now.Format(" 02 · 15:04")
		}
	}
	// POSIX locale names may have a codeset and a modifier after the territory.
	if i := strings.IndexAny(locale, ".@"); i >= 0 {
		locale = locale[:i]
	}
	return monday.Format(now, dateLayout, monday.Locale(locale))
}
