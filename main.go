package main

import (
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	osuser "os/user"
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

func supportsTrueColor() bool {
	ct := strings.ToLower(os.Getenv("COLORTERM"))
	return ct == "truecolor" || ct == "24bit"
}

func currentUser() string {
	if name := strings.TrimSpace(sanitize(first(os.Getenv("USER"), os.Getenv("LOGNAME")))); name != "" {
		return name
	}
	if u, err := osuser.Current(); err == nil {
		return strings.TrimSpace(sanitize(u.Username))
	}
	return ""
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

func run(args []string, stdout, stderr io.Writer) int {
	opts, err := parseOptions(args)
	if err != nil {
		fmt.Fprintf(stderr, "welcome: %v\nTry 'welcome --help' for usage.\n", err)
		return 2
	}
	if opts.help {
		fmt.Fprint(stdout, usage)
		return 0
	}
	if opts.version {
		fmt.Fprintln(stdout, "welcome", version)
		return 0
	}

	cfg, err := loadConfig(opts)
	if err != nil {
		fmt.Fprintln(stderr, "welcome:", err)
		return 1
	}
	columns, tty := terminal()
	if opts.width != 0 {
		columns = opts.width
	}
	term := os.Getenv("TERM")
	interactive := tty && term != "" && term != "dumb"
	color := interactive && !opts.noColor && os.Getenv("NO_COLOR") == ""
	s := screen{
		width:     max(34, min(88, columns-2)),
		color:     color,
		trueColor: color && supportsTrueColor(),
	}
	// Keep platform collection on the main thread. Only this worker writes
	// to the screen buffer until the banner and header are complete.
	var intro queryGroup
	var header, greeting, date string
	intro.run(func() {
		user := currentUser()
		greeting = "Welcome back, " + first(user, "developer")
		date = localDate(time.Now())
		host, _ := os.Hostname()
		host, _, _ = strings.Cut(strings.TrimSpace(sanitize(first(os.Getenv("HOST"), host))), ".")
		header = first(user, "unknown")
		if host != "" {
			header += "@" + host
		}
		if interactive && !opts.noClear {
			s.WriteString("\x1b[H\x1b[2J\x1b[3J")
		}
		s.WriteByte('\n')
		s.banner(cfg.Banner, columns)
	})
	machine := collect(cfg.Network)
	intro.Wait()
	s.render(header, greeting, date, machine, quotes[rand.IntN(len(quotes))])
	fmt.Fprint(stdout, s.String())
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
