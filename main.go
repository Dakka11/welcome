package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func join(a, sep, b string) string {
	if a == "" || b == "" {
		return a + b
	}
	return a + sep + b
}

const dateLayout = "Monday · January 02 · 15:04"

func localDate(now time.Time) string {
	locale := first(os.Getenv("LC_ALL"), os.Getenv("LC_TIME"), os.Getenv("LANG"), "C")
	if locale == "C" || locale == "POSIX" || strings.HasPrefix(locale, "C.") || strings.HasPrefix(locale, "en_") {
		return now.Format(dateLayout)
	}
	return localizedDate(now, locale)
}

func terminal() (columns int, tty bool) {
	columns, _ = strconv.Atoi(os.Getenv("COLUMNS"))
	// Shells can also have a terminal width when stdout is piped.
	for _, f := range []*os.File{os.Stdout, os.Stdin, os.Stderr} {
		if size, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ); err == nil {
			tty = f == os.Stdout
			if columns <= 0 {
				columns = int(size.Col)
			}
			break
		}
	}
	if columns <= 0 {
		columns = 80
	}
	return columns, tty
}

func main() {
	opts, err := parseOptions(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "welcome: %v\nTry 'welcome --help' for usage.\n", err)
		os.Exit(2)
	}
	if opts.help {
		fmt.Print(usage)
		return
	}
	if opts.version {
		fmt.Println("welcome", version)
		return
	}

	cfg, err := loadConfig(opts)
	if err != nil {
		fmt.Fprintln(os.Stderr, "welcome:", err)
		os.Exit(1)
	}
	columns, tty := terminal()
	if opts.width != 0 {
		columns = opts.width
	}
	term := os.Getenv("TERM")
	interactive := tty && term != "" && term != "dumb"
	s := screen{
		width: max(34, min(88, columns-2)),
		color: interactive && !opts.noColor && os.Getenv("NO_COLOR") == "",
	}
	// Keep platform collection on the main thread. Only this worker writes
	// to the screen buffer until the banner and header are complete.
	var intro queryGroup
	var header, greeting, date string
	intro.run(func() {
		user := os.Getenv("USER")
		greeting = "Welcome back, " + first(user, "developer")
		date = localDate(time.Now())
		host, _ := os.Hostname()
		host, _, _ = strings.Cut(first(os.Getenv("HOST"), host), ".")
		header = first(user, "unknown") + "@" + host
		if interactive && !opts.noClear {
			s.WriteString("\x1b[H\x1b[2J\x1b[3J")
		}
		s.WriteByte('\n')
		s.banner(cfg.Banner, columns)
	})
	machine := collect(cfg.Network)
	intro.Wait()
	s.render(header, greeting, date, machine, quotes[rand.IntN(len(quotes))])
	fmt.Print(s.String())
}
